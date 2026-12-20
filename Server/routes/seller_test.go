package routes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Chủ quán: thành chủ quán, tự tạo 1 quán (hiện ngay), sửa quán/menu/QR của mình, nhận quán có sẵn qua admin,
// không tự đánh giá quán mình, bỏ quán, quán điểm thấp bị ẩn rồi admin mở lại, xoá tài khoản thì quán thành không chủ.
func TestSellerStoreFlow(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &store.Store{}, &store.StoreImage{}, &store.Claim{}, &food.Food{}, &food.FoodImage{}, &food.FoodTranslation{},
		&food.FoodAllergen{}, &food.Size{}, &food.FoodVariant{}, &menu.Menu{}); err != nil {
		t.Fatal(err)
	}
	if err := food.SeedSizes(db); err != nil {
		t.Fatal(err)
	}
	pho := food.Food{Name: "Phở", Label: "pho", Variants: []food.FoodVariant{{SizeCode: "M"}}}
	if err := db.Create(&pho).Error; err != nil {
		t.Fatal(err)
	}
	ann, ben, cus, root := &user.User{UserName: "ann", Email: "ann@x.vn"}, &user.User{UserName: "ben", Email: "ben@x.vn", Role: "seller"},
		&user.User{UserName: "cus", Email: "cus@x.vn"}, &user.User{UserName: "root", Email: "root@x.vn", Role: "admin"}
	for _, u := range []*user.User{ann, ben, cus, root} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	seeded := store.Store{Name: "Quán có sẵn", Address: "1 Lê Duẩn", Latitude: 16.05, Longitude: 108.2}
	if err := db.Create(&seeded).Error; err != nil {
		t.Fatal(err)
	}

	local, err := storage.NewLocal(t.TempDir(), "http://img.test")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	admin := api.Group("/admin", middleware.RequireAuth(cfg), middleware.RequireRole("admin"))
	registerUser(api, db, nil, cfg, upload.New(local))
	registerStore(api, admin, db, cfg, upload.New(local), nil)
	registerMenu(api, admin, db, cfg)
	// đánh giá thật cần MongoDB: chỉ thử lớp chặn chủ quán đứng trước handler
	api.POST("/stores/:id/reviews", middleware.RequireAuth(cfg), notStoreOwner(db), func(c *gin.Context) { c.Status(201) })

	token := func(u *user.User) string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: u.Role, RegisteredClaims: jwt.RegisteredClaims{
			Subject: u.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}).SignedString([]byte("test"))
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	do := func(u *user.User, method, path, body string, want int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewBufferString(body))
		if u != nil {
			req.Header.Set("Authorization", "Bearer "+token(u))
		}
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body, want)
		}
		var got map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		return got
	}
	newStore := `{"name":"Bánh mì Ann","address":"2 Hùng Vương","latitude":16.06,"longitude":108.21,"open_time":"06:00","close_time":"20:00","image_urls":["http://img.test/a.jpg"]}`

	// khách hàng chưa tạo quán được; thành chủ quán (token cũ vẫn role user, server đọc role trong DB)
	do(ann, "POST", "/users/me/store", newStore, 403)
	if p := do(ann, "POST", "/users/me/seller", "", 200); p["role"] != "seller" {
		t.Fatalf("role sau khi thanh chu quan: %v", p["role"])
	}
	do(root, "POST", "/users/me/seller", "", 403) // admin không làm chủ quán
	do(ann, "POST", "/users/me/store", `{"name":"x","address":"y","latitude":16,"longitude":108,"open_time":"06:00","close_time":"20:00","image_urls":["https://ngoai.vn/a.jpg"]}`, 400)
	// tên chỉ có khoảng trắng coi như trống, kể cả đề nghị quán (SV-STORE-052)
	blank := `{"name":"   ","address":"2 Hùng Vương","latitude":16.06,"longitude":108.21,"open_time":"06:00","close_time":"20:00"}`
	nameRequired := "Key: 'Name' Error:Field validation for 'Name' failed on the 'required' tag"
	for _, path := range []string{"/users/me/store", "/store-suggestions"} {
		if got := do(ann, "POST", path, blank, 400); got["error"] != nameRequired {
			t.Fatalf("POST %s ten toan khoang trang: %v", path, got)
		}
	}
	st := do(ann, "POST", "/users/me/store", newStore, 201)
	annStore := fmt.Sprint(st["store_id"])
	if st["has_owner"] != true || st["hidden"] != false {
		t.Fatalf("quan vua tao: %v", st)
	}
	do(ann, "POST", "/users/me/store", newStore, 409) // mỗi người 1 quán
	// hiện ngay ở danh sách công khai
	if list := do(nil, "GET", "/stores", "", 200); list["total"] != float64(2) {
		t.Fatalf("GET /stores: %v", list)
	}

	// sửa quán, menu, QR của mình; ben chưa có quán thì không đụng được gì
	do(ann, "PATCH", "/users/me/store", `{"name":"Bánh mì Ann 2"}`, 200)
	// place_id là mã quán bên ngoài do admin nhập, chủ quán không đặt được (SV-STORE-064)
	do(ann, "PATCH", "/users/me/store", `{"place_id":"PLACE-HIJACK"}`, 200)
	var pid *string
	db.Model(&store.Store{}).Where("store_id = ?", annStore).Select("place_id").Scan(&pid)
	if pid != nil {
		t.Fatalf("chu quan dat duoc place_id = %q", *pid)
	}
	// giá quá cột decimal(10,2) là lỗi người gửi, không phải 500 (SV-MENU-011)
	do(ann, "POST", "/users/me/store/menu", fmt.Sprintf(`{"food_id":%d,"size":"M","price":100000000}`, pho.FoodID), 400)
	do(ann, "POST", "/users/me/store/menu", fmt.Sprintf(`{"food_id":%d,"size":"M","price":25000}`, pho.FoodID), 201)
	do(ann, "PATCH", "/users/me/store/menu/"+fmt.Sprint(pho.FoodID)+"/M", `{"price":100000000}`, 400)
	do(ann, "PATCH", "/users/me/store/menu/"+fmt.Sprint(pho.FoodID)+"/M", `{"is_available":false}`, 200)
	if qr := do(ann, "GET", "/users/me/store/qr-token", "", 200); qr["qr_content"] == "" || fmt.Sprint(qr["store_id"]) != annStore {
		t.Fatalf("QR: %v", qr)
	}
	do(ben, "PATCH", "/users/me/store", `{"name":"chiếm quán"}`, 404)
	do(ben, "POST", "/users/me/store/menu", fmt.Sprintf(`{"food_id":%d,"size":"M","price":1}`, pho.FoodID), 404)
	if me := do(ann, "GET", "/users/me/store", "", 200); me["store"].(map[string]any)["name"] != "Bánh mì Ann 2" || me["owner_created"] != true {
		t.Fatalf("GET /users/me/store: %v", me)
	}

	// chủ quán không tự đánh giá quán mình; quán khác và người khác thì được
	do(ann, "POST", "/stores/"+annStore+"/reviews", `{}`, 403)
	do(ann, "POST", "/stores/"+fmt.Sprint(seeded.StoreID)+"/reviews", `{}`, 201)
	do(cus, "POST", "/stores/"+annStore+"/reviews", `{}`, 201)

	// nhận quán có sẵn: chỉ chủ quán chưa có quán; 1 yêu cầu đang chờ; admin duyệt
	claim := `{"phone":"0905123456","note":"chủ từ 2010","image_urls":["http://img.test/giay-phep.jpg"]}`
	seededPath := "/stores/" + fmt.Sprint(seeded.StoreID) + "/claim"
	do(cus, "POST", seededPath, claim, 403)
	do(ann, "POST", seededPath, claim, 409)                   // đã có quán
	do(ben, "POST", "/stores/"+annStore+"/claim", claim, 409) // quán đã có chủ
	cl := do(ben, "POST", seededPath, claim, 201)
	do(ben, "POST", seededPath, claim, 409)
	do(ben, "POST", "/users/me/store", newStore, 409) // đang chờ nhận quán thì không tự tạo
	if me := do(ben, "GET", "/users/me/store", "", 200); me["store"] != nil || me["claim"].(map[string]any)["store_name"] != "Quán có sẵn" {
		t.Fatalf("GET /users/me/store khi dang cho: %v", me)
	}
	var claims []map[string]any
	req := httptest.NewRequest("GET", "/api/v1/admin/store-claims", nil)
	req.Header.Set("Authorization", "Bearer "+token(root))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if err := json.Unmarshal(w.Body.Bytes(), &claims); err != nil || len(claims) != 1 || claims[0]["email"] != "ben@x.vn" || claims[0]["phone"] != "0905123456" {
		t.Fatalf("GET /admin/store-claims: %s", w.Body)
	}
	// từ chối: giữ yêu cầu cho chủ quán đọc lý do, admin không còn thấy; gửi lại thì thay yêu cầu cũ
	clPath := "/admin/store-claims/" + fmt.Sprint(cl["claim_id"])
	do(root, "DELETE", clPath, "", 404) // route cũ đã bỏ
	do(root, "POST", clPath+"/reject", `{"reason":"  ảnh mờ  "}`, 204)
	do(root, "POST", clPath+"/reject", "", 404)
	do(root, "POST", clPath+"/approve", "", 404)
	if me := do(ben, "GET", "/users/me/store", "", 200); me["claim"].(map[string]any)["status"] != "rejected" ||
		me["claim"].(map[string]any)["reject_reason"] != "ảnh mờ" || me["claim"].(map[string]any)["rejected_at"] == nil {
		t.Fatalf("GET /users/me/store khi bi tu choi: %v", me)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Body.String() != "[]" {
		t.Fatalf("admin van thay yeu cau bi tu choi: %s", w.Body)
	}
	cl = do(ben, "POST", seededPath, claim, 201)
	if cl["status"] != "pending" || cl["rejected_at"] != nil {
		t.Fatalf("gui lai sau khi bi tu choi: %v", cl)
	}
	do(ben, "DELETE", "/users/me/store/claim", "", 204) // huỷ yêu cầu đang chờ
	do(ben, "DELETE", "/users/me/store/claim", "", 404)
	if me := do(ben, "GET", "/users/me/store", "", 200); me["claim"] != nil {
		t.Fatalf("sau khi huy yeu cau: %v", me)
	}
	cl = do(ben, "POST", seededPath, claim, 201)
	do(root, "POST", "/admin/store-claims/"+fmt.Sprint(cl["claim_id"])+"/approve", "", 200)
	if me := do(ben, "GET", "/users/me/store", "", 200); fmt.Sprint(me["store"].(map[string]any)["store_id"]) != fmt.Sprint(seeded.StoreID) || me["owner_created"] != false || me["claim"] != nil {
		t.Fatalf("sau khi duyet: %v", me)
	}
	// bỏ quán nhận: chỉ gỡ chủ, quán còn
	if res := do(ben, "DELETE", "/users/me/store", "", 200); res["store_deleted"] != false {
		t.Fatalf("bo quan nhan: %v", res)
	}
	if got := do(nil, "GET", "/stores/"+fmt.Sprint(seeded.StoreID), "", 200); got["has_owner"] != false {
		t.Fatalf("quan sau khi bo: %v", got)
	}

	// quán ≥ 10 đánh giá và < 3.5 điểm bị ẩn khỏi danh sách; admin vẫn thấy, mở lại thì miễn quét 30 ngày
	db.Model(&store.Store{}).Where("store_id = ?", annStore).Updates(map[string]any{"rating": 3.2, "rating_count": 12})
	db.Model(&store.Store{}).Where("store_id = ?", seeded.StoreID).Updates(map[string]any{"rating": 2, "rating_count": 9})
	if res := do(root, "POST", "/admin/stores/hide-low-rated", "", 200); res["hidden"] != float64(1) {
		t.Fatalf("quet: %v", res)
	}
	if list := do(nil, "GET", "/stores", "", 200); list["total"] != float64(1) {
		t.Fatalf("GET /stores sau khi an: %v", list)
	}
	if me := do(ann, "GET", "/users/me/store", "", 200); me["store"].(map[string]any)["hidden"] != true {
		t.Fatalf("chu quan phai thay quan bi an: %v", me)
	}
	// quán bị ẩn không xem được qua id công khai (QR pbl4://stores/<id>, MOB-EXP-046), admin vẫn xem được
	do(nil, "GET", "/stores/"+annStore, "", 404)
	do(cus, "GET", "/stores/"+annStore, "", 404)
	do(cus, "GET", "/admin/stores/"+annStore, "", 403)
	if got := do(root, "GET", "/admin/stores/"+annStore, "", 200); got["hidden"] != true {
		t.Fatalf("GET /admin/stores/:id quan bi an: %v", got)
	}
	hidden := do(root, "GET", "/admin/stores?hidden=true", "", 200)
	items := hidden["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["owner"].(map[string]any)["email"] != "ann@x.vn" {
		t.Fatalf("GET /admin/stores?hidden=true: %v", hidden)
	}
	do(root, "POST", "/admin/stores/"+annStore+"/unhide", "", 200)
	do(nil, "GET", "/stores/"+annStore, "", 200)
	if res := do(root, "POST", "/admin/stores/hide-low-rated", "", 200); res["hidden"] != float64(0) {
		t.Fatalf("quan vua mo lai bi an lai: %v", res)
	}
	if n, err := store.HideLowRated(db, time.Now().Add(31*24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("het 30 ngay mien quet: n=%d err=%v, want 1", n, err)
	}

	// xoá tài khoản: quán thành không chủ, vẫn còn
	do(ann, "DELETE", "/users/me", "", 204)
	var left store.Store
	if err := db.First(&left, annStore).Error; err != nil || left.OwnerID != nil || left.OwnerCreated {
		t.Fatalf("quan sau khi xoa tai khoan: %+v err=%v", left, err)
	}

	// bỏ quán tự tạo thì xoá hẳn
	do(ben, "POST", "/users/me/store", newStore, 201)
	do(ben, "DELETE", "/users/me/store", "", 204)
	var n int64
	db.Model(&store.Store{}).Where("owner_id = ?", ben.UserID).Count(&n)
	if n != 0 {
		t.Fatal("quan tu tao chua bi xoa")
	}
}
