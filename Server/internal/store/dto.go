package store

import (
	"time"

	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/clock"
)

type CreateRequest struct {
	PlaceID   *string      `json:"place_id"   binding:"omitempty,max=255"`
	Name      string       `json:"name"       binding:"required,max=255"`
	Address   string       `json:"address"    binding:"required,max=255"`
	Phone     *string      `json:"phone"      binding:"omitempty,max=20"`
	ImageURLs []string     `json:"image_urls" binding:"omitempty,max=10,dive,max=512,url"`
	Latitude  *float64     `json:"latitude"   binding:"required,latitude"`
	Longitude *float64     `json:"longitude"  binding:"required,longitude"`
	OpenTime  *clock.Clock `json:"open_time"  binding:"required"`
	CloseTime *clock.Clock `json:"close_time" binding:"required"`
}

type Response struct {
	FoodAvailable *bool `json:"food_available,omitempty"`

	StoreID     uint        `json:"store_id"`
	PlaceID     *string     `json:"place_id"`
	Name        string      `json:"name"`
	Address     string      `json:"address"`
	Phone       *string     `json:"phone"`
	ImageURLs   []string    `json:"images"`
	Latitude    float64     `json:"latitude"`
	Longitude   float64     `json:"longitude"`
	OpenTime    clock.Clock `json:"open_time"`
	CloseTime   clock.Clock `json:"close_time"`
	IsOpen      bool        `json:"is_open"`
	Rating      float64     `json:"rating"`
	RatingCount int         `json:"rating_count"`
	HasOwner    bool        `json:"has_owner"` // false: chủ quán nhận được (POST /stores/:id/claim)
	Hidden      bool        `json:"hidden"`    // bị ẩn vì điểm thấp; danh sách công khai không có quán ẩn
}
type UpdateRequest struct {
	PlaceID   *string      `json:"place_id" binding:"omitempty,max=255"`
	Name      *string      `json:"name" binding:"omitempty,min=1,max=255"`
	Address   *string      `json:"address" binding:"omitempty,min=1,max=255"`
	Phone     *string      `json:"phone" binding:"omitempty,max=20"`
	Latitude  *float64     `json:"latitude" binding:"omitempty,latitude" `
	Longitude *float64     `json:"longitude" binding:"omitempty,longitude"`
	OpenTime  *clock.Clock `json:"open_time"`
	CloseTime *clock.Clock `json:"close_time"`
}
type ListQuery struct {
	FoodID uint   `form:"food_id"`
	Page   int    `form:"page,default=1" binding:"min=1"`
	Size   int    `form:"size,default=20" binding:"min=1,max=30"`
	Q      string `form:"q" binding:"max=255"`
}

// GET /admin/stores: như GET /stores nhưng có cả quán bị ẩn; hidden=true chỉ lấy quán bị ẩn, low_rated=true chỉ lấy quán
// điểm thấp đang chờ admin xem (lowrating.go)
type AdminListQuery struct {
	ListQuery
	Hidden   bool `form:"hidden"`
	LowRated bool `form:"low_rated"`
}

type Owner struct {
	UserID   uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
}

type AdminResponse struct {
	Response
	Owner    *Owner     `json:"owner"`
	HiddenAt *time.Time `json:"hidden_at"`
}

type AdminListResponse struct {
	Items []AdminResponse `json:"items"`
	Total int64           `json:"total"`
	Page  int             `json:"page"`
	Size  int             `json:"size"`
}

type ListResponse struct {
	Items []Response `json:"items"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}

// POST (và GET cũ) /stores/nearby. food_id bỏ trống = mọi quán (ghim Home); có = chỉ quán có món đó trong menu (check-in khi quét món).
type NearbyQuery struct {
	Latitude  *float64 `form:"latitude"  json:"latitude"  binding:"required,latitude"`
	Longitude *float64 `form:"longitude" json:"longitude" binding:"required,longitude"`
	FoodID    uint     `form:"food_id"   json:"food_id"`
	RadiusM   float64  `form:"radius_m"  json:"radius_m"  binding:"min=1,max=5000"`
	Limit     int      `form:"limit"     json:"limit"     binding:"min=1,max=100"`
}

// NearbyResponse: đủ field như GET /stores/:id, thêm khoảng cách (m, làm tròn).
type NearbyResponse struct {
	Response
	DistanceM int `json:"distance_m"`
}

// AlongResponse: quán gần đường đi, AlongM = gặp sau bao nhiêu mét kể từ điểm đi, OffRouteM = cách đường bao nhiêu mét (chim bay).
type AlongResponse struct {
	Response
	AlongM    int `json:"along_m"`
	OffRouteM int `json:"off_route_m"`
}
type ImageResponse struct {
	ImageID   uint   `json:"image_id"`
	URL       string `json:"url"`
	IsCover   bool   `json:"is_cover"`
	SortOrder int    `json:"sort_order"`
}

type AddImagesRequest struct {
	URLs []string `json:"urls" binding:"required,min=1,max=10,dive,max=512,url"`
}
