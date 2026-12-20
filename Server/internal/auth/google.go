package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/oauth"
)

// Credential Manager nhận Web client ID công khai và nonce từ cùng server cấp phiên.
// Kho nonce tách riêng khỏi state/code của luồng OAuth trình duyệt.
type GoogleSignIn struct {
	svc      *Service
	clientID string
	verifier *oidc.IDTokenVerifier
	nonces   mobileFlows
}

func NewGoogleSignIn(svc *Service, clientID string) *GoogleSignIn {
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: oauthTimeout})
	keys := oidc.NewRemoteKeySet(ctx, "https://www.googleapis.com/oauth2/v3/certs")
	return &GoogleSignIn{
		svc: svc, clientID: clientID,
		verifier: googleVerifier(clientID, keys),
		nonces:   mobileFlows{m: make(map[string]mobileFlow)},
	}
}

func googleVerifier(clientID string, keys oidc.KeySet) *oidc.IDTokenVerifier {
	return oidc.NewVerifier("https://accounts.google.com", keys, &oidc.Config{
		ClientID: clientID, SupportedSigningAlgs: []string{oidc.RS256},
	})
}

func (g *GoogleSignIn) ready(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if g.clientID == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "google sign-in unavailable"})
		return false
	}
	return true
}

func (g *GoogleSignIn) Challenge(c *gin.Context) {
	if !g.ready(c) {
		return
	}
	nonce := rand.Text()
	if !g.nonces.put(nonce, mobileFlow{exp: time.Now().Add(mobileLoginTTL)}) {
		respondError(c, ErrTooManyRequests)
		return
	}
	c.JSON(http.StatusOK, gin.H{"server_client_id": g.clientID, "nonce": nonce})
}

func (g *GoogleSignIn) Login(c *gin.Context) {
	if !g.ready(c) {
		return
	}
	var req struct {
		IDToken string `json:"id_token" binding:"required,max=16384"`
		Nonce   string `json:"nonce" binding:"required,max=128"`
		Role    string `json:"role" binding:"omitempty,oneof=user seller"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 20<<10)
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	// Mỗi lần thử lấy nonce một lần, kể cả khi token sai. Không ghi token vào log.
	invalid := func() { c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid google credential"}) }
	if _, ok := g.nonces.take(req.Nonce); !ok {
		invalid()
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), oauthTimeout)
	defer cancel()
	token, err := g.verifier.Verify(ctx, req.IDToken)
	if err != nil || token.Nonce != req.Nonce || len(token.Audience) != 1 {
		invalid()
		return
	}
	var profile oauth.GoogleProfile
	if err := token.Claims(&profile); err != nil {
		invalid()
		return
	}
	info, err := profile.UserInfo()
	if err != nil {
		invalid()
		return
	}
	result, err := g.svc.signInOAuth(oauth.ProviderGoogle, info, req.Role)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, result)
	case errors.Is(err, ErrAdminOAuth):
		c.JSON(http.StatusForbidden, gin.H{"error": ErrAdminOAuth.Error()})
	case errors.Is(err, ErrEmailMissing), errors.Is(err, ErrEmailNotVerified):
		c.JSON(http.StatusForbidden, gin.H{"error": ErrEmailNotVerified.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		invalid()
	default:
		respondError(c, err)
	}
}
