package oauth

import (
	"context"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const googleUserInfoURL = "https://www.googleapis.com/oauth2/v3/userinfo"

type Google struct{ base }

func NewGoogle(clientID, clientSecret, redirectURL string) Provider {
	return &Google{base{
		name:   ProviderGoogle,
		isPKCE: true,
		cfg: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"openid", "email", "profile"},
			Endpoint:     google.Endpoint,
		},
	}}
}

// GoogleProfile dùng chung cho userinfo của web và các claim đã xác minh trên Android.
type GoogleProfile struct {
	HostedDomain  string `json:"hd"`
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

func (g *Google) FetchUser(ctx context.Context, tok *oauth2.Token) (*UserInfo, error) {
	var raw GoogleProfile
	if err := g.getJSON(ctx, tok, googleUserInfoURL, &raw); err != nil {
		return nil, err
	}
	return raw.UserInfo()
}

func (raw GoogleProfile) UserInfo() (*UserInfo, error) {
	if raw.Sub == "" {
		return nil, errMissingID(ProviderGoogle)
	}
	return &UserInfo{
		ProviderUserID:  raw.Sub,
		Email:           raw.Email,
		EmailVerified:   raw.EmailVerified,
		NeedsEmailProof: raw.HostedDomain == "" && !strings.HasSuffix(strings.ToLower(raw.Email), "@gmail.com"),
		UserName:        raw.Name,
		AvatarURL:       raw.Picture,
	}, nil
}
