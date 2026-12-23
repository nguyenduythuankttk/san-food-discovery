package routes

import (
	"bytes"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

func newFullRouter(t *testing.T, cfg *config.Config) *gin.Engine {
	t.Helper()
	if cfg.JWT.Secert == "" {
		cfg.JWT.Secert = "test"
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Register(r, testdb.Open(t), offlineMongo(t), cfg)
	return r
}

// ASVS 3.4: mọi response có nosniff, chống nhúng khung; API không cho chạy gì cả; response có dữ liệu riêng không được lưu cache.
func TestSecurityHeaders(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/a.jpg", []byte("<script>alert(1)</script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newFullRouter(t, &config.Config{Upload: config.UploadConfig{Dir: dir, PublicURL: "http://img"}})
	for path, cache := range map[string]string{"/uploads/a.jpg": "", "/health": "no-store", "/api/v1/users/me": "no-store", "/khong-co": "no-store"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		for k, want := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer",
			"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'", "Cache-Control": cache} {
			if got := w.Header().Get(k); got != want {
				t.Errorf("GET %s: %s = %q, muon %q", path, k, got, want)
			}
		}
	}
}

// Body JSON quá 1 MB bị từ chối trước khi đọc hết vào RAM; ảnh (multipart, image/jpeg) có hạn riêng ở từng handler.
func TestJSONBodyLimit(t *testing.T) {
	r := newFullRouter(t, &config.Config{})
	send := func(size int, ctype string) int {
		req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"a@x.vn","password":"`+strings.Repeat("a", size)+`"}`))
		req.Header.Set("Content-Type", ctype)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	if code := send(2<<20, "application/json"); code != 400 {
		t.Errorf("JSON 2 MB: %d, muon 400", code)
	}
	if code := send(2<<20, ""); code != 400 { // bỏ Content-Type không né được
		t.Errorf("2 MB khong Content-Type: %d, muon 400", code)
	}
}

// Chạy sau proxy mà quên TRUSTED_PROXIES: mọi người bị tính chung 1 IP. Server phải nói ra, 1 lần.
func TestWarnsWhenProxyNotTrusted(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	for _, tc := range []struct {
		proxies []string
		want    int
	}{{nil, 1}, {[]string{"192.0.2.0/24"}, 0}} { // httptest gọi từ 192.0.2.1
		r := newFullRouter(t, &config.Config{TrustedProxies: tc.proxies})
		logs.Reset()
		for range 3 {
			req := httptest.NewRequest("GET", "/khong-co", nil)
			req.Header.Set("X-Forwarded-For", "203.0.113.9")
			r.ServeHTTP(httptest.NewRecorder(), req)
		}
		if n := strings.Count(logs.String(), "TRUSTED_PROXIES"); n != tc.want {
			t.Errorf("proxies %v: canh bao %d lan, muon %d: %s", tc.proxies, n, tc.want, logs.String())
		}
	}
}

// Trang chính sách dữ liệu: ai cũng mở được, có style nhưng không cho chạy script; nêu đủ các loại dữ liệu nhạy cảm đang lưu.
func TestPrivacyPage(t *testing.T) {
	r := newFullRouter(t, &config.Config{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/privacy", nil))
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET /privacy: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(csp, "default-src 'none'; ") || !strings.Contains(csp, "style-src 'unsafe-inline'") || strings.Contains(csp, "script-src") {
		t.Errorf("CSP = %q", csp)
	}
	for _, s := range []string{"check-in", "Ảnh quét món", "Từ khoá", "Google", "Vietmap", "Cloudflare", "Xoá tài khoản"} {
		if !strings.Contains(w.Body.String(), s) {
			t.Errorf("trang chinh sach thieu %q", s)
		}
	}
}
