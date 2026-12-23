package config

import (
	"strings"
	"testing"
	"time"
)

func TestProductionConfiguration(t *testing.T) {
	t.Setenv("JWT_ACCESS", "")
	t.Setenv("JWT_REFESH", "")
	t.Setenv("MONGO_USER", "pbl4")
	valid := Config{
		JWT:          JWTConfig{Secert: strings.Repeat("a", 32), Access: 15 * time.Minute, Refesh: 168 * time.Hour},
		OAuth:        OAuthConfig{CookieSecure: true},
		AdminWebURLs: []string{"https://admin.example.org", "https://seller.example.org:8443"},
		SMTP:         SMTPConfig{Host: "smtp.example.org", From: "otp@example.org"},
		Mongo:        MongoConfig{URI: "mongodb://pbl4_app:mat-khau-rat-dai@mongo:27017/?authSource=pbl4", DB: "pbl4"},
		AIURL:        "http://ai:8001", AIKey: strings.Repeat("k", 32),
		TrustedProxies: []string{"172.16.0.0/12", "127.0.0.1"},
	}
	cfg := valid
	if err := cfg.applyEnvironment("production"); err != nil || !cfg.SMTP.RequireTLS || !cfg.Production || !cfg.AdminTOTPRequired {
		t.Fatalf("valid production config: %v", err)
	}
	for key, change := range map[string]func(*Config){
		"cookie":                    func(c *Config) { c.OAuth.CookieSecure = false },
		"otp":                       func(c *Config) { c.SMTP.Host = "" },
		"admin":                     func(c *Config) { c.Admin.Email = "test@example.org" },
		"db":                        func(c *Config) { c.DB.User = "root" },
		"short key":                 func(c *Config) { c.JWT.Secert = "short" },
		"access":                    func(c *Config) { c.JWT.Access = time.Hour },
		"refresh":                   func(c *Config) { c.JWT.Refesh = 0 },
		"upload":                    func(c *Config) { c.Upload.Dir = "/data"; c.Upload.PublicURL = "http://api.example.org/uploads" },
		"R2":                        func(c *Config) { c.R2.Bucket = "photos" },
		"oauth":                     func(c *Config) { c.OAuth.Google.ClientID = "google"; c.OAuth.Google.RedirectURL = "http://example.org" },
		"empty list":                func(c *Config) { c.AdminWebURLs = nil },
		"mongo without credentials": func(c *Config) { c.Mongo.URI = "mongodb://mongo:27017" },
		"mongo without password":    func(c *Config) { c.Mongo.URI = "mongodb://app@mongo:27017" },
		"mongo root":                func(c *Config) { c.Mongo.URI = "mongodb://root:mat-khau-rat-dai@mongo:27017" },
		// tài khoản khởi tạo của image Mongo có toàn quyền, tên do MONGO_USER đặt nên không nhất thiết là "root"
		"mongo init account":   func(c *Config) { c.Mongo.URI = "mongodb://pbl4:mat-khau-rat-dai@mongo:27017" },
		"ai url":               func(c *Config) { c.AIURL = "ai:8001" },
		"ai over the internet": func(c *Config) { c.AIURL = "http://ai.example.org:8001" },
		"ai key":               func(c *Config) { c.AIKey = "ngan" },
		"no proxy":             func(c *Config) { c.TrustedProxies = nil },
		"trust everyone":       func(c *Config) { c.TrustedProxies = []string{"0.0.0.0/0"} },
		"trust everyone v6":    func(c *Config) { c.TrustedProxies = []string{"127.0.0.1", "::/0"} },
		"proxy typo":           func(c *Config) { c.TrustedProxies = []string{"nginx"} },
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
	for _, uri := range []string{"http://ai:8001", "http://127.0.0.1:8001", "http://10.0.0.7:8001", "https://ai.example.org"} {
		cfg := valid
		cfg.AIURL = uri
		if err := cfg.applyEnvironment("production"); err != nil {
			t.Errorf("AI_URL %q: %v", uri, err)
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
