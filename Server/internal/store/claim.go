package store

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
)

// Nhận quán có sẵn: chủ quán gửi ảnh (biển hiệu, giấy phép…), SĐT, ghi chú; admin duyệt thì thành chủ quán đó.
// Mỗi người 1 yêu cầu (unique user_id), chưa có quán; quán phải chưa có chủ.
// Admin từ chối thì giữ lại (rejected_at, reject_reason) để chủ quán biết; gửi yêu cầu mới thì thay yêu cầu bị từ chối.
type Claim struct {
	ClaimID      uint             `gorm:"primaryKey"`
	StoreID      uint             `gorm:"not null;index"`
	UserID       uuid.UUID        `gorm:"type:char(36);not null;uniqueIndex"`
	Phone        string           `gorm:"type:varchar(20);not null"`
	Note         string           `gorm:"type:varchar(1000);not null;default:''"`
	Images       jsonlist.Strings `gorm:"type:text"`
	CreatedAt    time.Time
	RejectedAt   *time.Time // NULL = đang chờ duyệt
	RejectReason string     `gorm:"type:varchar(300);not null;default:''"`
	Store        Store      `gorm:"constraint:OnDelete:CASCADE"`
	User         user.User  `gorm:"constraint:OnDelete:CASCADE"`
}

func (Claim) TableName() string { return "store_claims" }

var ErrClaimNotFound = errors.New("claim not found")

type ClaimRequest struct {
	Phone     string   `json:"phone"      binding:"required,max=20"`
	Note      string   `json:"note"       binding:"max=1000"`
	ImageURLs []string `json:"image_urls" binding:"required,min=1,max=3,dive,max=512,url"`
}

type ClaimResponse struct {
	ClaimID      uint             `json:"claim_id"`
	StoreID      uint             `json:"store_id"`
	StoreName    string           `json:"store_name"`
	StoreAddress string           `json:"store_address"`
	UserID       uuid.UUID        `json:"user_id"`
	Username     string           `json:"username"`
	Email        string           `json:"email"`
	Phone        string           `json:"phone"`
	Note         string           `json:"note"`
	Images       jsonlist.Strings `json:"images"`
	CreatedAt    time.Time        `json:"created_at"`
	Status       string           `json:"status"` // pending | rejected
	RejectReason string           `json:"reject_reason"`
	RejectedAt   *time.Time       `json:"rejected_at"`
}

// RejectRequest: POST /admin/store-claims/:id/reject, body không bắt buộc
type RejectRequest struct {
	Reason string `json:"reason" binding:"max=300"`
}

// claims: yêu cầu kèm tên quán và người gửi, cũ nhất trước; tx mang sẵn điều kiện lọc.
func (svc *Service) claims(tx *gorm.DB) ([]ClaimResponse, error) {
	items := []ClaimResponse{}
	err := tx.Table("store_claims").
		Select("store_claims.claim_id, store_claims.store_id, stores.name AS store_name, stores.address AS store_address, " +
			"store_claims.user_id, users.user_name AS username, users.email, store_claims.phone, store_claims.note, " +
			"store_claims.images, store_claims.created_at, store_claims.reject_reason, store_claims.rejected_at, " +
			"CASE WHEN store_claims.rejected_at IS NULL THEN 'pending' ELSE 'rejected' END AS status").
		Joins("JOIN stores ON stores.store_id = store_claims.store_id").
		Joins("JOIN users ON users.user_id = store_claims.user_id").
		Order("store_claims.created_at, store_claims.claim_id").Scan(&items).Error
	return items, err
}

func (svc *Service) Claim(storeID uint, userID uuid.UUID, req *ClaimRequest) (*ClaimResponse, error) {
	if err := svc.requireFreeSeller(userID); err != nil {
		return nil, err
	}
	st, err := svc.findStore(storeID)
	if err != nil {
		return nil, err
	}
	if st.OwnerID != nil {
		return nil, ErrStoreOwned
	}
	// yêu cầu cũ bị từ chối thì thay bằng yêu cầu mới (đang chờ thì requireFreeSeller đã chặn)
	if err := svc.repo.db.Where("user_id = ? AND rejected_at IS NOT NULL", userID).Delete(&Claim{}).Error; err != nil {
		return nil, err
	}
	cl := &Claim{StoreID: storeID, UserID: userID, Phone: strings.TrimSpace(req.Phone), Note: strings.TrimSpace(req.Note), Images: req.ImageURLs}
	if err := svc.repo.db.Omit(clause.Associations).Create(cl).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrClaimPending
		}
		return nil, err
	}
	items, err := svc.claims(svc.repo.db.Where("store_claims.claim_id = ?", cl.ClaimID))
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// ApproveClaim (chỉ yêu cầu đang chờ) gắn người gửi làm chủ quán; yêu cầu đang chờ khác nhận cùng quán bị xoá theo,
// yêu cầu đã bị từ chối thì giữ để người gửi còn thấy.
func (svc *Service) ApproveClaim(id uint) (*Response, error) {
	var storeID uint
	err := svc.repo.db.Transaction(func(tx *gorm.DB) error {
		var cl Claim
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("rejected_at IS NULL").First(&cl, id).Error; err != nil {
			return err
		}
		res := tx.Model(&Store{}).Where("store_id = ? AND owner_id IS NULL", cl.StoreID).
			Updates(map[string]any{"owner_id": cl.UserID, "owner_created": false})
		if errors.Is(res.Error, gorm.ErrDuplicatedKey) { // người gửi đã có quán khác
			return ErrAlreadyOwner
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrStoreOwned
		}
		storeID = cl.StoreID
		return tx.Where("store_id = ? AND rejected_at IS NULL", cl.StoreID).Delete(&Claim{}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrClaimNotFound
	}
	if err != nil {
		return nil, err
	}
	return svc.GetStore(storeID)
}

// RejectClaim đánh dấu yêu cầu đang chờ là bị từ chối (giữ lại cho chủ quán đọc lý do).
func (svc *Service) RejectClaim(id uint, reason string) error {
	res := svc.repo.db.Model(&Claim{}).Where("claim_id = ? AND rejected_at IS NULL", id).
		Updates(map[string]any{"rejected_at": time.Now(), "reject_reason": reason})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrClaimNotFound
	}
	return res.Error
}

// DeleteMyClaim: chủ quán huỷ yêu cầu đang chờ hoặc bỏ thông báo bị từ chối; ảnh để lại trên R2 như đề nghị quán.
func (svc *Service) DeleteMyClaim(userID uuid.UUID) error {
	res := svc.repo.db.Where("user_id = ?", userID).Delete(&Claim{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrClaimNotFound
	}
	return res.Error
}

// ClaimStore: POST /stores/:id/claim (role seller), ảnh lấy từ POST /uploads
func (h *Handler) ClaimStore(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	userID, _ := middleware.UserID(c)
	var req ClaimRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if !h.images.RequireOwned(c, req.ImageURLs) {
		return
	}
	res, err := h.svc.Claim(id, userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// ListClaims: GET /admin/store-claims, chỉ yêu cầu đang chờ, cũ nhất trước
func (h *Handler) ListClaims(c *gin.Context) {
	res, err := h.svc.claims(h.svc.repo.db.Where("store_claims.rejected_at IS NULL"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// ApproveClaim: POST /admin/store-claims/:id/approve, trả quán đã có chủ
func (h *Handler) ApproveClaim(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.ApproveClaim(id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// RejectClaim: POST /admin/store-claims/:id/reject {"reason"?}
func (h *Handler) RejectClaim(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	var req RejectRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) { // không gửi body = không ghi lý do
		httpx.BindError(c, err)
		return
	}
	if err := h.svc.RejectClaim(id, strings.TrimSpace(req.Reason)); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteMyClaim: DELETE /users/me/store/claim ("Huỷ yêu cầu" khi đang chờ, "Đã hiểu" khi bị từ chối)
func (h *Handler) DeleteMyClaim(c *gin.Context) {
	userID, _ := middleware.UserID(c)
	if err := h.svc.DeleteMyClaim(userID); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
