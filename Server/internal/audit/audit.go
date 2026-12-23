// Package audit: nhật ký thao tác quản trị (ASVS 16.2, 16.3): ai, làm gì, lúc nào, từ đâu, kết quả.
// Chỉ ghi thêm: không API nào sửa hay xoá được. Muốn dọn dòng cũ thì xoá thẳng trong MySQL.
package audit

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// ContextDetail: handler đặt thêm 1 câu ngắn khi đường dẫn chưa nói đủ (vd mã tài khoản admin vừa tạo).
// Không ghi email, mật khẩu, nội dung người dùng vào đây.
const ContextDetail = "auditDetail"

type Entry struct {
	EntryID   uint64    `gorm:"primaryKey"                      json:"entry_id"`
	CreatedAt time.Time `gorm:"not null;index"                  json:"created_at"`
	ActorID   uuid.UUID `gorm:"type:char(36);not null;index"    json:"actor_id"`
	Role      string    `gorm:"type:varchar(20);not null"       json:"role"`
	Method    string    `gorm:"type:varchar(10);not null"       json:"method"`
	Path      string    `gorm:"type:varchar(255);not null"      json:"path"` // không có query
	Status    int       `gorm:"not null"                        json:"status"`
	IP        string    `gorm:"type:varchar(45);not null"       json:"ip"`
	Detail    string    `gorm:"type:varchar(255);not null"      json:"detail"`
}

func (Entry) TableName() string { return "audit_logs" }

// Record đặt trước mọi route của API. Ghi mọi request thay đổi dữ liệu do tài khoản quản trị gửi, kể cả bị từ chối và kể cả
// ngoài /admin (xoá bài, đánh giá của người khác, đổi mật khẩu). Đăng nhập chưa có token: handler đăng nhập tự đặt
// ContextUserID, ContextRole. Đọc thì không ghi, trừ tải file xuất (mang ảnh của người dùng ra ngoài). Khoá thiết bị (kiosk gửi khung hình) và khung của phiên quét không phải thao tác quản trị.
func Record(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		role := c.GetString(middleware.ContextRole)
		if c.GetBool(middleware.ContextTOTPMissing) {
			role = "admin" // đang bị hạ quyền vì chưa bật xác thực 2 lớp, vẫn là tài khoản quản trị
		}
		id, ok := middleware.UserID(c)
		if !ok || !middleware.IsAdminRole(role) || c.Request.Method == http.MethodGet && !strings.HasSuffix(c.FullPath(), "/export") ||
			device.CurrentDeviceID(c) != 0 || strings.HasSuffix(c.FullPath(), "/frames") { // khoá đã kiểm, không tin riêng header
			return
		}
		e := Entry{ActorID: id, Role: role, Method: c.Request.Method, Path: cut(c.Request.URL.Path, 255),
			Status: c.Writer.Status(), IP: c.ClientIP(), Detail: cut(c.GetString(ContextDetail), 255)}
		if err := db.Create(&e).Error; err != nil { // việc đã làm xong rồi, chỉ báo cho người vận hành
			log.Printf("audit: khong ghi duoc nhat ky %s %s: %v", e.Method, c.FullPath(), err)
		}
	}
}

func cut(s string, n int) string {
	r := []rune(strings.ToValidUTF8(s, "?"))
	return string(r[:min(n, len(r))])
}

type query struct {
	ActorID string `form:"actor_id" binding:"omitempty,uuid"`
	Page    int    `form:"page,default=1"  binding:"min=1,max=1000000"`
	Size    int    `form:"size,default=50" binding:"min=1,max=100"`
}

type item struct {
	Entry
	Username string `json:"username"`
}

// List: GET /admin/audit-logs?actor_id=&page=&size=, mới trước cũ sau. Chỉ superadmin (routes/audit.go).
func List(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var q query
		if err := c.ShouldBindQuery(&q); err != nil {
			httpx.BindError(c, err)
			return
		}
		tx := db.Model(&Entry{})
		if q.ActorID != "" {
			tx = tx.Where("actor_id = ?", q.ActorID)
		}
		var total int64
		items := []item{}
		err := tx.Session(&gorm.Session{}).Count(&total).Error
		if err == nil {
			err = tx.Session(&gorm.Session{}).Select("audit_logs.*, users.user_name AS username").
				Joins("LEFT JOIN users ON users.user_id = audit_logs.actor_id").
				Order("entry_id DESC").Offset((q.Page - 1) * q.Size).Limit(q.Size).Scan(&items).Error
		}
		if err != nil {
			log.Printf("audit: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": q.Page, "size": q.Size})
	}
}
