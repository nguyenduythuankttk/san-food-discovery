package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"gorm.io/gorm"
)

// newAIClient: client gọi AI service với hạn trong .env. Register tạo 1 cái cho cả scan và training.
func newAIClient(cfg *config.Config) *aiclient.Client {
	ai := aiclient.New(cfg.AIURL)
	ai.Key = cfg.AIKey
	if cfg.AITimeoutPredict > 0 { // test dựng Config tay thì giữ hạn mặc định của aiclient
		ai.PredictTimeout = cfg.AITimeoutPredict
	}
	if cfg.AITimeoutFrames > 0 {
		ai.FrameTimeout = cfg.AITimeoutFrames
	}
	return ai
}

func registerScan(api, admin *gin.RouterGroup, db *gorm.DB, cfg *config.Config, images *upload.Uploader, ai *aiclient.Client) {
	svc := scan.NewService(scan.NewRepository(db), food.NewRepository(db), ai, cfg.AIMinConfidence)
	h := scan.NewHandler(svc, images)

	// app: đăng nhập bằng JWT
	scans := api.Group("/scans", middleware.RequireAuth(cfg), requireActiveUser(db))
	scans.POST("", h.Upload)
	scans.GET("", h.List)
	scans.GET("/:id", h.Get)
	scans.POST("/:id/confirm", h.Confirm)
	scans.POST("/claim", h.Claim)    // quét QR trên màn kiosk: lượt quét vào lịch sử của mình
	admin.GET("/scans", h.AdminList) // web admin: lượt quét của mọi máy / mọi người

	// ESP32: xác thực bằng header X-Device-Key nên nằm ngoài group /devices (group đó cần JWT)
	devices := device.NewService(device.NewRepository(db))
	api.POST("/devices/scans", device.RequireKey(devices), requireActiveUser(db), h.UploadFromDevice)
	// AI service (luồng stream) gửi món đã chốt + khung hình, cũng xác thực bằng X-Device-Key
	api.POST("/devices/recognitions", device.RequireKey(devices), requireActiveUser(db), h.UploadRecognition)
	// camera ESP32 (bản mới, WiFi bất kỳ) gửi từng khung JPEG; Go chuyển sang AI, AI chốt theo camera, Go lưu khung đã chốt
	api.POST("/devices/frames", device.RequireKey(devices), requireActiveUser(db), h.UploadFrame)

	// phiên quét (HOP-DONG-API.md mục 2, 3, 5): điện thoại gửi khung, Go chốt bằng logic của decision.py
	confirmFrames := cfg.AIConfirmFrames
	if confirmFrames == 0 { // test dựng Config tay, không qua config.Load
		confirmFrames = 5
	}
	sessions := scan.NewSessions(h, devices, confirmFrames)
	phone := api.Group("/scan-sessions", middleware.RequireAuth(cfg), requireActiveUser(db))
	phone.POST("", sessions.Open)
	phone.POST("/:id/frames", sessions.Frame)
	// máy quét bấm "Quét" rồi hỏi trạng thái; app hỏi trạng thái của máy quét mình xem được
	api.POST("/devices/scan-start", device.RequireKey(devices), requireActiveUser(db), sessions.DeviceStart)
	api.GET("/devices/me/latest", device.RequireKey(devices), requireActiveUser(db), sessions.DeviceLatestMe)
	api.GET("/devices/:id/latest", middleware.RequireAuth(cfg), requireActiveUser(db), sessions.DeviceLatest)
}
