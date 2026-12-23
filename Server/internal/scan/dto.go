package scan

import (
	"mime/multipart"
	"time"

	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
)

const MaxImageSize = 5 << 20 // 5 MB

// UploadForm: POST /scans, Content-Type: multipart/form-data
type UploadForm struct {
	Image *multipart.FileHeader `form:"image" binding:"required"`
	Lat   *float64              `form:"lat"   binding:"omitempty,latitude"`
	Lng   *float64              `form:"lng"   binding:"omitempty,longitude"`
}

// DeviceQuery: POST /devices/scans?lat=&lng=  (body là ảnh JPEG thô)
type DeviceQuery struct {
	Lat *float64 `form:"lat" binding:"omitempty,latitude"`
	Lng *float64 `form:"lng" binding:"omitempty,longitude"`
}

// RecognitionForm: POST /devices/recognitions, Content-Type: multipart/form-data, header X-Device-Key.
// AI service (luồng stream) gửi món ĐÃ CHỐT kèm khung hình lúc chốt; Go chỉ lưu, không gọi lại AI.
//
//	image             file ảnh (JPEG/PNG/WebP, tối đa 5MB)
//	predictions       chuỗi JSON, xếp theo confidence giảm dần, label là mã món (khớp foods.label):
//	                  [{"label":"mi_quang","confidence":0.93},{"label":"cao_lau","confidence":0.04}]
//	frames_confirmed  số khung liên tiếp cùng 1 món vượt ngưỡng trước khi chốt (vd 5)
//	lat, lng          tuỳ chọn
type RecognitionForm struct {
	Threshold       *float64              `form:"threshold" binding:"omitempty,min=0,max=1"`
	ModelVersion    *int                  `form:"model_version" binding:"omitempty,min=1"`
	Image           *multipart.FileHeader `form:"image"            binding:"required"`
	Predictions     string                `form:"predictions"      binding:"required"`
	FramesConfirmed uint                  `form:"frames_confirmed" binding:"required,min=1,max=1000"`
	Lat             *float64              `form:"lat"              binding:"omitempty,latitude"`
	Lng             *float64              `form:"lng"              binding:"omitempty,longitude"`
}

type ListQuery struct {
	Page     int   `form:"page,default=1"  binding:"min=1"`
	Size     int   `form:"size,default=20" binding:"min=1,max=50"`
	DeviceID *uint `form:"device_id"` // chỉ lấy scan của 1 thiết bị
}

type ConfirmRequest struct {
	FoodID uint `json:"food_id" binding:"required"`
}

// ClaimRequest: POST /scans/claim. code = mã trong QR kiosk (gửi nguyên nội dung "san://scan/<mã>" cũng được)
type ClaimRequest struct {
	Code string `json:"code" binding:"required,max=64"`
}

// CreateInput là dữ liệu handler gom lại (từ app hoặc ESP32) để đưa cho service
type CreateInput struct {
	aiclient.ModelMetadata
	// nil = lượt quét máy quét kiosk: không thuộc ai, service tạo mã nhận
	UserID    *uuid.UUID
	DeviceID  *uint
	Source    SourceType
	Image     []byte // gửi sang AI
	ImageURL  string // link R2 handler đã tải lên
	Latitude  *float64
	Longitude *float64
	// Luồng stream: AI service đã chốt sẵn, service lưu đúng các dự đoán này và không gọi AI.
	// Để trống (ảnh chụp 1 lần) thì service gửi Image sang AI.
	Predictions []aiclient.Prediction
	// Số khung đã chốt, chỉ có ở luồng stream
	FramesConfirmed *uint
	// Lúc bấm "Quét" (nil nếu không có)
	StartedAt *time.Time
}

type ResultItem struct {
	Rank       uint    `json:"rank"`
	FoodID     uint    `json:"food_id"`
	FoodName   string  `json:"food_name"`
	Confidence float64 `json:"confidence"`
}

type Response struct {
	CatalogMismatch bool         `json:"catalog_mismatch"`
	ScanID          uint         `json:"scan_id"`
	UserID          *uuid.UUID   `json:"user_id"` // chỉ chính chủ thấy: GET /admin/scans và /devices/…/latest luôn trả null
	DeviceID        *uint        `json:"device_id"`
	ImageURL        string       `json:"image_url"`
	Source          SourceType   `json:"source"`
	Latitude        *float64     `json:"latitude"`
	Longitude       *float64     `json:"longitude"`
	ConfirmedFoodID *uint        `json:"confirmed_food_id"`
	ConfirmedAt     *time.Time   `json:"confirmed_at"`
	CreatedAt       time.Time    `json:"created_at"`
	Results         []ResultItem `json:"results"`
	// Recognized: dự đoán cao nhất đạt ngưỡng. false = "không nhận diện được / không phải món ăn",
	// khi đó Results vẫn có top-5 để xem chi tiết nhưng app/web không được hiện như món đã nhận diện.
	Recognized bool `json:"recognized"`
	// Threshold: ngưỡng của lượt quét (scan cũ dùng AI_MIN_CONFIDENCE), để app/web vẽ vạch ngưỡng mà không ghi cứng con số.
	Threshold    float64 `json:"threshold"`
	ModelVersion *int    `json:"model_version"`
	// FramesConfirmed: số khung liên tiếp đã chốt (luồng stream). null = ảnh chụp 1 lần, không qua bước chốt.
	FramesConfirmed *uint `json:"frames_confirmed"`
	// Food (N2): món của scan, tên 3 thứ tiếng + mã dị ứng, để kiosk / app khỏi gọi thêm /foods/:id.
	// = món đã xác nhận; chưa xác nhận thì món hạng 1 khi recognized; còn lại null.
	Food *food.Brief `json:"food"`
}

type ListResponse struct {
	Items []Response `json:"items"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}
