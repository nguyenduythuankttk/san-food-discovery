package device

import (
	"time"

	"github.com/google/uuid"
)

// Device là ESP32-CAM. ESP32 không đăng nhập bằng JWT mà gửi device key trong header X-Device-Key;
// DB chỉ lưu hash của key.
type Device struct {
	Disabled bool      `gorm:"not null;default:false"`
	DeviceID uint      `gorm:"primaryKey"`
	OwnerID  uuid.UUID `gorm:"type:char(36);not null;index"`
	Name     string    `gorm:"type:varchar(100);not null"`
	// NULL cho thiết bị cũ chưa được khai báo vị trí; (0, 0) là tọa độ hợp lệ.
	Latitude  *float64
	Longitude *float64
	KeyHash   string `gorm:"type:char(64);not null;uniqueIndex"` // sha256 dạng hex
	// Bảng device_members và cột share_code_hash, share_expires_at (chia sẻ camera bằng QR, bỏ 19/11 khi kiosk
	// chuyển sang QR mã nhận từng lượt quét) còn trong DB cũ: không code nào đọc, để nguyên.
	LastSeenAt *time.Time
	// IPv4 trong mạng LAN do ESP32 báo qua heartbeat
	LanIP     *string `gorm:"type:varchar(15)"`
	CreatedAt time.Time
	UpdatedAt time.Time
}
