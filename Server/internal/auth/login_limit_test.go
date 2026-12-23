package auth

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
)

type loginBench struct {
	t   *testing.T
	r   *gin.Engine
	h   *Handler
	now time.Time
}

// tài khoản an@x.vn, binh@x.vn, mật khẩu "dung-mat-khau"; proxies như TRUSTED_PROXIES
func newLoginBench(t *testing.T, proxies ...string) *loginBench {
	t.Helper()
	svc, db := newTestService(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("dung-mat-khau"), bcrypt.MinCost)
	h := string(hash)
	for _, name := range []string{"an", "binh"} {
		if err := db.Create(&user.User{UserName: name, Email: name + "@x.vn", PasswordHash: &h}).Error; err != nil {
			t.Fatal(err)
		}
	}
	b := &loginBench{t: t, h: NewHandler(svc, "", false), now: time.Now()}
	b.h.logins.now = func() time.Time { return b.now }
	b.h.perIP.Now = b.h.logins.now
	gin.SetMode(gin.TestMode)
	b.r = gin.New()
	if err := b.r.SetTrustedProxies(proxies); err != nil {
		t.Fatal(err)
	}
	b.r.POST("/login", b.h.Login)
	return b
}

func (b *loginBench) send(peer, forwarded, email, password string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/login", strings.NewReader(`{"email":"`+email+`","password":"`+password+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = peer + ":5000"
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	w := httptest.NewRecorder()
	b.r.ServeHTTP(w, req)
	return w
}

// login kiểm mã trả về và header Retry-After ("" = không có)
func (b *loginBench) login(peer, forwarded, email, password string, want int, retry string) {
	b.t.Helper()
	w := b.send(peer, forwarded, email, password)
	if w.Code != want || w.Header().Get("Retry-After") != retry {
		b.t.Fatalf("%s/%s %s %s: %d, Retry-After %q (muon %d, %q) %s", peer, forwarded, email, password,
			w.Code, w.Header().Get("Retry-After"), want, retry, w.Body)
	}
}

// Sai 5 lần với cùng (IP + email): phải chờ 30 giây, sai tiếp thì chờ gấp đôi, tối đa 15 phút. Thử trong lúc chờ
// không kéo dài thêm. Email khác, IP khác không bị ảnh hưởng; đúng mật khẩu thì xoá đếm.
func TestLoginLockout(t *testing.T) {
	b := newLoginBench(t)
	for range 5 {
		b.login("10.0.0.1", "", "an@x.vn", "sai", 401, "")
	}
	b.login("10.0.0.1", "", "AN@x.vn", "sai", 429, "30")           // email viết hoa vẫn cùng khoá
	b.login("10.0.0.1", "", "an@x.vn", "dung-mat-khau", 429, "30") // đang phải chờ thì nhập đúng cũng không vào
	b.login("10.0.0.2", "", "an@x.vn", "dung-mat-khau", 200, "")   // người khác không khoá được chủ tài khoản
	b.login("10.0.0.1", "", "binh@x.vn", "dung-mat-khau", 200, "") // cùng IP, tài khoản khác
	b.now = b.now.Add(29500 * time.Millisecond)
	b.login("10.0.0.1", "", "an@x.vn", "sai", 429, "1") // còn nửa giây: làm tròn lên
	b.now = b.now.Add(time.Second)
	for _, wait := range []int{60, 120, 240, 480, 900, 900} {
		b.login("10.0.0.1", "", "an@x.vn", "sai", 401, "")
		b.login("10.0.0.1", "", "an@x.vn", "sai", 429, fmt.Sprint(wait))
		b.now = b.now.Add(time.Duration(wait) * time.Second)
	}
	b.login("10.0.0.1", "", "an@x.vn", "dung-mat-khau", 200, "")
	for range 5 { // đăng nhập đúng đã xoá đếm
		b.login("10.0.0.1", "", "an@x.vn", "sai", 401, "")
	}
	b.now = b.now.Add(loginForget)
	b.login("10.0.0.1", "", "an@x.vn", "sai", 401, "") // lần sai cũ đã quên
	b.login("10.0.0.1", "", "an@x.vn", "sai", 401, "")
}

// Sau Nginx/ngrok mọi kết nối đều từ IP của proxy: đếm theo IP thật trong X-Forwarded-For, nhưng chỉ khi
// kết nối tới từ proxy đã khai (TRUSTED_PROXIES), không thì ai cũng tự đổi "IP" để né khoá.
func TestLoginLockoutBehindProxy(t *testing.T) {
	b := newLoginBench(t, "172.16.0.0/12")
	for range 5 {
		b.login("172.18.0.5", "203.0.113.9", "an@x.vn", "sai", 401, "")
	}
	b.login("172.18.0.5", "203.0.113.9", "an@x.vn", "sai", 429, "30")
	b.login("172.18.0.5", "198.51.100.7", "an@x.vn", "dung-mat-khau", 200, "")
	b.login("172.18.0.5", "1.2.3.4, 203.0.113.9", "an@x.vn", "dung-mat-khau", 429, "30") // tự chèn IP giả vào đầu header

	for i := range 5 { // kết nối thẳng, không qua proxy: header bị bỏ qua
		b.login("198.51.100.200", fmt.Sprintf("9.9.9.%d", i), "binh@x.vn", "sai", 401, "")
	}
	b.login("198.51.100.200", "9.9.9.99", "binh@x.vn", "sai", 429, "30")
}

// Rải 1 mật khẩu qua nhiều email từ 1 IP Internet: 100 lần / 15 phút. IP trong mạng riêng không tính luật này,
// vì chưa khai TRUSTED_PROXIES thì mọi người có thể đang mang chung IP của proxy.
func TestLoginSprayFromOneIP(t *testing.T) {
	b := newLoginBench(t)
	for _, tc := range []struct {
		ip   string
		want int
	}{{"203.0.113.9", 429}, {"192.168.1.20", 401}} {
		for i := range 100 {
			b.h.perIP.Take("login|"+tc.ip, loginPerIP)
			_ = i
		}
		if w := b.send(tc.ip, "", "ai-do@x.vn", "sai"); w.Code != tc.want {
			t.Errorf("%s: %d, muon %d", tc.ip, w.Code, tc.want)
		}
	}
}

// SV-AUTH-028: 20 lần sai mật khẩu gửi song song chỉ được kiểm tối đa 5 lần, còn lại 429.
func TestLoginLockoutParallel(t *testing.T) {
	b := newLoginBench(t)
	codes := make(chan int, 20)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { codes <- b.send("10.0.0.1", "", "an@x.vn", "sai").Code })
	}
	wg.Wait()
	close(codes)
	n := map[int]int{}
	for c := range codes {
		n[c]++
	}
	if n[401] != 5 || n[429] != 15 {
		t.Fatalf("muon 5 lan 401 va 15 lan 429, nhan %v", n)
	}
}

// 1 máy IPv6 có sẵn cả dải /64: đổi địa chỉ trong dải không né được khoá.
func TestLoginLockoutCountsIPv6ByNetwork(t *testing.T) {
	b := newLoginBench(t)
	for i := range 5 {
		b.login(fmt.Sprintf("[2001:db8:1:2::%x]", i+1), "", "an@x.vn", "sai", 401, "")
	}
	b.login("[2001:db8:1:2::99]", "", "an@x.vn", "sai", 429, "30")
	b.login("[2001:db8:1:3::1]", "", "an@x.vn", "dung-mat-khau", 200, "")
}
