package middleware

import (
	"log"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func CORS(origins []string) gin.HandlerFunc {
	cfg := cors.Config{
		AllowOrigins: origins,
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE"}, // web gửi PUT khi đổi avatar, bấm yêu thích
		// ngrok-skip-browser-warning: web gọi API qua ngrok gói free phải gửi, không thì ngrok trả trang cảnh báo thay cho JSON
		AllowHeaders: []string{"Authorization", "Content-Type", "ngrok-skip-browser-warning"},
		MaxAge:       12 * time.Hour,
	}
	if err := cfg.Validate(); err != nil {
		log.Fatalf("ADMIN_WEB_URL sai (phải bắt đầu bằng http:// hoặc https://): %v", err)
	}
	return cors.New(cfg)
}
