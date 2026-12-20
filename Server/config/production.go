package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Production URLs are explicit. Do not include the configured values in errors.
func httpsURL(raw string, originOnly bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(raw, "*#") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return false
		}
	}
	return !originOnly || u.EscapedPath() == "" || u.EscapedPath() == "/"
}

func (c *Config) applyEnvironment(mode string) error {
	switch mode {
	case "development", "test":
		return nil
	case "production":
		c.Production = true
		c.SMTP.RequireTLS = true
	default:
		return errors.New("PBL4_ENV must be development, test or production")
	}
	if len(strings.TrimSpace(c.JWT.Secert)) < 32 {
		return errors.New("JWT_SECERT requires a random secret of at least 32 bytes")
	}
	// Reject typos instead of accepting the development parser's fallback.
	for _, key := range []string{"JWT_ACCESS", "JWT_REFESH"} {
		if raw := os.Getenv(key); raw != "" {
			if _, err := time.ParseDuration(raw); err != nil {
				return fmt.Errorf("invalid duration for %s", key)
			}
		}
	}
	if c.JWT.Access <= 0 || c.JWT.Access > 15*time.Minute || c.JWT.Refesh <= c.JWT.Access || c.JWT.Refesh > 7*24*time.Hour {
		return errors.New("require 0 < JWT_ACCESS <= 15m and JWT_ACCESS < JWT_REFESH <= 168h")
	}
	if !c.OAuth.CookieSecure {
		return errors.New("production requires COOKIE_SECURE=true")
	}
	if !httpsURL(c.OAuth.FrontendURL, true) || len(c.AdminWebURLs) == 0 {
		return errors.New("set FRONTEND_URL and ADMIN_WEB_URL to HTTPS origins")
	}
	for _, origin := range c.AdminWebURLs {
		if !httpsURL(origin, true) {
			return errors.New("ADMIN_WEB_URL requires explicit HTTPS origins")
		}
	}
	for _, provider := range []OAuthProviderConfig{c.OAuth.Google, c.OAuth.Facebook} {
		if provider.ClientID != "" && !httpsURL(provider.RedirectURL, false) {
			return errors.New("configured OAuth providers require HTTPS callbacks")
		}
	}
	if strings.TrimSpace(c.SMTP.Host) == "" || strings.TrimSpace(c.SMTP.From) == "" {
		return errors.New("production requires SMTP_HOST and SMTP_FROM for OTP delivery")
	}
	if c.Admin.Email != "" && (len(strings.TrimSpace(c.Admin.Password)) < 16 || len(c.Admin.Password) > 72) {
		return errors.New("set a 16–72 byte ADMIN_PASSWORD for bootstrap, then remove ADMIN_EMAIL and ADMIN_PASSWORD")
	}
	if strings.EqualFold(c.DB.User, "root") {
		return errors.New("DB_USER must be an application account")
	}
	if c.R2.Bucket != "" {
		if c.R2.AccountID == "" || c.R2.AccessKey == "" || c.R2.SecretKey == "" || !httpsURL(c.R2.PublicURL, false) {
			return errors.New("set R2 credentials and an HTTPS R2_PUBLIC_URL")
		}
	} else if c.Upload.Dir != "" && !httpsURL(c.Upload.PublicURL, false) {
		return errors.New("UPLOAD_PUBLIC_URL requires HTTPS")
	}
	return nil
}
