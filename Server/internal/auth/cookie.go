package auth

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// Phiên của web quản trị: đăng nhập với "cookie_session": true thì refresh token nằm trong cookie HttpOnly thay vì JSON,
// mã JavaScript bị chèn vào trang không lấy đi được (ASVS 14.3.3). Cookie chỉ gửi kèm /api/v1/auth, mọi API khác vẫn dùng
// access token trong header nên không có CSRF. App mobile vẫn nhận refresh token trong JSON.
const (
	refreshCookie     = "pbl4_refresh"
	refreshCookiePath = "/api/v1/auth"
)

// fromAdminWeb: chỉ trang khai trong ADMIN_WEB_URL được dùng cookie (chống CSRF); sai thì đã trả 403.
func (h *Handler) fromAdminWeb(c *gin.Context) bool {
	if slices.Contains(h.Origins, c.GetHeader("Origin")) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": "origin not allowed"})
	return false
}

// setRefreshCookie: web và API cùng site thì SameSite=Strict. Web ở site khác (GitHub Pages gọi API qua ngrok) thì trình duyệt
// chỉ nhận None + Secure; Partitioned để cookie gắn riêng với trang đó. Safari trước bản 26.2 không nhận Partitioned:
// tải lại trang là phải đăng nhập lại. Không có Sec-Fetch-Site (http trong mạng LAN): Lax.
func (h *Handler) setRefreshCookie(c *gin.Context, value string, maxAge int) {
	ck := &http.Cookie{Name: refreshCookie, Value: value, Path: refreshCookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode}
	switch c.GetHeader("Sec-Fetch-Site") {
	case "same-origin", "same-site":
		ck.SameSite = http.SameSiteStrictMode
	case "cross-site":
		ck.SameSite, ck.Secure, ck.Partitioned = http.SameSiteNoneMode, true, true
	}
	http.SetCookie(c.Writer, ck)
}

// sendSession trả token cho client; cookie = true thì refresh token đi bằng cookie.
func (h *Handler) sendSession(c *gin.Context, res *TokenResponse, cookie bool) {
	if cookie {
		h.setRefreshCookie(c, res.RefreshToken, int(res.refreshFor.Seconds()))
		res.RefreshToken = ""
	}
	c.JSON(http.StatusOK, res)
}

// refreshToken lấy refresh token từ JSON (app) hoặc cookie (web quản trị). Lỗi thì đã trả response.
func (h *Handler) refreshToken(c *gin.Context) (raw string, cookie, ok bool) {
	var req RefreshRequest
	err := c.ShouldBindJSON(&req)
	if err == nil {
		return req.RefreshToken, false, true
	}
	if c.GetHeader("Origin") == "" { // không phải trình duyệt
		httpx.BindError(c, err)
		return "", false, false
	}
	if !h.fromAdminWeb(c) {
		return "", false, false
	}
	if raw, _ = c.Cookie(refreshCookie); raw == "" {
		respondError(c, ErrInvalidRefresh)
		return "", false, false
	}
	return raw, true, true
}
