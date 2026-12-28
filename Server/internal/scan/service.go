package scan

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
)

const (
	topK = 5 // số kết quả dự đoán giữ lại cho mỗi lần scan
	// QR màn kiosk = ClaimQRPrefix + mã nhận (GET /devices/me/latest trả sẵn "qr_content")
	ClaimQRPrefix = "san://scan/"
	// lượt quét kiosk chưa ai nhận quá hạn này thì mã hết hiệu lực; scan vẫn nằm trong DB, không thuộc ai
	claimTTL = 10 * time.Minute
)

var (
	ErrScanNotFound  = errors.New("scan not found")
	ErrAIUnavailable = errors.New("AI service unavailable")
	// field "predictions" của POST /devices/recognitions sai định dạng
	ErrInvalidPredictions = errors.New("predictions must be a JSON array of 1 to 10 {label, confidence 0..1}")
	ErrInvalidClaimCode   = errors.New("invalid or expired claim code")
	ErrScanClaimed        = errors.New("scan already claimed") // người khác đã quét mã này trước
)

type Service struct {
	repo  *Repository
	foods *food.Reponsitory
	ai    *aiclient.Client
	// minConfidence: dự đoán cao nhất thấp hơn mức này thì scan là "không nhận diện được" (AI_MIN_CONFIDENCE)
	minConfidence float64
}

func NewService(repo *Repository, foods *food.Reponsitory, ai *aiclient.Client, minConfidence float64) *Service {
	return &Service{repo: repo, foods: foods, ai: ai, minConfidence: minConfidence}
}

// Create đổi label thành món ăn rồi lưu scan. Có 2 nguồn dự đoán:
//   - in.Predictions có sẵn (luồng stream): AI service đã chốt món qua nhiều khung, lưu đúng các con số đó.
//     Không gọi lại AI: đoán lần 2 trên ảnh đã nén cho con số khác, có khi ra món khác với món đã chốt.
//   - in.Predictions rỗng (ảnh chụp 1 lần từ app / nút chụp ESP32): gửi ảnh sang AI.
//
// Ảnh đã được handler tải lên R2; lỗi thì handler xoá ảnh đó.
func (s *Service) Create(ctx context.Context, in CreateInput) (*Response, error) {
	preds := in.Predictions
	if len(preds) == 0 {
		result, err := s.ai.PredictWithModel(ctx, in.Image)
		if err != nil {
			log.Printf("scan: goi AI loi: %v", err)
			return nil, ErrAIUnavailable
		}
		preds, in.ModelMetadata = result.Predictions, result.ModelMetadata
	}
	sort.SliceStable(preds, func(i, j int) bool { return preds[i].Confidence > preds[j].Confidence })

	// AI trả mã món (to_dish_code) -> đổi sang món ăn, so theo mã chuẩn. Label chưa có trong bảng foods thì bỏ qua.
	byCode, err := s.foods.FoodsByCode()
	if err != nil {
		return nil, err
	}

	sc := &Scan{
		UserID:          in.UserID,
		DeviceID:        in.DeviceID,
		ImageURL:        in.ImageURL,
		Source:          in.Source,
		Latitude:        in.Latitude,
		Longitude:       in.Longitude,
		FramesConfirmed: in.FramesConfirmed,
		StartedAt:       in.StartedAt,
		Threshold:       in.Threshold,
		ModelVersion:    in.ModelVersion,
	}
	if in.UserID == nil { // lượt máy quét kiosk: chưa thuộc ai, ai quét QR mã nhận thì thành của người đó
		code, err := newClaimCode()
		if err != nil {
			return nil, err
		}
		sc.ClaimCode = &code
	}
	seen := make(map[uint]bool, len(preds))
	var unknown []string // label AI trả về mà bảng foods chưa có
	for rank, p := range preds {
		f, ok := byCode[food.CanonicalLabel(p.Label)]
		if !ok {
			unknown = append(unknown, p.Label)
			continue
		}
		if seen[f.FoodID] { // AI trả trùng label thì giữ lần có confidence cao nhất
			continue
		}
		seen[f.FoodID] = true
		sc.ScanResults = append(sc.ScanResults, ScanResult{
			Rank:       uint(rank + 1), // giữ hạng AI; label lạ hạng 1 không biến hạng 2 thành nhận diện
			FoodID:     f.FoodID,
			Confidence: p.Confidence,
		})
		if len(sc.ScanResults) == topK {
			break
		}
	}
	// Dự đoán bị bỏ vì label không khớp trước đây không để lại dấu vết: app chỉ thấy "không có kết quả".
	// Ghi log để biết lỗi nằm ở dữ liệu (cột Label trên web admin gõ sai / chưa nhập món), không phải ở AI.
	if len(unknown) > 0 {
		sc.CatalogMismatch = true
		log.Printf("scan: AI tra label chua co trong bang foods, da bo qua: %q (kiem tra cot Label cua mon tren web admin)", unknown)
	}

	if err := s.repo.Create(sc); err != nil {
		return nil, err
	}
	return s.response(sc)
}

// response: 1 scan -> Response (tra món: 3 query)
func (s *Service) response(sc *Scan) (*Response, error) {
	foods, err := s.foodsOf([]Scan{*sc})
	if err != nil {
		return nil, err
	}
	res := s.toResponse(sc, foods)
	return &res, nil
}

// foodsOf lấy món (kèm bản dịch, dị ứng) cho mọi kết quả + món đã xác nhận của các scan: 3 query cho cả trang
func (s *Service) foodsOf(scans []Scan) (map[uint]*food.Food, error) {
	var ids []uint
	for _, sc := range scans {
		for _, r := range sc.ScanResults {
			ids = append(ids, r.FoodID)
		}
		if sc.ConfirmedFoodID != nil {
			ids = append(ids, *sc.ConfirmedFoodID)
		}
	}
	foods, err := s.foods.FindByIDs(ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uint]*food.Food, len(foods))
	for i := range foods {
		byID[foods[i].FoodID] = &foods[i]
	}
	return byID, nil
}

// recognized so kết quả hạng 1 với ngưỡng của lượt quét.
func recognized(results []ScanResult, threshold float64) bool {
	for _, r := range results {
		if r.Rank == 1 {
			return r.Confidence >= threshold
		}
	}
	return false
}

// toResponse: nhóm không phải món ăn (foods.not_dish) bị bỏ ở đây, DB vẫn lưu đúng những gì AI trả. Món còn lại giữ hạng AI, nên nhóm
// này đứng đầu thì lượt không còn hạng 1, tức "Chưa rõ". Theo dấu tick hiện tại: lượt lưu trước khi admin tick cũng đúng.
func (svc *Service) toResponse(s *Scan, foods map[uint]*food.Food) Response {
	notDish := func(id uint) bool { return foods[id] != nil && foods[id].NotDish }
	dishes := make([]ScanResult, 0, len(s.ScanResults))
	for _, r := range s.ScanResults {
		if !notDish(r.FoodID) {
			dishes = append(dishes, r)
		}
	}
	results := make([]ResultItem, len(dishes))
	for i, r := range dishes {
		results[i] = ResultItem{
			Rank:       r.Rank,
			FoodID:     r.FoodID,
			Confidence: r.Confidence,
		}
		if f := foods[r.FoodID]; f != nil {
			results[i].FoodName = f.Name // giữ tên vi như trước; tên 3 thứ tiếng ở "food"
		}
	}
	threshold := EffectiveThreshold(s.Threshold, svc.minConfidence)
	recognized := recognized(dishes, threshold)
	confirmedID, confirmedAt := s.ConfirmedFoodID, s.ConfirmedAt
	if confirmedID != nil && notDish(*confirmedID) { // người dùng chọn nhóm này trước khi admin tick
		confirmedID, confirmedAt, recognized = nil, nil, false
	}
	// food: món đã xác nhận; chưa xác nhận thì món hạng 1 khi nhận diện được; còn lại null
	var brief *food.Brief
	if confirmedID != nil {
		if f := foods[*confirmedID]; f != nil {
			brief = f.Brief()
		}
	} else if recognized {
		for _, r := range dishes {
			if f := foods[r.FoodID]; r.Rank == 1 && f != nil {
				brief = f.Brief()
			}
		}
	}
	return Response{
		Food:            brief,
		ScanID:          s.ScanID,
		UserID:          s.UserID,
		DeviceID:        s.DeviceID,
		ImageURL:        s.ImageURL,
		Source:          s.Source,
		Latitude:        s.Latitude,
		Longitude:       s.Longitude,
		ConfirmedFoodID: confirmedID,
		ConfirmedAt:     confirmedAt,
		CreatedAt:       s.CreatedAt,
		Recognized:      recognized,
		CatalogMismatch: s.CatalogMismatch,
		Threshold:       threshold,
		ModelVersion:    s.ModelVersion,
		FramesConfirmed: s.FramesConfirmed,
		Results:         results,
	}
}

const maxPredictions = 10 // AI service gửi top-5; chừa dư, nhưng không nhận danh sách dài bất thường

// ParsePredictions đọc field "predictions" của POST /devices/recognitions:
// chuỗi JSON [{"label":"pho","confidence":0.92}, ...]. Dữ liệu này đi thẳng vào DB (không qua AI của server)
// nên kiểm tra kỹ: 1 đến maxPredictions phần tử, label không rỗng, confidence trong khoảng 0..1.
func ParsePredictions(raw string) ([]aiclient.Prediction, error) {
	var preds []aiclient.Prediction
	if err := json.Unmarshal([]byte(raw), &preds); err != nil {
		return nil, ErrInvalidPredictions
	}
	if len(preds) == 0 || len(preds) > maxPredictions {
		return nil, ErrInvalidPredictions
	}
	for i := range preds {
		preds[i].Label = strings.TrimSpace(preds[i].Label)
		if c := preds[i].Confidence; preds[i].Label == "" || len(preds[i].Label) > 255 || !(c >= 0 && c <= 1) {
			return nil, ErrInvalidPredictions
		}
	}
	return preds, nil
}

// findVisible: scan user không có quyền xem coi như không tồn tại (404, không lộ id hợp lệ)
func (s *Service) findVisible(id uint, userID uuid.UUID) (*Scan, error) {
	sc, err := s.repo.FindVisible(id, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrScanNotFound
	}
	return sc, err
}

func (s *Service) Get(id uint, userID uuid.UUID) (*Response, error) {
	sc, err := s.findVisible(id, userID)
	if err != nil {
		return nil, err
	}
	return s.response(sc)
}

// List: userID = nil -> mọi scan (web admin)
func (s *Service) List(userID *uuid.UUID, q ListQuery) (*ListResponse, error) {
	scans, total, err := s.repo.List(userID, q.DeviceID, (q.Page-1)*q.Size, q.Size)
	if err != nil {
		return nil, err
	}
	foods, err := s.foodsOf(scans)
	if err != nil {
		return nil, err
	}
	items := make([]Response, len(scans))
	for i := range scans {
		items[i] = s.toResponse(&scans[i], foods)
	}
	return &ListResponse{Items: items, Total: total, Page: q.Page, Size: q.Size}, nil
}

// newClaimCode: 10 byte ngẫu nhiên (80 bit) -> 14 ký tự [A-Za-z0-9_-]. Ngắn để QR trên màn 320×240 chỉ cần
// bản 2 (25×25 ô): "san://scan/" + 14 ký tự = 25 byte, vừa mức sửa lỗi MEDIUM của LVGL.
func newClaimCode() (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Claim: người dùng app quét QR trên màn kiosk -> lượt quét chuyển vào lịch sử của người đó.
// 1 mã = 1 người: người khác quét lại nhận 409; chính người đó quét lại nhận lại scan (200).
func (s *Service) Claim(code string, userID uuid.UUID) (*Response, error) {
	code = strings.TrimPrefix(strings.TrimSpace(code), ClaimQRPrefix)
	sc, err := s.repo.FindByClaimCode(code)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidClaimCode
	}
	if err != nil {
		return nil, err
	}
	switch {
	case sc.UserID != nil && *sc.UserID == userID:
	case sc.UserID != nil:
		return nil, ErrScanClaimed
	case time.Since(sc.CreatedAt) > claimTTL:
		return nil, ErrInvalidClaimCode
	default:
		ok, err := s.repo.Claim(sc.ScanID, userID)
		if err != nil {
			return nil, err
		}
		if !ok { // 2 người quét cùng lúc: người kia nhận trước
			return nil, ErrScanClaimed
		}
		sc.UserID = &userID
	}
	return s.response(sc)
}

// Confirm: user chọn món đúng (được chọn món khác nếu AI đoán sai).
func (s *Service) Confirm(id uint, userID uuid.UUID, req *ConfirmRequest) (*Response, error) {
	if _, err := s.findVisible(id, userID); err != nil {
		return nil, err
	}
	ok, err := s.foods.DishExist(req.FoodID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, food.ErrFoodNotFound
	}
	if err := s.repo.Confirm(id, req.FoodID); err != nil {
		return nil, err
	}
	return s.Get(id, userID)
}
