package recommend

import (
	"context"
	"log"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/geo"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/vietmap"
)

const (
	maxTripM      = 100_000 // xa hơn thì đi vài tiếng, không còn là "tiện đường"
	dishesPerItem = 3
)

// RouteFunc: hỏi đường đi thật. Lỗi trả về được ghi nhật ký, không được chứa điểm đi, điểm đến.
type RouteFunc func(ctx context.Context, from, to geo.Point) (*vietmap.Route, error)

type AlongHandler struct {
	db     *gorm.DB
	stores *store.Service
	route  RouteFunc
}

// NewAlongHandler: route nil (chưa có khoá Vietmap) thì luôn tính theo đường thẳng
func NewAlongHandler(db *gorm.DB, route RouteFunc) *AlongHandler {
	return &AlongHandler{db, store.NewService(store.NewRepository(db)), route}
}

type Place struct {
	Lat *float64 `json:"lat" binding:"required,latitude"`
	Lng *float64 `json:"lng" binding:"required,longitude"`
}

type AlongQuery struct {
	From    *Place  `json:"from" binding:"required"`
	To      *Place  `json:"to" binding:"required"`
	Topic   string  `json:"topic" binding:"omitempty,oneof=an_vat bun_pho_mi com_xoi_chao banh"`
	FoodID  uint    `json:"food_id"`
	RadiusM float64 `json:"radius_m" binding:"min=50,max=1000"`
	OpenNow bool    `json:"open_now"`
	Limit   int     `json:"limit" binding:"min=1,max=50"`
}

type RouteInfo struct {
	Source    string `json:"source"`     // vietmap | straight (chưa có khoá hoặc Vietmap lỗi: nối thẳng 2 điểm)
	DistanceM int    `json:"distance_m"` // straight: khoảng cách chim bay
	DurationS int    `json:"duration_s"` // đi xe máy; straight: 0
	Polyline  string `json:"polyline"`   // mã hoá kiểu Google, 5 số lẻ; straight: rỗng
}

type AlongItem struct {
	store.AlongResponse
	Foods []*food.Brief `json:"foods"` // món đang bán, khớp bộ lọc, tối đa 3
}

type AlongResponse struct {
	Route RouteInfo   `json:"route"`
	Total int         `json:"total"` // số quán hợp trên cả đường; hơn số items là các quán gặp sau bị cắt ở limit
	Items []AlongItem `json:"items"`
}

// POST /stores/along-route (đăng nhập): quán gặp trên đường từ A đến B, lọc theo món hoặc chủ đề. Điểm đi, điểm đến nằm trong
// body, không lưu và không ghi nhật ký; có khoá thì gửi sang Vietmap để hỏi đường, không kèm tài khoản.
func (h *AlongHandler) Along(c *gin.Context) {
	q := AlongQuery{RadiusM: 300, Limit: 30}
	if err := c.ShouldBindJSON(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	from, to := geo.Point{Lat: *q.From.Lat, Lng: *q.From.Lng}, geo.Point{Lat: *q.To.Lat, Lng: *q.To.Lng}
	straight := geo.DistanceM(from.Lat, from.Lng, to.Lat, to.Lng)
	if straight > maxTripM {
		c.JSON(http.StatusBadRequest, gin.H{"error": "route too long (max 100 km)"})
		return
	}
	ctx := c.Request.Context()
	info, points := RouteInfo{Source: "straight", DistanceM: int(math.Round(straight))}, []geo.Point{from, to}
	if h.route != nil {
		r, err := h.route(ctx, from, to)
		switch {
		case ctx.Err() != nil: // khách bỏ ngang, không còn ai đọc kết quả
			return
		case err != nil:
			log.Printf("along-route: tinh theo duong thang vi %v", err)
		default:
			info, points = RouteInfo{"vietmap", r.DistanceM, r.DurationS, r.Polyline}, r.Points
		}
	}
	stores, err := h.stores.Along(geo.NewLine(points), q.RadiusM)
	if err != nil {
		internal(c, err)
		return
	}
	dishes, err := h.dishes(ctx, stores, q)
	if err != nil {
		internal(c, err)
		return
	}
	res := AlongResponse{Route: info, Items: []AlongItem{}}
	for _, st := range stores {
		foods := dishes[st.StoreID]
		if len(foods) == 0 && (q.FoodID != 0 || q.Topic != "") || q.OpenNow && !st.IsOpen {
			continue
		}
		if res.Total++; res.Total > q.Limit {
			continue // chỉ đếm, để client nói còn quán ở đoạn sau
		}
		res.Items = append(res.Items, AlongItem{st, append([]*food.Brief{}, foods[:min(len(foods), dishesPerItem)]...)})
	}
	c.JSON(http.StatusOK, res)
}

// dishes: món đang bán của từng quán, đúng món hoặc chủ đề khách chọn
func (h *AlongHandler) dishes(ctx context.Context, stores []store.AlongResponse, q AlongQuery) (map[uint][]*food.Brief, error) {
	ids := make([]uint, len(stores))
	for i, st := range stores {
		ids[i] = st.StoreID
	}
	db := h.db.WithContext(ctx)
	tx := db.Table("menus").Select("DISTINCT menus.store_id, menus.food_id").Joins("JOIN foods ON foods.food_id = menus.food_id").
		Where("menus.store_id IN ? AND menus.is_available = ? AND foods.not_dish = ?", ids, true, false)
	if q.FoodID != 0 {
		tx = tx.Where("menus.food_id = ?", q.FoodID)
	}
	if q.Topic != "" {
		tx = tx.Where("foods.topic = ?", q.Topic)
	}
	var rows []struct{ StoreID, FoodID uint }
	if err := tx.Order("menus.store_id, menus.food_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	foodIDs := make([]uint, len(rows))
	for i, row := range rows {
		foodIDs[i] = row.FoodID
	}
	var foods []food.Food
	if err := db.Preload("Translations").Preload("Allergens").Where("food_id IN ?", foodIDs).Find(&foods).Error; err != nil {
		return nil, err
	}
	brief := map[uint]*food.Brief{}
	for i := range foods {
		brief[foods[i].FoodID] = foods[i].Brief()
	}
	out := map[uint][]*food.Brief{}
	for _, row := range rows {
		out[row.StoreID] = append(out[row.StoreID], brief[row.FoodID])
	}
	return out, nil
}
