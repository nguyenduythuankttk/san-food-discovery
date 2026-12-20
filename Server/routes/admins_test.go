package routes

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/auth"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Superadmin (tài khoản ADMIN_EMAIL) dùng được mọi API admin và thêm được tài khoản admin; admin thường thì không.
func TestSuperadminAddsAdmins(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &auth.RefreshToken{}, &auth.OAuthAccount{}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SeedAdmin(user.NewRepository(db), config.AdminSeed{Email: "boss@x.vn", Password: "matkhau1", Name: "boss"}); err != nil {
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

	boss := login("boss@x.vn", "matkhau1", "superadmin")
	call(boss, "GET", "/admin/ping", nil, 204)
	call(rootTok, "GET", "/admin/ping", nil, 204)

	// chỉ superadmin xem / thêm admin
	newbie := map[string]string{"username": "newbie", "email": "new@x.vn", "password": "matkhau2"}
	call("", "GET", "/admin/admins", nil, 401)
	call(rootTok, "GET", "/admin/admins", nil, 403)
	call(rootTok, "POST", "/admin/admins", newbie, 403)
	call(boss, "POST", "/admin/admins", map[string]string{"username": "newbie", "email": "new@x.vn", "password": "123"}, 400)
	created := call(boss, "POST", "/admin/admins", newbie, 201).(map[string]any)
	if created["role"] != "admin" || created["email"] != "new@x.vn" || created["username"] != "newbie" {
		t.Fatalf("admin vua them: %v", created)
	}
	call(boss, "POST", "/admin/admins", newbie, 409)                                                                             // trùng email
	call(boss, "POST", "/admin/admins", map[string]string{"username": "x22", "email": "root@x.vn", "password": "matkhau2"}, 409) // email của tài khoản khác

	var got []string
	for _, a := range call(boss, "GET", "/admin/admins", nil, 200).([]any) {
		m := a.(map[string]any)
		got = append(got, m["email"].(string)+":"+m["role"].(string))
	}
	if want := "boss@x.vn:superadmin root@x.vn:admin new@x.vn:admin"; strings.Join(got, " ") != want {
		t.Fatalf("danh sach admin %v, want %s", got, want)
	}

	// admin vừa thêm đăng nhập được, có quyền admin nhưng không thêm được admin
	nt := login("new@x.vn", "matkhau2", "admin")
	call(nt, "GET", "/admin/ping", nil, 204)
	call(nt, "POST", "/admin/admins", map[string]string{"username": "x3", "email": "x3@x.vn", "password": "matkhau3"}, 403)
}
