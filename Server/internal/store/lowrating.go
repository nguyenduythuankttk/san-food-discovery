package store

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// Quán có từ lowRatingMinCount đánh giá và điểm dưới lowRatingMax bị ẩn khỏi bản đồ, tìm kiếm, gợi ý.
// Dữ liệu giữ nguyên nhưng GET /stores/:id trả 404 (admin xem qua GET /admin/stores/:id); chủ quán thấy nhãn bị ẩn
// ở GET /users/me/store, admin mở lại trên web.
const (
	lowRatingMax      = 3.5
	lowRatingMinCount = 10
	reopenGrace       = 30 * 24 * time.Hour // admin mở lại thì miễn quét 30 ngày để quán lấy lại điểm
)

// HideLowRated ẩn mọi quán đủ điều kiện (áp cho cả quán admin/seed lẫn quán chủ tự tạo), trả số quán vừa ẩn.
func HideLowRated(db *gorm.DB, now time.Time) (int64, error) {
	res := db.Model(&Store{}).
		Where("hidden_at IS NULL AND rating_count >= ? AND rating < ?", lowRatingMinCount, lowRatingMax).
		Where("scan_exempt_until IS NULL OR scan_exempt_until <= ?", now).
		Update("hidden_at", now)
	return res.RowsAffected, res.Error
}

// nextScan: 3 giờ sáng thứ Hai kế tiếp theo giờ máy chủ.
func nextScan(now time.Time) time.Time {
	days := (int(time.Monday) - int(now.Weekday()) + 7) % 7
	t := time.Date(now.Year(), now.Month(), now.Day()+days, 3, 0, 0, 0, now.Location())
	if !t.After(now) {
		t = t.AddDate(0, 0, 7)
	}
	return t
}

// ScanWeekly chạy HideLowRated mỗi tuần, cmd/api gọi bằng go.
// ponytail: server tắt đúng lúc 3 giờ sáng thứ Hai thì bỏ lượt tuần đó; admin bấm "Quét ngay" trên web.
func ScanWeekly(db *gorm.DB) {
	for {
		time.Sleep(time.Until(nextScan(time.Now())))
		n, err := HideLowRated(db, time.Now())
		if err != nil {
			log.Printf("quet quan diem thap: %v", err)
			continue
		}
		log.Printf("quet quan diem thap: an %d quan", n)
	}
}

// Unhide: admin mở lại quán bị ẩn, miễn quét reopenGrace.
func (svc *Service) Unhide(id uint, now time.Time) (*Response, error) {
	res := svc.repo.db.Model(&Store{}).Where("store_id = ?", id).
		Updates(map[string]any{"hidden_at": nil, "scan_exempt_until": now.Add(reopenGrace)})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrStoreNotFound
	}
	return svc.GetStore(id)
}

// AdminList: như ListStore nhưng có quán bị ẩn (hidden=true chỉ lấy quán bị ẩn) và người chủ.
func (svc *Service) AdminList(q AdminListQuery) (*AdminListResponse, error) {
	stores, total, err := svc.repo.List(strings.TrimSpace(q.Q), &q.Hidden, (q.Page-1)*q.Size, q.Size)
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

// AdminListStores: GET /admin/stores?q=&page=&size=&hidden=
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

// Unhide: POST /admin/stores/:id/unhide
func (h *Handler) Unhide(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.Unhide(id, time.Now())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// HideLowRatedNow: POST /admin/stores/hide-low-rated, chạy tool quét ngay, trả {"hidden": số quán vừa ẩn}
func (h *Handler) HideLowRatedNow(c *gin.Context) {
	n, err := HideLowRated(h.svc.repo.db, time.Now())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"hidden": n})
}
