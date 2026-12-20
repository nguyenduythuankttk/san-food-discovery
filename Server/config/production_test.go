package config

import (
	"strings"
	"testing"
	"time"
)

func TestProductionConfiguration(t *testing.T) {
	t.Setenv("JWT_ACCESS", "")
	t.Setenv("JWT_REFESH", "")
	valid := Config{
		JWT:          JWTConfig{Secert: strings.Repeat("a", 32), Access: 15 * time.Minute, Refesh: 168 * time.Hour},
		OAuth:        OAuthConfig{CookieSecure: true, FrontendURL: "https://admin.example.org"},
		AdminWebURLs: []string{"https://admin.example.org", "https://seller.example.org:8443"},
		SMTP:         SMTPConfig{Host: "smtp.example.org", From: "otp@example.org"},
	}
	cfg := valid
	if err := cfg.applyEnvironment("production"); err != nil || !cfg.SMTP.RequireTLS || !cfg.Production {
		t.Fatalf("valid production config: %v", err)
	}
	for key, change := range map[string]func(*Config){
		"cookie":     func(c *Config) { c.OAuth.CookieSecure = false },
		"otp":        func(c *Config) { c.SMTP.Host = "" },
		"admin":      func(c *Config) { c.Admin.Email = "test@example.org" },
		"db":         func(c *Config) { c.DB.User = "root" },
		"short key":  func(c *Config) { c.JWT.Secert = "short" },
		"access":     func(c *Config) { c.JWT.Access = time.Hour },
		"refresh":    func(c *Config) { c.JWT.Refesh = 0 },
		"upload":     func(c *Config) { c.Upload.Dir = "/data"; c.Upload.PublicURL = "http://api.example.org/uploads" },
		"R2":         func(c *Config) { c.R2.Bucket = "photos" },
		"oauth":      func(c *Config) { c.OAuth.Google.ClientID = "google"; c.OAuth.Google.RedirectURL = "http://example.org" },
		"empty list": func(c *Config) { c.AdminWebURLs = nil },
	} {
		t.Run(key, func(t *testing.T) {
			cfg := valid
			change(&cfg)
			if err := cfg.applyEnvironment("production"); err == nil {
				t.Error("accepted invalid setting")
			}
		})
	}
	for _, raw := range []string{"*", "https://*.example.org", "http://admin.example.org", "https://admin.example.org/path", "https://localhost", "https://127.0.0.1", "https://[::1]", "https://usr@admin.example.org", "https://admin.example.org?q", "https://admin.example.org:99999"} {
		cfg := valid
		cfg.AdminWebURLs = []string{valid.AdminWebURLs[0], raw}
		if cfg.applyEnvironment("production") == nil {
			t.Errorf("accepted origin %q", raw)
		}
	}
	t.Setenv("JWT_ACCESS", "invalid")
	if valid.applyEnvironment("production") == nil {
		t.Error("ignored invalid duration")
	}
	var dev Config
	if dev.applyEnvironment("development") != nil || dev.Production || dev.SMTP.RequireTLS {
		t.Error("development defaults changed")
	}
	if dev.applyEnvironment("prodution") == nil {
		t.Error("unknown mode accepted")
	}
}
