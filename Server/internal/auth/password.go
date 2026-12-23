package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// Quên mật khẩu (chưa đăng nhập), mã gửi tới email của tài khoản:
//
//	POST /auth/password/otp        {"email"}                  -> 204 (email không có tài khoản cũng trả y như vậy, không lộ ai đã đăng ký)
//	POST /auth/password/otp/verify {"email","otp"}            -> 204 / 400: kiểm mã để app sang bước đặt mật khẩu, mã chưa bị dùng
//	POST /auth/password/reset      {"email","otp","password"} -> 204, đăng xuất mọi máy
//
// Việc nhạy cảm của tài khoản đang đăng nhập, mã gửi tới email HIỆN TẠI:
//
//	POST /users/me/otp                         -> 204
//	POST /users/me/otp/verify {"otp"}          -> 204 / 400: kiểm mã trước rồi app mới cho nhập email / mật khẩu / SĐT mới, mã chưa bị dùng
//	POST /users/me/phone    {"phone","otp"}    -> 200 hồ sơ mới (thêm hoặc đổi SĐT)
//	POST /users/me/password {"password","otp"} -> 204 (đổi, hoặc đặt lần đầu cho tài khoản Google)
//	DELETE /users/me        {"otp"}            -> 204 xoá tài khoản (ConfirmOTP, routes/user.go)
//
// Đổi email ở email.go: cần mã của email hiện tại (current_otp) rồi thêm mã gửi tới email MỚI.

type ResetPasswordRequest struct {
	Email    string `json:"email" binding:"required,email,max=255"`
	OTP      string `json:"otp" binding:"required,len=6,numeric"`
	Password string `json:"password" binding:"required,min=8"` // luật đầy đủ: password_policy.go
}

type VerifyOTPRequest struct {
	Email string `json:"email" binding:"required,email,max=255"`
	OTP   string `json:"otp" binding:"required,len=6,numeric"`
}

type AccountOTPRequest struct {
	OTP string `json:"otp" binding:"required,len=6,numeric"`
}

type ChangePhoneRequest struct {
	Phone string `json:"phone" binding:"required,e164"`
	OTP   string `json:"otp" binding:"required,len=6,numeric"`
}

type ChangePasswordRequest struct {
	Password string `json:"password" binding:"required,min=8"` // luật đầy đủ: password_policy.go
	OTP      string `json:"otp" binding:"required,len=6,numeric"`
}

func resetKey(email string) string   { return "reset:" + strings.ToLower(email) }
func accountKey(id uuid.UUID) string { return "me:" + id.String() }

// SendResetOTP: email không có tài khoản cũng cấp mã (không gửi đi) để lần xin lại bị từ chối y như email có thật.
func (s *Service) SendResetOTP(email string) error {
	if s.mailBusy() {
		return ErrTooManyRequests
	}
	u, err := s.users.FindByEmail(email)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	key := resetKey(email)
	code, issueErr := s.otps.issue(key, email, time.Now())
	if issueErr != nil || err != nil {
		return issueErr
	}
	return s.sendOTP(key, u.Email, code)
}

func (s *Service) VerifyResetOTP(req *VerifyOTPRequest) error {
	if !s.otps.peek(resetKey(req.Email), req.OTP, time.Now()) {
		return ErrInvalidOTP
	}
	return nil
}

// ResetPassword trả cả tài khoản được đặt lại (nil khi mã sai) cho nhật ký quản trị.
func (s *Service) ResetPassword(req *ResetPasswordRequest) (*user.User, error) {
	now, key := time.Now(), resetKey(req.Email)
	if !s.otps.peek(key, req.OTP, now) {
		return nil, ErrInvalidOTP
	}
	u, err := s.users.FindByEmail(req.Email)
	if errors.Is(err, gorm.ErrRecordNotFound) { // tài khoản bị xoá giữa chừng
		return nil, ErrInvalidOTP
	}
	if err != nil {
		return nil, err
	}
	return u, s.setPassword(u, req.Password, key, req.OTP, now)
}

// setPassword kiểm luật mật khẩu trước rồi mới dùng mã: mật khẩu bị từ chối thì nhập lại được, không phải xin mã khác.
func (s *Service) setPassword(u *user.User, password, otpKey, otp string, now time.Time) error {
	if err := checkPolicy(password, u); err != nil {
		return err
	}
	if !s.otps.check(otpKey, otp, now) {
		return ErrInvalidOTP
	}
	hash, err := hashPassword(password, u)
	if err != nil {
		return err
	}
	if err := s.repo.ChangePasswordAndRevoke(u.UserID, hash, now); err != nil {
		return err
	}
	s.notify(u.Email, "Mật khẩu đã được đổi", "Mật khẩu tài khoản của bạn vừa được đổi và mọi thiết bị đã bị đăng xuất."+notMe)
	return nil
}

func (s *Service) SendAccountOTP(id uuid.UUID) error {
	u, err := s.users.FindByID(id)
	if err != nil {
		return err
	}
	key := accountKey(id)
	code, err := s.otps.issue(key, key, time.Now()) // đếm riêng: người lạ xin mã quên mật khẩu liên tục không làm chủ tài khoản hết lượt
	if err != nil {
		return err
	}
	return s.sendOTP(key, u.Email, code)
}

func (s *Service) VerifyAccountOTP(id uuid.UUID, otp string) error {
	if !s.otps.peek(accountKey(id), otp, time.Now()) {
		return ErrInvalidOTP
	}
	return nil
}

func (s *Service) ChangePhone(id uuid.UUID, req *ChangePhoneRequest) (*user.Profile, error) {
	now, key := time.Now(), accountKey(id)
	if !s.otps.peek(key, req.OTP, now) {
		return nil, ErrInvalidOTP
	}
	taken, err := s.users.PhoneTaken(req.Phone, id)
	if err != nil {
		return nil, err
	}
	if taken {
		s.otps.strike(key) // 1 mã không dò được quá 5 số điện thoại
		return nil, ErrPhoneTaken
	}
	if !s.otps.check(key, req.OTP, now) {
		return nil, ErrInvalidOTP
	}
	if err := s.users.SetPhone(id, req.Phone); err != nil { // tranh SĐT: unique index -> 409
		return nil, err
	}
	u, err := s.users.FindByID(id)
	if err != nil {
		return nil, err
	}
	return user.ProfileOf(u), nil
}

func (s *Service) ChangePassword(id uuid.UUID, req *ChangePasswordRequest) error {
	u, err := s.users.FindByID(id)
	if err != nil {
		return err
	}
	return s.setPassword(u, req.Password, accountKey(id), req.OTP, time.Now())
}

// ---------- handler ----------

// bind đọc JSON vào req; lỗi thì đã trả 400
func bind[T any](c *gin.Context) (*T, bool) {
	var req T
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return nil, false
	}
	return &req, true
}

func reply(c *gin.Context, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func me(c *gin.Context) (uuid.UUID, bool) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	}
	return id, ok
}

// POST /auth/password/otp
func (h *Handler) SendResetOTP(c *gin.Context) {
	if req, ok := bind[SendOTPRequest](c); ok && h.limitIP(c, "otp", otpPerIP) {
		reply(c, h.svc.SendResetOTP(req.Email))
	}
}

// POST /auth/password/otp/verify
func (h *Handler) VerifyResetOTP(c *gin.Context) {
	if req, ok := bind[VerifyOTPRequest](c); ok && h.limitIP(c, "otp-try", otpTryPerIP) {
		reply(c, h.svc.VerifyResetOTP(req))
	}
}

// POST /auth/password/reset
func (h *Handler) ResetPassword(c *gin.Context) {
	if req, ok := bind[ResetPasswordRequest](c); ok && h.limitIP(c, "otp-try", otpTryPerIP) {
		u, err := h.svc.ResetPassword(req)
		actor(c, u)
		reply(c, err)
	}
}

// POST /users/me/otp
func (h *Handler) SendAccountOTP(c *gin.Context) {
	if id, ok := me(c); ok {
		reply(c, h.svc.SendAccountOTP(id))
	}
}

// POST /users/me/otp/verify
func (h *Handler) VerifyAccountOTP(c *gin.Context) {
	if id, ok := me(c); ok {
		if req, ok := bind[AccountOTPRequest](c); ok {
			reply(c, h.svc.VerifyAccountOTP(id, req.OTP))
		}
	}
}

// POST /users/me/phone
func (h *Handler) ChangePhone(c *gin.Context) {
	id, ok := me(c)
	if !ok {
		return
	}
	req, ok := bind[ChangePhoneRequest](c)
	if !ok {
		return
	}
	profile, err := h.svc.ChangePhone(id, req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

// ConfirmOTP đặt trước thao tác không hoàn tác được của tài khoản (DELETE /users/me): body phải có {"otp"} đúng mã gửi qua
// POST /users/me/otp. Người mượn được máy đang đăng nhập không xoá được tài khoản nếu không đọc được hộp thư.
func (h *Handler) ConfirmOTP(c *gin.Context) {
	id, ok := me(c)
	if !ok {
		c.Abort()
		return
	}
	req, ok := bind[AccountOTPRequest](c)
	if !ok {
		c.Abort()
		return
	}
	if !h.svc.otps.check(accountKey(id), req.OTP, time.Now()) {
		respondError(c, ErrInvalidOTP)
		c.Abort()
	}
}

// POST /users/me/password
func (h *Handler) ChangePassword(c *gin.Context) {
	if id, ok := me(c); ok {
		if req, ok := bind[ChangePasswordRequest](c); ok {
			reply(c, h.svc.ChangePassword(id, req))
		}
	}
}
