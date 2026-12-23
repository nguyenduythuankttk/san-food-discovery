package user

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type UpdateRequest struct {
	Username *string `json:"username"   binding:"omitempty,min=3,max=255"`
	// Chỉ nhận email trùng email hiện tại (app/web gửi lại cả hồ sơ). Đổi email: POST /users/me/email/otp + /users/me/email
	Email     *string `json:"email"      binding:"omitempty,email"`
	Phone     *string `json:"phone"      binding:"omitempty,e164"`
	AvatarURL *string `json:"avatar_url" binding:"omitempty,max=512,url"`
}

type Profile struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	// false: tài khoản chưa chứng minh email là của mình, chưa gắn được đăng nhập Google/Facebook
	EmailVerified bool    `json:"email_verified"`
	Phone         *string `json:"phone"`
	AvatarURL     *string `json:"avatar_url"`
	Role          string  `json:"role"`
}

type PublicProfile struct {
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatar_url"`
}
