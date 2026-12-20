package store

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/clock"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
)

// Đề nghị quán từ người dùng: lưu bảng riêng, admin duyệt mới thành quán thật,
// nên mọi API công khai (danh sách, menu, đánh giá, yêu thích) không thấy quán chưa duyệt.
// ponytail: không phân trang, không giới hạn số đề nghị mỗi user; thêm khi bị spam
type Suggestion struct {
	SuggestionID uint             `gorm:"primaryKey" json:"suggestion_id"`
	UserID       uuid.UUID        `gorm:"type:char(36);not null;index" json:"user_id"`
	Name         string           `gorm:"type:varchar(255);not null" json:"name"`
	Address      string           `gorm:"type:varchar(255);not null" json:"address"`
	Phone        *string          `gorm:"type:varchar(20)" json:"phone"`
	Latitude     float64          `gorm:"not null" json:"latitude"`
	Longitude    float64          `gorm:"not null" json:"longitude"`
	OpenTime     clock.Clock      `gorm:"type:smallint;not null" json:"open_time"`
	CloseTime    clock.Clock      `gorm:"type:smallint;not null" json:"close_time"`
	Images       jsonlist.Strings `gorm:"type:text" json:"images"`
	CreatedAt    time.Time        `json:"created_at"`
	User         user.User        `gorm:"constraint:OnDelete:CASCADE" json:"-"`
}

func (Suggestion) TableName() string { return "store_suggestions" }

var ErrSuggestionNotFound = errors.New("suggestion not found")

// toStore: ảnh giữ người đề nghị làm người tải lên
func (s *Suggestion) toStore() *Store {
	images := make([]StoreImage, len(s.Images))
	for i, url := range s.Images {
		images[i] = StoreImage{UploaderID: &s.UserID, URL: url, IsCover: i == 0, SortOrder: i}
	}
	return &Store{
		Name: s.Name, Address: s.Address, Phone: s.Phone,
		Latitude: s.Latitude, Longitude: s.Longitude,
		OpenTime: s.OpenTime, CloseTime: s.CloseTime,
		Images: images,
	}
}

func (svc *Service) Suggest(userID uuid.UUID, req *CreateRequest) (*Suggestion, error) {
	s := &Suggestion{
		UserID:    userID,
		Name:      strings.TrimSpace(req.Name),
		Address:   strings.TrimSpace(req.Address),
		Phone:     nullable(req.Phone),
		Latitude:  *req.Latitude,
		Longitude: *req.Longitude,
		OpenTime:  *req.OpenTime,
		CloseTime: *req.CloseTime,
		Images:    req.ImageURLs,
	}
	return s, svc.repo.db.Omit(clause.Associations).Create(s).Error
}

func (svc *Service) ListSuggestions() ([]Suggestion, error) {
	items := []Suggestion{}
	return items, svc.repo.db.Order("created_at, suggestion_id").Find(&items).Error
}

// ApproveSuggestion tạo quán từ đề nghị rồi xoá đề nghị, trong 1 transaction để không duyệt trùng.
func (svc *Service) ApproveSuggestion(id uint) (*Response, error) {
	var st *Store
	err := svc.repo.db.Transaction(func(tx *gorm.DB) error {
		var s Suggestion
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, id).Error; err != nil {
			return err
		}
		st = s.toStore()
		if err := tx.Create(st).Error; err != nil {
			return err
		}
		return tx.Delete(&s).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSuggestionNotFound
	}
	if err != nil {
		return nil, err
	}
	return toResponse(st), nil
}

// RejectSuggestion chỉ xoá đề nghị.
// ponytail: ảnh để lại trên R2 vì link do user gửi có thể trỏ tới ảnh của quán khác
func (svc *Service) RejectSuggestion(id uint) error {
	res := svc.repo.db.Delete(&Suggestion{}, id)
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrSuggestionNotFound
	}
	return res.Error
}

// SuggestStore: POST /store-suggestions, ảnh lấy từ POST /uploads
func (h *Handler) SuggestStore(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var req CreateRequest
	if !bindCreate(c, &req) {
		return
	}
	if !h.images.RequireOwned(c, req.ImageURLs) {
		return
	}
	res, err := h.svc.Suggest(userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// ListSuggestions: GET /admin/store-suggestions, cũ nhất trước
func (h *Handler) ListSuggestions(c *gin.Context) {
	res, err := h.svc.ListSuggestions()
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// ApproveSuggestion: POST /admin/store-suggestions/:id/approve, trả quán vừa tạo
func (h *Handler) ApproveSuggestion(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.ApproveSuggestion(id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// RejectSuggestion: DELETE /admin/store-suggestions/:id
func (h *Handler) RejectSuggestion(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.RejectSuggestion(id); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
