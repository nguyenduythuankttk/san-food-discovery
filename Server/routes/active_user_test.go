package routes

import (
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Tài khoản đã xoá bị chặn ở MỌI route cần đăng nhập (N5-H7). Duyệt hết route của Register:
// gọi không token mà nhận 401 thì route đó cần đăng nhập (JWT hoặc X-Device-Key); gọi lại bằng token còn hạn
// của tài khoản đã xoá (role admin để qua RequireRole) thì phải 401. Route mới quên requireActiveUser -> test đỏ.
// go test ./routes -run TestDeletedUserBlockedEverywhere -v in bảng route.
func TestDeletedUserBlockedEverywhere(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}); err != nil {
		t.Fatal(err)
	}
	gone := user.User{UserName: "gone", Email: "g@x.vn", Role: "admin"}
	if err := db.Create(&gone).Error; err != nil {
		t.Fatal(err)
	}
	db.Delete(&gone) // xoá mềm như DELETE /users/me
	// MongoDB không cần chạy: route nào lỡ tới handler thì lỗi nhanh, không treo
	client, err := mongo.Connect(options.Client().ApplyURI("mongodb://127.0.0.1:1").SetServerSelectionTimeout(50 * time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}, Upload: config.UploadConfig{Dir: t.TempDir(), PublicURL: "http://img"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Register(r, db, client.Database("x"), cfg)
	tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "admin", RegisteredClaims: jwt.RegisteredClaims{
		Subject: gone.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte("test"))
	call := func(method, path, token string) int {
		req := httptest.NewRequest(method, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	param := regexp.MustCompile(`[:*][a-z_]+`)
	routes := r.Routes()
	sort.Slice(routes, func(i, j int) bool { return routes[i].Path+routes[i].Method < routes[j].Path+routes[j].Method })
	protected := 0
	for _, rt := range routes {
		path := param.ReplaceAllString(rt.Path, "1")
		anon := call(rt.Method, path, "")
		if anon != 401 {
			t.Logf("cong khai %3d  %-6s %s", anon, rt.Method, rt.Path)
			continue
		}
		protected++
		got := call(rt.Method, path, tok)
		t.Logf("dang nhap %3d  %-6s %s", got, rt.Method, rt.Path)
		if got != 401 {
			t.Errorf("%s %s: tai khoan da xoa nhan %d, muon 401 (thieu requireActiveUser?)", rt.Method, rt.Path, got)
		}
	}
	t.Log("so route can dang nhap: " + strconv.Itoa(protected))
}

// Vai trò trong JWT cũ không giữ quyền admin sau khi DB hạ quyền; phiên cũ bị thu hồi ngay.
func TestCurrentRoleAndTokenVersion(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}); err != nil {
		t.Fatal(err)
	}
	u := user.User{UserName: "operator", Email: "version@example.test", Role: "admin"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}}
	r := gin.New()
	r.GET("/admin", middleware.RequireAuth(cfg), requireActiveUser(db), middleware.RequireAdmin(), func(c *gin.Context) { c.Status(204) })
	r.GET("/me", middleware.RequireAuth(cfg), requireActiveUser(db), func(c *gin.Context) { c.Status(204) })
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "admin", RegisteredClaims: jwt.RegisteredClaims{Subject: u.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}).SignedString([]byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	call := func(path string, want int) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d, want %d", path, w.Code, want)
		}
	}
	call("/admin", 204)
	if err := db.Model(&u).Update("role", "user").Error; err != nil {
		t.Fatal(err)
	}
	call("/admin", 403)
	call("/me", 204)
	if err := db.Model(&u).Update("token_version", 1).Error; err != nil {
		t.Fatal(err)
	}
	call("/me", 401)
}
