package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// Quên mật khẩu (chưa đăng nhập), mã gửi tới email của tài khoản:
//
//	POST /auth/password/otp        {"email"}                  -> 204 (email không có tài khoản cũng 204, không lộ ai đã đăng ký)
//	POST /auth/password/otp/verify {"email","otp"}            -> 204 / 400: kiểm mã để app sang bước đặt mật khẩu, mã chưa bị dùng
//	POST /auth/password/reset      {"email","otp","password"} -> 204, đăng xuất mọi máy
//
// Việc nhạy cảm của tài khoản đang đăng nhập, mã gửi tới email HIỆN TẠI:
//
//	POST /users/me/otp                         -> 204
//	POST /users/me/otp/verify {"otp"}          -> 204 / 400: kiểm mã trước rồi app mới cho nhập email / mật khẩu / SĐT mới, mã chưa bị dùng
//	POST /users/me/phone    {"phone","otp"}    -> 200 hồ sơ mới (thêm hoặc đổi SĐT)
//	POST /users/me/password {"password","otp"} -> 204 (đổi, hoặc đặt lần đầu cho tài khoản Google)
//
// Đổi email ở email.go: cần mã của email hiện tại (current_otp) rồi thêm mã gửi tới email MỚI.

type ResetPasswordRequest struct {
	Email    string `json:"email" binding:"required,email,max=255"`
	OTP      string `json:"otp" binding:"required,len=6,numeric"`
	Password string `json:"password" binding:"required,min=6"`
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
	Password string `json:"password" binding:"required,min=6"`
	OTP      string `json:"otp" binding:"required,len=6,numeric"`
}

func resetKey(email string) string   { return "reset:" + strings.ToLower(email) }
func accountKey(id uuid.UUID) string { return "me:" + id.String() }
func hashPassword(p string) (string, error) {
	if len(p) > maxPasswordBytes {
		return "", ErrPasswordTooLong
	}
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}

func (s *Service) SendResetOTP(email string) error {
	u, err := s.users.FindByEmail(email)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	key := resetKey(u.Email)
	code, err := s.otps.issue(key, u.Email, time.Now())
	if err != nil {
		return err
	}
	return s.sendOTP(key, u.Email, code)
}

func (s *Service) VerifyResetOTP(req *VerifyOTPRequest) error {
	if !s.otps.peek(resetKey(req.Email), req.OTP, time.Now()) {
		return ErrInvalidOTP
	}
	return nil
}

func (s *Service) ResetPassword(req *ResetPasswordRequest) error {
	hash, err := hashPassword(req.Password)
	if err != nil {
		return err
	}
	now := time.Now()
	if !s.otps.check(resetKey(req.Email), req.OTP, now) {
		return ErrInvalidOTP
	}
	u, err := s.users.FindByEmail(req.Email)
	if errors.Is(err, gorm.ErrRecordNotFound) { // tài khoản bị xoá giữa chừng
		return ErrInvalidOTP
	}
	if err != nil {
		return err
	}
	return s.repo.ChangePasswordAndRevoke(u.UserID, hash, now)
}

func (s *Service) SendAccountOTP(id uuid.UUID) error {
	u, err := s.users.FindByID(id)
	if err != nil {
		return err
	}
	key := accountKey(id)
	code, err := s.otps.issue(key, u.Email, time.Now())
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
	taken, err := s.users.PhoneTaken(req.Phone, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrPhoneTaken
	}
	if !s.otps.check(accountKey(id), req.OTP, time.Now()) {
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
	hash, err := hashPassword(req.Password)
	if err != nil {
		return err
	}
	if !s.otps.check(accountKey(id), req.OTP, time.Now()) {
		return ErrInvalidOTP
	}
	return s.repo.ChangePasswordAndRevoke(id, hash, time.Now())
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
	if req, ok := bind[SendOTPRequest](c); ok {
		reply(c, h.svc.SendResetOTP(req.Email))
	}
}

// POST /auth/password/otp/verify
func (h *Handler) VerifyResetOTP(c *gin.Context) {
	if req, ok := bind[VerifyOTPRequest](c); ok {
		reply(c, h.svc.VerifyResetOTP(req))
	}
}

// POST /auth/password/reset
func (h *Handler) ResetPassword(c *gin.Context) {
	if req, ok := bind[ResetPasswordRequest](c); ok {
		reply(c, h.svc.ResetPassword(req))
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

// POST /users/me/password
func (h *Handler) ChangePassword(c *gin.Context) {
	if id, ok := me(c); ok {
		if req, ok := bind[ChangePasswordRequest](c); ok {
			reply(c, h.svc.ChangePassword(id, req))
		}
	}
}
