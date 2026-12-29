package food

import "time"

type CreateRequest struct {
	Name        string   `json:"name" binding:"required,max=255"`
	Label       string   `json:"label" binding:"required,max=255"` // lưu mã chuẩn CanonicalLabel: "Tàu hũ" -> "tau_hu"
	SearchKey   []string `json:"search_key" binding:"required,max=255"`
	Description *string  `json:"description"`
	ImageURLs   []string `json:"image_urls" binding:"required,min=1,dive,max=512,url"`
	Sizes       []string `json:"sizes" binding:"required,min=1,unique,dive,required"`
	Region      *string  `json:"region" binding:"omitempty,oneof=bac trung nam"`
	Vegetarian  *string  `json:"vegetarian" binding:"omitempty,oneof=yes no depends"`
	Topic       *string  `json:"topic" binding:"omitempty,oneof=an_vat bun_pho_mi com_xoi_chao banh"` // trống: món gốc tự lấy theo topic.go
	NotDish     bool     `json:"not_dish"`
}

type UpdateRequest struct {
	Name        *string  `json:"name" binding:"omitempty,min=1,max=255"`
	Label       *string  `json:"label" binding:"omitempty,min=1,max=255"` // như CreateRequest.Label
	SearchKey   []string `json:"search_key"`
	Description *string  `json:"description"`
	// "" = xoá về chưa rõ (null); omitempty chỉ bỏ qua con trỏ nil nên oneof phải nhận cả ''
	Region     *string `json:"region" binding:"omitempty,oneof='' bac trung nam"`
	Vegetarian *string `json:"vegetarian" binding:"omitempty,oneof='' yes no depends"`
	Topic      *string `json:"topic" binding:"omitempty,oneof='' an_vat bun_pho_mi com_xoi_chao banh"`
	NotDish    *bool   `json:"not_dish"`
}

// TranslationRequest: PUT /admin/foods/:id/translations/:lang, và từng tiếng trong 1 món của import
type TranslationRequest struct {
	Name        string   `json:"name" binding:"max=255"` // trống -> "translation name required" (không dùng luật required của gin)
	Description *string  `json:"description"`
	Ingredients []string `json:"ingredients" binding:"max=50,dive,max=100"`
	Reviewed    bool     `json:"reviewed"`
}

type TranslationResponse struct {
	FoodID      uint      `json:"food_id"`
	Lang        string    `json:"lang"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Ingredients []string  `json:"ingredients"`
	Reviewed    bool      `json:"reviewed"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// AllergensRequest: PUT /admin/foods/:id/allergens, thay toàn bộ ([] = không có chất dị ứng nào)
type AllergensRequest struct {
	Codes []string `json:"codes" binding:"required"`
}

// ImportItem: 1 món trong POST /admin/foods/import (file i18n/build/foods_import.json), upsert theo label
type ImportItem struct {
	Label        string                        `json:"label" binding:"required,max=255"`
	Region       *string                       `json:"region" binding:"omitempty,oneof=bac trung nam"`
	Vegetarian   *string                       `json:"vegetarian" binding:"omitempty,oneof=yes no depends"`
	Allergens    []string                      `json:"allergens"`
	Translations map[string]TranslationRequest `json:"translations" binding:"dive"`
}

type ImportError struct {
	Index int    `json:"index"`
	Label string `json:"label"`
	Error string `json:"error"`
}

type ImportResponse struct {
	Created int           `json:"created"`
	Updated int           `json:"updated"`
	Skipped int           `json:"skipped"` // món có sẵn, dữ liệu y hệt file
	Errors  []ImportError `json:"errors"`  // món mới tạo nhưng chưa có ảnh: "food has no image"
}

type AddPictureRequest struct {
	URL string `json:"url" binding:"required,max=512,url"`
}
type Response struct {
	FoodID      uint     `json:"food_id" binding:"required"`
	Name        string   `json:"name" binding:"required,max=255"`
	Label       string   `json:"label" binding:"required,max=255"`
	SearchKey   []string `json:"search_key" binding:"required,max=255"`
	Description *string  `json:"description"`
	ImageURLs   []string `json:"images"`
	Sizes       []string `json:"sizes"`

	// Đa ngôn ngữ (N2). name / description ở trên theo tiếng đã chọn, lùi về vi theo từng trường;
	// ?lang=all thì name / description là bản vi và có thêm names, descriptions, reviewed.
	NameVI         string   `json:"name_vi"`
	Lang           string   `json:"lang"` // tiếng của name; khác tiếng đã chọn = chưa có bản dịch
	Region         *string  `json:"region"`
	Vegetarian     *string  `json:"vegetarian"`
	Topic          *string  `json:"topic"`
	Allergens      []string `json:"allergens"`
	Ingredients    any      `json:"ingredients"` // []string; ?lang=all: {"vi":[…],"en":[…]}
	AvailableLangs []string `json:"available_langs"`
	NotDish        bool     `json:"not_dish,omitempty"` // chỉ có khi true: phản hồi của món thật không đổi

	Names        map[string]string  `json:"names,omitempty"`
	Descriptions map[string]*string `json:"descriptions,omitempty"`
	Reviewed     map[string]bool    `json:"reviewed,omitempty"`
}
type ImageResponse struct {
	ImageID   uint   `json:"image_id"`
	URL       string `json:"url"`
	IsCover   bool   `json:"is_cover"`
	SortOrder int    `json:"sort_order"`
}

type ListQuery struct {
	Page int    `form:"page,default=1" binding:"min=1,max=1000000"`
	Size int    `form:"size,default=20" binding:"min=1,max=30"`
	Q    string `form:"q" binding:"max=255"`
	// web admin: món còn thiếu bản dịch (en / ja chưa có) hoặc có ja nhưng chưa duyệt
	Missing string `form:"missing" binding:"omitempty,oneof=en ja ja_unreviewed"`
	// web admin: lấy cả nhóm không phải món ăn (foods.not_dish)
	IncludeNotDish bool `form:"include_not_dish"`
}

type ListResponse struct {
	Items []Response `json:"items"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}
