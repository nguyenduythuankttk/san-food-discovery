package aiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

type Prediction struct {
	Label      string  `json:"label"`      // khớp với foods.label
	Confidence float64 `json:"confidence"` // 0..1
}

// ModelMetadata là thông tin model đi kèm đúng lần dự đoán. AI cũ bỏ qua cả hai trường.
type ModelMetadata struct {
	Threshold    *float64 `json:"threshold"`
	ModelVersion *int     `json:"model_version"`
}

type PredictResult struct {
	ModelMetadata
	Predictions []Prediction `json:"predictions"`
}

// ErrBadImage: service AI không giải mã được ảnh (trả 400)
var ErrBadImage = errors.New("aiclient: cannot decode image")

// FrameResult: trạng thái chốt của 1 camera sau khi AI nhận thêm 1 khung (POST /frames/:device_id)
type FrameResult struct {
	ModelMetadata
	Status        string       `json:"status"`         // none | confirming (đang gom khung) | confirmed
	Streak        int          `json:"streak"`         // số khung liền cùng 1 món vượt ngưỡng
	JustConfirmed bool         `json:"just_confirmed"` // true đúng 1 lần, lúc vừa chốt: Go lưu scan với Result
	Top           []Prediction `json:"top"`            // top-k của khung này
	Result        []Prediction `json:"result"`         // trung bình các khung đã chốt, chỉ có khi JustConfirmed
}

type Client struct {
	baseURL string
	http    *http.Client
	// Key: khoá nội bộ (AI_INTERNAL_KEY), AI service từ chối lời gọi thiếu hay sai khoá. Rỗng = AI chưa đặt khoá.
	Key string
	// Hết giờ thì trả lỗi, handler đổi thành 502 "AI service unavailable" (app đã có bản dịch).
	// FrameTimeout dùng cho cả khung camera và khung phiên quét điện thoại (app chờ từng khung).
	PredictTimeout time.Duration
	FrameTimeout   time.Duration
	// ngưỡng của model AI đang chạy, nhớ theo lần dự đoán / khung / GET /models gần nhất. nil = chưa biết: Go vừa chạy,
	// model vừa đổi (activate), hoặc AI cũ không gửi ngưỡng. Scan và training dùng chung 1 Client (routes.Register) để
	// activate qua trang admin xoá được ngưỡng cũ.
	threshold atomic.Pointer[float64]
}

// Threshold: ngưỡng của model AI đang chạy, phiên quét mới báo cho app. Chưa biết thì hỏi AI GET /models (hạn
// FrameTimeout). nil khi AI lỗi hoặc không có ngưỡng: nơi gọi dùng AI_MIN_CONFIDENCE.
func (c *Client) Threshold(ctx context.Context) *float64 {
	if t := c.threshold.Load(); t != nil {
		return t
	}
	ctx, cancel := context.WithTimeout(ctx, c.FrameTimeout)
	defer cancel()
	_, _ = c.Models(ctx) // Models nhớ ngưỡng của version đang chạy
	return c.threshold.Load()
}

// forgetThreshold: AI vừa đổi model, ngưỡng đã nhớ hết đúng; lần sau Threshold hỏi lại AI.
func (c *Client) forgetThreshold() { c.threshold.Store(nil) }

func (c *Client) remember(m ModelMetadata) {
	if m.Threshold != nil {
		v := *m.Threshold // bản sao: con trỏ gốc còn đi tiếp vào scan
		c.threshold.Store(&v)
	}
}

func New(baseURL string) *Client {
	return &Client{
		baseURL:        strings.TrimRight(baseURL, "/"),
		http:           &http.Client{},
		PredictTimeout: 15 * time.Second,
		FrameTimeout:   5 * time.Second,
	}
}

func (c *Client) do(req *http.Request) (*http.Response, error) {
	if c.Key != "" {
		req.Header.Set("X-AI-Key", c.Key)
	}
	resp, err := c.http.Do(req)
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		log.Print("AI service tu choi khoa: dat AI_INTERNAL_KEY giong nhau cho server Go va AI service")
	}
	return resp, err
}

// Predict gửi ảnh sang service AI: POST {baseURL}/predict, form-data field "file".
// Service AI trả về: {"predictions": [{"label": "pho_bo", "confidence": 0.92}, ...]}
// Nhóm AI dùng format khác thì chỉ sửa hàm này.
func (c *Client) Predict(ctx context.Context, image []byte) ([]Prediction, error) {
	result, err := c.PredictWithModel(ctx, image)
	if err != nil {
		return nil, err
	}
	return result.Predictions, nil
}

func (c *Client) PredictWithModel(ctx context.Context, image []byte) (*PredictResult, error) {
	ctx, cancel := context.WithTimeout(ctx, c.PredictTimeout)
	defer cancel()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "image")
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(image); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/predict", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aiclient: status %d", resp.StatusCode)
	}

	var out PredictResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	c.remember(out.ModelMetadata)
	return &out, nil
}

// ResetFrames xoá trạng thái chốt của camera deviceID ở AI: POST {baseURL}/frames/{deviceID}/reset.
// Gọi lúc máy quét bấm "Quét": kiosk tắt camera giữa 2 lượt nên AI không thấy món bị nhấc ra,
// không xoá thì quét lại cùng món không bao giờ just_confirmed (C6-1).
func (c *Client) ResetFrames(ctx context.Context, deviceID uint) error {
	ctx, cancel := context.WithTimeout(ctx, c.FrameTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/frames/%d/reset", c.baseURL, deviceID), nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("aiclient: reset status %d", resp.StatusCode)
	}
	return nil
}

// Frame gửi 1 khung JPEG của camera deviceID sang AI: POST {baseURL}/frames/{deviceID}, body là ảnh thô.
// AI giữ logic chốt nhiều khung riêng cho từng camera (AI/ai-service/decision.py); Go không đoán lại.
func (c *Client) Frame(ctx context.Context, deviceID uint, jpeg []byte) (*FrameResult, error) {
	ctx, cancel := context.WithTimeout(ctx, c.FrameTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/frames/%d", c.baseURL, deviceID), bytes.NewReader(jpeg))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "image/jpeg")
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusBadRequest {
		return nil, ErrBadImage
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aiclient: status %d", resp.StatusCode)
	}
	var out FrameResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	c.remember(out.ModelMetadata)
	return &out, nil
}

type TrainingFood struct {
	FoodID  uint   `json:"food_id"`
	Label   string `json:"label"`
	Name    string `json:"name"`
	NotDish bool   `json:"not_dish,omitempty"` // nhóm không phải món ăn: AI học nhưng máy quét không chốt
}

type TrainingFoodScore struct {
	FoodID     *uint    `json:"food_id"`
	Label      string   `json:"label,omitempty"`
	Name       string   `json:"name"`
	Top1       *float64 `json:"top1"`
	TestImages *int     `json:"test_images"`
}

type TrainingModel struct {
	Version   uint                `json:"version"`
	CreatedAt *time.Time          `json:"created_at"`
	Source    *string             `json:"source"`
	JobID     *uint               `json:"job_id"`
	BaseTop1  *float64            `json:"base_top1"`
	Threshold *float64            `json:"threshold"`
	Foods     []TrainingFoodScore `json:"foods"`
}

type TrainingModels struct {
	Current  uint            `json:"current"`
	Versions []TrainingModel `json:"versions"`
	// mã 30 món gốc của model nhà máy (AI không train thêm các món này); AI cũ không trả thì rỗng
	BaseLabels []string `json:"base_labels,omitempty"`
}

type TrainingSkippedFood struct {
	TrainingFood
	Images int    `json:"images"`
	Groups int    `json:"groups"`
	Reason string `json:"reason,omitempty"`
}

type TrainingMetrics struct {
	BaseTop1 *float64            `json:"base_top1"`
	Foods    []TrainingFoodScore `json:"foods"`
	// chỉ có ở lượt train toàn bộ ảnh (mode "full"): điểm 30 món gốc của model trước lượt này, và điểm trên ảnh admin
	// thêm cho món gốc
	BaseTop1Before *float64           `json:"base_top1_before,omitempty"`
	AddedBase      *TrainingAddedBase `json:"added_base,omitempty"`
}

type TrainingAddedBase struct {
	Images     int     `json:"images"`
	Top1Before float64 `json:"top1_before"`
	Top1       float64 `json:"top1"`
}

type TrainingStatus struct {
	JobID      uint                  `json:"job_id"`
	Status     string                `json:"status"`
	FinishedAt *time.Time            `json:"finished_at"`
	Version    *int                  `json:"version"`
	Error      *string               `json:"error"`
	Skipped    []TrainingSkippedFood `json:"skipped"`
	Metrics    *TrainingMetrics      `json:"metrics"`
	Progress   *string               `json:"progress"`
	KaggleURL  *string               `json:"kaggle_url"`
}

type TrainingHTTPError struct {
	Status  int
	Message string
}

func (e *TrainingHTTPError) Error() string { return e.Message }

const (
	trainingTimeout     = 15 * time.Second
	sampleUploadTimeout = 60 * time.Second
)

var ErrTrainingUnavailable = errors.New("ai service unavailable")

func (c *Client) Models(ctx context.Context) (TrainingModels, error) {
	var out TrainingModels
	err := c.trainingRequest(ctx, trainingTimeout, http.MethodGet, "/models", "", nil, &out)
	if err == nil {
		for _, v := range out.Versions {
			if v.Version == out.Current {
				c.remember(ModelMetadata{Threshold: v.Threshold})
			}
		}
	}
	return out, err
}

func (c *Client) ActivateModel(ctx context.Context, version uint) (json.RawMessage, error) {
	var out json.RawMessage
	path := fmt.Sprintf("/models/%d/activate", version)
	err := c.trainingRequest(ctx, trainingTimeout, http.MethodPost, path, "", nil, &out)
	if err == nil {
		c.forgetThreshold()
	}
	return out, err
}

// ModelReport: báo cáo số liệu của 1 version (AI/ai-service/bao_cao.py), chuyển nguyên tới web.
func (c *Client) ModelReport(ctx context.Context, version uint) (json.RawMessage, error) {
	var out json.RawMessage
	path := fmt.Sprintf("/models/%d/report", version)
	err := c.trainingRequest(ctx, trainingTimeout, http.MethodGet, path, "", nil, &out)
	return out, err
}

func (c *Client) Samples(ctx context.Context, foodID uint) (json.RawMessage, error) {
	var out json.RawMessage
	path := fmt.Sprintf("/samples/%d", foodID)
	err := c.trainingRequest(ctx, trainingTimeout, http.MethodGet, path, "", nil, &out)
	return out, err
}

func (c *Client) AddSamples(ctx context.Context, foodID uint, label, group, contentType string, body []byte) (json.RawMessage, error) {
	var out json.RawMessage
	query := url.Values{"label": {label}}
	if group != "" {
		query.Set("group", group)
	}
	path := fmt.Sprintf("/samples/%d?%s", foodID, query.Encode())
	err := c.trainingRequest(ctx, sampleUploadTimeout, http.MethodPost, path, contentType, body, &out)
	return out, err
}

func (c *Client) SampleImage(ctx context.Context, foodID uint, sha1 string) ([]byte, error) {
	var out []byte
	path := fmt.Sprintf("/samples/%d/%s.jpg", foodID, url.PathEscape(sha1))
	err := c.trainingRequest(ctx, trainingTimeout, http.MethodGet, path, "", nil, &out)
	return out, err
}

func (c *Client) DeleteSample(ctx context.Context, foodID uint, sha1 string) error {
	path := fmt.Sprintf("/samples/%d/%s", foodID, url.PathEscape(sha1))
	return c.trainingRequest(ctx, trainingTimeout, http.MethodDelete, path, "", nil, nil)
}

func (c *Client) Train(ctx context.Context, jobID uint, foods []TrainingFood, mode string) (TrainingStatus, error) {
	var out TrainingStatus
	// expires_at: AI bị treo (docker pause) rồi mới đọc lệnh này thì Go đã báo 503 và xoá lượt -> AI phải bỏ lệnh, không
	// chạy lượt ngoài lịch sử (SV-TRAIN-017). Chừa 1 s để AI kịp trả lời trước khi Go hết hạn.
	// ponytail: so đồng hồ 2 bên, đúng khi Go và AI cùng máy (docker-compose); khác máy thì cần đồng bộ giờ (NTP).
	expires := float64(time.Now().Add(trainingTimeout-time.Second).UnixMilli()) / 1000
	body, err := json.Marshal(struct {
		JobID     uint           `json:"job_id"`
		Foods     []TrainingFood `json:"foods"`
		Mode      string         `json:"mode"`
		ExpiresAt float64        `json:"expires_at"`
	}{jobID, foods, mode, expires})
	if err != nil {
		return out, err
	}
	err = c.trainingRequest(ctx, trainingTimeout, http.MethodPost, "/train", "application/json", body, &out)
	return out, err
}

func (c *Client) TrainStatus(ctx context.Context, jobID uint) (TrainingStatus, error) {
	var out TrainingStatus
	path := fmt.Sprintf("/train/%d", jobID)
	err := c.trainingRequest(ctx, trainingTimeout, http.MethodGet, path, "", nil, &out)
	return out, err
}

func (c *Client) CancelTrain(ctx context.Context, jobID uint) (TrainingStatus, error) {
	var out TrainingStatus
	path := fmt.Sprintf("/train/%d/cancel", jobID)
	err := c.trainingRequest(ctx, trainingTimeout, http.MethodPost, path, "", nil, &out)
	return out, err
}

func (c *Client) trainingRequest(ctx context.Context, timeout time.Duration, method, path, contentType string, body []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// AI đọc body theo Content-Length. bytes.Reader giúp net/http đặt đúng kích thước.
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return ErrTrainingUnavailable
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.do(req)
	if err != nil {
		return ErrTrainingUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized { // sai khoá nội bộ: 401 trả ra ngoài thì web tưởng admin hết phiên
		return ErrTrainingUnavailable
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var failure struct {
			Error string `json:"error"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&failure); err != nil || failure.Error == "" {
			return ErrTrainingUnavailable
		}
		return &TrainingHTTPError{Status: resp.StatusCode, Message: failure.Error}
	}
	switch dest := out.(type) {
	case nil: // 204
		return nil
	case *[]byte: // ảnh JPEG
		*dest, err = io.ReadAll(resp.Body)
	default:
		err = json.NewDecoder(resp.Body).Decode(out)
	}
	if err != nil {
		return ErrTrainingUnavailable
	}
	return nil
}
