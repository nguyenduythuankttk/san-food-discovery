package auth

import (
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
)

// Mỗi email: gửi lại sau ≥ 60 giây, tối đa 5 mã / giờ (tính theo địa chỉ nhận, kể cả mã đổi email của người khác).
func TestOTPRateLimit(t *testing.T) {
	s := newOTPStore()
	t0 := time.Now()
	for i := 0; i < otpPerHour; i++ {
		if _, err := s.issue("dk@x.vn", "DK@x.vn", t0.Add(time.Duration(i)*61*time.Second)); err != nil {
			t.Fatalf("lan %d: %v", i+1, err)
		}
	}
	if _, err := s.issue("dk@x.vn", "dk@x.vn", t0.Add(4*61*time.Second+30*time.Second)); !errors.Is(err, ErrOTPTooSoon) {
		t.Fatalf("chua du 60 giay: %v, muon ErrOTPTooSoon", err)
	}
	if _, err := s.issue("dk@x.vn", "dk@x.vn", t0.Add(6*61*time.Second)); !errors.Is(err, ErrTooManyRequests) {
		t.Fatalf("lan 6 trong 1 gio: %v, muon ErrTooManyRequests", err)
	}
	if _, err := s.issue("user-2|dk@x.vn", "dk@x.vn", t0.Add(7*61*time.Second)); !errors.Is(err, ErrTooManyRequests) {
		t.Fatalf("doi email ve cung dia chi: %v, muon ErrTooManyRequests", err)
	}
	if _, err := s.issue("dk@x.vn", "dk@x.vn", t0.Add(time.Hour+time.Second)); err != nil {
		t.Fatalf("ma dau tien qua 1 gio thi duoc gui tiep: %v", err)
	}
}

// SMTP treo (nhận kết nối nhưng không trả lời): API xin mã vẫn trả ngay, mail gửi ở goroutine riêng.
func TestOTPSendDoesNotWaitForSMTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { conn.Close() })
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	_, db := newTestService(t)
	jwt := config.JWTConfig{Secert: "test", Access: time.Minute, Refesh: time.Hour}
	svc := NewService(NewRepository(db), user.NewRepository(db), jwt, nil,
		config.SMTPConfig{Host: host, Port: port, From: "pbl4@x.vn"})

	start := time.Now()
	if err := svc.SendRegisterOTP("cham@x.vn"); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("API xin ma mat %v, muon < 300ms", d)
	}
}

// Người lạ dùng hết lượt "Quên mật khẩu" của 1 email thì chủ tài khoản đang đăng nhập vẫn lấy được mã.
func TestStrangersCannotUseUpOwnersCodes(t *testing.T) {
	svc, db := newTestService(t)
	u := &user.User{UserName: "chu", Email: "chu@x.vn"}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	for i := range otpPerHour {
		if _, err := svc.otps.issue(resetKey(u.Email), u.Email, time.Now().Add(time.Duration(i-50)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.SendResetOTP(u.Email); !errors.Is(err, ErrTooManyRequests) {
		t.Fatalf("quen mat khau lan 6: %v, muon ErrTooManyRequests", err)
	}
	if err := svc.SendAccountOTP(u.UserID); err != nil {
		t.Errorf("chu tai khoan xin ma: %v", err)
	}
}

// Đổi email không dùng được để gửi thư tới hàng loạt địa chỉ của người khác.
func TestEmailChangeCannotMailManyStrangers(t *testing.T) {
	svc, db := newTestService(t)
	u := &user.User{UserName: "chu", Email: "chu@x.vn"}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	code, err := svc.otps.issue(accountKey(u.UserID), u.Email, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	sent := 0
	for i := range 20 {
		if err := svc.SendEmailChangeOTP(u.UserID, fmt.Sprintf("la%d@x.vn", i), code); err == nil {
			sent++
		} else if !errors.Is(err, ErrTooManyRequests) {
			t.Fatal(err)
		}
	}
	if sent != otpPerHour {
		t.Errorf("gui duoc toi %d dia chi la, muon %d", sent, otpPerHour)
	}
}

// Hàng đợi thư đầy: email có tài khoản hay chưa đều nhận cùng câu trả lời.
func TestFullMailQueueDoesNotRevealAccounts(t *testing.T) {
	svc, db := newTestService(t)
	if err := db.Create(&user.User{UserName: "co", Email: "co@x.vn"}).Error; err != nil {
		t.Fatal(err)
	}
	svc.mail.Host = "mail.x.vn" // NewService chạy lúc Host còn trống nên không có goroutine lấy thư ra
	for svc.queueMail(mailJob{}) {
	}
	me := uuid.New()
	code, err := svc.otps.issue(accountKey(me), "toi@x.vn", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	change := func(email string) error { return svc.SendEmailChangeOTP(me, email, code) }
	for name, send := range map[string]func(string) error{"quen mat khau": svc.SendResetOTP, "dang ky": svc.SendRegisterOTP, "doi email": change} {
		if a, b := send("co@x.vn"), send("chua-co@x.vn"); !errors.Is(a, ErrTooManyRequests) || !errors.Is(b, ErrTooManyRequests) {
			t.Errorf("%s: co tai khoan %v, chua co %v", name, a, b)
		}
	}
}
