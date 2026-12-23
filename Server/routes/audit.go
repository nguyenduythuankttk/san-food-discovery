package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
)

// nhật ký thao tác quản trị: chỉ superadmin đọc (admin không tự xem ai đang để ý mình), không ai sửa / xoá qua API
func registerAudit(admin *gin.RouterGroup, db *gorm.DB) {
	admin.GET("/audit-logs", middleware.RequireRole("superadmin"), audit.List(db))
}
