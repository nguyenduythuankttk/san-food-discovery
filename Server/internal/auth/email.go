package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

// Đổi email của tài khoản đang đăng nhập:
//
//	POST /users/me/otp + /users/me/otp/verify {"otp"}      mã tới email HIỆN TẠI (password.go), app kiểm rồi mới cho nhập email mới
//	POST /users/me/email/otp {"email","current_otp"}       gửi mã 6 số tới email MỚI                          -> 204
//	POST /users/me/email     {"email","otp","current_otp"} đúng cả 2 mã thì đổi email, dùng hết cả 2 mã      -> 200 hồ sơ mới
//
// current_otp: người cầm được access token (máy bị mượn, token lộ) vẫn không đổi được email nếu không đọc được
// hộp thư hiện tại. Mã email mới thì chứng minh email mới là của mình (gõ nhầm email không khoá mất tài khoản).
//
// PATCH /users/me không đổi được email nữa: trước đây đổi thẳng không cần chứng minh, nên ai cũng gán được
// cho mình email của người khác rồi chờ người đó đăng nhập Google/Facebook (bị gắn vào tài khoản của kẻ đó).
// Gửi email đang dùng cũng được: nhập đúng mã thì tài khoản được đánh dấu đã xác thực email.

type SendEmailChangeOTPRequest struct {
	Email      string `json:"email" binding:"required,email,max=255"`
	CurrentOTP string `json:"current_otp" binding:"required,len=6,numeric"` // mã gửi qua POST /users/me/otp
}

type ChangeEmailRequest struct {
	Email      string `json:"email" binding:"required,email,max=255"`
	OTP        string `json:"otp" binding:"required,len=6,numeric"`         // mã gửi qua POST /users/me/email/otp
	CurrentOTP string `json:"current_otp" binding:"required,len=6,numeric"` // mã gửi qua POST /users/me/otp
}

// Mã gắn với cả tài khoản lẫn email: mã xin để đăng ký, hoặc mã của tài khoản khác, không dùng được ở đây.
func emailChangeKey(userID uuid.UUID, email string) string {
	return "change:" + userID.String() + ":" + strings.ToLower(email)
}

func (s *Service) SendEmailChangeOTP(userID uuid.UUID, email, currentOTP string) error {
	if !s.otps.peek(accountKey(userID), currentOTP, time.Now()) {
		return ErrInvalidOTP
	}
	// 1 mã email hiện tại dùng được cho nhiều email mới: không có hạn này thì 1 tài khoản gửi thư được tới hàng loạt người lạ
	if s.tries.Take("email-change "+userID.String(), ratelimit.Rule{Max: otpPerHour, Per: time.Hour}) > 0 {
		return ErrTooManyRequests
	}
	taken, err := s.users.EmailTaken(email, userID)
	if err != nil {
		return err
	}
	return s.sendOwnershipOTP(emailChangeKey(userID, email), email, taken)
}

func (s *Service) ChangeEmail(userID uuid.UUID, req *ChangeEmailRequest) (*user.Profile, error) {
	now := time.Now()
	// mã email hiện tại chỉ kiểm (chưa dùng) để mã email mới gõ sai không đốt mất nó; đổi xong mới huỷ
	if !s.otps.peek(accountKey(userID), req.CurrentOTP, now) || !s.otps.check(emailChangeKey(userID, req.Email), req.OTP, now) {
		return nil, ErrInvalidOTP
	}
	u, err := s.users.FindByID(userID)
	if err != nil {
		return nil, err
	}
	old := u.Email
	// email đã có tài khoản khác: unique index chặn, respondError trả 409
	if err := s.users.SetEmail(userID, req.Email, now); err != nil {
		return nil, err
	}
	s.otps.drop(accountKey(userID))
	if !strings.EqualFold(old, req.Email) {
		s.notify(old, "Email đăng nhập đã được đổi", "Tài khoản của bạn vừa được chuyển sang đăng nhập bằng một email khác.\r\n"+
			"Nếu không phải bạn làm, hãy báo ngay cho quản trị viên của ứng dụng.")
	}
	u.Email, u.EmailVerifiedAt = req.Email, &now
	return user.ProfileOf(u), nil
}

// POST /users/me/email/otp
func (h *Handler) SendEmailChangeOTP(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var req SendEmailChangeOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if err := h.svc.SendEmailChangeOTP(userID, req.Email, req.CurrentOTP); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// POST /users/me/email
func (h *Handler) ChangeEmail(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var req ChangeEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	profile, err := h.svc.ChangeEmail(userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}
