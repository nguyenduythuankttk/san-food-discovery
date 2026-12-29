package recommend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/clock"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/geo"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/vietmap"
)

// Đi từ tây sang đông theo vĩ độ 16,06, kinh độ 108,20 đến 108,24 (≈ 4274 m).
//
//	quán        chỗ               sau (m)  cách đường (m)
//	Đầu đường   16,0605 108,205   534      56
//	Hết món     16,0601 108,215   1603     11
//	Giữa đường  16,0620 108,220   2137     222
//	Xa đường    16,0680 108,230   3206     890
//	Đang đóng   16,0599 108,235   3740     11
//	Bị ẩn       16,0600 108,210   1069     0
func TestAlongRoute(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&store.Store{}, &store.StoreImage{}, &food.Food{}, &food.FoodTranslation{}, &food.FoodAllergen{},
		&food.Size{}, &food.FoodVariant{}, &menu.Menu{}); err != nil {
		t.Fatal(err)
	}
	xeo, pho := food.Food{Name: "Bánh xèo", Label: "banh_xeo"}, food.Food{Name: "Phở", Label: "pho"}
	db.Create(&xeo)
	db.Create(&pho)
	add := func(name string, lat, lng float64, dish uint, available, open, hidden bool) {
		st := store.Store{Name: name, Address: "Đà Nẵng", Latitude: lat, Longitude: lng}
		if open {
			st.CloseTime = clock.Clock(24 * 60) // mở cả ngày; 0h đến 0h là luôn đóng
		}
		if hidden {
			st.HiddenAt = &noon
		}
		if err := db.Create(&st).Error; err != nil {
			t.Fatal(err)
		}
		for _, size := range []string{"M", "L"} { // 2 cỡ của 1 món vẫn là 1 món
			if err := db.Create(&menu.Menu{StoreID: st.StoreID, FoodID: dish, Size: size, IsAvailable: available}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	add("Đang đóng", 16.0599, 108.235, xeo.FoodID, true, false, false)
	add("Xa đường", 16.0680, 108.230, xeo.FoodID, true, true, false)
	add("Giữa đường", 16.0620, 108.220, pho.FoodID, true, true, false)
	add("Hết món", 16.0601, 108.215, xeo.FoodID, false, true, false)
	add("Bị ẩn", 16.0600, 108.210, xeo.FoodID, true, true, true)
	add("Đầu đường", 16.0605, 108.205, xeo.FoodID, true, true, false)

	gin.SetMode(gin.TestMode)
	h := NewAlongHandler(db, nil)
	r := gin.New()
	r.POST("/stores/along-route", h.Along)
	call := func(extra string) (int, AlongResponse, string) {
		w := httptest.NewRecorder()
		body := `{"from":{"lat":16.06,"lng":108.20},"to":{"lat":16.06,"lng":108.24}` + extra + `}`
		r.ServeHTTP(w, httptest.NewRequest("POST", "/stores/along-route", strings.NewReader(body)))
		var res AlongResponse
		json.Unmarshal(w.Body.Bytes(), &res)
		return w.Code, res, w.Body.String()
	}
	names := func(res AlongResponse) string {
		out := []string{}
		for _, it := range res.Items {
			out = append(out, it.Name)
		}
		return strings.Join(out, ", ")
	}
	for _, tc := range []struct {
		extra, want string
		total       int // số quán hợp trên cả đường, đếm cả quán bị cắt ở limit
	}{
		{``, "Đầu đường, Hết món, Giữa đường, Đang đóng", 4},
		{`,"topic":"an_vat"`, "Đầu đường, Đang đóng", 2}, // quán hết món đó thì không tính
		{`,"topic":"an_vat","open_now":true`, "Đầu đường", 1},
		{`,"topic":"an_vat","radius_m":1000`, "Đầu đường, Xa đường, Đang đóng", 3},
		{`,"topic":"com_xoi_chao"`, "", 0},
		{`,"food_id":2`, "Giữa đường", 1},
		{`,"limit":2`, "Đầu đường, Hết món", 4},
		{`,"limit":1,"topic":"an_vat"`, "Đầu đường", 2},
	} {
		code, res, body := call(tc.extra)
		if code != 200 || names(res) != tc.want || !strings.Contains(body, fmt.Sprintf(`"total":%d,`, tc.total)) {
			t.Errorf("%s: %d %q, muon %q, total %d (%.300s)", tc.extra, code, names(res), tc.want, tc.total, body)
		}
	}

	_, res, body := call("")
	if res.Route.Source != "straight" || math.Abs(float64(res.Route.DistanceM)-4274) > 2 || res.Route.Polyline != "" {
		t.Errorf("chua co khoa Vietmap thi tinh duong thang: %+v", res.Route)
	}
	first, soldOut := res.Items[0], res.Items[1]
	if math.Abs(float64(first.AlongM)-534) > 2 || first.OffRouteM != 56 || !first.IsOpen || len(first.Foods) != 1 || first.Foods[0].Names["vi"] != "Bánh xèo" {
		t.Errorf("quan dau: %+v", first)
	}
	if soldOut.Foods == nil || len(soldOut.Foods) != 0 || res.Items[3].IsOpen {
		t.Errorf("het mon phai la [], quan cuoi dang dong: %s", body)
	}

	// đường thật vòng lên phía bắc nên đi ngang "Xa đường"
	h.route = func(_ context.Context, from, to geo.Point) (*vietmap.Route, error) {
		return &vietmap.Route{DistanceM: 6100, DurationS: 900, Polyline: "abc",
			Points: []geo.Point{from, {Lat: 16.068, Lng: 108.20}, {Lat: 16.068, Lng: 108.24}, to}}, nil
	}
	if _, res, _ := call(`,"topic":"an_vat"`); names(res) != "Xa đường" || res.Route != (RouteInfo{"vietmap", 6100, 900, "abc"}) {
		t.Errorf("theo duong that: %q %+v", names(res), res.Route)
	}
	h.route = func(context.Context, geo.Point, geo.Point) (*vietmap.Route, error) {
		return nil, errors.New("het han muc")
	}
	if code, res, _ := call(""); code != 200 || res.Route.Source != "straight" || len(res.Items) != 4 {
		t.Errorf("Vietmap loi thi van tra quan theo duong thang: %d %+v", code, res)
	}

	// khách bỏ ngang lúc đang hỏi đường: dừng luôn, không đọc DB rồi báo lỗi 500 vào nhật ký
	ctx, leave := context.WithCancel(context.Background())
	h.route = func(context.Context, geo.Point, geo.Point) (*vietmap.Route, error) {
		leave()
		return nil, context.Canceled
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "POST", "/stores/along-route",
		strings.NewReader(`{"from":{"lat":16.06,"lng":108.20},"to":{"lat":16.06,"lng":108.24}}`)))
	if w.Code == 500 || w.Body.Len() > 0 {
		t.Errorf("khach da bo di: %d %s", w.Code, w.Body)
	}
}

func TestAlongRouteRejectsBadInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/stores/along-route", NewAlongHandler(testdb.Open(t), nil).Along)
	const ok = `"from":{"lat":16.06,"lng":108.20},"to":{"lat":16.06,"lng":108.24}`
	for body, want := range map[string]string{
		`{}`:                                  "From",
		`{"from":{"lat":16.06,"lng":108.20}}`: "To",
		`{"from":{"lat":16.06},"to":{"lat":16.06,"lng":108.24}}`:              "Lng",
		`{"from":{"lat":91,"lng":108.20},"to":{"lat":16.06,"lng":108.24}}`:    "Lat",
		`{` + ok + `,"topic":"do_uong"}`:                                      "Topic",
		`{` + ok + `,"radius_m":5000}`:                                        "RadiusM",
		`{` + ok + `,"limit":51}`:                                             "Limit",
		`{"from":{"lat":16.06,"lng":108.20},"to":{"lat":10.77,"lng":106.70}}`: "route too long (max 100 km)",
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/stores/along-route", strings.NewReader(body)))
		if w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s, muon 400 %s", body, w.Code, w.Body.String(), want)
		}
	}
}
