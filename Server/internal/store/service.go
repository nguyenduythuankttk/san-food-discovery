package store

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/clock"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/geo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrStoreNotFound = errors.New("store not found")
	ErrImageNotFound = errors.New("image not found")
	ErrTooManyImages = fmt.Errorf("too many images (max %d)", maxImages)
)

const maxImages = 30 // mỗi quán; GET /stores/:id trả hết ảnh trong 1 lần

type Service struct {
	repo *Reponsitory
}

func NewService(repo *Reponsitory) *Service {
	return &Service{repo: repo}
}

func nullable(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// IsOpen: quán đang mở lúc now (giờ đóng < giờ mở = mở qua đêm). Gợi ý quán (N8) dùng chung.
func IsOpen(open, close clock.Clock, now time.Time) bool {
	cur := clock.Clock(now.Hour()*60 + now.Minute())
	if open <= close {
		return open <= cur && cur < close
	}
	return cur >= open || cur < close
}
func toResponse(st *Store) *Response {
	urls := make([]string, 0, len(st.Images))
	for _, img := range st.Images {
		urls = append(urls, img.URL)
	}
	return &Response{
		FoodAvailable: st.FoodAvailable,

		StoreID:     st.StoreID,
		PlaceID:     st.PlaceID,
		Name:        st.Name,
		Address:     st.Address,
		Phone:       st.Phone,
		ImageURLs:   urls,
		Latitude:    st.Latitude,
		Longitude:   st.Longitude,
		OpenTime:    st.OpenTime,
		CloseTime:   st.CloseTime,
		IsOpen:      IsOpen(st.OpenTime, st.CloseTime, time.Now()),
		Rating:      st.Rating,
		RatingCount: st.RatingCount,
		HasOwner:    st.OwnerID != nil,
		Hidden:      st.HiddenAt != nil,
	}
}

// newStore: uploader = người tải ảnh lên (chủ quán), nil khi admin tạo
func newStore(req *CreateRequest, uploader *uuid.UUID) *Store {
	images := make([]StoreImage, 0, len(req.ImageURLs))
	for i, url := range req.ImageURLs {
		images = append(images, StoreImage{UploaderID: uploader, URL: url, IsCover: i == 0, SortOrder: i})
	}
	return &Store{
		PlaceID:     nullable(req.PlaceID),
		Name:        req.Name,
		Address:     req.Address,
		Phone:       nullable(req.Phone),
		Images:      images,
		Latitude:    *req.Latitude,
		Longitude:   *req.Longitude,
		Rating:      0,
		RatingCount: 0,
		CloseTime:   *req.CloseTime,
		OpenTime:    *req.OpenTime,
	}
}

func (svc *Service) CreateStore(req *CreateRequest) (*Response, error) {
	st := newStore(req, nil)
	err := svc.repo.Create(st)
	if err != nil {
		return nil, err
	}
	return toResponse(st), nil
}
func toImageResponse(img *StoreImage) ImageResponse {
	return ImageResponse{
		ImageID:   img.ImageID,
		URL:       img.URL,
		IsCover:   img.IsCover,
		SortOrder: img.SortOrder,
	}
}
func (svc *Service) findStore(storeID uint) (*Store, error) {
	st, err := svc.repo.FindByID(storeID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStoreNotFound
	}
	return st, err
}
func (svc *Service) ensureStore(storeID uint) error {
	b, err := svc.repo.StoreExist(storeID)
	if err != nil {
		return err
	}
	if b == false {
		return ErrStoreNotFound
	}
	return nil
}
func (svc *Service) GetStore(storeID uint) (*Response, error) {
	st, err := svc.findStore(storeID)
	if err != nil {
		return nil, err
	}
	return toResponse(st), nil
}
func (svc *Service) ListStore(q ListQuery) (*ListResponse, error) {
	stores, total, err := svc.repo.List(strings.TrimSpace(q.Q), visible, (q.Page-1)*q.Size, q.Size, q.FoodID)
	if err != nil {
		return nil, err
	}
	items := make([]Response, len(stores))
	for i := range stores {
		items[i] = *toResponse(&stores[i])
	}
	return &ListResponse{
		Items: items,
		Total: total,
		Page:  q.Page,
		Size:  q.Size,
	}, nil
}

// Nearby: quán cách (latitude, longitude) không quá radius_m, gần trước, tối đa limit quán.
// ponytail: tính khoảng cách trong Go trên mọi quán (đã lọc theo món nếu có); vài nghìn quán thì lọc trước bằng khung lat/lng trong SQL.
func (svc *Service) Nearby(q NearbyQuery) ([]NearbyResponse, error) {
	stores, err := svc.repo.Nearby(q.FoodID)
	if err != nil {
		return nil, err
	}
	type hit struct {
		st *Store
		d  float64 // sắp xếp theo số chưa làm tròn
	}
	hits := []hit{}
	for i := range stores {
		if d := geo.DistanceM(*q.Latitude, *q.Longitude, stores[i].Latitude, stores[i].Longitude); d <= q.RadiusM {
			hits = append(hits, hit{&stores[i], d})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].d < hits[j].d }) // cách bằng nhau: store_id nhỏ trước
	hits = hits[:min(len(hits), q.Limit)]
	items := make([]NearbyResponse, len(hits))
	for i, h := range hits {
		items[i] = NearbyResponse{Response: *toResponse(h.st), DistanceM: int(math.Round(h.d))}
	}
	return items, nil
}

// Along: quán cách đường đi không quá radiusM, gặp trước đứng trước. So bằng Go như Nearby: vài nghìn quán vẫn nhanh.
func (svc *Service) Along(line *geo.Line, radiusM float64) ([]AlongResponse, error) {
	stores, err := svc.repo.Nearby(0)
	if err != nil {
		return nil, err
	}
	items := []AlongResponse{}
	for i := range stores {
		along, off := line.Nearest(geo.Point{Lat: stores[i].Latitude, Lng: stores[i].Longitude})
		if off <= radiusM {
			items = append(items, AlongResponse{*toResponse(&stores[i]), int(math.Round(along)), int(math.Round(off))})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].AlongM < items[j].AlongM }) // cùng chỗ: store_id nhỏ trước
	return items, nil
}

func (svc *Service) UpdateStore(id uint, req *UpdateRequest) (*Response, error) {
	st, err := svc.findStore(id)
	if err != nil {
		return nil, err
	}
	if req.PlaceID != nil {
		st.PlaceID = nullable(req.PlaceID)
	}
	if req.Name != nil {
		st.Name = *req.Name
	}
	if req.Address != nil {
		st.Address = *req.Address
	}
	if req.Phone != nil {
		st.Phone = nullable(req.Phone)
	}
	if req.Latitude != nil {
		st.Latitude = *req.Latitude
	}
	if req.Longitude != nil {
		st.Longitude = *req.Longitude
	}
	if req.OpenTime != nil {
		st.OpenTime = *req.OpenTime
	}
	if req.CloseTime != nil {
		st.CloseTime = *req.CloseTime
	}
	if err := svc.repo.Update(st); err != nil {
		return nil, err
	}
	return toResponse(st), nil
}
func (svc *Service) DeleteStore(id uint) error {
	err := svc.repo.DeleteStore(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrStoreNotFound
	}
	return err
}

func (svc *Service) ListImages(storeID uint) ([]ImageResponse, error) {
	if err := svc.ensureStore(storeID); err != nil {
		return nil, err
	}
	images, err := svc.repo.ListImage(storeID)
	if err != nil {
		return nil, err
	}
	res := make([]ImageResponse, len(images))
	for i := range images {
		res[i] = toImageResponse(&images[i])
	}
	return res, nil
}
func (svc *Service) AddImages(storeID uint, uploaderID uuid.UUID, req *AddImagesRequest) ([]ImageResponse, error) {
	images := make([]StoreImage, 0, len(req.URLs))
	err := svc.repo.db.Transaction(func(tx *gorm.DB) error {
		// khoá dòng quán: nhiều lần thêm cùng lúc mà cùng đọc 1 số đếm thì vượt trần
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("store_id").Take(&Store{}, storeID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrStoreNotFound
		}
		if err != nil {
			return err
		}
		repo := NewRepository(tx)
		count, maxSort, err := repo.ImageStats(storeID)
		if err != nil {
			return err
		}
		if count+int64(len(req.URLs)) > maxImages {
			return ErrTooManyImages
		}
		for i, url := range req.URLs {
			images = append(images, StoreImage{
				StoreID:    storeID,
				UploaderID: &uploaderID,
				URL:        url,
				IsCover:    count == 0 && i == 0,
				SortOrder:  int(maxSort) + 1 + i,
			})
		}
		return repo.CreateImage(images)
	})
	if err != nil {
		return nil, err
	}
	res := make([]ImageResponse, len(images))
	for i := range images {
		res[i] = toImageResponse(&images[i])
	}
	return res, nil
}

func (svc *Service) DeleteImage(storeID, imageID uint) error {
	err := svc.repo.DeleteImage(storeID, imageID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrImageNotFound
	}
	return err
}

// QRResponse: mã QR dán tại quán (HOP-DONG-API.md mục 4.1). Web admin in qr_content ra QR.
type QRResponse struct {
	StoreID   uint   `json:"store_id"`
	QRToken   string `json:"qr_token"`
	QRContent string `json:"qr_content"`
}

// QRToken trả mã của quán; quán chưa có mã hoặc rotate=true (mã bị lộ) thì tạo mã mới, QR cũ hết hiệu lực.
func (svc *Service) QRToken(id uint, rotate bool) (*QRResponse, error) {
	st, err := svc.findStore(id)
	if err != nil {
		return nil, err
	}
	if rotate || st.QRToken == nil {
		b := make([]byte, 9)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		tok := base64.RawURLEncoding.EncodeToString(b) // 12 ký tự [A-Za-z0-9_-], khớp regex QR của app
		if err := svc.repo.SetQRToken(id, tok); err != nil {
			return nil, err
		}
		st.QRToken = &tok
	}
	return &QRResponse{StoreID: id, QRToken: *st.QRToken, QRContent: fmt.Sprintf("san://store/%d?t=%s", id, *st.QRToken)}, nil
}
