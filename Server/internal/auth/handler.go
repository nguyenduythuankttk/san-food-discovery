package auth

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

const (
	cookieState    = "oauth_state_"
	cookieVerifier = "oauth_verifier_"
	cookieMaxAge   = 10 * 60

	frontendCallbackPath = "/auth/callback"
	frontendLoginPath    = "/login"
)

type Handler struct {
	svc          *Service
	frontendURL  string
	mobileURL    string
	secureCookie bool
	flows        *mobileFlows
	logins       *loginLimiter
}

func NewHandler(svc *Service, frontendURL, mobileURL string, secureCookie bool) *Handler {
	return &Handler{svc: svc, frontendURL: frontendURL, mobileURL: mobileURL, secureCookie: secureCookie,
		flows: &mobileFlows{m: map[string]mobileFlow{}}, logins: newLoginLimiter()}
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInvalidRefresh):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, ErrEmailTaken), errors.Is(err, ErrPhoneTaken):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrDuplicatedKey):
		c.JSON(http.StatusConflict, gin.H{"error": "email or phone already in use"})
	case errors.Is(err, ErrPasswordTooLong), errors.Is(err, ErrInvalidOTP):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrOTPTooSoon), errors.Is(err, ErrTooManyRequests):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	default:
		log.Printf("auth: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

func (h *Handler) SendRegisterOTP(c *gin.Context) {
	var req SendOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if err := h.svc.SendRegisterOTP(req.Email); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.Register(&req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	// RemoteIP: IP của kết nối, không đọc X-Forwarded-For (gin mặc định tin mọi proxy nên header đó giả được)
	key := c.RemoteIP() + "|" + strings.ToLower(strings.TrimSpace(req.Email))
	at, ok := h.logins.take(key)
	if !ok {
		respondError(c, ErrTooManyRequests)
		return
	}
	res, err := h.svc.Login(&req)
	if err != nil {
		if !errors.Is(err, ErrInvalidCredentials) {
			h.logins.release(key, at)
		}
		respondError(c, err)
		return
	}
	h.logins.reset(key)
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.Refresh(req.RefreshToken)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Logout(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if err := h.svc.Logout(req.RefreshToken); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) OAuthLogin(c *gin.Context) {
	provider := c.Param("provider")
	state := rand.Text()
	verifier := oauth2.GenerateVerifier()

	challenge := c.Query("app_challenge")
	authURL, err := h.svc.OAuthURL(provider, state, verifier)
	if err != nil {
		if challenge != "" {
			h.redirectMobile(c, url.Values{"error": {errorCode(err)}})
			return
		}
		h.redirectError(c, errorCode(err))
		return
	}
	if challenge != "" {
		h.mobileLogin(c, state, verifier, challenge, authURL)
		return
	}
	h.setCookie(c, cookieState+provider, state, cookieMaxAge)
	h.setCookie(c, cookieVerifier+provider, verifier, cookieMaxAge)
	c.Redirect(http.StatusFound, authURL)
}

func (h *Handler) OAuthCallback(c *gin.Context) {
	provider := c.Param("provider")
	code, state := c.Query("code"), c.Query("state")
	flow, mobile := h.flows.take("s:" + state)
	fail := h.redirectError
	savedState, verifier := state, flow.verifier
	if mobile {
		fail = func(c *gin.Context, code string) { h.redirectMobile(c, url.Values{"error": {code}}) }
	} else {
		savedState, _ = c.Cookie(cookieState + provider)
		verifier, _ = c.Cookie(cookieVerifier + provider)
		h.setCookie(c, cookieState+provider, "", -1)
		h.setCookie(c, cookieVerifier+provider, "", -1)
	}

	if c.Query("error") != "" {
		fail(c, "access_denied")
		return
	}
	if code == "" || state == "" || savedState == "" || verifier == "" || state != savedState {
		fail(c, "invalid_state")
		return
	}

	res, err := h.svc.OAuthCallback(c.Request.Context(), provider, code, verifier)
	if err != nil {
		log.Printf("oauth callback %s failed (%T)", provider, err)
		fail(c, errorCode(err))
		return
	}
	if mobile {
		h.mobileCallback(c, flow, res)
		return
	}

	frag := url.Values{
		"access_token":  {res.AccessToken},
		"refresh_token": {res.RefreshToken},
		"token_type":    {res.TokenType},
		"expires_in":    {strconv.FormatInt(res.ExpiresIn, 10)},
	}
	c.Redirect(http.StatusFound, h.frontendURL+frontendCallbackPath+"#"+frag.Encode())
}

func (h *Handler) setCookie(c *gin.Context, name, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, value, maxAge, "/", "", h.secureCookie, true)
}

func (h *Handler) redirectError(c *gin.Context, code string) {
	c.Redirect(http.StatusFound, h.frontendURL+frontendLoginPath+"?error="+url.QueryEscape(code))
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
