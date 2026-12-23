package routes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/checkin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// HOP-DONG-API.md mục 4: admin lấy mã QR, user check-in bằng QR / lượt quét trong 100 m, danh sách check-in,
// quán gần (lọc hoặc không lọc theo món). Router đăng ký cả device, scan, store để bắt trùng route (/devices/me/latest, /stores/nearby).
func TestCheckinFlow(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &store.Store{}, &store.StoreImage{}, &food.Food{}, &food.FoodTranslation{}, &food.FoodAllergen{}, &food.Size{}, &food.FoodVariant{},
		&menu.Menu{}, &device.Device{}, &scan.Scan{}, &scan.ScanResult{}, &checkin.Checkin{}); err != nil {
		t.Fatal(err)
	}
	alice, bob, root := &user.User{UserName: "alice", Email: "a@x.vn"}, &user.User{UserName: "bob", Email: "b@x.vn"}, &user.User{UserName: "root", Email: "r@x.vn"}
	for _, u := range []*user.User{alice, bob, root} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	pho, bun := food.Food{Name: "Phở", Label: "pho"}, food.Food{Name: "Bún bò", Label: "bun_bo"}
	db.Create(&pho)
	db.Create(&bun)
	// điện thoại đứng ở (16.05471, 108.2022): quán A cách ~34 m, B ~48 m, C ~2,6 km, D sát bên nhưng chỉ bán bún
	stores := []store.Store{
		{Name: "Quán A", Address: "1", Latitude: 16.0544, Longitude: 108.2022},
		{Name: "Quán B", Address: "2", Latitude: 16.0549, Longitude: 108.2026},
		{Name: "Quán C", Address: "3", Latitude: 16.0712, Longitude: 108.2195},
		{Name: "Quán D", Address: "4", Latitude: 16.05471, Longitude: 108.2022},
	}
	for i := range stores {
		if err := db.Create(&stores[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	a, b, cStore, d := stores[0].StoreID, stores[1].StoreID, stores[2].StoreID, stores[3].StoreID
	for _, m := range []menu.Menu{{StoreID: a, FoodID: pho.FoodID, Size: "M"}, {StoreID: b, FoodID: pho.FoodID, Size: "M"},
		{StoreID: b, FoodID: pho.FoodID, Size: "L", IsAvailable: true}, {StoreID: cStore, FoodID: pho.FoodID, Size: "M"}, {StoreID: d, FoodID: bun.FoodID, Size: "M"}} {
		if err := db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
	}
	aliceScan := scan.Scan{UserID: &alice.UserID, ImageURL: "http://img/1.jpg", Source: scan.PHONE}
	db.Create(&aliceScan)
	db.Create(&scan.ScanResult{ScanID: aliceScan.ScanID, Rank: 1, FoodID: pho.FoodID, Confidence: 0.9})
	db.Create(&scan.ScanResult{ScanID: aliceScan.ScanID, Rank: 2, FoodID: bun.FoodID, Confidence: 0.05})

	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}, AIURL: "http://127.0.0.1:1", AIMinConfidence: 0.6}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	admin := api.Group("/admin", middleware.RequireAuth(cfg), middleware.RequireRole("admin"))
	registerStore(api, admin, db, cfg, nil, nil)
	registerDevice(api, admin, db, cfg)
	registerScan(api, admin, db, cfg, nil, newAIClient(cfg))
	registerCheckin(api, db, cfg, nil)

	token := func(id uuid.UUID, role string) string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: role, RegisteredClaims: jwt.RegisteredClaims{
			Subject: id.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}).SignedString([]byte("test"))
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	ta, tb, tr := token(alice.UserID, "user"), token(bob.UserID, "user"), token(root.UserID, "admin")
	call := func(tok, method, path, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	obj := func(s string) map[string]any {
		var m map[string]any
		json.Unmarshal([]byte(s), &m)
		return m
	}

	// admin: mã QR tạo lần đầu, xem lại không đổi, tạo lại thì đổi; user thường không xem được; GET /stores không lộ mã
	code, body := call(tr, "GET", fmt.Sprintf("/admin/stores/%d/qr-token", a), "")
	qr := obj(body)
	tokA, _ := qr["qr_token"].(string)
	if code != 200 || len(tokA) != 12 || qr["qr_content"] != fmt.Sprintf("san://store/%d?t=%s", a, tokA) {
		t.Fatalf("qr: %d %s", code, body)
	}
	if _, body := call(tr, "GET", fmt.Sprintf("/admin/stores/%d/qr-token", a), ""); obj(body)["qr_token"] != tokA {
		t.Fatalf("xem lai doi ma: %s", body)
	}
	_, body = call(tr, "POST", fmt.Sprintf("/admin/stores/%d/qr-token", b), "")
	oldB := obj(body)["qr_token"]
	_, body = call(tr, "POST", fmt.Sprintf("/admin/stores/%d/qr-token", b), "")
	tokB := obj(body)["qr_token"].(string)
	if tokB == oldB {
		t.Fatal("tao lai khong doi ma")
	}
	if code, _ := call(ta, "GET", fmt.Sprintf("/admin/stores/%d/qr-token", a), ""); code != 403 {
		t.Fatalf("user xem ma: %d", code)
	}
	if code, body := call("", "GET", fmt.Sprintf("/stores/%d", a), ""); code != 200 || strings.Contains(body, tokA) || strings.Contains(body, "qr") {
		t.Fatalf("GET /stores lo ma: %d %s", code, body)
	}

	const here = `"latitude":16.05471,"longitude":108.2022`
	ck := func(tok, body string) (int, map[string]any) {
		t.Helper()
		code, out := call(tok, "POST", "/checkins", body)
		return code, obj(out)
	}
	for _, tc := range []struct {
		name, body string
		code       int
		err        string
	}{
		{"thieu qr_token", fmt.Sprintf(`{"store_id":%d,"method":"qr",%s}`, a, here), 400, "qr_token required"},
		{"thieu scan_id", fmt.Sprintf(`{"store_id":%d,"method":"scan",%s}`, a, here), 400, "scan_id required"},
		{"sai ma", fmt.Sprintf(`{"store_id":%d,"method":"qr","qr_token":"%s",%s}`, a, tokB, here), 400, "invalid qr token"},
		{"ma cu da tao lai", fmt.Sprintf(`{"store_id":%d,"method":"qr","qr_token":"%s",%s}`, b, oldB, here), 400, "invalid qr token"},
		{"quan chua co ma", fmt.Sprintf(`{"store_id":%d,"method":"qr","qr_token":"x",%s}`, cStore, here), 400, "invalid qr token"},
		{"quan khong ton tai", fmt.Sprintf(`{"store_id":999,"method":"qr","qr_token":"x",%s}`, here), 404, "store not found"},
		{"scan cua nguoi khac", fmt.Sprintf(`{"store_id":%d,"method":"scan","scan_id":%d,%s}`, a, aliceScan.ScanID, here), 404, "scan not found"},
		{"o xa", fmt.Sprintf(`{"store_id":%d,"method":"qr","qr_token":"%s","latitude":16.0712,"longitude":108.2300}`, a, tokA), 403, "too far from store"},
		{"thieu vi tri", fmt.Sprintf(`{"store_id":%d,"method":"qr","qr_token":"%s"}`, a, tokA), 400, ""},
		{"method la", fmt.Sprintf(`{"store_id":%d,"method":"gps",%s}`, a, here), 400, ""},
	} {
		code, got := ck(tb, tc.body)
		if code != tc.code || (tc.err != "" && got["error"] != tc.err) {
			t.Errorf("%s: %d %v, want %d %q", tc.name, code, got, tc.code, tc.err)
		}
	}

	// Quán ẩn không nhận check-in qua QR hoặc scan hợp lệ.
	if err := db.Model(&store.Store{}).Where("store_id = ?", a).Update("hidden_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		fmt.Sprintf(`{"store_id":%d,"method":"qr","qr_token":"%s",%s}`, a, tokA, here),
		fmt.Sprintf(`{"store_id":%d,"method":"scan","scan_id":%d,%s}`, a, aliceScan.ScanID, here),
	} {
		if code, got := ck(ta, body); code != 404 || got["error"] != "store not found" {
			t.Fatalf("hidden: %d %v", code, got)
		}
	}
	if err := db.Model(&store.Store{}).Where("store_id = ?", a).Update("hidden_at", nil).Error; err != nil {
		t.Fatal(err)
	}
	// Danh sách lọc món: nhiều cỡ không nhân đôi quán, tổng và phân trang cùng điều kiện.
	code, body = call("", "GET", fmt.Sprintf("/stores?food_id=%d&size=1&page=2", pho.FoodID), "")
	filtered := obj(body)
	if code != 200 || filtered["total"] != float64(3) || len(filtered["items"].([]any)) != 1 {
		t.Fatalf("food filter: %d %s", code, body)
	}

	if filtered["items"].([]any)[0].(map[string]any)["food_available"] != true {
		t.Fatalf("one size available: %s", body)
	}
	_, body = call("", "GET", fmt.Sprintf("/stores?food_id=%d&size=1", pho.FoodID), "")
	if obj(body)["items"].([]any)[0].(map[string]any)["food_available"] != false {
		t.Fatalf("all sizes sold out: %s", body)
	}
	_, body = call("", "GET", "/stores?size=1", "")
	if strings.Contains(body, "food_available") {
		t.Fatalf("availability without food filter: %s", body)
	}

	// lần đầu 201 first_time, lần sau 200 cùng checkin_id
	code, got := ck(ta, fmt.Sprintf(`{"store_id":%d,"method":"qr","qr_token":"%s",%s}`, a, tokA, here))
	if code != 201 || got["first_time"] != true || got["store_id"] != float64(a) || got["checkin_id"] == nil || got["created_at"] == nil {
		t.Fatalf("lan dau: %d %v", code, got)
	}
	first := got["checkin_id"]
	code, got = ck(ta, fmt.Sprintf(`{"store_id":%d,"method":"scan","scan_id":%d,%s}`, a, aliceScan.ScanID, here))
	if code != 200 || got["first_time"] != false || got["checkin_id"] != first {
		t.Fatalf("lan sau: %d %v", code, got)
	}
	if code, got := ck(ta, fmt.Sprintf(`{"store_id":%d,"method":"scan","scan_id":%d,%s}`, b, aliceScan.ScanID, here)); code != 201 || got["first_time"] != true {
		t.Fatalf("quan B bang scan: %d %v", code, got)
	}

	// danh sách: của ai người đó thấy, cũ trước
	code, body = call(ta, "GET", "/checkins", "")
	var list []map[string]any
	json.Unmarshal([]byte(body), &list)
	if code != 200 || len(list) != 2 || list[0]["store_name"] != "Quán A" || list[0]["method"] != "qr" || list[0]["latitude"] != 16.0544 ||
		list[1]["store_name"] != "Quán B" || list[1]["method"] != "scan" || list[0]["created_at"] == nil {
		t.Fatalf("danh sach: %d %s", code, body)
	}
	// C1: check-in QR -> scan_id, food_label null; check-in bằng quét -> món hạng 1, đã xác nhận món thì lấy món xác nhận
	if v, ok := list[0]["scan_id"]; !ok || v != nil || list[0]["food_label"] != nil {
		t.Fatalf("QR phai co scan_id, food_label = null: %s", body)
	}
	if list[1]["scan_id"] != float64(aliceScan.ScanID) || list[1]["food_label"] != "pho" {
		t.Fatalf("scan: %s", body)
	}
	db.Model(&aliceScan).Update("confirmed_food_id", bun.FoodID)
	_, body = call(ta, "GET", "/checkins", "")
	json.Unmarshal([]byte(body), &list)
	if len(list) != 2 || list[1]["food_label"] != "bun_bo" {
		t.Fatalf("mon da xac nhan: %s", body)
	}
	if code, body := call(tb, "GET", "/checkins", ""); code != 200 || body != "[]" {
		t.Fatalf("danh sach rong: %d %s", code, body)
	}
	if code, _ := call("", "GET", "/checkins", ""); code != 401 {
		t.Fatalf("chua dang nhap: %d", code)
	}

	// quán gần (GET /stores/nearby, gói store): điện thoại ở (16.05471, 108.2022), D 0 m, A 34 m, B 48 m, C ~2,6 km
	nearby := func(tok, query string) (int, string, []map[string]any) {
		code, body := call(tok, "GET", "/stores/nearby?latitude=16.05471&longitude=108.2022"+query, "")
		var near []map[string]any
		json.Unmarshal([]byte(body), &near)
		return code, body, near
	}
	ids := func(near []map[string]any) string {
		out := []uint{}
		for _, s := range near {
			id, _ := s["store_id"].(float64)
			out = append(out, uint(id))
		}
		return fmt.Sprint(out)
	}
	// có food_id: A trước B, C xa và D không bán phở bị loại; B có 2 size vẫn chỉ 1 dòng
	code, body, near := nearby(ta, fmt.Sprintf("&food_id=%d&radius_m=100", pho.FoodID))
	if code != 200 || ids(near) != fmt.Sprint([]uint{a, b}) || near[0]["name"] != "Quán A" || near[0]["distance_m"] != 34.0 {
		t.Fatalf("quan gan: %d %s", code, body)
	}
	if code, body, near := nearby(ta, fmt.Sprintf("&food_id=%d", bun.FoodID)); code != 200 || ids(near) != fmt.Sprint([]uint{d}) ||
		near[0]["distance_m"] != 0.0 {
		t.Fatalf("radius mac dinh: %d %s", code, body)
	}
	if code, body, _ := nearby(ta, "&food_id=999"); code != 200 || body != "[]" {
		t.Fatalf("khong quan nao: %d %s", code, body)
	}
	if code, _ := call(ta, "GET", "/stores/nearby?latitude=999&longitude=108.2022&food_id=1", ""); code != 400 {
		t.Fatalf("toa do sai: %d", code)
	}
	// không food_id (ghim Home): mọi quán trong bán kính, đủ field như GET /stores/:id + distance_m
	code, body, near = nearby(ta, "")
	if code != 200 || ids(near) != fmt.Sprint([]uint{d, a, b}) || near[1]["address"] != "1" || near[1]["latitude"] != 16.0544 ||
		near[1]["distance_m"] != 34.0 || near[1]["is_open"] == nil || near[1]["rating_count"] != 0.0 || fmt.Sprint(near[1]["images"]) != "[]" {
		t.Fatalf("khong food_id: %d %s", code, body)
	}
	if code, body, near := nearby(ta, "&radius_m=5000"); code != 200 || ids(near) != fmt.Sprint([]uint{d, a, b, cStore}) {
		t.Fatalf("ban kinh 5 km: %d %s", code, body)
	}
	if code, body, near := nearby(ta, "&radius_m=5000&limit=2"); code != 200 || ids(near) != fmt.Sprint([]uint{d, a}) {
		t.Fatalf("limit: %d %s", code, body)
	}
	if code, _, _ := nearby(ta, "&limit=101"); code != 400 {
		t.Fatalf("limit qua 100: %d", code)
	}
	if code, _, _ := nearby("", ""); code != 401 {
		t.Fatalf("quan gan chua dang nhap: %d", code)
	}
	// POST: app gửi vị trí trong body, không để trên URL (ASVS 14.2.1). Kết quả và giá trị mặc định như GET.
	for _, tc := range []struct {
		name, tok, path, body string
		code                  int
		want                  []uint
	}{
		{"có món, bán kính mặc định 100 m", ta, "", fmt.Sprintf(`{"latitude":16.05471,"longitude":108.2022,"food_id":%d}`, pho.FoodID), 200, []uint{a, b}},
		{"5 km, 2 quán", ta, "", `{"latitude":16.05471,"longitude":108.2022,"radius_m":5000,"limit":2}`, 200, []uint{d, a}},
		{"thiếu kinh độ", ta, "", `{"latitude":16.05471}`, 400, nil},
		{"vị trí trên URL thì không nhận", ta, "?latitude=16.05471&longitude=108.2022", `{}`, 400, nil},
		{"chưa đăng nhập", "", "", `{"latitude":16.05471,"longitude":108.2022}`, 401, nil},
	} {
		code, body := call(tc.tok, "POST", "/stores/nearby"+tc.path, tc.body)
		var near []map[string]any
		json.Unmarshal([]byte(body), &near)
		if code != tc.code || code == 200 && ids(near) != fmt.Sprint(tc.want) {
			t.Fatalf("POST quan gan, %s: %d %s", tc.name, code, body)
		}
	}
    // Chính sách đã chốt: không thêm hạn tuổi scan hoặc buộc món nằm trong menu quán.
    db.Model(&aliceScan).Update("created_at", time.Now().Add(-24*time.Hour))
    if code, got := ck(ta, fmt.Sprintf(`{"store_id":%d,"method":"scan","scan_id":%d,%s}`, d, aliceScan.ScanID, here)); code != 201 { t.Fatalf("scan cu, mon khong trong menu: %d %v", code, got) }

}
