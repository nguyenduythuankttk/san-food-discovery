package device

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

const (
	KeyHeader       = "X-Device-Key" // header ESP32 gửi kèm mỗi request
	ContextDeviceID = "deviceID"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func currentUser(c *gin.Context) (uuid.UUID, bool) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	}
	return id, ok
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrDeviceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrDeviceDisabled):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidKey):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidDetails), errors.Is(err, ErrInvalidLocation), errors.Is(err, ErrInvalidLanIP):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		log.Printf("device: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

// RequireKey xác thực ESP32 bằng header X-Device-Key, rồi gắn chủ thiết bị + device id vào context.
// Handler phía sau đọc user như request từ app: scan từ /devices/scans, /devices/recognitions thuộc về chủ thiết bị,
// scan máy quét kiosk (/devices/frames) không thuộc ai cho tới khi có người quét QR nhận.
// Nằm ở package device chứ không phải middleware để tránh import vòng.
func RequireKey(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		d, err := svc.Authenticate(c.GetHeader(KeyHeader))
		if err != nil {
			respondError(c, err)
			c.Abort()
			return
		}
		c.Set(middleware.ContextUserID, d.OwnerID)
		c.Set(ContextDeviceID, d.DeviceID)
		c.Next()
		// chỉ tính online khi request qua được requireActiveUser: thiết bị của tài khoản đã xoá bị chặn (401)
		// thì không ghi last_seen_at, trang Trạng thái hệ thống không hiện online (SV-DEV-044)
		if !c.IsAborted() {
			if err := svc.Touch(d.DeviceID); err != nil {
				log.Printf("device %d: ghi last_seen_at: %v", d.DeviceID, err)
			}
		}
	}
}

// CurrentDeviceID đọc device id do RequireKey gắn vào (dùng ở module scan)
func CurrentDeviceID(c *gin.Context) uint {
	return c.GetUint(ContextDeviceID)
}

// POST /devices/heartbeat (X-Device-Key): ESP32 báo IP trong mạng LAN, gọi lúc khởi động và mỗi 60 giây
func (h *Handler) Heartbeat(c *gin.Context) {
	var req HeartbeatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if err := h.svc.Heartbeat(CurrentDeviceID(c), req.IP); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// trimName cắt khoảng trắng 2 đầu trước khi kiểm max=100 (tên 1–100 ký tự sau khi cắt, SV-DEV-005).
// Tên toàn khoảng trắng giữ nguyên để service trả "device name must contain 1 to 100 characters".
func trimName(name *string) {
	if t := strings.TrimSpace(*name); t != "" {
		*name = t
	}
}

// POST /devices
func (h *Handler) Create(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var req CreateRequest
	if !httpx.BindJSONAfter(c, &req, func() { trimName(&req.Name) }) {
		return
	}
	res, err := h.svc.Create(userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// GET /devices
func (h *Handler) List(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	res, err := h.svc.List(userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GET /devices/:id
func (h *Handler) Get(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.Get(id, userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// DELETE /devices/:id  (chủ thiết bị)
func (h *Handler) Delete(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(id, userID); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// POST /devices/:id/rotate-key  (chủ thiết bị) → device key mới, key cũ hết hiệu lực. Key chỉ hiện 1 lần.
func (h *Handler) RotateKey(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.RotateKey(id, userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
