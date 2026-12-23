package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/oauth"
)

type fakeProvider struct{}

func (fakeProvider) Name() string { return "google" }
func (fakeProvider) AuthCodeURL(state, _ string) string {
	return "https://idp.example/auth?state=" + url.QueryEscape(state)
}
func (fakeProvider) Exchange(context.Context, string, string) (*oauth2.Token, error) {
	return &oauth2.Token{}, nil
}
func (fakeProvider) FetchUser(context.Context, *oauth2.Token) (*oauth.UserInfo, error) {
	return &oauth.UserInfo{ProviderUserID: "1", Email: "khach@example.test", EmailVerified: true}, nil
}

// ASVS 14.2.1: token không bao giờ nằm trong URL. App đổi mã dùng 1 lần bằng POST kèm verifier; mở bằng trình duyệt (không
// có app_challenge) thì không đăng nhập được.
func TestOAuthNeverPutsTokensInURL(t *testing.T) {
	_, db := newTestService(t)
	svc := NewService(NewRepository(db), user.NewRepository(db), config.JWTConfig{Secert: "test", Access: time.Minute, Refesh: time.Hour},
		[]oauth.Provider{fakeProvider{}}, config.SMTPConfig{})
	h := NewHandler(svc, "app://oauth", false)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/oauth/:provider/login", h.OAuthLogin)
	r.GET("/oauth/:provider/callback", h.OAuthCallback)
	r.POST("/oauth/exchange", h.OAuthExchange)
	send := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	w := send("GET", "/oauth/google/login", "")
	if got := w.Header().Get("Location"); got != "app://oauth?error=invalid_request" || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("khong co app_challenge: %d %q cookie %q", w.Code, got, w.Header().Get("Set-Cookie"))
	}

	verifier := oauth2.GenerateVerifier()
	w = send("GET", "/oauth/google/login?app_challenge="+oauth2.S256ChallengeFromVerifier(verifier), "")
	idp, _ := url.Parse(w.Header().Get("Location"))
	back := "/oauth/google/callback?code=c&state=" + url.QueryEscape(idp.Query().Get("state"))
	w = send("GET", back, "")
	loc, _ := url.Parse(w.Header().Get("Location"))
	code := loc.Query().Get("code")
	if loc.Scheme != "app" || code == "" || strings.Contains(w.Header().Get("Location"), "token") {
		t.Fatalf("callback chuyen ve %q", loc)
	}
	if got := send("GET", back, "").Header().Get("Location"); got != "app://oauth?error=invalid_state" {
		t.Fatalf("dung lai state: %q", got)
	}
	if w = send("POST", "/oauth/exchange", `{"code":"`+code+`","code_verifier":"`+verifier+`"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "access_token") {
		t.Fatalf("doi ma: %d %s", w.Code, w.Body)
	}
}
