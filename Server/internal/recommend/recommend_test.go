package recommend

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/clock"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Bảng tính tay (cũng chép vào docs/goi-y-quan.txt). C = 5, d0 = 1500 m, trọng số 0,5 / 0,2 / 0,3.
// m = trung bình các quán đã có đánh giá = (5,0 + 4,6 + 4,0 + 4,8) / 4 = 4,6 (E chưa ai chấm, không tính). n_max = 128.
//
//	quán  R    n    d(m)  mở   Bayes = (5·4,6 + R·n)/(5+n)   rating=Bayes/5  pop=ln(1+n)/ln129  dist=e^(−d/1500)  score
//	A     5,0  1    300   có   (23+5)/6       = 4,6667        0,9333          0,1426            0,8187           0,7408
//	B     4,6  128  1200  có   (23+588,8)/133 = 4,6           0,9200          1,0000            0,4493           0,7948
//	C     4,0  40   200   có   (23+160)/45    = 4,0667        0,8133          0,7641            0,8752           0,8220
//	D     4,8  60   5000  ĐÓNG (23+288)/65    = 4,7846        0,9569          0,8459            0,0357           0,6583
//	E     0    0    100   có   23/5           = 4,6           0,9200          0                 0,9355           0,7407
//
// Thứ tự: quán mở theo điểm C > B > A > E, rồi D (đóng cửa xếp sau dù điểm 0,66).
// Lý do: C gần nhưng Bayes < 4,2 -> nearest; B xa, điểm cao, 128 đánh giá -> top_rated;
// A gần nhưng chỉ 1 đánh giá (< 5) -> nearest; E gần, chưa ai chấm -> nearest; D xa, điểm cao -> top_rated.
//
// Không có toạ độ: trọng số còn 0,5/0,7 = 0,7143 và 0,2/0,7 = 0,2857.
//
//	B 0,9429 top_rated · C 0,7993 popular · A 0,7074 popular · E 0,6571 popular · D (đóng) 0,9252 top_rated
var noon = time.Date(2026, 11, 17, 12, 0, 0, 0, time.Local)

func cands(withDistance bool) []Candidate {
	open := func(c Candidate) Candidate { c.OpenTime, c.CloseTime = 6*60, 22*60; return c }
	list := []Candidate{
		open(Candidate{StoreID: 1, Name: "A", Rating: 5.0, RatingCount: 1, DistanceM: 300}),
		open(Candidate{StoreID: 2, Name: "B", Rating: 4.6, RatingCount: 128, DistanceM: 1200}),
		open(Candidate{StoreID: 3, Name: "C", Rating: 4.0, RatingCount: 40, DistanceM: 200}),
		{StoreID: 4, Name: "D", Rating: 4.8, RatingCount: 60, DistanceM: 5000, OpenTime: 17 * 60, CloseTime: 23 * 60}, // đóng lúc trưa
		open(Candidate{StoreID: 5, Name: "E", Rating: 0, RatingCount: 0, DistanceM: 100}),
	}
	if !withDistance {
		for i := range list {
			list[i].DistanceM = -1
		}
	}
	return list
}

func TestRankMatchesHandTable(t *testing.T) {
	for _, tc := range []struct {
		name     string
		location bool
		want     []struct {
			name, reason string
			score        float64
			open         bool
		}
	}{
		{"co toa do", true, []struct {
			name, reason string
			score        float64
			open         bool
		}{{"C", "nearest", 0.822, true}, {"B", "top_rated", 0.795, true}, {"A", "nearest", 0.741, true}, {"E", "nearest", 0.741, true}, {"D", "top_rated", 0.658, false}}},
		{"khong toa do", false, []struct {
			name, reason string
			score        float64
			open         bool
		}{{"B", "top_rated", 0.943, true}, {"C", "popular", 0.799, true}, {"A", "popular", 0.707, true}, {"E", "popular", 0.657, true}, {"D", "top_rated", 0.925, false}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Rank(cands(tc.location), 4.6, tc.location, Default, noon)
			for i, w := range tc.want {
				g := got[i]
				if g.Name != w.name || g.Reason != w.reason || math.Abs(g.Score-w.score) > 0.0011 || g.OpenNow != w.open {
					t.Fatalf("hang %d: %s %s %.3f mo=%v, muon %+v", i+1, g.Name, g.Reason, g.Score, g.OpenNow, w)
				}
				if (g.Parts.Distance != nil) != tc.location || (g.DistanceM != nil) != tc.location {
					t.Fatalf("%s: thanh phan khoang cach phai %v", g.Name, tc.location)
				}
			}
			// A (5 sao, 1 đánh giá) bị kéo về 4,67; B (4,6 sao, 128 đánh giá) đứng trên A
			if got[0].Name == "A" || got[indexOf(got, "A")].BayesRating != 4.667 || indexOf(got, "B") > indexOf(got, "A") {
				t.Fatalf("Bayes: %+v", got)
			}
		})
	}
	w := Default.Weights(false)
	if math.Abs(w["rating"]-0.5/0.7) > 1e-9 || math.Abs(w["popularity"]-0.2/0.7) > 1e-9 || len(w) != 2 {
		t.Fatalf("trong so khi khong co toa do: %v", w)
	}
}

func indexOf(items []Item, name string) int {
	for i, it := range items {
		if it.Name == name {
			return i
		}
	}
	return -1
}

// Qua HTTP + SQLite: chỉ xét quán có món (và còn bán), limit ≤ 20, thiếu 1 toạ độ -> 400, món lạ -> 404, ≤ 3 truy vấn.
func TestRecommendEndpoint(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&store.Store{}, &food.Food{}, &food.Size{}, &food.FoodVariant{}, &menu.Menu{}); err != nil {
		t.Fatal(err)
	}
	pho := food.Food{Name: "Phở", Label: "pho"}
	other := food.Food{Name: "Cao lầu", Label: "cao_lau"}
	db.Create(&pho)
	db.Create(&other)
	// toạ độ quanh 16,0600 / 108,2200 (Đà Nẵng): 0,001 độ vĩ ≈ 111 m
	mk := func(name string, lat, rating float64, n int, foodID uint, available bool) {
		st := store.Store{Name: name, Address: "Đà Nẵng", Latitude: lat, Longitude: 108.22, OpenTime: clock.Clock(0), CloseTime: clock.Clock(1439), Rating: rating, RatingCount: n}
		if err := db.Create(&st).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&menu.Menu{StoreID: st.StoreID, FoodID: foodID, Size: "M", Price: decimal.NewFromInt(40000), IsAvailable: available}).Error; err != nil {
			t.Fatal(err)
		}
	}
	mk("Gần, ít đánh giá", 16.0610, 4.9, 2, pho.FoodID, true)
	mk("Xa, nhiều đánh giá", 16.0800, 4.7, 90, pho.FoodID, true)
	mk("Tạm hết phở", 16.0601, 5.0, 50, pho.FoodID, false)
	mk("Chỉ bán cao lầu", 16.0600, 5.0, 50, other.FoodID, true)
	for i := 0; i < 25; i++ {
		mk(fmt.Sprintf("Quán phở %02d", i), 16.07+float64(i)/1000, 4.0, i, pho.FoodID, true)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewHandler(db, Default)
	h.now = func() time.Time { return noon }
	r.GET("/foods/:id/recommend-stores", h.Recommend)
	r.POST("/foods/:id/recommend-stores", h.Recommend)
	call := func(method, path, body string) (int, Response, map[string]any) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		var res Response
		var raw map[string]any
		json.Unmarshal(w.Body.Bytes(), &res)
		json.Unmarshal(w.Body.Bytes(), &raw)
		return w.Code, res, raw
	}
	get := func(path string) (int, Response, map[string]any) { return call("GET", path, "") }

	var queries int
	db.Callback().Query().Before("gorm:query").Register("dem", func(*gorm.DB) { queries++ })
	db.Callback().Row().Before("gorm:row").Register("dem_row", func(*gorm.DB) { queries++ })
	code, res, _ := get(fmt.Sprintf("/foods/%d/recommend-stores?lat=16.0600&lng=108.2200&limit=20", pho.FoodID))
	t.Logf("GET recommend-stores (29 quán có món): %d truy vấn", queries)
	if code != 200 || len(res.Items) != 20 || queries > 3 {
		t.Fatalf("%d, %d quan, %d truy van (muon 200, 20, <= 3)", code, len(res.Items), queries)
	}
	for _, it := range res.Items {
		if it.Name == "Tạm hết phở" || it.Name == "Chỉ bán cao lầu" {
			t.Fatalf("khong duoc goi y %q", it.Name)
		}
	}
	if res.Items[0].DistanceM == nil || res.Weights["distance"] != 0.3 || res.Lang != "vi" {
		t.Fatalf("co toa do: %+v", res)
	}

	// không toạ độ: vẫn chạy, bỏ thành phần khoảng cách
	code, res, raw := get(fmt.Sprintf("/foods/%d/recommend-stores?lang=en", pho.FoodID))
	if code != 200 || len(res.Items) != 5 || res.Items[0].DistanceM != nil || res.Weights["distance"] != 0 || res.Lang != "en" {
		t.Fatalf("khong toa do: %d %+v", code, res)
	}
	if _, ok := raw["weights"].(map[string]any)["distance"]; ok {
		t.Fatal("khong toa do thi weights khong co distance")
	}
	for _, tc := range []struct {
		path string
		code int
	}{
		{fmt.Sprintf("/foods/%d/recommend-stores?limit=21", pho.FoodID), 400},
		{fmt.Sprintf("/foods/%d/recommend-stores?lat=16.06", pho.FoodID), 400},
		{"/foods/999/recommend-stores", 404},
	} {
		if code, _, _ := get(tc.path); code != tc.code {
			t.Fatalf("%s: %d, muon %d", tc.path, code, tc.code)
		}
	}

	// POST: app gửi vị trí người dùng trong body, không để trên URL (ASVS 14.2.1). Kết quả và số quán mặc định như GET.
	path := fmt.Sprintf("/foods/%d/recommend-stores", pho.FoodID)
	_, want, _ := get(path + "?lat=16.0600&lng=108.2200")
	if code, res, _ := call("POST", path, `{"lat":16.0600,"lng":108.2200}`); code != 200 || len(res.Items) != 5 || !reflect.DeepEqual(res, want) {
		t.Fatalf("POST co toa do: %d %+v, muon nhu GET %+v", code, res, want)
	}
	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{path, `{}`, 200}, // chưa cho quyền vị trí
		{path, `{"lat":16.06}`, 400},
		{path, `{"lat":999,"lng":108.22}`, 400},
		{path, `{"limit":21}`, 400},
		{path, ``, 400},
	} {
		if code, _, _ := call("POST", tc.path, tc.body); code != tc.code {
			t.Fatalf("POST %q: %d, muon %d", tc.body, code, tc.code)
		}
	}
	if code, res, _ := call("POST", path+"?lat=16.0600&lng=108.2200", `{}`); code != 200 || res.Items[0].DistanceM != nil {
		t.Fatalf("POST khong duoc doc vi tri tren URL: %d %+v", code, res)
	}
}
