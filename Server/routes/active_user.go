package routes

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"gorm.io/gorm"
)

// A signed access token may outlive the account that created it.
func requireActiveUser(db *gorm.DB) gin.HandlerFunc {
	repo := user.NewRepository(db)
	return func(c *gin.Context) {
		id, ok := middleware.UserID(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		u, err := repo.FindByID(id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "user no longer exists"})
			return
		}
		if err != nil {
			log.Printf("active user: %v", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			return
		}
		// Device keys have no JWT version. JWTs issued before a password change
		// must not survive that change, including legacy tokens (version zero).
		if v, exists := c.Get(middleware.ContextTokenVersion); exists && v != u.TokenVersion {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		c.Set(middleware.ContextRole, u.Role)
		c.Next()
	}
}
