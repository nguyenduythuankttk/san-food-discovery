package auth

import (
	"sync"
	"time"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

// Chặn dò mật khẩu (N5-H3): sai 5 lần với cùng (IP + email) thì phải chờ 30 giây mới được thử tiếp, sai nữa thì chờ
// gấp đôi, tối đa 15 phút (429 + Retry-After). Trước đây khoá cứng 15 phút: một người gõ sai liên tục là chủ tài khoản
// dùng chung IP không vào được. Đúng mật khẩu thì xoá đếm; 1 giờ không sai thêm thì quên.
// ponytail: đếm trong RAM của 1 server, khởi động lại là mất đếm; chạy nhiều instance thì chuyển sang Redis.
const (
	loginFreeFails = 5
	loginFirstWait = 30 * time.Second
	loginMaxWait   = 15 * time.Minute
	loginForget    = time.Hour
	maxLoginKeys   = 100_000 // quá số khoá này thì dọn khoá cũ, tránh ai đó gửi email ngẫu nhiên làm đầy RAM
)

// loginPerIP chặn rải 1 mật khẩu qua nhiều email: mỗi email chỉ sai 1 lần nên luật ở trên không thấy.
var loginPerIP = ratelimit.Rule{Max: 100, Per: 15 * time.Minute}

type loginFails struct {
	n     int
	last  time.Time
	until time.Time // chưa tới lúc này thì chưa được thử tiếp
}

type loginLimiter struct {
	mu    sync.Mutex
	fails map[string]loginFails
	now   func() time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{fails: map[string]loginFails{}, now: time.Now}
}

// take trả thời gian còn phải chờ, hoặc 0 và tính luôn 1 lần sai trước khi kiểm mật khẩu: nếu kiểm rồi mới tính thì
// nhiều request song song cùng lọt qua (bcrypt chạy ở giữa) và dò được quá 5 mật khẩu (SV-AUTH-028).
// Đúng mật khẩu thì reset; lỗi khác (không phải sai mật khẩu) thì release.
func (l *loginLimiter) take(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.fails) >= maxLoginKeys {
		for k, f := range l.fails {
			if now.Sub(f.last) >= loginForget {
				delete(l.fails, k)
			}
		}
	}
	f := l.fails[key]
	if now.Sub(f.last) >= loginForget {
		f = loginFails{}
	}
	if wait := f.until.Sub(now); wait > 0 {
		return wait
	}
	f.n++
	f.last = now
	if over := f.n - loginFreeFails; over >= 0 {
		f.until = now.Add(min(loginFirstWait<<min(over, 10), loginMaxWait))
	}
	l.fails[key] = f
	return 0
}

// release trả lại lượt take đã tính.
func (l *loginLimiter) release(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f, ok := l.fails[key]; ok && f.n > 0 {
		f.n--
		f.until = time.Time{}
		l.fails[key] = f
	}
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}
