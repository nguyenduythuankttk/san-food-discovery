package routes

import (
	"log"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/recommend"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/vietmap"
)

// gợi ý quán cho món vừa nhận diện (N8), công khai như GET /foods
func registerRecommend(api *gin.RouterGroup, db *gorm.DB, cfg *config.Config) {
	p := recommend.Params(cfg.Recommend)
	if p == (recommend.Params{}) { // test dựng Config tay, không qua config.Load
		p = recommend.Default
	}
	h := recommend.NewHandler(db, p)
	api.GET("/foods/:id/recommend-stores", h.Recommend)
	api.POST("/foods/:id/recommend-stores", h.Recommend) // vị trí người dùng nằm trong body

	// quán dọc đường từ A đến B
	var route recommend.RouteFunc
	if cfg.VietmapKey != "" {
		route = vietmap.New(cfg.VietmapKey).Route
	} else {
		log.Print("VIETMAP_API_KEY trong, quan doc duong tinh theo duong thang")
	}
	api.POST("/stores/along-route", middleware.RequireAuth(cfg), requireActiveUser(db), recommend.NewAlongHandler(db, route).Along)
}
