package auth

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
)

// Khóa chỉ dùng cho test. Đi qua cả bước xác minh chữ ký OIDC, không gọi Google.
func TestGoogleSignIn(t *testing.T) {
	svc, db := newTestService(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const client = "web.apps.googleusercontent.com"
	g := NewGoogleSignIn(svc, client)
	g.verifier = googleVerifier(client, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}})
	r := gin.New()
	r.POST("/google/nonce", g.Challenge)
	r.POST("/google", g.Login)
	post := func(path string, body gin.H, want int) []byte {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", path, bytes.NewReader(data)))
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: got %d, want %d with no-store", path, w.Code, want)
		}
		return w.Body.Bytes()
	}
	challenge := func() string {
		t.Helper()
		var res map[string]string
		if err := json.Unmarshal(post("/google/nonce", gin.H{}, 200), &res); err != nil ||
			len(res) != 2 || res["nonce"] == "" || res["server_client_id"] != client {
			t.Fatal("invalid challenge")
		}
		return res["nonce"]
	}
	login := func(overrides jwt.MapClaims, role string, status int) TokenResponse {
		t.Helper()
		nonce := challenge()
		claims := jwt.MapClaims{
			"iss": "https://accounts.google.com", "aud": client, "exp": time.Now().Add(time.Hour).Unix(),
			"nonce": nonce, "sub": "g1", "email": "customer@gmail.com", "email_verified": true, "name": "Khách hàng",
		}
		for k, v := range overrides {
			claims[k] = v
		}
		token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		body := gin.H{"id_token": token, "nonce": nonce, "role": role}
		data := post("/google", body, status)
		var res TokenResponse
		if status == 200 {
			if err := json.Unmarshal(data, &res); err != nil || res.AccessToken == "" || res.RefreshToken == "" {
				t.Fatal("expected app tokens")
			}
			post("/google", body, 401) // phát lại
			body["nonce"] = challenge()
			post("/google", body, 401) // dùng nonce mới với ID token cũ
		}
		return res
	}

	for _, invalid := range []jwt.MapClaims{
		{"iss": "https://other.example"}, {"aud": "other-client"}, {"exp": time.Now().Add(-time.Hour).Unix()},
		{"sub": ""}, {"nonce": ""}, {"nonce": "another"}, {"aud": []string{client, "other-client"}},
	} {
		login(invalid, "", 401)
	}
	post("/google", gin.H{"nonce": challenge(), "id_token": "malformed"}, 401)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	key, other = other, key
	login(nil, "", 401)
	key = other
	login(jwt.MapClaims{"email_verified": false}, "", 403)
	login(jwt.MapClaims{"email": "name@external.example"}, "", 403)
	login(nil, "admin", 400)
	var n int64
	if err := db.Model(&user.User{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("rejected attempts must not create users")
	}

	if !login(nil, "", 200).IsNew || login(nil, "seller", 200).IsNew {
		t.Fatal("is_new must be true only for the first login")
	}
	if u, err := svc.users.FindByEmail("customer@gmail.com"); err != nil || u.Role != "user" || u.EmailVerifiedAt == nil {
		t.Fatal("wrong existing user role or email verification")
	}
	if !login(jwt.MapClaims{"sub": "g2", "email": "store@example.org", "hd": "example.org"}, "seller", 200).IsNew {
		t.Fatal("new Workspace seller")
	}
	if u, err := svc.users.FindByEmail("store@example.org"); err != nil || u.Role != "seller" {
		t.Fatal("seller role not applied at registration")
	}
	now := time.Now()
	for _, u := range []*user.User{
		{Email: "admin@gmail.com", UserName: "Admin", Role: "admin", EmailVerifiedAt: &now},
		{Email: "unknown@gmail.com", UserName: "Chưa xác thực", Role: "user"},
		{Email: "owner@gmail.com", UserName: "Chủ quán", Role: "seller", EmailVerifiedAt: &now},
	} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	login(jwt.MapClaims{"sub": "g3", "email": "admin@gmail.com"}, "", 403)
	login(jwt.MapClaims{"sub": "g4", "email": "unknown@gmail.com"}, "", 409)
	if login(jwt.MapClaims{"sub": "g5", "email": "owner@gmail.com"}, "user", 200).IsNew {
		t.Fatal("must link existing verified email")
	}
	if u, err := svc.users.FindByEmail("owner@gmail.com"); err != nil || u.Role != "seller" {
		t.Fatal("must keep existing seller role")
	}
	g.clientID = ""
	post("/google/nonce", gin.H{}, 503)
	post("/google", gin.H{}, 503)
}
