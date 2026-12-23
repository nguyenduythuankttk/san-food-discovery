package routes

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/auth"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Superadmin (tài khoản ADMIN_EMAIL) dùng được mọi API admin, thêm và gỡ được admin; admin thường thì không.
func TestSuperadminManagesAdmins(t *testing.T) {
	var logs bytes.Buffer // chưa cấu hình SMTP thì thư báo in ra log
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &auth.RefreshToken{}, &auth.OAuthAccount{}, &auth.TOTP{}, &device.Device{}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SeedAdmin(user.NewRepository(db), config.AdminSeed{Email: "boss@x.vn", Password: "ba con meo den", Name: "boss"}); err != nil {
		t.Fatal(err)
	}
	root := &user.User{UserName: "root", Email: "root@x.vn", Role: "admin"}
	if err := db.Create(root).Error; err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test", Access: time.Hour, Refesh: time.Hour}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	admin := api.Group("/admin", middleware.RequireAuth(cfg), requireActiveUser(db), middleware.RequireAdmin()) // như routes.go
	admin.GET("/ping", func(c *gin.Context) { c.Status(204) })                                                  // thay cho mọi API admin có sẵn
	registerAuth(api, admin, db, cfg)

	call := func(tok, method, path string, body any, want int) any {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, "/api/v1"+path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body, want)
		}
		var got any
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		return got
	}
	login := func(email, password, wantRole string) string {
		t.Helper()
		tok := call("", "POST", "/auth/login", map[string]string{"email": email, "password": password}, 200).(map[string]any)["access_token"].(string)
		if claims, err := middleware.ParseToken(tok, "test"); err != nil || claims.Role != wantRole {
			t.Fatalf("token cua %s: %+v %v, want role %s", email, claims, err, wantRole)
		}
		return tok
	}
	rootTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "admin", RegisteredClaims: jwt.RegisteredClaims{
		Subject: root.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte("test"))
	if err != nil {
		t.Fatal(err)
	}

	boss := login("boss@x.vn", "ba con meo den", "superadmin")
	call(boss, "GET", "/admin/ping", nil, 204)
	call(rootTok, "GET", "/admin/ping", nil, 204)

	// chỉ superadmin xem / thêm admin
	newbie := map[string]string{"username": "newbie", "email": "new@x.vn", "password": "hai con meo den"}
	call("", "GET", "/admin/admins", nil, 401)
	call(rootTok, "GET", "/admin/admins", nil, 403)
	call(rootTok, "POST", "/admin/admins", newbie, 403)
	call(boss, "POST", "/admin/admins", map[string]string{"username": "newbie", "email": "new@x.vn", "password": "123"}, 400)
	call(boss, "POST", "/admin/admins", map[string]string{"username": "newbie", "email": "new@x.vn", "password": "bon con meo"}, 400) // quản trị: 12 ký tự
	created := call(boss, "POST", "/admin/admins", newbie, 201).(map[string]any)
	if created["role"] != "admin" || created["email"] != "new@x.vn" || created["username"] != "newbie" {
		t.Fatalf("admin vua them: %v", created)
	}
	call(boss, "POST", "/admin/admins", newbie, 409)                                                                                    // trùng email
	call(boss, "POST", "/admin/admins", map[string]string{"username": "x22", "email": "root@x.vn", "password": "hai con meo den"}, 409) // email của tài khoản khác

	var got []string
	for _, a := range call(boss, "GET", "/admin/admins", nil, 200).([]any) {
		m := a.(map[string]any)
		got = append(got, m["email"].(string)+":"+m["role"].(string))
	}
	if want := "boss@x.vn:superadmin root@x.vn:admin new@x.vn:admin"; strings.Join(got, " ") != want {
		t.Fatalf("danh sach admin %v, want %s", got, want)
	}

	// admin vừa thêm đăng nhập được, có quyền admin nhưng không thêm được admin
	nt := login("new@x.vn", "hai con meo den", "admin")
	call(nt, "GET", "/admin/ping", nil, 204)
	call(nt, "POST", "/admin/admins", map[string]string{"username": "x3", "email": "x3@x.vn", "password": "nam con meo den"}, 403)

	// gỡ quyền (nghỉ việc, lộ tài khoản): hết quyền ngay, phiên cũ hết hiệu lực, tài khoản còn là người dùng thường
	id := created["user_id"].(string)
	bossID := call(boss, "GET", "/admin/admins", nil, 200).([]any)[0].(map[string]any)["user_id"].(string)
	db.Create(&auth.TOTP{UserID: uuid.MustParse(id)})
	db.Create(&device.Device{OwnerID: uuid.MustParse(id), Name: "Kiosk quầy", KeyHash: "x"})
	call(rootTok, "DELETE", "/admin/admins/"+id, nil, 403)  // admin thường
	call(boss, "DELETE", "/admin/admins/"+bossID, nil, 403) // chính mình: hết người quản lý
	call(boss, "DELETE", "/admin/admins/khong-phai-id", nil, 400)
	call(boss, "DELETE", "/admin/admins/"+uuid.NewString(), nil, 404)
	call(boss, "DELETE", "/admin/admins/"+id, nil, 204)
	call(nt, "GET", "/admin/ping", nil, 401)
	call(boss, "DELETE", "/admin/admins/"+id, nil, 403) // không còn là admin
	call(login("new@x.vn", "hai con meo den", "user"), "GET", "/admin/ping", nil, 403)
	var left int64
	if db.Model(&auth.TOTP{}).Where("user_id = ?", id).Count(&left); left != 0 {
		t.Fatal("con khoa 2 lop cua tai khoan da go quyen")
	}
	// chủ máy đổi được khoá và xoá được máy: để lại thì người vừa bị gỡ quyền vẫn tắt được kiosk đang chạy
	var kiosk device.Device
	if db.First(&kiosk); kiosk.OwnerID.String() != bossID {
		t.Errorf("may quet cua admin bi go quyen thuoc ve %s, muon superadmin %s", kiosk.OwnerID, bossID)
	}
	// ai lấy được phiên của superadmin rồi tự thêm admin để ở lại thì hộp thư của superadmin phải biết
	if want := "Thư cho boss@x.vn: Vừa thêm một quản trị viên"; !strings.Contains(logs.String(), want) {
		t.Errorf("log khong co %q", want)
	}
}
