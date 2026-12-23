package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/auth"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/oauth"
)

// trả handler cho registerDeleteMe: xoá tài khoản cũng phải nhập OTP
func registerAuth(rg, admin *gin.RouterGroup, db *gorm.DB, cfg *config.Config) *auth.Handler {
	var providers []oauth.Provider
	if g := cfg.OAuth.Google; g.ClientID != "" {
		providers = append(providers, oauth.NewGoogle(g.ClientID, g.ClientSecret, g.RedirectURL))
	}
	if f := cfg.OAuth.Facebook; f.ClientID != "" {
		providers = append(providers, oauth.NewFacebook(f.ClientID, f.ClientSecret, f.RedirectURL))
	}

	svc := auth.NewService(auth.NewRepository(db), user.NewRepository(db), cfg.JWT, providers, cfg.SMTP)
	h := auth.NewHandler(svc, cfg.OAuth.MobileRedirectURL, cfg.OAuth.CookieSecure)
	h.Origins = cfg.AdminWebURLs
	google := auth.NewGoogleSignIn(svc, cfg.OAuth.Google.ClientID)

	a := rg.Group("/auth")
	{
		a.POST("/register/otp", h.SendRegisterOTP)
		a.POST("/register", h.Register)
		a.POST("/login", h.Login)
		a.POST("/google/nonce", h.PerIP("nonce", auth.FlowPerIP), google.Challenge)
		a.POST("/google", google.Login)
		a.POST("/refresh", h.Refresh)
		a.POST("/logout", h.Logout)
		a.POST("/password/otp", h.SendResetOTP)
		a.POST("/password/otp/verify", h.VerifyResetOTP)
		a.POST("/password/reset", h.ResetPassword)

		a.GET("/oauth/:provider/login", h.PerIP("oauth", auth.FlowPerIP), h.OAuthLogin)
		a.GET("/oauth/:provider/callback", h.OAuthCallback)
		a.POST("/oauth/exchange", h.OAuthExchange)
	}

	// Đổi email cần OTP gửi tới email mới: handler nằm ở module auth (nơi giữ OTP và gửi mail),
	// đường dẫn đặt cạnh /users/me cho đúng tài nguyên. PATCH /users/me không đổi được email.
	email := rg.Group("/users/me/email", middleware.RequireAuth(cfg), requireActiveUser(db))
	email.POST("/otp", h.SendEmailChangeOTP)
	email.POST("", h.ChangeEmail)

	a.POST("/logout-all", middleware.RequireAuth(cfg), requireActiveUser(db), h.LogoutAll)

	// SĐT, mật khẩu (và bước đầu của đổi email): mã gửi tới email hiện tại (internal/auth/password.go)
	me := rg.Group("/users/me", middleware.RequireAuth(cfg), requireActiveUser(db))
	me.POST("/otp", h.SendAccountOTP)
	me.POST("/otp/verify", h.VerifyAccountOTP)
	me.POST("/phone", h.ChangePhone)
	me.POST("/password", h.ChangePassword)

	// xác thực 2 lớp của tài khoản quản trị (internal/auth/totp.go); service tự kiểm vai trò vì admin chưa bật
	// thì chưa qua được RequireAdmin khi cấu hình bắt buộc (requireActiveUser)
	totp := me.Group("/totp")
	totp.GET("", h.TOTPStatus)
	totp.POST("/setup", h.SetupTOTP)
	totp.POST("/enable", h.EnableTOTP)
	totp.POST("/disable", h.DisableTOTP)

	// tài khoản quản trị: chỉ superadmin (tài khoản ADMIN_EMAIL trong .env) xem và thêm admin (internal/auth/admins.go)
	admins := admin.Group("/admins", middleware.RequireRole("superadmin"))
	admins.GET("", h.ListAdmins)
	admins.POST("", h.CreateAdmin)
	admins.DELETE("/:id", h.RemoveAdmin)
	admins.DELETE("/:id/totp", h.ResetAdminTOTP)
	return h
}
