package auth

import "time"

type RegisterRequest struct {
	Username string  `json:"username" binding:"required,min=3,max=255"`
	Email    string  `json:"email" binding:"required,email,max=255"`
	Password string  `json:"password" binding:"required,min=8"` // luật đầy đủ: password_policy.go
	Phone    *string `json:"phone" binding:"omitempty,e164"`
	OTP      string  `json:"otp" binding:"required,len=6,numeric"`       // mã gửi qua POST /auth/register/otp
	Role     string  `json:"role" binding:"omitempty,oneof=user seller"` // trống = user (khách hàng)
}

type SendOTPRequest struct {
	Email string `json:"email" binding:"required,email,max=255"`
}

type LoginRequest struct {
	Email         string `json:"email" binding:"required,email,max=255"` // khoá đếm lần sai nằm trong RAM theo email
	Password      string `json:"password" binding:"required"`
	Code          string `json:"code" binding:"max=32"` // tài khoản quản trị đã bật xác thực 2 lớp: mã 6 số hoặc mã dự phòng
	CookieSession bool   `json:"cookie_session"`        // web quản trị: refresh token đi bằng cookie HttpOnly (cookie.go)
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"` // trống khi phiên dùng cookie
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	// true: đăng nhập Google/Facebook vừa tạo tài khoản mới, app hỏi khách hàng hay chủ quán (POST /users/me/seller)
	IsNew bool `json:"is_new,omitempty"`

	refreshFor time.Duration // refresh token còn hạn bao lâu (hạn của cookie)
}

type OAuthExchangeRequest struct {
	Code         string `json:"code"          binding:"required"`
	CodeVerifier string `json:"code_verifier" binding:"required,min=43,max=128"`
}
