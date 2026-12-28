package scan

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// AI đoán nhóm "Đồ điện tử" (foods.not_dish) cao nhất
const electronicsHigh = `[{"label":"dien_tu","confidence":0.95},{"label":"pho","confidence":0.04}]`

func addFood(t *testing.T, db *gorm.DB, f food.Food) food.Food {
	t.Helper()
	if err := db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
	return f
}

func tick(t *testing.T, db *gorm.DB, label string, notDish bool) {
	t.Helper()
	res := db.Model(&food.Food{}).Where("label = ?", label).Update("not_dish", notDish)
	if res.Error != nil || res.RowsAffected != 1 {
		t.Fatalf("tick %s: %v, %d dòng", label, res.Error, res.RowsAffected)
	}
}

func brief(res *Response) string {
	var items []string
	for _, r := range res.Results {
		items = append(items, fmt.Sprintf("%d:%s", r.Rank, r.FoodName))
	}
	name := "chưa rõ"
	if res.Food != nil {
		name = res.Food.Label
	}
	return fmt.Sprintf("%s %t [%s]", name, res.Recognized, strings.Join(items, " "))
}

// Hạng 1 là nhóm không phải món ăn: "Chưa rõ", không phải lỗi danh mục. Món hạng 2 giữ hạng 2, kể cả khi ngưỡng của model
// thấp hơn độ tin cậy của nó. DB vẫn giữ đúng những gì AI trả.
func TestNotDishIsNotRecognized(t *testing.T) {
	for _, tc := range []struct {
		name, predictions string
		threshold         float64
		want              string
		saved             int64
	}{
		{"hạng 1", electronicsHigh, 0.6, "chưa rõ false [2:Phở]", 2},
		{"hạng 2 vượt ngưỡng thấp", `[{"label":"dien_tu","confidence":0.5},{"label":"pho","confidence":0.45}]`, 0.4, "chưa rõ false [2:Phở]", 2},
		{"hạng 2 là nhóm", `[{"label":"pho","confidence":0.9},{"label":"dien_tu","confidence":0.05},{"label":"bun_bo_hue","confidence":0.03}]`, 0.6, "pho true [1:Phở 3:Bún bò Huế]", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newTestDB(t)
			addFood(t, db, food.Food{Name: "Đồ điện tử", Label: "dien_tu", NotDish: true})
			res, err := newTestService(t, db, tc.predictions, tc.threshold).Create(t.Context(), CreateInput{
				UserID: uid(uuid.New()), Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg",
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := brief(res); got != tc.want || res.CatalogMismatch {
				t.Errorf("%s, catalog_mismatch=%t; muốn %s, false", got, res.CatalogMismatch, tc.want)
			}
			var saved int64
			db.Model(&ScanResult{}).Count(&saved)
			if saved != tc.saved {
				t.Errorf("DB có %d kết quả, muốn %d", saved, tc.saved)
			}
		})
	}
}

// Lọc lúc trả: lượt lưu trước khi admin tick cũng thành "Chưa rõ", bỏ tick thì trở lại như cũ.
func TestNotDishFollowsCurrentTick(t *testing.T) {
	db := newTestDB(t)
	addFood(t, db, food.Food{Name: "Đồ điện tử", Label: "dien_tu"})
	me := uuid.New()
	svc := newTestService(t, db, electronicsHigh, 0.6)
	saved, err := svc.Create(t.Context(), CreateInput{UserID: &me, Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		notDish bool
		want    string
	}{
		{false, "dien_tu true [1:Đồ điện tử 2:Phở]"},
		{true, "chưa rõ false [2:Phở]"},
		{false, "dien_tu true [1:Đồ điện tử 2:Phở]"},
	} {
		tick(t, db, "dien_tu", step.notDish)
		one, err := svc.Get(saved.ScanID, me)
		if err != nil {
			t.Fatal(err)
		}
		page, err := svc.List(&me, ListQuery{Page: 1, Size: 10})
		if err != nil {
			t.Fatal(err)
		}
		if a, b := brief(one), brief(&page.Items[0]); a != step.want || b != step.want {
			t.Errorf("not_dish=%t: chi tiết %s, lịch sử %s; muốn %s", step.notDish, a, b, step.want)
		}
	}
}

// Người dùng không chọn được nhóm này làm món đúng. Lượt đã chọn trước khi tick thành "Chưa rõ": app đọc confirmed_food_id trước
// food nên phải bỏ cả hai, và không quay về món AI đoán (người dùng đã nói món đó sai).
func TestNotDishCannotBeConfirmed(t *testing.T) {
	db := newTestDB(t)
	group := addFood(t, db, food.Food{Name: "Đồ điện tử", Label: "dien_tu"})
	me := uuid.New()
	svc := newTestService(t, db, `[{"label":"pho","confidence":0.95}]`, 0.6)
	saved, err := svc.Create(t.Context(), CreateInput{UserID: &me, Source: UPLOAD, Image: []byte("jpeg"), ImageURL: "http://img/1.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Confirm(saved.ScanID, me, &ConfirmRequest{FoodID: group.FoodID}); err != nil {
		t.Fatalf("chọn trước khi tick: %v", err)
	}
	tick(t, db, "dien_tu", true)
	if got, err := svc.Get(saved.ScanID, me); err != nil || got.ConfirmedFoodID != nil || got.ConfirmedAt != nil || brief(got) != "chưa rõ false [1:Phở]" {
		t.Errorf("lượt đã chọn nhóm này: %s, confirmed_food_id %v, %v", brief(got), got.ConfirmedFoodID, err)
	}
	if _, err := svc.Confirm(saved.ScanID, me, &ConfirmRequest{FoodID: group.FoodID}); !errors.Is(err, food.ErrFoodNotFound) {
		t.Errorf("chọn sau khi tick: %v, muốn %v", err, food.ErrFoodNotFound)
	}
	var pho food.Food
	db.First(&pho, "label = ?", "pho")
	if got, err := svc.Confirm(saved.ScanID, me, &ConfirmRequest{FoodID: pho.FoodID}); err != nil || got.Food == nil || got.Food.Label != "pho" {
		t.Errorf("chọn món thật: %+v, %v", got, err)
	}
}

// Quét bằng điện thoại: khung có nhóm này đứng đầu tính như khung dưới ngưỡng, app không nhận tên của nó.
func TestPhoneSessionSkipsNotDish(t *testing.T) {
	env, _ := newSessionEnv(t)
	db := env.s.h.svc.repo.db
	addFood(t, db, food.Food{Name: "Đồ điện tử", Label: "dien_tu", NotDish: true})
	me := uuid.New()
	id := env.open(me)
	frames := func(reply string, streaks ...float64) (last map[string]any) {
		t.Helper()
		for i, want := range streaks {
			code, got := env.frame(id, me, reply)
			if code != 200 || got["streak"] != want {
				t.Fatalf("khung %d của %s: %d %v, muốn streak %v", i+1, reply, code, got, want)
			}
			last = got
		}
		return last
	}

	if got := frames(electronicsHigh, 0, 0, 0, 0, 0, 0); got["status"] != SessionScanning || got["top"] != nil || got["scan"] != nil {
		t.Fatalf("điện thoại trước camera: %v", got)
	}
	frames(phoHigh, 1, 2, 3)
	frames(electronicsHigh, 0) // lia qua đồ điện tử: đếm lại từ đầu
	got := frames(phoHigh, 1, 2, 3, 4, 5)
	sc, _ := got["scan"].(map[string]any)
	if got["status"] != SessionConfirmed || sc["recognized"] != true {
		t.Fatalf("món thật sau đó: %v", got)
	}
	var n int64
	db.Model(&Scan{}).Count(&n)
	if n != 1 {
		t.Errorf("lưu %d lượt quét, muốn 1", n)
	}
}

// Kiosk khi AI chưa biết dấu tick (version train trước lúc tick) và vẫn chốt nhóm này: máy nhận "không nhận diện được".
func TestKioskGetsUnknownForNotDish(t *testing.T) {
	env, devices := newSessionEnv(t)
	env.s.now = time.Now // scan lưu created_at theo giờ thật
	tick(t, env.s.h.svc.repo.db, "pho", true)
	owner := uuid.New()
	created, err := devices.Create(owner, &device.CreateRequest{Name: "Kiosk"})
	if err != nil {
		t.Fatal(err)
	}
	env.r.POST("/devices/frames", env.s.h.UploadFrame)
	env.do("POST", "/devices/scan-start", uuid.Nil, created.DeviceID, nil, "")
	var got map[string]any
	for range 5 { // AI giả chốt "pho" ở khung thứ 5
		_, got = env.do("POST", "/devices/frames", owner, created.DeviceID, bytes.NewBuffer(testdb.JPEG()), "image/jpeg")
	}
	_, latest := env.do("GET", "/devices/me/latest", uuid.Nil, created.DeviceID, nil, "")
	sc, _ := latest["scan"].(map[string]any)
	if got["scan_id"] == nil || got["food"] != nil || sc == nil || sc["recognized"] != false || sc["food"] != nil {
		t.Errorf("khung chốt %v, me/latest %v", got, latest)
	}
}
