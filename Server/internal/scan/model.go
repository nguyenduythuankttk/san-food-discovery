package scan

import (
	"time"

	"github.com/google/uuid"
)

type SourceType string

const (
	ESP32  SourceType = "ESP32"
	UPLOAD SourceType = "Upload"
	PHONE  SourceType = "Phone" // phiên quét bằng camera điện thoại (POST /scan-sessions)
)

type Scan struct {
	CatalogMismatch bool `gorm:"not null;default:false"`
	ScanID          uint `gorm:"primaryKey"`
	// người sở hữu scan (chỉ người này thấy trong lịch sử): user upload / quét bằng app, chủ thiết bị với ảnh từ
	// /devices/scans, /devices/recognitions. NULL = lượt quét của máy quét kiosk (/devices/frames) chưa ai nhận.
	UserID *uuid.UUID `gorm:"type:char(36);index"`
	// mã nhận: kiosk hiện QR "san://scan/<mã>", người quét bằng app thành chủ scan (POST /scans/claim).
	// Chỉ scan máy quét kiosk có; nhận xong vẫn giữ để người đó quét lại mã không lỗi.
	ClaimCode *string `gorm:"type:varchar(32);uniqueIndex"`
	// thiết bị đã chụp (nil nếu upload từ app)
	DeviceID        *uint      `gorm:"index"`
	ImageURL        string     `gorm:"type:varchar(512);not null" validate:"required,url"`
	Source          SourceType `gorm:"type:varchar(50);not null" validate:"required,oneof=ESP32 Upload Phone"`
	Latitude        *float64   `validate:"omitempty,latitude"`
	Longitude       *float64   `validate:"omitempty,longitude"`
	ConfirmedFoodID *uint      `gorm:"index"`
	ConfirmedAt     *time.Time
	CreatedAt       time.Time
	ScanResults     []ScanResult `gorm:"foreignKey:ScanID;references:ScanID;constraint:OnDelete:CASCADE"`
	// Số khung liên tiếp AI service đã thấy cùng 1 món trước khi chốt (luồng stream, POST /devices/recognitions).
	// NULL = ảnh chụp 1 lần (app upload, nút chụp ESP32): Go tự gọi AI, không có bước chốt nhiều khung.
	FramesConfirmed *uint
	// Lúc bấm "Quét" (máy quét: POST /devices/scan-start; điện thoại: mở phiên quét). Thống kê thời gian từ bấm tới
	// lúc chốt món (N9). NULL = ảnh chụp 1 lần, hoặc scan lưu trước khi có cột này.
	StartedAt    *time.Time
	Threshold    *float64
	ModelVersion *int
	// Duyệt ảnh làm ảnh huấn luyện (GET/POST /admin/training-candidates): NULL = chưa duyệt, approved | rejected
	TrainingStatus *string `gorm:"type:varchar(10)"`
}

// EffectiveThreshold dùng ngưỡng dự phòng khi AI chưa cung cấp ngưỡng cho scan.
func EffectiveThreshold(stored *float64, fallback float64) float64 {
	if stored != nil {
		return *stored
	}
	return fallback
}

type ScanResult struct {
	ScanID     uint    `gorm:"primaryKey"`
	Rank       uint    `gorm:"primaryKey"`
	FoodID     uint    `gorm:"not null;index"`
	Confidence float64 `gorm:"not null" validate:"min=0,max=1"`
}
