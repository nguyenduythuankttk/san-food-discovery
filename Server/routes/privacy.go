package routes

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Chính sách dữ liệu, app mở bằng trình duyệt (màn Đăng nhập, Đăng ký, Cài đặt). Nằm ở API vì đây là địa chỉ duy nhất app chắc chắn biết.
//
//go:embed privacy.html
var privacyPage []byte

func privacy(c *gin.Context) {
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	c.Data(http.StatusOK, "text/html; charset=utf-8", privacyPage)
}
