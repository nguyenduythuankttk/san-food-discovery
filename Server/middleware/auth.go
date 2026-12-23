package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/config"
)

const (
	ContextUserID       = "userID"
	ContextRole         = "role"
	ContextTokenVersion = "tokenVersion"
	ContextTOTPRequired = "totpRequired" // cấu hình bắt tài khoản quản trị bật xác thực 2 lớp
	ContextTOTPMissing  = "totpMissing"  // tài khoản quản trị chưa bật: tạm thời chỉ có quyền như người dùng thường
)

type Claims struct {
	Role         string `json:"role"`
	TokenVersion uint   `json:"ver,omitempty"`
	jwt.RegisteredClaims
}

func RequireAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr, problem := extractBearer(c.GetHeader("Authorization"))
		if problem != "" {
			abort(c, http.StatusUnauthorized, problem)
			return
		}

		claims, err := ParseToken(tokenStr, cfg.JWT.Secert)
		if err != nil {
			abort(c, http.StatusUnauthorized, "invalid or expired token")
			return
		}

		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			abort(c, http.StatusUnauthorized, "invalid token subject")
			return
		}

		c.Set(ContextUserID, userID)
		c.Set(ContextRole, claims.Role)
		c.Set(ContextTokenVersion, claims.TokenVersion)
		c.Set(ContextTOTPRequired, cfg.AdminTOTPRequired)
		c.Next()
	}
}

// OptionalAuth cho API công khai có phần riêng của người xem (vd my_reaction của bài đăng):
// không gửi token thì đi tiếp như khách, gửi token sai/hết hạn vẫn trả 401 để app gia hạn token.
func OptionalAuth(cfg *config.Config) gin.HandlerFunc {
	auth := RequireAuth(cfg)
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.Next()
			return
		}
		auth(c)
	}
}

func UserID(c *gin.Context) (uuid.UUID, bool) {
	v, _ := c.Get(ContextUserID)
	id, ok := v.(uuid.UUID)
	return id, ok
}

func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextRole)
		for _, r := range roles {
			if role == r {
				c.Next()
				return
			}
		}
		abort(c, http.StatusForbidden, "forbidden")
	}
}

// IsAdminRole: superadmin có mọi quyền của admin, thêm quyền xem và thêm tài khoản admin (/admin/admins).
// Mọi chỗ xét "là admin" dùng hàm này để superadmin không bị sót.
func IsAdminRole(role string) bool { return role == "admin" || role == "superadmin" }

// RequireAdmin: nhóm /admin, cho admin và superadmin
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetBool(ContextTOTPMissing) {
			abort(c, http.StatusForbidden, "totp setup required") // web mở trang Hồ sơ để bật
			return
		}
		if !IsAdminRole(c.GetString(ContextRole)) {
			abort(c, http.StatusForbidden, "forbidden")
			return
		}
		c.Next()
	}
}

func ParseToken(tokenStr, secret string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(*jwt.Token) (any, error) { return []byte(secret), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})) // đúng thuật toán server ký, không nhận loại khác
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

// extractBearer trả token, hoặc câu lỗi cố định khi header sai
func extractBearer(header string) (string, string) {
	if header == "" {
		return "", "missing Authorization header"
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", "Authorization header must be 'Bearer <token>'"
	}
	return parts[1], ""
}

func abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}
