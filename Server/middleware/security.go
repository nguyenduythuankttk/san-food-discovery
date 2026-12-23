package middleware

import (
	"log"
	"strings"

	"github.com/gin-gonic/gin"
)

// SecurityHeaders (ASVS 3.4): API chỉ trả JSON và ảnh, không trang nào cần chạy script hay bị nhúng khung.
// nosniff quan trọng nhất với /uploads: trình duyệt không được đoán file người dùng tải lên thành HTML.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if !strings.HasPrefix(c.Request.URL.Path, "/uploads/") {
			h.Set("Cache-Control", "no-store") // token, hồ sơ, lịch sử: proxy và trình duyệt không giữ lại
		}
		c.Next()
	}
}

// AccessLog ghi mỗi request 1 dòng, không có query: vị trí, từ khoá tìm kiếm, mã đăng nhập Google đều đi qua query.
// Bản production chỉ ghi mẫu route (không mã người dùng, không IP).
func AccessLog(production bool) gin.HandlerFunc {
	if !production {
		return gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true})
	}
	out := log.New(gin.DefaultWriter, "", log.LstdFlags)
	return func(c *gin.Context) {
		c.Next()
		out.Printf("%s %s %d", c.Request.Method, c.FullPath(), c.Writer.Status())
	}
}
