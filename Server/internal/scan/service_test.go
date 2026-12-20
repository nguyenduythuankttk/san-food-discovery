package scan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// newTestService: DB SQLite có 2 món (pho, bun_bo_hue) và service AI giả luôn trả predictions cho trước.
func newTestService(t *testing.T, db *gorm.DB, predictions string, threshold float64) *Service {
	t.Helper()
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"predictions":` + predictions + `}`))
	}))
	t.Cleanup(ai.Close)
	return NewService(NewRepository(db), food.NewRepository(db), aiclient.New(ai.URL), threshold)
}

func uid(u uuid.UUID) *uuid.UUID { return &u }

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t)
	if err := db.AutoMigrate(&food.Food{}, &food.FoodTranslation{}, &food.FoodAllergen{}, &Scan{}, &ScanResult{}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []food.Food{{Name: "Phở", Label: "pho"}, {Name: "Bún bò Huế", Label: "bun_bo_hue"}} {
		if err := db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// Ý cô: confidence thấp = "không phải món ăn". Scan vẫn lưu đủ top-k để xem chi tiết,
// nhưng recognized chỉ true khi dự đoán hạng 1 đạt ngưỡng AI_MIN_CONFIDENCE.
func TestCreateMarksRecognizedByThreshold(t *testing.T) {
	for _, tc := range []struct {
		name, predictions string
		recognized        bool
		results           int
		top               string // tên món hạng 1, "" khi không có kết quả nào
	}{
		{"tren nguong", `[{"label":"pho","confidence":0.92},{"label":"bun_bo_hue","confidence":0.05}]`, true, 2, "Phở"},
		{"dung bang nguong", `[{"label":"pho","confidence":0.6}]`, true, 1, "Phở"},
		{"duoi nguong van luu top-k", `[{"label":"pho","confidence":0.4},{"label":"bun_bo_hue","confidence":0.3}]`, false, 2, "Phở"},
		{"AI tra chua sap xep", `[{"label":"bun_bo_hue","confidence":0.1},{"label":"pho","confidence":0.8}]`, true, 2, "Phở"},
		// label hạng 1 lạ: hạng 2 vẫn không được nhận diện, dù vượt ngưỡng.
		{"label la o hang 1", `[{"label":"mon_la","confidence":0.9},{"label":"pho","confidence":0.8}]`, false, 1, ""},
		{"khong khop mon nao", `[{"label":"mon_la","confidence":0.9}]`, false, 0, ""},
		{"AI khong tra gi", `[]`, false, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestService(t, newTestDB(t), tc.predictions, 0.6)
			res, err := svc.Create(context.Background(), CreateInput{
				UserID: uid(uuid.New()), Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg",
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.Recognized != tc.recognized || res.Threshold != 0.6 || len(res.Results) != tc.results {
				t.Fatalf("recognized=%v threshold=%v results=%d, want recognized=%v threshold=0.6 results=%d",
					res.Recognized, res.Threshold, len(res.Results), tc.recognized, tc.results)
			}
			if tc.name == "label la o hang 1" && (res.Results[0].Rank != 2 || res.Food != nil) {
				t.Fatalf("khong duoc nang hang: %+v", res)
			}
			if tc.top != "" && (res.Results[0].Rank != 1 || res.Results[0].FoodName != tc.top) {
				t.Fatalf("hang 1 = %+v, want %q", res.Results[0], tc.top)
			}
		})
	}
}

func TestScanKeepsModelThreshold(t *testing.T) {
	for _, tc := range []struct {
		name, metadata string
		threshold      float64
		recognized     bool
		versioned      bool
	}{
		{"version 2", `,"threshold":0.7,"model_version":2`, 0.7, false, true},
		{"AI cũ", "", 0.6, true, false},
		{"ngưỡng bằng 0", `,"threshold":0,"model_version":2`, 0, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newTestDB(t)
			ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"predictions":[{"label":"pho","confidence":0.65}]` + tc.metadata + `}`))
			}))
			defer ai.Close()
			svc := NewService(NewRepository(db), food.NewRepository(db), aiclient.New(ai.URL), 0.6)
			userID := uuid.New()
			got, err := svc.Create(t.Context(), CreateInput{UserID: &userID, Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg"})
			if err != nil {
				t.Fatal(err)
			}
			var saved Scan
			if err := db.First(&saved, got.ScanID).Error; err != nil {
				t.Fatal(err)
			}
			if (saved.Threshold != nil) != tc.versioned || (saved.ModelVersion != nil) != tc.versioned {
				t.Fatalf("metadata trong DB: %+v", saved)
			}
			got, err = svc.Get(got.ScanID, userID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Recognized != tc.recognized || got.Threshold != tc.threshold || (got.Food != nil) != tc.recognized || (tc.versioned && (got.ModelVersion == nil || *got.ModelVersion != 2)) {
				t.Fatalf("scan: %+v", got)
			}
		})
	}
}

// recognized được tính lúc trả về, không lưu thành cột: GET /scans và GET /scans/:id cho cùng kết quả với lúc tạo,
// và khi đổi AI_MIN_CONFIDENCE thì scan cũ được đánh giá lại theo ngưỡng mới.
func TestRecognizedIsComputedOnRead(t *testing.T) {
	db := newTestDB(t)
	userID := uuid.New()
	svc := newTestService(t, db, `[{"label":"pho","confidence":0.4}]`, 0.6)
	created, err := svc.Create(context.Background(), CreateInput{
		UserID: &userID, Source: ESP32, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg",
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.Get(created.ScanID, userID)
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.List(&userID, ListQuery{Page: 1, Size: 20})
	if err != nil {
		t.Fatal(err)
	}
	if got.Recognized || len(list.Items) != 1 || list.Items[0].Recognized || list.Items[0].Threshold != 0.6 {
		t.Fatalf("nguong 0.6: get=%+v list=%+v, want recognized=false", got, list.Items)
	}

	lower := newTestService(t, db, `[]`, 0.3)
	got, err = lower.Get(created.ScanID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Recognized || got.Threshold != 0.3 {
		t.Fatalf("nguong 0.3: recognized=%v threshold=%v, want true 0.3", got.Recognized, got.Threshold)
	}
}

// Luồng stream: dự đoán do AI service gửi sẵn. Service phải lưu đúng các con số đó và không gọi AI
// (gọi lại AI trên ảnh đã nén cho con số khác với lúc chốt, có khi ra món khác).
func TestCreateKeepsGivenPredictionsAndSkipsAI(t *testing.T) {
	db := newTestDB(t)
	called := false
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.Write([]byte(`{"predictions":[{"label":"bun_bo_hue","confidence":0.99}]}`))
	}))
	t.Cleanup(ai.Close)
	svc := NewService(NewRepository(db), food.NewRepository(db), aiclient.New(ai.URL), 0.6)

	frames := uint(5)
	res, err := svc.Create(context.Background(), CreateInput{
		UserID: uid(uuid.New()), Source: ESP32, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg",
		Predictions:     []aiclient.Prediction{{Label: "bun_bo_hue", Confidence: 0.2}, {Label: "pho", Confidence: 0.71}},
		FramesConfirmed: &frames,
	})
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("service da goi AI du da co san predictions")
	}
	if !res.Recognized || len(res.Results) != 2 || res.Results[0].FoodName != "Phở" || res.Results[0].Confidence != 0.71 ||
		res.FramesConfirmed == nil || *res.FramesConfirmed != 5 {
		t.Fatalf("got %+v", res)
	}

	// ảnh chụp 1 lần (không có predictions): vẫn gọi AI, frames_confirmed để trống
	res, err = svc.Create(context.Background(), CreateInput{
		UserID: uid(uuid.New()), Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/2.jpg",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !called || res.Results[0].FoodName != "Bún bò Huế" || res.FramesConfirmed != nil {
		t.Fatalf("anh chup 1 lan: called=%v res=%+v", called, res)
	}
}

// AI trả mã chuẩn (labels_map.to_dish_code). Món đổi theo mã chuẩn của label: dòng cũ lưu nguyên văn ("Tau_Hu", trước khi
// Go chuẩn hoá label) vẫn khớp "tau_hu"; 2 dòng cũ cùng mã thì lấy món food_id nhỏ nhất, trừ khi có dòng lưu đúng mã
// (món so label cũ khớp: "banh_can" thắng "Banh-Can" dù tạo sau). Lượt train gửi AI cùng món đó (food.FoodsByCode).
// Label gửi tới không theo mã chuẩn (POST /devices/recognitions nhận label tuỳ ý) cũng so theo mã chuẩn: "Phở" -> "pho".
func TestCreateMatchesLegacyLabel(t *testing.T) {
	db := newTestDB(t)
	legacy, twin := food.Food{Name: "Tàu hũ", Label: "Tau_Hu"}, food.Food{Name: "Tàu hũ nước đường", Label: "tau-hu"}
	oldCan, exact := food.Food{Name: "Bánh căn cũ", Label: "Banh-Can"}, food.Food{Name: "Bánh căn", Label: "banh_can"}
	for _, f := range []*food.Food{&legacy, &twin, &oldCan, &exact} {
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := newTestService(t, db, `[{"label":"tau_hu","confidence":0.9},{"label":"banh_can","confidence":0.06},{"label":"Phở","confidence":0.04}]`, 0.6)
	uid := uuid.New()
	res, err := svc.Create(context.Background(), CreateInput{UserID: &uid, Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Recognized || len(res.Results) != 3 || res.Results[0].FoodID != legacy.FoodID || res.Results[0].FoodName != "Tàu hũ" ||
		res.Food == nil || res.Food.FoodID != legacy.FoodID || res.Results[1].FoodID != exact.FoodID || res.Results[2].FoodName != "Phở" {
		t.Fatalf("dong cu khong khop ma AI: %+v", res)
	}
}

func TestParsePredictions(t *testing.T) {
	got, err := ParsePredictions(` [{"label":" pho ","confidence":1},{"label":"bun_bo_hue","confidence":0}] `)
	if err != nil || len(got) != 2 || got[0].Label != "pho" || got[0].Confidence != 1 {
		t.Fatalf("hop le: %v %v", got, err)
	}
	for _, raw := range []string{
		``, `null`, `{}`, `[]`, `"pho"`, `[{"label":"","confidence":0.5}]`, `[{"confidence":0.5}]`,
		`[{"label":"pho","confidence":1.01}]`, `[{"label":"pho","confidence":-1}]`, `[{"label":"pho","confidence":"cao"}]`,
		`[` + strings.Repeat(`{"label":"pho","confidence":0.1},`, 10) + `{"label":"pho","confidence":0.1}]`, // 11 phần tử
	} {
		if _, err := ParsePredictions(raw); err == nil {
			t.Errorf("ParsePredictions(%.40q) khong bao loi", raw)
		}
	}
}

// N2-S4: mọi chỗ trả scan có "food" (tên 3 thứ tiếng + mã dị ứng): món đã xác nhận, chưa xác nhận thì món hạng 1
// khi nhận diện được, còn lại null. Thiếu bản dịch thì tên lùi về vi (kiosk luôn có chữ để hiện).
func TestScanResponseCarriesFood(t *testing.T) {
	db := newTestDB(t)
	if err := food.BackfillVI(db); err != nil {
		t.Fatal(err)
	}
	var pho, bun food.Food
	db.First(&pho, "label = ?", "pho")
	db.First(&bun, "label = ?", "bun_bo_hue")
	db.Create(&food.FoodTranslation{FoodID: pho.FoodID, Lang: "en", Name: "Pho"})
	db.Create(&food.FoodTranslation{FoodID: pho.FoodID, Lang: "ja", Name: "フォー"})
	db.Create(&food.FoodAllergen{FoodID: pho.FoodID, AllergenCode: "fish_sauce"})

	user := uuid.New()
	create := func(preds string) *Response {
		res, err := newTestService(t, db, preds, 0.6).Create(context.Background(), CreateInput{
			UserID: &user, Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg",
		})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := create(`[{"label":"pho","confidence":0.9},{"label":"bun_bo_hue","confidence":0.05}]`)
	if f := res.Food; f == nil || f.Label != "pho" || f.Names["vi"] != "Phở" || f.Names["en"] != "Pho" || f.Names["ja"] != "フォー" ||
		len(f.Allergens) != 1 || f.Allergens[0] != "fish_sauce" {
		t.Fatalf("food: %+v", res.Food)
	}
	if res.Results[0].FoodName != "Phở" { // tên trong results giữ vi như trước
		t.Fatalf("results[0].food_name = %q", res.Results[0].FoodName)
	}
	if low := create(`[{"label":"pho","confidence":0.3}]`); low.Food != nil {
		t.Fatalf("chua nhan dien duoc thi food = null, nhan %+v", low.Food)
	}
	// người dùng chọn món khác -> food = món đã xác nhận; bún bò chưa có en/ja -> lùi vi
	svc := newTestService(t, db, `[]`, 0.6)
	got, err := svc.Confirm(res.ScanID, user, &ConfirmRequest{FoodID: bun.FoodID})
	if err != nil {
		t.Fatal(err)
	}
	if f := got.Food; f == nil || f.FoodID != bun.FoodID || f.Names["en"] != "Bún bò Huế" || f.Names["ja"] != "Bún bò Huế" || len(f.Allergens) != 0 {
		t.Fatalf("food sau confirm: %+v", got.Food)
	}
	list, err := svc.List(&user, ListQuery{Page: 1, Size: 10})
	if err != nil || len(list.Items) != 2 || list.Items[0].Food != nil && list.Items[0].Food.FoodID == 0 {
		t.Fatalf("list: %v %+v", err, list)
	}
}

// GET /admin/scans (N6-W7): userID = nil -> scan của mọi người, mới nhất trước; có userID -> chỉ scan người đó xem được
func TestListAllForAdmin(t *testing.T) {
	db := newTestDB(t)
	svc := newTestService(t, db, `[{"label":"pho","confidence":0.9}]`, 0.6)
	a, b := uuid.New(), uuid.New()
	for _, u := range []uuid.UUID{a, b, b} {
		if _, err := svc.Create(context.Background(), CreateInput{UserID: uid(u), Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg"}); err != nil {
			t.Fatal(err)
		}
	}
	db.Model(&Scan{}).Where("user_id = ?", a).Update("created_at", time.Now().Add(-time.Hour)) // scan của a cũ nhất
	all, err := svc.List(nil, ListQuery{Page: 1, Size: 1})
	if err != nil || all.Total != 3 || len(all.Items) != 1 || *all.Items[0].UserID != b {
		t.Fatalf("admin: %v %+v", err, all)
	}
	mine, err := svc.List(&a, ListQuery{Page: 1, Size: 10})
	if err != nil || mine.Total != 1 || *mine.Items[0].UserID != a {
		t.Fatalf("user a: %v %+v", err, mine)
	}
}
