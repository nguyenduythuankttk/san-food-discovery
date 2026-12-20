package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"gorm.io/gorm"
)

func registerDevice(api, admin *gin.RouterGroup, db *gorm.DB, cfg *config.Config) {
	svc := device.NewService(device.NewRepository(db))
	h := device.NewHandler(svc)

	// ESP32 xác thực bằng X-Device-Key, không phải JWT (giống /devices/scans)
	api.POST("/devices/heartbeat", device.RequireKey(svc), requireActiveUser(db), h.Heartbeat)

	managed := admin.Group("/devices") // nhóm admin đã có requireActiveUser
	managed.POST("", h.AdminCreate)
	managed.GET("", h.AdminList)
	managed.PATCH("/:id", h.AdminUpdate)
	managed.POST("/:id/rotate-key", h.AdminRotateKey)

	devices := api.Group("/devices", middleware.RequireAuth(cfg), requireActiveUser(db))
	devices.POST("", h.Create)
	devices.GET("", h.List)
	devices.GET("/:id", h.Get)
	devices.DELETE("/:id", h.Delete)
	devices.POST("/:id/rotate-key", h.RotateKey)
}
