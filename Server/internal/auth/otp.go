package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"math/big"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"

	"github.com/nguyenduythuankttk/PBL4/server/config"
)

// Xác thực email lúc đăng ký: POST /auth/register/otp gửi mã 6 số tới email,
// POST /auth/register phải kèm đúng mã đó mới tạo tài khoản.

const (
	otpTTL         = 10 * time.Minute
	otpResendAfter = time.Minute // mỗi email chỉ được xin mã mới sau khoảng này
	otpMaxAttempts = 5           // nhập sai quá số lần này thì mã bị huỷ, phải xin mã mới
	otpPerHour     = 5           // mỗi địa chỉ email nhận tối đa bấy nhiêu mã trong 1 giờ
	maxOTPs        = 10_000

	smtpDialTimeout = 10 * time.Second
	smtpTimeout     = 30 * time.Second // cả phiên gửi 1 mail
	mailQueueSize   = 32
)

var (
	ErrInvalidOTP = errors.New("invalid or expired otp")
	ErrOTPTooSoon = errors.New("otp requested too recently")
	// ErrTooManyRequests: quá 5 mã / giờ cho 1 email, hàng đợi gửi mail đầy, hoặc đăng nhập sai quá nhiều (429)
	ErrTooManyRequests = errors.New("too many requests")
)

type otpEntry struct {
	code     string
	sentAt   time.Time
	attempts int
}

// ponytail: lưu trong RAM như mobileFlows nên chỉ đúng khi chạy 1 instance; nhiều instance thì chuyển sang DB/Redis.
type otpStore struct {
	mu   sync.Mutex
	m    map[string]*otpEntry
	sent map[string][]time.Time // địa chỉ email (chữ thường), hoặc accountKey -> các lần cấp mã trong 1 giờ qua
}

func newOTPStore() *otpStore {
	return &otpStore{m: map[string]*otpEntry{}, sent: map[string][]time.Time{}}
}

// issue cấp mã cho key (đăng ký: email; đổi email: người dùng + email mới). to: tính vào hạn otpPerHour của địa chỉ nào.
func (s *otpStore) issue(key, to string, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.m[key]; ok && now.Sub(e.sentAt) < otpResendAfter {
		return "", ErrOTPTooSoon
	}
	for k, e := range s.m {
		if now.Sub(e.sentAt) > otpTTL {
			delete(s.m, k)
		}
	}
	for k, times := range s.sent {
		if now.Sub(times[len(times)-1]) > time.Hour {
			delete(s.sent, k)
		}
	}
	if len(s.m) >= maxOTPs {
		return "", ErrOTPTooSoon
	}
	to = strings.ToLower(to)
	var recent []time.Time
	for _, t := range s.sent[to] {
		if now.Sub(t) < time.Hour {
			recent = append(recent, t)
		}
	}
	if len(recent) >= otpPerHour {
		return "", ErrTooManyRequests
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n)
	s.m[key] = &otpEntry{code: code, sentAt: now}
	s.sent[to] = append(recent, now)
	return code, nil
}

func (s *otpStore) drop(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, email)
}

// check đúng mã thì xoá luôn (mỗi mã dùng 1 lần). Mã bị khoá vẫn giữ lại tới hết hạn để không né được thời gian chờ gửi lại.
func (s *otpStore) check(key, code string, now time.Time) bool { return s.match(key, code, now, true) }

// peek như check nhưng đúng mã thì giữ lại (quên mật khẩu: kiểm mã trước, bước đặt mật khẩu mới mới dùng mã). Sai vẫn tính lượt.
func (s *otpStore) peek(key, code string, now time.Time) bool { return s.match(key, code, now, false) }

// strike tính 1 lần sai cho mã: mã đúng nhưng dùng để thử email / SĐT đã có người dùng.
func (s *otpStore) strike(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.m[key]; ok {
		e.attempts++
	}
}

func (s *otpStore) match(key, code string, now time.Time, consume bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[key]
	if !ok || e.attempts >= otpMaxAttempts || now.Sub(e.sentAt) > otpTTL {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(e.code), []byte(code)) == 1 {
		if consume {
			delete(s.m, key)
		}
		return true
	}
	e.attempts++
	return false
}

type mailJob struct{ key, to, subject, body string }

const otpSubject = "Mã xác thực BUMP" // dùng chung: đăng ký, đổi email/SĐT/mật khẩu, xoá tài khoản, quên mật khẩu

// sendOTP: chưa cấu hình SMTP thì in mã ra log ngay (máy dev, test đọc log). Có SMTP thì đưa vào hàng đợi,
// 1 goroutine gửi lần lượt: API trả ngay, SMTP chậm / treo không giữ request. Hàng đợi đầy -> 429.
// ponytail: hàng đợi trong RAM, server tắt lúc còn mail chưa gửi thì mail đó mất (người dùng bấm gửi lại sau 1 phút).
func (s *Service) sendOTP(key, to, code string) error {
	if s.mail.Host == "" {
		if s.mail.RequireTLS { // production: log không bao giờ được chứa mã (config cũng bắt buộc có SMTP_HOST)
			return errors.New("SMTP is not configured")
		}
		log.Printf("OTP cho %s: %s (chưa cấu hình SMTP_HOST nên chỉ in ra log)", to, code)
		return nil
	}
	if !s.queueMail(mailJob{key, to, otpSubject, "Mã xác thực của bạn là " + code + ". Mã có hiệu lực trong 10 phút.\r\n" +
		"Nếu bạn không yêu cầu mã này, hãy bỏ qua email này."}) {
		s.otps.drop(key)
		return ErrTooManyRequests
	}
	return nil
}

// sendOwnershipOTP gửi mã chứng minh email là của mình (đăng ký, đổi email). Email đã thuộc tài khoản khác thì chủ hộp thư
// nhận thư báo thay cho mã, còn người gọi API thấy y như email chưa ai dùng, kể cả thời gian chờ gửi lại.
func (s *Service) sendOwnershipOTP(key, to string, taken bool) error {
	if s.mailBusy() {
		return ErrTooManyRequests
	}
	code, err := s.otps.issue(key, to, time.Now())
	if err != nil {
		return err
	}
	if taken {
		s.notify(to, "Email này đã có tài khoản", "Có người vừa dùng email này để đăng ký hoặc đổi email, nhưng email đã có tài khoản.\r\n"+
			"Nếu là bạn, hãy đăng nhập, hoặc chọn Quên mật khẩu để đặt lại mật khẩu. Nếu không phải bạn, không cần làm gì.")
		return nil
	}
	return s.sendOTP(key, to, code)
}

const notMe = "\r\nNếu không phải bạn làm, hãy đặt lại mật khẩu ngay."

// notify gửi thư báo việc quan trọng của tài khoản. Không gửi được thì thôi, việc chính đã xong.
func (s *Service) notify(to, subject, body string) {
	if s.mail.Host == "" {
		if !s.mail.RequireTLS {
			log.Printf("Thư cho %s: %s (chưa cấu hình SMTP_HOST nên chỉ in ra log)", to, subject)
		}
		return
	}
	s.queueMail(mailJob{"", to, subject, body})
}

// mailBusy: hàng đợi thư đầy thì từ chối mọi email như nhau. Để tới lúc gửi mới biết thì chỉ email có gửi thư mới bị từ chối,
// lộ ra email nào có tài khoản.
func (s *Service) mailBusy() bool { return len(s.mailQueue) == cap(s.mailQueue) }

func (s *Service) queueMail(j mailJob) bool {
	select {
	case s.mailQueue <- j:
		return true
	default:
		return false
	}
}

func (s *Service) sendLoop() {
	for j := range s.mailQueue {
		if err := sendMail(s.mail, j); err != nil {
			log.Printf("auth: gửi mail không thành công (%T)", err)
			s.otps.drop(j.key) // gửi lỗi thì cho xin lại ngay
		}
	}
}

// sendMail như smtp.SendMail nhưng có hạn giờ: kết nối 10 giây, cả phiên 30 giây.
func sendMail(m config.SMTPConfig, j mailJob) error {
	msg := "From: " + m.From + "\r\n" +
		"To: " + j.to + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("utf-8", j.subject) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" + j.body + "\r\n"
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(m.Host, m.Port), smtpDialTimeout)
	if err != nil {
		return err
	}
	if err := conn.SetDeadline(time.Now().Add(smtpTimeout)); err != nil {
		conn.Close()
		return err
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if m.RequireTLS {
		return errors.New("SMTP requires STARTTLS in production")
	}
	if m.User != "" {
		if err := c.Auth(smtp.PlainAuth("", m.User, m.Password, m.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(m.From); err != nil {
		return err
	}
	if err := c.Rcpt(j.to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
