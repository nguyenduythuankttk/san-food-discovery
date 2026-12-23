package routes

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Gõ tên món thì nhóm QUÁN chỉ có quán bán món đó hoặc tên chứa chữ đó, không có quán chỉ trùng chữ ở địa chỉ (APP-079).
// Trên MySQL "Phở" còn khớp "Lê Hồng Phong" vì collation bỏ dấu; SQLite không bỏ dấu nên test dùng địa chỉ có đúng chữ "Phở".
func TestStoreSearchByDishIgnoresAddress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t)
	if err := db.AutoMigrate(&food.Food{}, &food.FoodImage{}, &food.Size{}, &food.FoodVariant{}, &store.Store{}, &store.StoreImage{}, &menu.Menu{}); err != nil {
		t.Fatal(err)
	}
	pho := food.Food{Name: "Phở", Label: "pho"}
	hue := food.Food{Name: "Bún bò Huế", Label: "bun_bo_hue"}
	for _, f := range []*food.Food{&pho, &hue} {
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
	}
	add := func(name, address string) uint {
		st := store.Store{Name: name, Address: address}
		if err := db.Create(&st).Error; err != nil {
			t.Fatal(err)
		}
		return st.StoreID
	}
	add("Phở Bác Khiêm", "13 Lê Duẩn")
	add("Bún O Lựu", "77 Phở Cổ, Huế")
	seller := add("Quán cô Ba", "7 Hùng Vương")
	add("Cơm tấm", "1 Lê Duẩn")
	if err := db.Create(&menu.Menu{StoreID: seller, FoodID: pho.FoodID, Size: "M", IsAvailable: true}).Error; err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.GET("/stores", store.NewHandler(store.NewService(store.NewRepository(db)), nil).ListStores)
	for q, want := range map[string][]string{
		"Phở":     {"Phở Bác Khiêm", "Quán cô Ba"},
		"Lê Duẩn": {"Phở Bác Khiêm", "Cơm tấm"}, // không phải món: vẫn tìm theo địa chỉ
		"Huế":     {"Bún O Lựu"},                // có trong tên món nhưng không mở đầu tên món nào: vẫn là địa danh
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/stores?page=1&size=20&q="+url.QueryEscape(q), nil))
		var body struct {
			Items []struct{ Name string }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, it := range body.Items {
			got = append(got, it.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("q=%s: %v, want %v", q, got, want)
		}
	}
}
