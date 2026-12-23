package config

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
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

// internalURL: http chỉ dùng được trong mạng riêng (tên service Docker, IP riêng); ra Internet phải là https.
func internalURL(raw string) bool {
	if httpsURL(raw, false) {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Hostname() == "" || u.User != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback()) || ip == nil && !strings.Contains(u.Hostname(), ".")
}

func (c *Config) applyEnvironment(mode string) error {
	switch mode {
	case "development", "test":
		if len(c.JWT.Secert) < 32 {
			log.Print("JWT_SECERT ngan hon 32 ky tu: ai co 1 token cung do ra duoc khoa. Tao lai: openssl rand -hex 32")
		}
		return nil
	case "production":
		c.Production = true
		c.SMTP.RequireTLS = true
		c.AdminTOTPRequired = true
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
	if len(c.AdminWebURLs) == 0 {
		return errors.New("set ADMIN_WEB_URL to HTTPS origins")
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
	mongo, err := url.Parse(c.Mongo.URI)
	if err != nil || !strings.HasPrefix(mongo.Scheme, "mongodb") || mongo.User == nil {
		return errors.New("MONGO_URI requires an application account (mongodb://user:password@host)")
	}
	// MONGO_USER: tài khoản image Mongo tạo lúc khởi tạo, có toàn quyền
	if password, _ := mongo.User.Password(); password == "" || mongo.User.Username() == "" ||
		strings.EqualFold(mongo.User.Username(), "root") || mongo.User.Username() == os.Getenv("MONGO_USER") {
		return errors.New("MONGO_URI requires an application account with a password, not the MONGO_USER init account")
	}
	if !internalURL(c.AIURL) {
		return errors.New("AI_URL must be HTTPS, or HTTP inside the private network")
	}
	if len(c.AIKey) < 32 {
		return errors.New("AI_INTERNAL_KEY requires a random secret of at least 32 bytes, same value for the AI service")
	}
	if len(c.TrustedProxies) == 0 {
		return errors.New("set TRUSTED_PROXIES to the reverse proxy address, otherwise every client shares one IP")
	}
	for _, raw := range c.TrustedProxies {
		if prefix, err := netip.ParsePrefix(raw); err == nil && prefix.Bits() > 0 {
			continue
		}
		if _, err := netip.ParseAddr(raw); err != nil {
			return errors.New("TRUSTED_PROXIES accepts IP addresses or CIDR ranges of the reverse proxy only")
		}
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
