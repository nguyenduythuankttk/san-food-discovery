package config

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type JWTConfig struct{
	Secert string
	Access time.Duration
	Refesh time.Duration
}

type DBConfig struct{
	Host string
	Port string
	User string
	Name string
	Password string
}
type OAuthProviderConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

type OAuthConfig struct {
	Google       OAuthProviderConfig
	Facebook     OAuthProviderConfig
	CookieSecure bool
	// App mobile nhận kết quả OAuth qua địa chỉ này (custom scheme khai báo trong AndroidManifest)
	MobileRedirectURL string
}

type AdminSeed struct {
	Email    string
	Password string
	Name     string
}

type R2Config struct {
	AccountID string
	AccessKey string
	SecretKey string
	Bucket    string
	PublicURL string
}

// Lưu ảnh ra thư mục local khi không có R2 (demo không có Internet). Dir trống = tắt.
type UploadConfig struct {
	Dir       string
	PublicURL string // URL gốc trỏ tới thư mục trên, vd http://192.168.1.10:8080/uploads
}

// SMTP gửi mã OTP xác thực email. SMTP_HOST trống thì mã chỉ in ra log (dùng khi dev).
type SMTPConfig struct {
	RequireTLS bool
	Host     string
	Port     string
	User     string
	Password string
	From     string
}

// MongoDB lưu đánh giá món/quán và bài đăng; quán, món, người dùng vẫn ở MySQL.
type MongoConfig struct {
	URI string
	DB  string
}

// Keys stay on the server. Empty LibreURL uses MyMemory's public API.
type TranslationConfig struct {
	GoogleKey     string
	AzureKey      string
	AzureRegion   string
	AzureEndpoint string
	LibreURL      string
	LibreKey      string
	MyMemoryEmail string
}

type Config struct{
	Production bool
	Port string
	Admin AdminSeed
	DB DBConfig
	Mongo MongoConfig
	JWT JWTConfig
	OAuth OAuthConfig
	AdminWebURLs []string
	// Tài khoản quản trị phải bật xác thực 2 lớp mới dùng được quyền quản trị. Production luôn bật.
	AdminTOTPRequired bool
	// IP / dải IP của proxy đứng trước server (Nginx, ngrok). Chỉ kết nối tới từ đây mới được đọc X-Forwarded-For.
	TrustedProxies []string
	R2 R2Config
	Upload UploadConfig
	AIURL string // địa chỉ service AI nhận diện món
	AIKey string // AI_INTERNAL_KEY: khoá chung với AI service, Go gửi kèm mọi lời gọi
	// Dịch máy bài / bình luận / đánh giá (POST /translate, C6-3). Trống -> 503 "translation unavailable"
	TranslationGoogleKey string
	// Chờ AI tối đa bao lâu (AI_TIMEOUT_FRAMES, AI_TIMEOUT_PREDICT, dạng "5s"); hết giờ -> 502 "AI service unavailable"
	AITimeoutFrames  time.Duration
	AITimeoutPredict time.Duration
	// Ngưỡng tin cậy (0..1): dự đoán cao nhất thấp hơn mức này thì scan coi như "không nhận diện được".
	// Phải cùng con số với CONF_THRESHOLD trong AI/ai-service/config.py.
	AIMinConfidence float64
	// Số khung liên tiếp cùng 1 món đạt ngưỡng thì chốt (phiên quét điện thoại, POST /scan-sessions).
	// Phải cùng con số với CONFIRM_FRAMES trong AI/ai-service/config.py.
	AIConfirmFrames int
	SMTP SMTPConfig
	Translation TranslationConfig
	// Gợi ý quán (N8, docs/goi-y-quan.txt): RECOMMEND_W_RATING / _W_POPULARITY / _W_DISTANCE (0..1, tự chia lại cho
	// tổng = 1), RECOMMEND_C (hằng số Bayes), RECOMMEND_D0_M (mét: xa thêm d0 thì điểm khoảng cách còn 1/e)
	Recommend RecommendConfig
	// Khoá Vietmap loại "default" để hỏi đường đi (POST /stores/along-route). Trống thì tính theo đường thẳng.
	VietmapKey string
}

// RecommendConfig: cùng thứ tự trường với recommend.Params (routes đổi kiểu trực tiếp)
type RecommendConfig struct {
	WRating, WPopularity, WDistance float64
	C, D0                           float64
}
func getENV(key,defaultValue string) string{
	value  := os.Getenv(key)
	if value!=""{
		return  value
	}
	return defaultValue
	
}
func getMustENV(key string) string{
	value   :=  os.Getenv(key);
	if (value==""){
		log.Fatalf("Khong co bien moi truong %q", key)
	}
	return value
}
func getListENV(key, defaultValue string) []string{
	var list []string
	for _, v := range strings.Split(getENV(key, defaultValue), ","){
		if v = strings.TrimRight(strings.TrimSpace(v), "/"); v != ""{
			list = append(list, v)
		}
	}
	return list
}
func getDurationENV(key string, defaultValue time.Duration) time.Duration{
	if value  := os.Getenv(key); value == ""{
		return defaultValue
	} else{
		v, err  := time.ParseDuration(value);
		if err!=nil {
			return defaultValue;
		}
		return v;
	}
}
// getRatioENV đọc số trong khoảng 0..1. Sai định dạng thì dừng luôn: âm thầm dùng số mặc định
// sẽ làm ngưỡng nhận diện khác với con số ghi trong .env mà không ai biết.
func getRatioENV(key string, defaultValue float64) float64{
	value := os.Getenv(key)
	if value == ""{
		return defaultValue
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil || !(v >= 0 && v <= 1) { // viết kiểu này để NaN cũng bị loại
		log.Fatalf("%s phai la so tu 0 den 1, dang la %q", key, value)
	}
	return v
}
// getPositiveFloatENV: số thực > 0, sai thì dừng như getRatioENV
func getPositiveFloatENV(key string, defaultValue float64) float64{
	value := os.Getenv(key)
	if value == ""{
		return defaultValue
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil || !(v > 0) || math.IsInf(v, 1) {
		log.Fatalf("%s phai la so lon hon 0, dang la %q", key, value)
	}
	return v
}
// getPositiveIntENV: sai định dạng thì dừng, như getRatioENV
func getPositiveIntENV(key string, defaultValue int) int{
	value := os.Getenv(key)
	if value == ""{
		return defaultValue
	}
	v, err := strconv.Atoi(value)
	if err != nil || v < 1 {
		log.Fatalf("%s phai la so nguyen duong, dang la %q", key, value)
	}
	return v
}
func Load() *Config{
	// Docker truyền biến qua môi trường, không có file .env: chỉ dừng khi file có mà đọc lỗi
	if err := godotenv.Load(); err!=nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("Can't read .env")
	}
	cfg := &Config{
		Port: getENV("PORT", "8080"),
		DB: DBConfig{
			Host: getENV("DB_HOST","localhost"),
			Port: getENV("DB_PORT","3306"),
			User: getMustENV("DB_USER"),
			Name: getMustENV("DB_NAME"),
			Password: getMustENV("DB_PASSWORD"),
		},
		// khai báo trong .env, không có giá trị mặc định: thiếu thì dừng thay vì âm thầm nối vào Mongo khác ở localhost
		Mongo: MongoConfig{
			URI: getMustENV("MONGO_URI"),
			DB:  getMustENV("MONGO_DB"),
		},
		JWT: JWTConfig{
			Secert: getMustENV("JWT_SECERT"),
			Access: getDurationENV("JWT_ACCESS",15*time.Minute),
			Refesh: getDurationENV("JWT_REFESH",168*time.Hour),
		},
		OAuth: OAuthConfig{
			Google: OAuthProviderConfig{
				ClientID:     getENV("GOOGLE_CLIENT_ID", ""),
				ClientSecret: getENV("GOOGLE_CLIENT_SECRET", ""),
				RedirectURL:  getENV("GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/auth/oauth/google/callback"),
			},
			Facebook: OAuthProviderConfig{
				ClientID:     getENV("FACEBOOK_APP_ID", ""),
				ClientSecret: getENV("FACEBOOK_APP_SECRET", ""),
				RedirectURL:  getENV("FACEBOOK_REDIRECT_URL", "http://localhost:8080/api/v1/auth/oauth/facebook/callback"),
			},
			MobileRedirectURL: getENV("MOBILE_REDIRECT_URL", "pbl4food://oauth"),
			CookieSecure: getENV("COOKIE_SECURE", "false") == "true",
		},
		AdminWebURLs: getListENV("ADMIN_WEB_URL", "http://localhost:8000"),
		AdminTOTPRequired: getENV("ADMIN_TOTP_REQUIRED", "false") == "true",
		TrustedProxies: getListENV("TRUSTED_PROXIES", ""),
		Admin: AdminSeed{
			Email:    getENV("ADMIN_EMAIL", ""),
			Password: getENV("ADMIN_PASSWORD", ""),
			Name:     getENV("ADMIN_NAME", "admin"),
		},
		R2: R2Config{
			AccountID: getENV("R2_ACCOUNT_ID", ""),
			AccessKey: getENV("R2_ACCESS_KEY_ID", ""),
			SecretKey: getENV("R2_SECRET_ACCESS_KEY", ""),
			Bucket:    getENV("R2_BUCKET", ""),
			PublicURL: strings.TrimRight(getENV("R2_PUBLIC_URL", ""), "/"),
		},
		Upload: UploadConfig{
			Dir:       getENV("UPLOAD_DIR", ""),
			PublicURL: strings.TrimRight(getENV("UPLOAD_PUBLIC_URL", "http://localhost:8080/uploads"), "/"),
		},
		AITimeoutFrames:  getDurationENV("AI_TIMEOUT_FRAMES", 5*time.Second),
		AITimeoutPredict: getDurationENV("AI_TIMEOUT_PREDICT", 15*time.Second),
		AIURL: getENV("AI_URL", "http://localhost:8001"),
		AIKey: getENV("AI_INTERNAL_KEY", ""),
		TranslationGoogleKey: getENV("TRANSLATION_GOOGLE_API_KEY", ""),
		AIMinConfidence: getRatioENV("AI_MIN_CONFIDENCE", 0.6),
		AIConfirmFrames: getPositiveIntENV("CONFIRM_FRAMES", 5),
		Translation: TranslationConfig{
			GoogleKey:     getENV("TRANSLATION_GOOGLE_API_KEY", ""),
			AzureKey:      getENV("TRANSLATION_AZURE_KEY", ""),
			AzureRegion:   getENV("TRANSLATION_AZURE_REGION", ""),
			AzureEndpoint: getENV("TRANSLATION_AZURE_ENDPOINT", ""),
			LibreURL:      strings.TrimRight(getENV("TRANSLATION_LIBRE_URL", ""), "/"),
			LibreKey:      getENV("TRANSLATION_LIBRE_API_KEY", ""),
			MyMemoryEmail: getENV("TRANSLATION_MYMEMORY_EMAIL", ""),
		},
		Recommend: RecommendConfig{
			WRating:     getRatioENV("RECOMMEND_W_RATING", 0.5),
			WPopularity: getRatioENV("RECOMMEND_W_POPULARITY", 0.2),
			WDistance:   getRatioENV("RECOMMEND_W_DISTANCE", 0.3),
			C:           getPositiveFloatENV("RECOMMEND_C", 5),
			D0:          getPositiveFloatENV("RECOMMEND_D0_M", 1500),
		},
		VietmapKey: getENV("VIETMAP_API_KEY", ""),
		SMTP: SMTPConfig{
			Host:     getENV("SMTP_HOST", ""),
			Port:     getENV("SMTP_PORT", "587"),
			User:     getENV("SMTP_USER", ""),
			Password: getENV("SMTP_PASSWORD", ""),
			From:     getENV("SMTP_FROM", getENV("SMTP_USER", "")),
		},
	}
	if err := cfg.applyEnvironment(getENV("PBL4_ENV", "development")); err != nil {
		log.Fatal(err)
	}
	return cfg
}
func (d DBConfig) DSN() string {
	return fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		d.User, d.Password, d.Host, d.Port, d.Name,
	)
}
