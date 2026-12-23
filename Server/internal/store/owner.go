package store

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// Chủ quán (role seller): mỗi người tối đa 1 quán, tự tạo (hiện ngay trên bản đồ, không qua admin)
// hoặc nhận quán có sẵn (claim.go, admin duyệt). Sửa thông tin, ảnh, menu, xem QR: routes dùng lại handler
// của admin, middleware ownStore gắn :id = quán của người gọi.

var (
	ErrNotSeller    = errors.New("seller role required")
	ErrAlreadyOwner = errors.New("you already have a store")
	ErrNoStore      = errors.New("you have no store")
	ErrStoreOwned   = errors.New("store already has an owner")
	ErrClaimPending = errors.New("store claim already pending")
	ErrStoreHidden  = errors.New("store is hidden by an admin")
)

// MyStoreResponse: GET /users/me/store. Chưa có quán thì store = null; claim = yêu cầu nhận quán đang chờ hoặc bị từ chối.
type MyStoreResponse struct {
	Store        *Response      `json:"store"`
	OwnerCreated bool           `json:"owner_created"` // true: bỏ quán là xoá hẳn; false: chỉ gỡ chủ
	Claim        *ClaimResponse `json:"claim"`
}

// OwnedStoreID: quán của userID, 0 nếu chưa có.
func (r *Reponsitory) OwnedStoreID(userID uuid.UUID) (uint, error) {
	var ids []uint
	err := r.db.Model(&Store{}).Where("owner_id = ?", userID).Limit(1).Pluck("store_id", &ids).Error
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	return ids[0], nil
}

// requireFreeSeller: role seller (đọc trong DB, token cũ có thể còn role user), chưa có quán, không có yêu cầu nhận quán đang chờ.
func (svc *Service) requireFreeSeller(userID uuid.UUID) error {
	var u user.User
	if err := svc.repo.db.Select("role").Take(&u, "user_id = ?", userID).Error; err != nil {
		return err
	}
	if u.Role != "seller" {
		return ErrNotSeller
	}
	if id, err := svc.repo.OwnedStoreID(userID); err != nil {
		return err
	} else if id != 0 {
		return ErrAlreadyOwner
	}
	var n int64
	if err := svc.repo.db.Model(&Claim{}).Where("user_id = ? AND rejected_at IS NULL", userID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return ErrClaimPending
	}
	return nil
}

func (svc *Service) MyStore(userID uuid.UUID) (*MyStoreResponse, error) {
	res := &MyStoreResponse{}
	var st Store
	err := withImage(svc.repo.db).Where("owner_id = ?", userID).Take(&st).Error
	if err == nil {
		res.Store, res.OwnerCreated = toResponse(&st), st.OwnerCreated
		return res, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	claims, err := svc.claims(svc.repo.db.Where("store_claims.user_id = ?", userID))
	if err != nil {
		return nil, err
	}
	if len(claims) > 0 {
		res.Claim = &claims[0]
	}
	return res, nil
}

func (svc *Service) CreateMyStore(userID uuid.UUID, req *CreateRequest) (*Response, error) {
	if err := svc.requireFreeSeller(userID); err != nil {
		return nil, err
	}
	req.PlaceID = nil // place_id là mã quán bên ngoài do admin nhập
	st := newStore(req, &userID)
	st.OwnerID, st.OwnerCreated = &userID, true
	// yêu cầu nhận quán bị từ chối (nếu có) không còn ý nghĩa khi đã có quán
	if err := svc.repo.db.Where("user_id = ?", userID).Delete(&Claim{}).Error; err != nil {
		return nil, err
	}
	if err := svc.repo.Create(st); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) { // 2 request tạo quán cùng lúc
			return nil, ErrAlreadyOwner
		}
		return nil, err
	}
	return toResponse(st), nil
}

// LeaveStore: quán chủ tự tạo thì xoá hẳn (deleted = true), quán nhận từ dữ liệu có sẵn thì chỉ gỡ chủ.
// Quán đang bị admin ẩn thì không bỏ được: bỏ rồi tạo lại là hiện ngay với điểm trắng.
// ponytail: xoá cả tài khoản rồi đăng ký lại vẫn né được. Bị lạm dụng thì cho quán tự tạo chờ admin duyệt.
func (svc *Service) LeaveStore(storeID uint) (deleted bool, err error) {
	st, err := svc.findStore(storeID)
	if err != nil {
		return false, err
	}
	if st.HiddenAt != nil {
		return false, ErrStoreHidden
	}
	if st.OwnerCreated {
		return true, svc.DeleteStore(storeID)
	}
	return false, svc.repo.db.Model(&Store{}).Where("store_id = ?", storeID).Update("owner_id", nil).Error
}

// ReleaseOwner: tài khoản bị xoá (xoá mềm, khoá ngoại không tự chạy) thì quán của họ thành quán không chủ,
// vẫn hiện trên bản đồ, chủ khác nhận được; yêu cầu nhận quán đang chờ bị huỷ.
func ReleaseOwner(db *gorm.DB, userID uuid.UUID) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Store{}).Where("owner_id = ?", userID).
			Updates(map[string]any{"owner_id": nil, "owner_created": false}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", userID).Delete(&Claim{}).Error
	})
}

// MyStore: GET /users/me/store
func (h *Handler) MyStore(c *gin.Context) {
	userID, _ := middleware.UserID(c)
	res, err := h.svc.MyStore(userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// CreateMyStore: POST /users/me/store (role seller), ảnh lấy từ POST /uploads
func (h *Handler) CreateMyStore(c *gin.Context) {
	userID, _ := middleware.UserID(c)
	var req CreateRequest
	if !bindCreate(c, &req) {
		return
	}
	if !h.images.RequireOwned(c, req.ImageURLs) {
		return
	}
	res, err := h.svc.CreateMyStore(userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// LeaveStore: DELETE /users/me/store. 204 = đã xoá quán (routes xoá luôn đánh giá trong MongoDB),
// 200 {"store_deleted": false} = chỉ gỡ chủ, quán và đánh giá vẫn còn.
func (h *Handler) LeaveStore(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	deleted, err := h.svc.LeaveStore(id)
	if err != nil {
		respondError(c, err)
		return
	}
	if deleted {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, gin.H{"store_deleted": false})
}
