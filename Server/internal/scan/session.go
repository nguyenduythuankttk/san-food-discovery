package scan

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sort"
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

// Phiên quét (HOP-DONG-API.md mục 1, 2, 3, 5). Server giữ toàn bộ trạng thái, AI chỉ trả top-5 qua POST /predict.
const (
	SessionScanning      = "scanning"
	SessionConfirmed     = "confirmed"
	SessionNotRecognized = "not_recognized"
	SessionIdle          = "idle"

	sessionFPS     = 2                // app gửi bấy nhiêu khung/giây
	sessionTimeout = 10 * time.Second // quá thời gian này chưa chốt -> not_recognized (8 -> 10 s ngày 20/11)
	sessionTTL     = 30 * time.Second // sau thời gian này phiên bị xoá -> 404

	maxSuggestions = 3    // số món gợi ý khi hết giờ
	suggestMin     = 0.02 // món có trung bình dưới mức này chỉ loé lên ở một hai khung, không gợi ý
)

// decider: quy tắc chốt của AI/ai-service/decision.py viết lại bằng Go. ĐỔI QUY TẮC THÌ SỬA CẢ 2 BÊN.
// Cùng 1 món >= threshold ở confirmFrames khung liên tiếp thì chốt; kết quả = trung bình top-k của đúng các khung đó.
// Bỏ phần reset_frames của decision.py: phiên điện thoại kết thúc ngay khi chốt nên không có "nhấc món ra rồi đặt lại".
type decider struct {
	modelVersion  int
	threshold     float64
	confirmFrames int
	candidate     string
	window        [][]aiclient.Prediction // top-k của các khung trong chuỗi hiện tại
}

// update nhận top-k của 1 khung (cao nhất trước). Trả streak và kết quả trung bình (khác nil đúng lúc chốt).
func (d *decider) update(top []aiclient.Prediction) (int, []aiclient.Prediction) {
	if len(top) == 0 || top[0].Confidence < d.threshold {
		d.candidate, d.window = "", nil
		return 0, nil
	}
	if top[0].Label != d.candidate {
		d.candidate, d.window = top[0].Label, nil
	}
	d.window = append(d.window, top)
	if len(d.window) < d.confirmFrames {
		return len(d.window), nil
	}
	res := average(d.window)
	return len(d.window), res[:min(len(res), len(top))]
}

// average: trung bình confidence từng món qua các khung; món không lọt top-k của 1 khung tính 0 ở khung đó.
func average(tops [][]aiclient.Prediction) []aiclient.Prediction {
	var out []aiclient.Prediction
	idx := map[string]int{}
	for _, top := range tops {
		for _, p := range top {
			i, ok := idx[p.Label]
			if !ok {
				i = len(out)
				idx[p.Label] = i
				out = append(out, aiclient.Prediction{Label: p.Label})
			}
			out[i].Confidence += p.Confidence
		}
	}
	for i := range out {
		out[i].Confidence /= float64(len(tops))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Confidence > out[j].Confidence })
	return out
}

type phoneSession struct {
	mu        sync.Mutex // giữ suốt 1 khung (cả lúc gọi AI): khung của 1 phiên xử lý lần lượt, chỉ lưu 1 scan
	userID    uuid.UUID
	startedAt time.Time
	expiresAt time.Time
	status    string
	dec       decider
	seen      [][]aiclient.Prediction // top-k của mọi khung AI đã xem, để gợi ý món khi hết giờ
}

// Sessions giữ phiên quét điện thoại và lần bấm "Quét" của máy quét trong RAM.
// Server khởi động lại thì mất hết: app mở phiên mới, máy quét về idle.
// ponytail: 1 process, RAM; chạy nhiều instance server thì chuyển sang Redis/DB.
type Sessions struct {
	h             *Handler
	devices       *device.Service
	confirmFrames int
	now           func() time.Time

	mu     sync.Mutex
	phone  map[string]*phoneSession
	starts map[uint]time.Time // device_id -> lúc máy quét bấm "Quét"
}

func NewSessions(h *Handler, devices *device.Service, confirmFrames int) *Sessions {
	s := &Sessions{h: h, devices: devices, confirmFrames: confirmFrames, now: time.Now,
		phone: map[string]*phoneSession{}, starts: map[uint]time.Time{}}
	h.deviceStarted = s.deviceStartedAt
	return s
}

// deviceStartedAt: lúc bấm "Quét" của lượt đang chạy (còn trong hạn sessionTimeout), không có thì nil
func (s *Sessions) deviceStartedAt(deviceID uint) *time.Time {
	s.mu.Lock()
	started, ok := s.starts[deviceID]
	s.mu.Unlock()
	if !ok || s.now().Sub(started) > sessionTimeout {
		return nil
	}
	return &started
}

// POST /scan-sessions (JWT)
func (s *Sessions) Open(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	now := s.now()
	// ngưỡng của model AI đang chạy (aiclient nhớ, chưa biết thì hỏi AI GET /models); AI lỗi thì AI_MIN_CONFIDENCE.
	// app chỉ đọc ngưỡng ở đây; khung nào AI gửi ngưỡng khác thì phiên đếm lại theo ngưỡng đó.
	threshold := EffectiveThreshold(s.h.svc.ai.Threshold(c.Request.Context()), s.h.svc.minConfidence)
	ps := &phoneSession{userID: userID, startedAt: now, expiresAt: now.Add(sessionTTL), status: SessionScanning,
		dec: decider{threshold: threshold, confirmFrames: s.confirmFrames}}
	id := uuid.NewString()
	s.mu.Lock()
	// dọn phiên hết hạn; mỗi người 1 phiên: phiên cũ của người này bị huỷ, khung gửi vào đó trả 404
	for k, v := range s.phone {
		if now.After(v.expiresAt) || v.userID == userID {
			delete(s.phone, k)
		}
	}
	s.phone[id] = ps
	s.mu.Unlock()
	c.JSON(http.StatusCreated, gin.H{
		"session_id":     id,
		"status":         ps.status,
		"fps":            sessionFPS,
		"confirm_frames": s.confirmFrames,
		"threshold":      threshold,
		"timeout_s":      int(sessionTimeout / time.Second),
		"expires_at":     ps.expiresAt.UTC(),
	})
}

// POST /scan-sessions/:id/frames (JWT, multipart field "file" = 1 khung JPEG)
func (s *Sessions) Frame(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	s.mu.Lock()
	ps := s.phone[c.Param("id")]
	s.mu.Unlock()
	// phiên của người khác coi như không tồn tại
	if ps == nil || ps.userID != userID || s.now().After(ps.expiresAt) {
		c.JSON(http.StatusNotFound, gin.H{"error": "scan session not found"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxImageSize+64<<10)
	fh, err := c.FormFile("file")
	if err != nil {
		if !bodyTooLarge(c, err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file (jpeg) required"})
		}
		return
	}
	data, ok := readFormImage(c, fh)
	if !ok || !upload.RequireImage(c, data) { // file giả: 415 như POST /scans, không gửi AI
		return
	}

	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.status != SessionScanning {
		c.JSON(http.StatusConflict, gin.H{"error": "scan session finished"})
		return
	}
	if s.now().Sub(ps.startedAt) > sessionTimeout {
		ps.status = SessionNotRecognized
		c.JSON(http.StatusOK, gin.H{"status": ps.status, "streak": 0, "top": nil, "scan": nil, "threshold": ps.dec.threshold,
			"suggestions": s.suggest(ps.seen)})
		return
	}
	// app chờ từng khung: hạn như khung camera (AI_TIMEOUT_FRAMES), không phải hạn ảnh chụp 1 lần
	ctx, cancel := context.WithTimeout(c.Request.Context(), s.h.svc.ai.FrameTimeout)
	prediction, err := s.h.svc.ai.PredictWithModel(ctx, data)
	cancel()
	if err != nil {
		log.Printf("scan session: goi AI loi: %v", err)
		respondError(c, ErrAIUnavailable)
		return
	}
	// Hai version có thể trả cùng nhãn. Chỉ lấy trung bình các khung cùng model và ngưỡng.
	threshold := EffectiveThreshold(prediction.Threshold, s.h.svc.minConfidence)
	var version int
	if prediction.ModelVersion != nil {
		version = *prediction.ModelVersion
	}
	if version != ps.dec.modelVersion || threshold != ps.dec.threshold {
		ps.dec = decider{threshold: threshold, modelVersion: version, confirmFrames: s.confirmFrames}
		ps.seen = nil
	}
	preds := prediction.Predictions
	sort.SliceStable(preds, func(i, j int) bool { return preds[i].Confidence > preds[j].Confidence })
	if len(preds) > 0 {
		ps.seen = append(ps.seen, preds)
	}
	var top any
	if len(preds) > 0 {
		if byCode, err := s.h.svc.foods.FoodsByCode(); err == nil {
			if f, ok := byCode[food.CanonicalLabel(preds[0].Label)]; ok && f.NotDish {
				preds = nil // nhóm không phải món ăn đứng đầu: tính như khung dưới ngưỡng, app không nhận tên nhóm
			} else if ok {
				top = gin.H{"food_id": f.FoodID, "food_name": f.Name, "confidence": preds[0].Confidence}
			}
		}
	}
	streak, result := ps.dec.update(preds)

	// threshold: ngưỡng AI gửi kèm khung này (khung chốt dùng đúng ngưỡng đó), app vẽ vạch ngưỡng không ghi cứng
	out := gin.H{"status": ps.status, "streak": streak, "top": top, "scan": nil, "threshold": ps.dec.threshold}
	if result != nil {
		res, ok := s.save(c, userID, data, result, uint(streak), ps.startedAt, prediction.ModelMetadata)
		if !ok {
			ps.dec.candidate, ps.dec.window = "", nil // lưu lỗi: đếm lại, khung sau vẫn chốt được
			return
		}
		ps.status = SessionConfirmed
		out["status"], out["scan"] = ps.status, res
	}
	c.JSON(http.StatusOK, out)
}

// Suggestion: 1 món AI nghi khi phiên hết giờ, kèm tên 3 thứ tiếng + mã dị ứng như món đã chốt (Response.Food).
type Suggestion struct {
	*food.Brief
	FoodName   string  `json:"food_name"`
	Confidence float64 `json:"confidence"`
}

// suggest: các món AI nghi nhất tính trung bình mọi khung của lượt quét, để app hỏi khách khi hết giờ mà chưa chốt được.
// Đứng đầu là nhóm không phải món ăn thì không gợi ý món nào. Đo với model v4 trên 3.249 ảnh của 30 món: 774 ảnh ra "Chưa rõ",
// 82,6% số đó có món đúng trong 3 món này. Lỗi đọc DB thì chỉ ghi log: app vẫn có màn "Chưa rõ" như khi không có gợi ý.
func (s *Sessions) suggest(tops [][]aiclient.Prediction) []Suggestion {
	out := []Suggestion{}
	if len(tops) == 0 {
		return out
	}
	byCode, err := s.h.svc.foods.FoodsByCode()
	if err != nil {
		log.Printf("scan session: khong doc duoc mon de goi y: %v", err)
		return out
	}
	var ids []uint
	confidence := map[uint]float64{}
	for i, p := range average(tops) {
		f, ok := byCode[food.CanonicalLabel(p.Label)]
		if i == 0 && f.NotDish {
			return out
		}
		if !ok || f.NotDish || p.Confidence < suggestMin || confidence[f.FoodID] > 0 {
			continue
		}
		confidence[f.FoodID] = p.Confidence
		if ids = append(ids, f.FoodID); len(ids) == maxSuggestions {
			break
		}
	}
	foods, err := s.h.svc.foods.FindByIDs(ids)
	if err != nil {
		log.Printf("scan session: khong doc duoc ten mon goi y: %v", err)
		return out
	}
	for i := range foods {
		out = append(out, Suggestion{Brief: foods[i].Brief(), FoodName: foods[i].Name, Confidence: confidence[foods[i].FoodID]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Confidence > out[j].Confidence })
	return out
}

// save lưu khung vừa chốt thành scan (source Phone). Lỗi thì đã ghi response và xoá ảnh vừa tải.
func (s *Sessions) save(c *gin.Context, userID uuid.UUID, img []byte, result []aiclient.Prediction, frames uint, startedAt time.Time, model aiclient.ModelMetadata) (*Response, bool) {
	url, ok := s.h.images.PutBytes(c, img)
	if !ok {
		return nil, false
	}
	res, err := s.h.svc.Create(c.Request.Context(), CreateInput{
		UserID: &userID, Source: PHONE, Image: img, ImageURL: url, ModelMetadata: model, Predictions: result, FramesConfirmed: &frames, StartedAt: &startedAt,
	})
	if err != nil {
		s.h.images.Discard(c, []string{url})
		respondError(c, err)
		return nil, false
	}
	return res, true
}

// POST /devices/scan-start (X-Device-Key): máy quét bấm nút "Quét"
func (s *Sessions) DeviceStart(c *gin.Context) {
	id := device.CurrentDeviceID(c)
	// lượt mới: AI đếm khung lại từ 0, quét lại cùng món vẫn chốt được. AI lỗi chỉ ghi log, khung gửi sau sẽ báo lỗi AI.
	if err := s.h.svc.ai.ResetFrames(c.Request.Context(), id); err != nil {
		log.Printf("scan: reset bo chot AI cua may quet %d loi: %v", id, err)
	}
	started := s.now().Truncate(time.Millisecond) // DB lưu tới mili giây: so created_at >= started không bị lệch
	s.mu.Lock()
	s.starts[id] = started
	s.mu.Unlock()
	c.JSON(http.StatusOK, gin.H{"status": SessionScanning, "timeout_s": int(sessionTimeout / time.Second), "started_at": started})
}

// GET /devices/me/latest (X-Device-Key)
func (s *Sessions) DeviceLatestMe(c *gin.Context) {
	s.deviceLatest(c, device.CurrentDeviceID(c), true)
}

// GET /devices/:id/latest (JWT, chủ thiết bị hoặc admin)
func (s *Sessions) DeviceLatest(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	// admin xem được mọi máy quét (màn kiosk lớn trên web chiếu cho hội đồng, N7)
	get := s.devices.Get
	if middleware.IsAdminRole(c.GetString(middleware.ContextRole)) {
		get = s.devices.GetByAdmin
	}
	if _, err := get(id, userID); err != nil {
		if errors.Is(err, device.ErrDeviceNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		} else {
			respondError(c, err)
		}
		return
	}
	s.deviceLatest(c, id, false)
}

// deviceLatest: scan đầu tiên của thiết bị trong timeout kể từ lúc bấm "Quét" -> confirmed.
// Không cần biết scan tới từ đường nào (/devices/frames hay /devices/recognitions): cả 2 đều lưu device_id.
// forDevice: máy quét hỏi -> kèm qr_content (QR mã nhận) khi lượt quét chưa ai nhận.
func (s *Sessions) deviceLatest(c *gin.Context, deviceID uint, forDevice bool) {
	s.mu.Lock()
	started, ok := s.starts[deviceID]
	s.mu.Unlock()
	// timeout_s, confirm_frames: màn kiosk vẽ đồng hồ đếm ngược và 5 chấm mà không ghi cứng con số
	base := gin.H{"timeout_s": int(sessionTimeout / time.Second), "confirm_frames": s.confirmFrames, "streak": 0}
	if !ok {
		base["status"], base["started_at"], base["scan"] = SessionIdle, nil, nil
		c.JSON(http.StatusOK, base)
		return
	}
	sc, err := s.h.svc.repo.FirstByDeviceBetween(deviceID, started, started.Add(sessionTimeout))
	if err != nil {
		respondError(c, err)
		return
	}
	out := base
	out["status"], out["started_at"], out["scan"] = SessionScanning, started, nil
	// streak: số khung liên tiếp cùng món của lần quét này (khung gửi trước lúc bấm "Quét" không tính)
	if v, ok := s.h.streaks.Load(deviceID); ok && !v.(frameStreak).at.Before(started) {
		out["streak"] = v.(frameStreak).n
	}
	switch {
	case sc != nil:
		res, err := s.h.svc.response(sc)
		if err != nil {
			respondError(c, err)
			return
		}
		res.UserID = nil // máy và chủ máy không cần biết ai vừa nhận lượt quét
		out["status"], out["scan"] = SessionConfirmed, res
		// chỉ máy quét nhận mã: chủ máy / admin xem kết quả trên web không nhận hộ lượt quét của khách
		if forDevice && sc.UserID == nil && sc.ClaimCode != nil {
			out["qr_content"] = ClaimQRPrefix + *sc.ClaimCode
		}
	case s.now().Sub(started) > sessionTimeout:
		out["status"] = SessionNotRecognized
	}
	c.JSON(http.StatusOK, out)
}
