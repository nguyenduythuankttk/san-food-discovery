package store

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// Quán có từ lowRatingMinCount đánh giá và điểm dưới lowRatingMax vào hàng chờ của admin (GET /admin/stores?low_rated=true).
// Server KHÔNG tự ẩn: một nhóm tài khoản có thể dìm điểm quán tốt, nên người phải xem rồi mới bấm ẩn hay giữ lại.
// Ẩn = biến mất khỏi bản đồ, tìm kiếm, gợi ý; dữ liệu giữ nguyên nhưng GET /stores/:id trả 404 (admin xem qua
// GET /admin/stores/:id); chủ quán thấy nhãn bị ẩn ở GET /users/me/store.
const (
	lowRatingMax      = 3.5
	lowRatingMinCount = 10
	reopenGrace       = 30 * 24 * time.Hour // admin mở lại hoặc giữ lại thì 30 ngày sau mới vào hàng chờ tiếp
)

func lowRated(tx *gorm.DB) *gorm.DB {
	return visible(tx).Where("rating_count >= ? AND rating < ?", lowRatingMinCount, lowRatingMax).
		Where("scan_exempt_until IS NULL OR scan_exempt_until <= ?", time.Now())
}

func (svc *Service) setHidden(id uint, changes map[string]any) (*Response, error) {
	res := svc.repo.db.Model(&Store{}).Where("store_id = ?", id).Updates(changes)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrStoreNotFound
	}
	return svc.GetStore(id)
}

// AdminList: như ListStore nhưng có quán bị ẩn (hidden=true chỉ lấy quán bị ẩn, low_rated=true hàng chờ quán điểm thấp) và người chủ.
func (svc *Service) AdminList(q AdminListQuery) (*AdminListResponse, error) {
	scope := func(tx *gorm.DB) *gorm.DB { return tx } // mọi quán
	switch {
	case q.LowRated:
		scope = lowRated
	case q.Hidden:
		scope = func(tx *gorm.DB) *gorm.DB { return tx.Where("hidden_at IS NOT NULL") }
	}
	stores, total, err := svc.repo.List(strings.TrimSpace(q.Q), scope, (q.Page-1)*q.Size, q.Size)
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	for _, st := range stores {
		if st.OwnerID != nil {
			ids = append(ids, *st.OwnerID)
		}
	}
	owners := map[uuid.UUID]*Owner{}
	if len(ids) > 0 {
		var users []user.User
		if err := svc.repo.db.Select("user_id", "user_name", "email").Where("user_id IN ?", ids).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, u := range users {
			owners[u.UserID] = &Owner{UserID: u.UserID, Username: u.UserName, Email: u.Email}
		}
	}
	items := make([]AdminResponse, len(stores))
	for i := range stores {
		items[i] = AdminResponse{Response: *toResponse(&stores[i]), HiddenAt: stores[i].HiddenAt}
		if id := stores[i].OwnerID; id != nil {
			items[i].Owner = owners[*id]
		}
	}
	return &AdminListResponse{Items: items, Total: total, Page: q.Page, Size: q.Size}, nil
}

// AdminListStores: GET /admin/stores?q=&page=&size=&hidden=&low_rated=
func (h *Handler) AdminListStores(c *gin.Context) {
	var q AdminListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.AdminList(q)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Hide: POST /admin/stores/:id/hide
func (h *Handler) Hide(c *gin.Context) {
	h.setHidden(c, map[string]any{"hidden_at": time.Now()})
}

// Unhide: POST /admin/stores/:id/unhide. Mở lại quán bị ẩn, hoặc giữ lại quán đang trong hàng chờ.
func (h *Handler) Unhide(c *gin.Context) {
	h.setHidden(c, map[string]any{"hidden_at": nil, "scan_exempt_until": time.Now().Add(reopenGrace)})
}

func (h *Handler) setHidden(c *gin.Context, changes map[string]any) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.setHidden(id, changes)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
