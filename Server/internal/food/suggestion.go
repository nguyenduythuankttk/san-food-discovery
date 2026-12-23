package food

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
)

// Gợi ý món từ người dùng: món chưa có trong danh mục. Các gợi ý cùng Key (tên bỏ dấu, vd "Bún chả" và "bun cha")
// gom thành 1 hàng; mỗi người chỉ tính 1 lần cho mỗi món (unique user_id + name_key).
// Admin duyệt = tạo món bằng POST /admin/foods như bình thường rồi xoá cả nhóm; không đụng tới model AI.
type Suggestion struct {
	SuggestionID uint             `gorm:"primaryKey" json:"suggestion_id"`
	UserID       uuid.UUID        `gorm:"type:char(36);not null;uniqueIndex:idx_food_suggestion_user_key" json:"user_id"`
	Key          string           `gorm:"column:name_key;type:varchar(255);not null;uniqueIndex:idx_food_suggestion_user_key;index" json:"key"`
	Name         string           `gorm:"type:varchar(255);not null" json:"name"`
	Description  *string          `gorm:"type:text" json:"description"`
	Images       jsonlist.Strings `gorm:"type:text" json:"images"`
	CreatedAt    time.Time        `json:"created_at"`
	User         user.User        `gorm:"constraint:OnDelete:CASCADE" json:"-"`
}

func (Suggestion) TableName() string { return "food_suggestions" }

// SuggestionGroup: 1 hàng của bảng gợi ý. Name = tên người gợi ý đầu tiên gõ; Items chỉ có ở API admin.
type SuggestionGroup struct {
	Key     string       `json:"key"`
	Name    string       `json:"name"`
	Count   int          `json:"count"`
	Mine    bool         `json:"mine"`
	FirstAt time.Time    `json:"first_at"`
	LastAt  time.Time    `json:"last_at"`
	Items   []Suggestion `json:"items,omitempty"`
}

type SuggestRequest struct {
	Name        string   `json:"name" binding:"required,max=255"`
	Description *string  `json:"description" binding:"omitempty,max=2000"`
	ImageURLs   []string `json:"image_urls" binding:"omitempty,max=5,dive,max=512,url"`
}

var (
	ErrSuggestionNotFound = errors.New("suggestion not found")
	ErrFoodExists         = errors.New("food already exists")
	ErrSuggestionName     = errors.New("name must contain letters or digits")
)

// SuggestionKey: viết thường, bỏ dấu, đ -> d, ký tự khác chữ/số thành "_" (cùng dạng label: "Bún bò Huế" -> "bun_bo_hue").
func SuggestionKey(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range norm.NFD.String(strings.ToLower(name)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r == 'đ' {
			r = 'd'
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('_')
		}
		gap = false
		b.WriteRune(r)
	}
	return b.String()
}

// foodExists: đã có món cùng label hoặc cùng tên bỏ dấu.
// ponytail: đọc cả bảng foods (vài chục món); thêm cột tên bỏ dấu có index khi danh mục lên hàng nghìn món
func (svc *Service) foodExists(key string) (bool, error) {
	var foods []Food
	if err := svc.repo.db.Select("name", "label").Find(&foods).Error; err != nil {
		return false, err
	}
	for _, f := range foods {
		if f.Label == key || SuggestionKey(f.Name) == key {
			return true, nil
		}
	}
	return false, nil
}

// Suggest thêm 1 phiếu cho món; người này đã gợi ý món cùng Key thì không thêm (created = false).
func (svc *Service) Suggest(userID uuid.UUID, req *SuggestRequest) (group *SuggestionGroup, created bool, err error) {
	name := strings.TrimSpace(req.Name)
	key := SuggestionKey(name)
	if key == "" {
		return nil, false, ErrSuggestionName
	}
	if exists, err := svc.foodExists(key); err != nil || exists {
		if err == nil {
			err = ErrFoodExists
		}
		return nil, false, err
	}
	s := &Suggestion{UserID: userID, Key: key, Name: name, Description: nullable(req.Description), Images: req.ImageURLs}
	res := svc.repo.db.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(s)
	if res.Error != nil {
		return nil, false, res.Error
	}
	groups, err := svc.groups(svc.repo.db.Where("name_key = ?", key), userID, false)
	if err != nil || len(groups) == 0 {
		return nil, false, err
	}
	return &groups[0], res.RowsAffected == 1, nil
}

func (svc *Service) SuggestionGroups(me uuid.UUID, withItems bool) ([]SuggestionGroup, error) {
	return svc.groups(svc.repo.db, me, withItems)
}

// groups gom gợi ý theo Key, nhiều người gợi ý trước, cùng số thì nhóm mới có phiếu trước.
// ponytail: gom trong Go, không phân trang; chuyển sang GROUP BY khi bảng lên hàng chục nghìn dòng
func (svc *Service) groups(q *gorm.DB, me uuid.UUID, withItems bool) ([]SuggestionGroup, error) {
	var rows []Suggestion
	// tài khoản đã xoá (xoá mềm nên khoá ngoại CASCADE không chạy): phiếu của họ không còn được đếm
	active := svc.repo.db.Model(&user.User{}).Select("user_id")
	if err := q.Where("user_id IN (?)", active).Order("created_at, suggestion_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := []SuggestionGroup{}
	at := map[string]int{}
	for _, s := range rows {
		i, ok := at[s.Key]
		if !ok {
			i = len(out)
			at[s.Key] = i
			out = append(out, SuggestionGroup{Key: s.Key, Name: s.Name, FirstAt: s.CreatedAt})
		}
		g := &out[i]
		g.Count++
		g.LastAt = s.CreatedAt
		g.Mine = g.Mine || s.UserID == me
		if withItems {
			g.Items = append(g.Items, s)
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Count != out[b].Count {
			return out[a].Count > out[b].Count
		}
		return out[a].LastAt.After(out[b].LastAt)
	})
	return out, nil
}

// DeleteSuggestionGroup xoá mọi phiếu của 1 món (admin đã thêm món hoặc bỏ qua).
func (svc *Service) DeleteSuggestionGroup(key string) error {
	res := svc.repo.db.Where("name_key = ?", key).Delete(&Suggestion{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrSuggestionNotFound
	}
	return res.Error
}

func nullable(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	v := strings.TrimSpace(*s)
	return &v
}

// SuggestFood: POST /food-suggestions; 201 = phiếu mới, 200 = người này đã gợi ý món này rồi. Ảnh lấy từ POST /uploads.
func (h *Handler) SuggestFood(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var req SuggestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if !h.images.RequireOwned(c, req.ImageURLs) {
		return
	}
	g, created, err := h.svc.Suggest(userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, g)
}

// ListFoodSuggestions: GET /food-suggestions (người dùng), không có Items để không lộ ai gợi ý gì
func (h *Handler) ListFoodSuggestions(c *gin.Context) {
	me, _ := middleware.UserID(c)
	res, err := h.svc.SuggestionGroups(me, false)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// AdminListFoodSuggestions: GET /admin/food-suggestions, kèm từng phiếu (người gợi ý, mô tả, ảnh)
func (h *Handler) AdminListFoodSuggestions(c *gin.Context) {
	res, err := h.svc.SuggestionGroups(uuid.Nil, true)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// DeleteFoodSuggestions: DELETE /admin/food-suggestions/:key
func (h *Handler) DeleteFoodSuggestions(c *gin.Context) {
	if err := h.svc.DeleteSuggestionGroup(c.Param("key")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
