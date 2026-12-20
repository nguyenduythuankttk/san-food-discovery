package store

import (
	"errors"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/like"
	"gorm.io/gorm"
)

type Reponsitory struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Reponsitory {
	return &Reponsitory{db: db}
}
func withImage(db *gorm.DB) *gorm.DB {
	return db.Preload("Images", func(tx *gorm.DB) *gorm.DB {
		return tx.Order("is_cover DESC,sort_order")
	})
}
func (r *Reponsitory) Create(str *Store) error {
	return r.db.Create(str).Error
}

// visible: quán không bị ẩn vì điểm thấp (mọi danh sách công khai)
func visible(tx *gorm.DB) *gorm.DB { return tx.Where("hidden_at IS NULL") }

// filter: hidden = nil chỉ quán đang hiện (công khai); admin truyền false = mọi quán, true = chỉ quán bị ẩn
func (r *Reponsitory) filter(q string, hidden *bool, foodIDs ...uint) *gorm.DB {
	tx := r.db.Model(&Store{})
	if len(foodIDs) > 0 && foodIDs[0] != 0 {
		tx = tx.Where("store_id IN (?)", r.db.Table("menus").Select("store_id").Where("food_id = ?", foodIDs[0]))
	}
	switch {
	case hidden == nil:
		tx = visible(tx)
	case *hidden:
		tx = tx.Where("hidden_at IS NOT NULL")
	}
	if q != "" {
		p := like.Contains(q)
		tx = tx.Where("name LIKE ? ESCAPE '!' or address LIKE ? ESCAPE '!'", p, p)
	}
	return tx
}
func (r *Reponsitory) FindByID(id uint) (*Store, error) {
	var st Store
	if err := withImage(r.db).First(&st, id).Error; err != nil {
		return nil, err
	}
	return &st, nil
}
func (r *Reponsitory) List(q string, hidden *bool, offset int, limit int, foodIDs ...uint) ([]Store, int64, error) {
	var total int64
	if err := r.filter(q, hidden, foodIDs...).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var stores []Store
	tx := r.filter(q, hidden, foodIDs...)
	if len(foodIDs) > 0 && foodIDs[0] != 0 {
		// Giữ quán đã hết món trong kết quả. Chỉ cần một cỡ còn bán để đánh dấu còn món.
		tx = tx.Select("stores.*, EXISTS (SELECT 1 FROM menus m WHERE m.store_id = stores.store_id AND m.food_id = ? AND m.is_available = ?) AS food_available", foodIDs[0], true)
	}
	err := withImage(tx).Order("store_id").Offset(offset).Limit(limit).Find(&stores).Error
	return stores, total, err
}

// Nearby: mọi quán, hoặc chỉ quán có món foodID trong menu khi foodID != 0 (không xét is_available:
// người dùng đang cầm món trên tay). Quán có nhiều size của món vẫn 1 dòng.
func (r *Reponsitory) Nearby(foodID uint) ([]Store, error) {
	tx := visible(r.db.Model(&Store{}))
	if foodID != 0 {
		tx = tx.Where("store_id IN (?)", r.db.Table("menus").Select("store_id").Where("food_id = ?", foodID))
	}
	var stores []Store
	err := withImage(tx).Order("store_id").Find(&stores).Error
	return stores, err
}

// Update ghi thông tin quán; chủ quán, trạng thái ẩn, điểm do chỗ khác ghi riêng nên không ghi đè
// (tool quét ẩn quán đúng lúc chủ quán đang sửa thì quán vẫn bị ẩn).
func (r *Reponsitory) Update(st *Store) error {
	return r.db.Omit("Images", "Rating", "RatingCount", "OwnerID", "OwnerCreated", "HiddenAt", "ScanExemptUntil").Save(st).Error
}

func (r *Reponsitory) StoreExist(id uint) (bool, error) {
	var n int64
	err := r.db.Model(Store{}).Where("store_id = ?", id).Count(&n).Error
	return n > 0, err
}
func (r *Reponsitory) ImageStats(id uint) (count int64, maxSort int64, err error) {
	var s struct {
		Count   int64
		MaxSort int64
	}
	err = r.db.Model(&StoreImage{}).Select("COUNT(*) AS count, COALESCE(MAX(sort_order), -1) AS max_sort").Where("store_id = ?", id).Scan(&s).Error
	return s.Count, s.MaxSort, err
}

func (r *Reponsitory) CreateImage(images []StoreImage) error {
	return r.db.Save(&images).Error

}
func (r *Reponsitory) ListImage(storeID uint) ([]StoreImage, error) {
	var storeimg []StoreImage
	err := r.db.Where("store_id = ?", storeID).Order("is_cover DESC,sort_order").Find(&storeimg).Error
	return storeimg, err
}
func (r *Reponsitory) DeleteStore(storeID uint) error {
	var res = r.db.Delete(&Store{}, storeID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func (r *Reponsitory) DeleteImage(storeID, imageID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var img StoreImage
		if err := tx.Where("store_id = ? AND image_id = ?", storeID, imageID).First(&img).Error; err != nil {
			return err
		}
		if err := tx.Delete(&img).Error; err != nil {
			return err
		}
		if !img.IsCover {
			return nil
		}
		var next StoreImage
		err := tx.Where("store_id = ?", storeID).Order("sort_order").First(&next).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return tx.Model(&next).Update("is_cover", true).Error
	})
}

func (r *Reponsitory) SetQRToken(id uint, token string) error {
	return r.db.Model(&Store{}).Where("store_id = ?", id).Update("qr_token", token).Error
}
