package auth

import (
	"cmp"
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

type Handler struct {
	svc          *Service
	mobileURL    string
	secureCookie bool
	flows        *mobileFlows
	logins       *loginLimiter
	perIP        *ratelimit.Limiter // rải mật khẩu, xin mã OTP cho nhiều email từ 1 IP
	Origins      []string           // trang được dùng cookie phiên (cookie.go)
}

func NewHandler(svc *Service, mobileURL string, secureCookie bool) *Handler {
	return &Handler{svc: svc, mobileURL: mobileURL, secureCookie: secureCookie,
		flows: &mobileFlows{m: map[string]mobileFlow{}}, logins: newLoginLimiter(), perIP: ratelimit.New()}
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInvalidRefresh), errors.Is(err, ErrTOTPRequired):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
	case errors.Is(err, ErrEmailTaken), errors.Is(err, ErrPhoneTaken), errors.Is(err, ErrTOTPEnabled):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrDuplicatedKey):
		c.JSON(http.StatusConflict, gin.H{"error": "email or phone already in use"})
	case errors.Is(err, ErrPasswordTooLong), errors.Is(err, ErrPasswordTooShort), errors.Is(err, ErrAdminPassword),
		errors.Is(err, ErrPasswordCommon), errors.Is(err, ErrInvalidOTP), errors.Is(err, ErrInvalidTOTP),
		errors.Is(err, ErrTOTPNotSetUp), errors.Is(err, ErrWrongPassword):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrOTPTooSoon), errors.Is(err, ErrTooManyRequests):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	default:
		log.Printf("auth: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

// limitIP: true = được làm tiếp; quá luật thì đã trả 429. IP trong mạng riêng không tính: chưa khai TRUSTED_PROXIES
// thì mọi người mang chung IP của proxy, chặn theo IP là một người khoá được tất cả.
func (h *Handler) limitIP(c *gin.Context, what string, rule ratelimit.Rule) bool {
	ip := httpx.ClientKey(c)
	if ip == "" {
		return true
	}
	if wait := h.perIP.Take(what+"|"+ip, rule); wait > 0 {
		httpx.TooMany(c, wait)
		return false
	}
	return true
}

// PerIP là limitIP cho route đặt ngoài Handler hoặc trả về trang chuyển hướng.
func (h *Handler) PerIP(what string, rule ratelimit.Rule) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.limitIP(c, what, rule) {
			c.Abort()
		}
	}
}

var (
	// otpPerIP: mỗi email đã có hạn riêng (otpPerHour), luật này chặn 1 máy xin mã cho hàng loạt email.
	otpPerIP = ratelimit.Rule{Max: 20, Per: time.Hour}
	// otpTryPerIP: sai 5 lần là mã bị huỷ, nên ai thử mã liên tục cho email của nạn nhân thì nạn nhân không kịp dùng mã thật.
	otpTryPerIP = ratelimit.Rule{Max: 60, Per: time.Hour}
	// FlowPerIP: nonce Google, state OAuth nằm trong kho 10.000 chỗ, sống 10 phút (mobile.go); 1 máy không được lấp đầy.
	FlowPerIP = ratelimit.Rule{Max: 300, Per: mobileLoginTTL}
)

func (h *Handler) SendRegisterOTP(c *gin.Context) {
	if req, ok := bind[SendOTPRequest](c); ok && h.limitIP(c, "otp", otpPerIP) {
		reply(c, h.svc.SendRegisterOTP(req.Email))
	}
}

func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if !h.limitIP(c, "otp-try", otpTryPerIP) {
		return
	}
	res, err := h.svc.Register(&req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// actor báo cho nhật ký quản trị (internal/audit) tài khoản nào đang đăng nhập / đặt lại mật khẩu, vì lúc này chưa có token
func actor(c *gin.Context, u *user.User) {
	if u != nil {
		c.Set(middleware.ContextUserID, u.UserID)
		c.Set(middleware.ContextRole, u.Role)
	}
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if req.CookieSession && !h.fromAdminWeb(c) || !h.limitIP(c, "login", loginPerIP) {
		return
	}
	// ClientIP chỉ đọc X-Forwarded-For khi kết nối tới từ proxy khai trong TRUSTED_PROXIES (routes.Register).
	// ClientKey gộp IPv6 theo /64: 1 máy có sẵn cả dải để đổi địa chỉ.
	key := cmp.Or(httpx.ClientKey(c), c.ClientIP()) + "|" + strings.ToLower(req.Email)
	if wait := h.logins.take(key); wait > 0 {
		httpx.TooMany(c, wait)
		return
	}
	res, u, err := h.svc.Login(&req)
	actor(c, u)
	switch {
	case err == nil:
		h.logins.reset(key)
		h.sendSession(c, res, req.CookieSession)
	case errors.Is(err, ErrInvalidTOTP): // tính 1 lần sai như mật khẩu
		c.Set(audit.ContextDetail, "đúng mật khẩu, sai mã 2 lớp") // ai đó đã biết mật khẩu
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	default:
		if !errors.Is(err, ErrInvalidCredentials) {
			h.logins.release(key)
		}
		respondError(c, err)
	}
}

func (h *Handler) Refresh(c *gin.Context) {
	raw, cookie, ok := h.refreshToken(c)
	if !ok {
		return
	}
	res, err := h.svc.Refresh(raw)
	if err != nil {
		respondError(c, err)
		return
	}
	h.sendSession(c, res, cookie)
}

func (h *Handler) Logout(c *gin.Context) {
	raw, cookie, ok := h.refreshToken(c)
	if !ok {
		return
	}
	if cookie {
		h.setRefreshCookie(c, "", -1)
	}
	reply(c, h.svc.Logout(raw))
}

// POST /auth/logout-all
func (h *Handler) LogoutAll(c *gin.Context) {
	if id, ok := me(c); ok {
		reply(c, h.svc.LogoutAll(id))
	}
}

// OAuth qua trình duyệt chỉ còn luồng app (PKCE, mobile.go): token trả bằng POST /oauth/exchange, không bao giờ nằm trong URL.
func (h *Handler) OAuthLogin(c *gin.Context) {
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	authURL, err := h.svc.OAuthURL(c.Param("provider"), state, verifier)
	if err != nil {
		h.redirectMobile(c, url.Values{"error": {errorCode(err)}})
		return
	}
	h.mobileLogin(c, state, verifier, c.Query("app_challenge"), authURL)
}

func (h *Handler) OAuthCallback(c *gin.Context) {
	provider, code := c.Param("provider"), c.Query("code")
	flow, ok := h.flows.take("s:" + c.Query("state"))
	fail := func(code string) { h.redirectMobile(c, url.Values{"error": {code}}) }
	if c.Query("error") != "" {
		fail("access_denied")
		return
	}
	if code == "" || !ok {
		fail("invalid_state")
		return
	}
	res, err := h.svc.OAuthCallback(c.Request.Context(), provider, code, flow.verifier)
	if err != nil {
		log.Printf("oauth callback %s failed (%T)", provider, err)
		fail(errorCode(err))
		return
	}
	h.mobileCallback(c, flow, res)
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrUnknownProvider):
		return "unsupported_provider"
	case errors.Is(err, ErrEmailMissing):
		return "email_missing"
	case errors.Is(err, ErrEmailNotVerified):
		return "email_not_verified"
	case errors.Is(err, ErrEmailTaken):
		return "email_taken"
	case errors.Is(err, ErrAdminOAuth):
		return "admin_oauth_disabled"
	default:
		return "login_failed"
	}
}
