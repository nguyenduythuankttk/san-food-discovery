package scan

import (
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

type Handler struct {
	svc    *Service
	images *upload.Uploader
	// streak của khung gần nhất mỗi máy quét (device_id -> frameStreak): màn kiosk lớn vẽ chấm đếm khung (N7)
	streaks sync.Map
	// lúc máy quét bấm "Quét" của lượt đang chạy (Sessions gắn vào), để scan lưu started_at (N9)
	deviceStarted func(deviceID uint) *time.Time
}

func (h *Handler) startedAt(deviceID uint) *time.Time {
	if h.deviceStarted == nil {
		return nil
	}
	return h.deviceStarted(deviceID)
}

type frameStreak struct {
	n  int
	at time.Time
}

func NewHandler(svc *Service, images *upload.Uploader) *Handler {
	return &Handler{svc: svc, images: images}
}

// currentUser đọc user id do RequireAuth (app) hoặc device.RequireKey (ESP32) gắn vào
func currentUser(c *gin.Context) (uuid.UUID, bool) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	}
	return id, ok
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrScanNotFound), errors.Is(err, food.ErrFoodNotFound), errors.Is(err, ErrInvalidClaimCode):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrScanClaimed):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrAIUnavailable):
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	default:
		log.Printf("scan: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

func tooLarge(c *gin.Context) {
	c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image too large (max 5MB)"})
}

// bodyTooLarge: body vượt hạn MaxBytesReader (ảnh lớn hơn 5MB + phần multipart) làm đọc form lỗi giữa chừng;
// trả 413 như ảnh vừa quá 5MB thay vì 400 của lỗi đọc form (SV-SCAN-006). false = lỗi khác, caller tự trả.
func bodyTooLarge(c *gin.Context, err error) bool {
	var big *http.MaxBytesError
	if !errors.As(err, &big) {
		return false
	}
	tooLarge(c)
	return true
}

// create tải ảnh lên R2 rồi nhận diện + lưu; lưu lỗi thì xoá ảnh vừa tải để không mồ côi trên R2
func (h *Handler) create(c *gin.Context, in CreateInput) {
	url, ok := h.images.PutBytes(c, in.Image)
	if !ok {
		return
	}
	in.ImageURL = url
	res, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		h.images.Discard(c, []string{url})
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// POST /scans  (app upload ảnh, multipart/form-data)
func (h *Handler) Upload(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	// chừa 64KB cho lat, lng và phần header multipart
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxImageSize+64<<10)
	var form UploadForm
	if err := c.ShouldBind(&form); err != nil {
		if !bodyTooLarge(c, err) {
			httpx.BindError(c, err)
		}
		return
	}
	data, ok := readFormImage(c, form.Image)
	if !ok {
		return
	}
	h.create(c, CreateInput{
		UserID:    &userID,
		Source:    UPLOAD,
		Image:     data,
		Latitude:  form.Lat,
		Longitude: form.Lng,
	})
}

// readFormImage đọc file ảnh trong form multipart. Lỗi thì đã ghi response, caller chỉ cần return.
func readFormImage(c *gin.Context, fh *multipart.FileHeader) ([]byte, bool) {
	if fh.Size > MaxImageSize {
		tooLarge(c)
		return nil, false
	}
	f, err := fh.Open()
	if err != nil {
		respondError(c, err)
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		respondError(c, err)
		return nil, false
	}
	return data, true
}

// POST /devices/recognitions  (AI service luồng stream, header X-Device-Key, multipart/form-data: xem RecognitionForm)
// Khác /devices/scans: món đã được AI service chốt qua nhiều khung, Go lưu đúng kết quả đó chứ không gọi lại AI.
func (h *Handler) UploadRecognition(c *gin.Context) {
	userID, ok := currentUser(c) // chủ thiết bị, do device.RequireKey gắn vào
	if !ok {
		return
	}
	// chừa 64KB cho predictions, frames_confirmed, lat, lng và phần header multipart
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxImageSize+64<<10)
	var form RecognitionForm
	if err := c.ShouldBind(&form); err != nil {
		if !bodyTooLarge(c, err) {
			httpx.BindError(c, err)
		}
		return
	}
	preds, err := ParsePredictions(form.Predictions)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": ErrInvalidPredictions.Error()})
		return
	}
	data, ok := readFormImage(c, form.Image)
	if !ok {
		return
	}
	deviceID := device.CurrentDeviceID(c)
	h.create(c, CreateInput{
		UserID:          &userID,
		DeviceID:        &deviceID,
		Source:          ESP32, // app/web đang hiện "Camera" theo đúng giá trị này; phân biệt stream bằng frames_confirmed
		Image:           data,
		Latitude:        form.Lat,
		Longitude:       form.Lng,
		Predictions:     preds,
		ModelMetadata:   aiclient.ModelMetadata{Threshold: form.Threshold, ModelVersion: form.ModelVersion},
		FramesConfirmed: &form.FramesConfirmed,
		StartedAt:       h.startedAt(deviceID),
	})
}

// POST /devices/frames  (ESP32, header X-Device-Key, body = 1 khung JPEG thô)
// Camera ở WiFi bất kỳ gửi khung liên tục lên đây (không phát video cho ai xem, không cần cùng LAN với server).
// Go chuyển khung sang AI /frames/:device_id, AI giữ logic chốt nhiều khung riêng cho từng camera; đúng khung vừa chốt
// Go lưu scan KHÔNG thuộc ai (kèm mã nhận, kiosk hiện QR để người dùng app nhận về) và trả scan_id.
// Response gọn để ESP đọc: status quyết định tốc độ gửi.
// ponytail: mỗi khung = 1 SELECT + 1 UPDATE last_seen_at trong RequireKey; vài chục camera trở lên thì giãn Touch.
func (h *Handler) UploadFrame(c *gin.Context) {
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, MaxImageSize+1))
	if err != nil {
		respondError(c, err)
		return
	}
	if len(data) > MaxImageSize {
		tooLarge(c)
		return
	}
	if len(data) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "jpeg frame required in body"})
		return
	}
	deviceID := device.CurrentDeviceID(c)
	fr, err := h.svc.ai.Frame(c.Request.Context(), deviceID, data)
	if errors.Is(err, aiclient.ErrBadImage) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot decode image"})
		return
	}
	if err != nil {
		log.Printf("scan: goi AI /frames loi: %v", err)
		respondError(c, ErrAIUnavailable)
		return
	}
	h.streaks.Store(deviceID, frameStreak{n: fr.Streak, at: time.Now()})
	out := gin.H{"status": fr.Status, "streak": fr.Streak}
	if len(fr.Top) > 0 {
		out["label"], out["confidence"] = fr.Top[0].Label, fr.Top[0].Confidence
	}
	if fr.JustConfirmed && len(fr.Result) > 0 {
		url, ok := h.images.PutBytes(c, data)
		if !ok {
			return // PutBytes đã ghi lỗi
		}
		frames := uint(fr.Streak)
		res, err := h.svc.Create(c.Request.Context(), CreateInput{
			DeviceID: &deviceID, Source: ESP32, Image: data, ImageURL: url,
			ModelMetadata: fr.ModelMetadata, Predictions: fr.Result, FramesConfirmed: &frames, StartedAt: h.startedAt(deviceID),
		})
		if err != nil {
			h.images.Discard(c, []string{url})
			log.Printf("scan: luu khung camera %d vua chot loi: %v", deviceID, err) // vd label chưa có trong bảng foods
			out["error"] = "internal server error"
		} else {
			out["scan_id"], out["food"] = res.ScanID, res.Food // food: tên 3 thứ tiếng cho kiosk (N2)
		}
	}
	c.JSON(http.StatusOK, out)
}

// POST /devices/scans  (ESP32 gửi ảnh JPEG thô trong body, header X-Device-Key)
func (h *Handler) UploadFromDevice(c *gin.Context) {
	userID, ok := currentUser(c) // chủ thiết bị, do device.RequireKey gắn vào
	if !ok {
		return
	}
	var q DeviceQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, MaxImageSize))
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		tooLarge(c)
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot read image"})
		return
	}
	deviceID := device.CurrentDeviceID(c)
	h.create(c, CreateInput{
		UserID:    &userID,
		DeviceID:  &deviceID,
		Source:    ESP32,
		Image:     data,
		Latitude:  q.Lat,
		Longitude: q.Lng,
	})
}

// POST /scans/claim {"code"}: quét QR trên màn kiosk -> lượt quét vào lịch sử của mình
func (h *Handler) Claim(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var req ClaimRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.Claim(req.Code, userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GET /scans?page=&size=&device_id=
func (h *Handler) List(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var q ListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.List(&userID, q)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GET /admin/scans?page=&size=&device_id=  (web admin): mọi scan, mới nhất trước — trang "Trạng thái hệ thống"
func (h *Handler) AdminList(c *gin.Context) {
	var q ListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.List(nil, q)
	if err != nil {
		respondError(c, err)
		return
	}
	for i := range res.Items { // trang quản trị chỉ cần món, ảnh, máy, giờ: không đưa ra ai quét, ở đâu
		it := &res.Items[i]
		it.UserID, it.Latitude, it.Longitude = nil, nil, nil
	}
	c.JSON(http.StatusOK, res)
}

// GET /scans/:id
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

// POST /scans/:id/confirm
func (h *Handler) Confirm(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	var req ConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.Confirm(id, userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
