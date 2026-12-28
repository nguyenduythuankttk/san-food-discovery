package routes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	"github.com/nguyenduythuankttk/PBL4/server/internal/checkin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/recommend"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Nhóm không phải món ăn (foods.not_dish) ở những chỗ khác ngoài danh sách món: thực đơn, gợi ý quán, tìm quán, nhật ký check-in.
func TestNotDishOutsideFoodList(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &food.Food{}, &food.FoodImage{}, &food.Size{}, &food.FoodVariant{}, &food.FoodTranslation{}, &food.FoodAllergen{},
		&store.Store{}, &store.StoreImage{}, &menu.Menu{}, &scan.Scan{}, &scan.ScanResult{}, &checkin.Checkin{}); err != nil {
		t.Fatal(err)
	}
	create := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(&food.Size{Code: "M", Name: "Vừa"})
	group := food.Food{Name: "Đồ điện tử", Label: "dien_tu", NotDish: true, Variants: []food.FoodVariant{{SizeCode: "M"}}}
	create(&group)
	st := store.Store{Name: "Quán cô Ba", Address: "12 Đồ Bàn, Đà Nẵng"}
	create(&st)

	// thực đơn: chủ quán không thêm được, theo mã hay theo tên
	menus := menu.NewService(menu.NewRepository(db), store.NewRepository(db), food.NewRepository(db))
	for _, req := range []menu.CreateRequest{{FoodID: group.FoodID}, {FoodName: group.Name}} {
		req.Size, req.Price = "M", decimal.NewFromInt(30000)
		if _, err := menus.Create(st.StoreID, &req); !errors.Is(err, food.ErrFoodNotFound) {
			t.Errorf("thêm vào thực đơn %+v: %v, muốn %v", req, err, food.ErrFoodNotFound)
		}
	}

	guest := user.User{UserName: "khach", Email: "khach@example.test"}
	create(&guest)
	sc := scan.Scan{UserID: &guest.UserID, Source: scan.PHONE, ScanResults: []scan.ScanResult{{Rank: 1, FoodID: group.FoodID, Confidence: 0.95}}}
	create(&sc)
	create(&checkin.Checkin{UserID: guest.UserID, StoreID: st.StoreID, Method: "scan", ScanID: &sc.ScanID})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set(middleware.ContextUserID, guest.UserID) })
	r.GET("/foods/:id/recommend-stores", recommend.NewHandler(db, recommend.Default).Recommend)
	r.GET("/stores", store.NewHandler(store.NewService(store.NewRepository(db)), nil).ListStores)
	r.GET("/checkins", checkin.NewHandler(db).List)
	get := func(path string) (int, string) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Code, w.Body.String()
	}
	if code, body := get(fmt.Sprintf("/foods/%d/recommend-stores", group.FoodID)); code != 404 || !strings.Contains(body, food.ErrFoodNotFound.Error()) {
		t.Errorf("gợi ý quán: %d %s", code, body)
	}
	// "Đồ" mở đầu tên nhóm: không được coi là đang gõ tên món mà bỏ tìm theo địa chỉ
	if code, body := get("/stores?q=" + url.QueryEscape("Đồ")); code != 200 || !strings.Contains(body, st.Name) {
		t.Errorf("tìm quán theo địa chỉ: %d %s", code, body)
	}
	var visits []struct {
		StoreName string  `json:"store_name"`
		FoodLabel *string `json:"food_label"`
	}
	if _, body := get("/checkins"); json.Unmarshal([]byte(body), &visits) != nil || len(visits) != 1 || visits[0].StoreName != st.Name || visits[0].FoodLabel != nil {
		t.Errorf("nhật ký check-in: %s", body)
	}
}

// Trang Huấn luyện AI vẫn thêm ảnh và train được cho nhóm; lệnh /train kèm dấu tick để AI không chốt nhóm này ở kiosk.
func TestTrainingSendsNotDish(t *testing.T) {
	var samples, train string
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasPrefix(r.URL.Path, "/samples/"):
			samples = r.Method + " " + r.URL.String()
			fmt.Fprint(w, `{"added":1}`)
		case r.URL.Path == "/train":
			train = string(body)
			fmt.Fprint(w, `{"job_id":1,"status":"Running"}`)
		}
	}))
	defer ai.Close()
	f := newTrainingFixture(t, ai.URL)
	group := food.Food{Name: "Đồ điện tử", Label: "dien_tu", NotDish: true}
	if err := f.db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}

	if rec := f.call("admin", "POST", fmt.Sprintf("/foods/%d/training-samples", group.FoodID), strings.NewReader("jpeg"), "image/jpeg"); rec.Code != 200 ||
		samples != fmt.Sprintf("POST /samples/%d?label=dien_tu", group.FoodID) {
		t.Errorf("thêm ảnh: %d %s, AI nhận %q", rec.Code, rec.Body, samples)
	}
	if rec := f.call("admin", "POST", "/training-jobs", nil, ""); rec.Code != 201 {
		t.Fatalf("train: %d %s", rec.Code, rec.Body)
	}
	want := fmt.Sprintf(`"foods":[{"food_id":%d,"label":"tau_hu","name":"Tàu hũ"},{"food_id":%d,"label":"dien_tu","name":"Đồ điện tử","not_dish":true}]`, f.dish.FoodID, group.FoodID)
	if !strings.Contains(train, want) {
		t.Errorf("lệnh /train: %s\nmuốn có: %s", train, want)
	}
}
