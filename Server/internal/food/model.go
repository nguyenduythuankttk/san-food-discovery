package food

import (
	"time"

	"github.com/google/uuid"
)

type Food struct {
	FoodID       uint     `gorm:"primaryKey"`
	Name         string   `gorm:"type:varchar(255);not null" validate:"required,max=255"`
	Label        string   `gorm:"type:varchar(255);not null;uniqueIndex" validate:"required,max=255"`
	SearchKey    []string `gorm:"type:json;serializer:json"`
	Description  *string  `gorm:"type:text"`
	Region       *string  `gorm:"type:varchar(10)"`       // bac | trung | nam
	Vegetarian   *string  `gorm:"type:varchar(10)"`       // yes | no | depends
	Topic        *string  `gorm:"type:varchar(20)"`       // chủ đề (topic.go), để tìm "ăn vặt" dọc đường
	NotDish      bool     `gorm:"not null;default:false"` // nhóm để dạy AI (vd đồ điện tử), không phải món: ẩn với khách, quét ra thì "Chưa rõ"
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Images       []FoodImage       `gorm:"foreignKey:FoodID;references:FoodID;constraint:OnDelete:CASCADE"`
	Variants     []FoodVariant     `gorm:"foreignKey:FoodID;references:FoodID;constraint:OnDelete:CASCADE"`
	Translations []FoodTranslation `gorm:"foreignKey:FoodID;references:FoodID;constraint:OnDelete:CASCADE"`
	Allergens    []FoodAllergen    `gorm:"foreignKey:FoodID;references:FoodID;constraint:OnDelete:CASCADE"`
}

type Size struct {
	Code      string `gorm:"type:varchar(10);primaryKey" json:"code"`
	Name      string `gorm:"type:varchar(50);not null" json:"name"`
	SortOrder int    `gorm:"not null;default:0" json:"sort_order"`
}

type FoodVariant struct {
	FoodID   uint   `gorm:"primaryKey"`
	SizeCode string `gorm:"column:size;type:varchar(10);primaryKey"`
	Size     Size   `gorm:"foreignKey:SizeCode;references:Code" json:"-"`
}

type FoodImage struct {
	ImageID    uint       `gorm:"primaryKey"`
	FoodID     uint       `gorm:"not null;index"`
	UploaderID *uuid.UUID `gorm:"type:char(36);index"`
	URL        string     `gorm:"type:varchar(512);not null" validate:"required,url"`
	IsCover    bool       `gorm:"not null;default:false"`
	SortOrder  int        `gorm:"not null;default:0"`
	CreatedAt  time.Time
}
