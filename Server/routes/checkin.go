package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/checkin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
)

// check-in quán (HOP-DONG-API.md mục 4), đều cần đăng nhập
func registerCheckin(api *gin.RouterGroup, db *gorm.DB, cfg *config.Config, reviews *review.Repository) {
	h := checkin.NewHandler(db)
	if reviews != nil { // nil: test dựng router không có MongoDB
		h.Visited = reviews.Recount
	}
	auth := []gin.HandlerFunc{middleware.RequireAuth(cfg), requireActiveUser(db)}
	api.POST("/checkins", append(auth, h.Create)...)
	api.GET("/checkins", append(auth, h.List)...)
}
