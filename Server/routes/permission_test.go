package routes

import (
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

// Route ai cũng gọi được. Thêm dòng vào đây là chủ đích mở cho khách chưa đăng nhập: đọc lại xem route đó trả gì, tốn gì.
var publicRoutes = lines(`
GET /health
GET /privacy
GET /uploads/*filepath
HEAD /uploads/*filepath
GET /api/v1/auth/oauth/:provider/login
GET /api/v1/auth/oauth/:provider/callback
POST /api/v1/auth/oauth/exchange
POST /api/v1/auth/google
POST /api/v1/auth/google/nonce
POST /api/v1/auth/login
POST /api/v1/auth/logout
POST /api/v1/auth/refresh
POST /api/v1/auth/register
POST /api/v1/auth/register/otp
POST /api/v1/auth/password/otp
POST /api/v1/auth/password/otp/verify
POST /api/v1/auth/password/reset
POST /api/v1/translations
GET /api/v1/users/:id
GET /api/v1/sizes
GET /api/v1/stores
GET /api/v1/stores/:id
GET /api/v1/stores/:id/images
GET /api/v1/stores/:id/menu
GET /api/v1/stores/:id/menu/:food_id/:size
GET /api/v1/stores/:id/reviews
GET /api/v1/stores/:id/reviews/:review_id
GET /api/v1/foods
GET /api/v1/foods/:id
GET /api/v1/foods/:id/images
GET /api/v1/foods/:id/recommend-stores
POST /api/v1/foods/:id/recommend-stores
GET /api/v1/foods/:id/reviews
GET /api/v1/foods/:id/reviews/:review_id
GET /api/v1/posts
GET /api/v1/posts/:post_id
GET /api/v1/posts/:post_id/comments`)

// Route của máy quét: chỉ nhận X-Device-Key, token của người dùng không vào được (kể cả superadmin).
var deviceRoutes = lines(`
GET /api/v1/devices/me/latest
POST /api/v1/devices/scans
POST /api/v1/devices/scan-start
POST /api/v1/devices/heartbeat
POST /api/v1/devices/recognitions
POST /api/v1/devices/frames`)

var superadminRoutes = lines(`
GET /api/v1/admin/admins
POST /api/v1/admin/admins
DELETE /api/v1/admin/admins/:id
DELETE /api/v1/admin/admins/:id/totp
GET /api/v1/admin/audit-logs`)

// Route ngoài /admin nhưng handler tự chặn theo vai trò: 2 lớp chỉ dành cho quản trị, admin không đổi mình thành chủ quán.
var deniedRoles = map[string][]string{
	"GET /api/v1/users/me/totp":    {"user", "seller"},
	"POST /api/v1/users/me/seller": {"admin", "superadmin"},
}

func lines(s string) map[string]bool {
	m := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		m[l] = true
	}
	return m
}

// Ma trận quyền (ASVS 8.2.1): gọi MỌI route bằng từng loại tài khoản. Route mới không nằm trong 3 danh sách trên phải đòi
// đăng nhập, và nằm dưới /admin thì phải đòi admin: quên middleware thì test đỏ.
func TestPermissionMatrix(t *testing.T) {
	a := newFullAPI(t, false)
	tokens := map[string]string{"khách": ""}
	for _, role := range []string{"user", "seller", "admin", "superadmin"} {
		_, tokens[role] = a.user(role, role, 48*time.Hour)
	}
	param := regexp.MustCompile(`[:*][a-z0-9_]+`)
	seen := map[string]bool{}
	for _, rt := range a.r.Routes() {
		name := rt.Method + " " + rt.Path
		seen[name] = true
		for who, tok := range tokens {
			want := 0 // vào được: mã nào cũng được, trừ 401 và 403
			switch {
			case publicRoutes[name]:
			case deviceRoutes[name], who == "khách":
				want = 401
			case superadminRoutes[name] && who != "superadmin", slices.Contains(deniedRoles[name], who),
				strings.HasPrefix(rt.Path, "/api/v1/admin/") && (who == "user" || who == "seller"):
				want = 403
			}
			a.db.Exec("UPDATE users SET token_version = 0") // logout-all vừa gọi đã thu hồi token đang dùng
			writes = ratelimit.New()                        // gọi vài trăm route liền nhau sẽ chạm giới hạn ghi
			req := httptest.NewRequest(rt.Method, param.ReplaceAllString(rt.Path, "1"), nil)
			if tok != "" {
				req.Header.Set("Authorization", "Bearer "+tok)
			}
			w := httptest.NewRecorder()
			a.r.ServeHTTP(w, req)
			if want != 0 && w.Code != want || want == 0 && (w.Code == 401 || w.Code == 403) {
				t.Errorf("%s bằng %s: %d %s, muốn %d (0 = vào được)", name, who, w.Code, w.Body, want)
			}
		}
	}
	for _, list := range []map[string]bool{publicRoutes, deviceRoutes, superadminRoutes} {
		for name := range list {
			if !seen[name] {
				t.Errorf("không còn route %s: xoá khỏi danh sách", name)
			}
		}
	}
	t.Logf("%d route x %d loại tài khoản", len(seen), len(tokens))
}
