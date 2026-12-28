package food

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/like"
)

type Reponsitory struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Reponsitory {
	return &Reponsitory{db: db}
}
func (r *Reponsitory) withRelations() *gorm.DB {
	return r.db.Preload("Images", func(tx *gorm.DB) *gorm.DB {
		return tx.Order("is_cover DESC, sort_order")
	}).Preload("Variants", func(tx *gorm.DB) *gorm.DB {
		return tx.Joins("JOIN sizes ON sizes.code = food_variants.size").Order("sizes.sort_order")
	}).Preload("Translations").Preload("Allergens")
}
func (r *Reponsitory) Create(food *Food) error {
	return r.db.Create(food).Error
}

// Update lưu cột của foods và bản vi trong cùng giao dịch (bản vi = foods.name / description)
func (r *Reponsitory) Update(food *Food) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit(clause.Associations).Save(food).Error; err != nil {
			return err
		}
		return syncVI(tx, food)
	})
}

// syncVI ghi foods.name / description vào bản vi (giữ thành phần, ô đã duyệt đang có)
func syncVI(tx *gorm.DB, f *Food) error {
	vi := FoodTranslation{FoodID: f.FoodID, Lang: LangVI, Name: f.Name, Description: f.Description, Reviewed: true}
	return tx.Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"name", "description", "updated_at"})}).
		Create(&vi).Error
}

// SaveTranslation ghi 1 tiếng; tiếng vi thì đổi luôn foods.name / description (cùng giao dịch)
func (r *Reponsitory) SaveTranslation(t *FoodTranslation) error {
	return r.db.Transaction(func(tx *gorm.DB) error { return saveTranslation(tx, t) })
}

func saveTranslation(tx *gorm.DB, t *FoodTranslation) error {
	if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(t).Error; err != nil {
		return err
	}
	if t.Lang != LangVI {
		return nil
	}
	return tx.Model(&Food{}).Where("food_id = ?", t.FoodID).
		Updates(map[string]any{"name": t.Name, "description": t.Description}).Error
}

// ReplaceAllergens thay toàn bộ mã dị ứng của 1 món
func (r *Reponsitory) ReplaceAllergens(foodID uint, codes []string) error {
	return r.db.Transaction(func(tx *gorm.DB) error { return replaceAllergens(tx, foodID, codes) })
}

func replaceAllergens(tx *gorm.DB, foodID uint, codes []string) error {
	if err := tx.Where("food_id = ?", foodID).Delete(&FoodAllergen{}).Error; err != nil {
		return err
	}
	if len(codes) == 0 {
		return nil
	}
	rows := make([]FoodAllergen, len(codes))
	for i, code := range codes {
		rows[i] = FoodAllergen{FoodID: foodID, AllergenCode: code}
	}
	return tx.Create(&rows).Error
}

func (r *Reponsitory) FindByID(foodID uint) (*Food, error) {
	var f Food
	if err := r.withRelations().Where("food_id = ?", foodID).First(&f).Error; err != nil {
		return nil, err
	}
	return &f, nil
}

// FindByName resolves a complete name, never a partial search result. Nhóm không phải món ăn không tính.
func (r *Reponsitory) FindByName(name string) ([]Food, error) {
	var candidates []Food
	if err := r.withRelations().Where("LOWER(TRIM(name)) = LOWER(?) AND not_dish = ?", name, false).Find(&candidates).Error; err != nil {
		return nil, err
	}
	matches := make([]Food, 0, len(candidates))
	for _, candidate := range candidates {
		// MySQL collations may ignore accents; keep distinct Vietnamese names distinct.
		if strings.EqualFold(strings.TrimSpace(candidate.Name), name) {
			matches = append(matches, candidate)
		}
	}
	return matches, nil
}

// List: 1 truy vấn đếm + 1 truy vấn món + 1 truy vấn cho mỗi Preload (ảnh, size, bản dịch, dị ứng) = 6,
// không đổi theo số món trong trang. Tìm q khớp tên mọi tiếng; không dấu nhờ collation MySQL (utf8mb4_0900_ai_ci).
func (r *Reponsitory) List(q, missing string, includeNotDish bool, offset, limit int) ([]Food, int64, error) {
	query := func() *gorm.DB {
		tx := r.withRelations().Model(&Food{})
		if !includeNotDish {
			tx = tx.Where("not_dish = ?", false)
		}
		if q != "" {
			// search_key là cột JSON: CAST sang chuỗi để LIKE theo collation kết nối (không phân biệt hoa thường, dấu) như cột name (SV-FOOD-009)
			p := like.Contains(q)
			tx = tx.Where("name LIKE ? ESCAPE '!' OR label LIKE ? ESCAPE '!' OR CAST(search_key AS CHAR) LIKE ? ESCAPE '!' OR "+
				"food_id IN (SELECT food_id FROM food_translations WHERE name LIKE ? ESCAPE '!')", p, p, p, p)
		}
		switch missing {
		case "en", "ja":
			tx = tx.Where("food_id NOT IN (SELECT food_id FROM food_translations WHERE lang = ?)", missing)
		case "ja_unreviewed":
			tx = tx.Where("food_id IN (SELECT food_id FROM food_translations WHERE lang = 'ja' AND reviewed = ?)", false)
		}
		return tx
	}
	var total int64
	if err := query().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var foods []Food
	err := query().Order("food_id").Offset(offset).Limit(limit).Find(&foods).Error
	return foods, total, err
}

func (r *Reponsitory) Delete(foodID uint) error {
	res := r.db.Delete(&Food{}, foodID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func (r *Reponsitory) DeleteImage(foodID uint, imageID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("food_id").First(&Food{}, foodID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrFoodNotFound // service đổi ErrRecordNotFound còn lại thành "image not found" (SV-FOOD-070)
			}
			return err
		}
		var img FoodImage
		if err := tx.Where("food_id = ? AND image_id = ?", foodID, imageID).First(&img).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&FoodImage{}).Where("food_id = ?", foodID).Count(&count).Error; err != nil {
			return err
		}
		if count <= 1 {
			return ErrLastImage
		}
		if err := tx.Delete(&img).Error; err != nil {
			return err
		}
		if !img.IsCover {
			return nil
		}
		var next FoodImage
		if err := tx.Where("food_id = ?", foodID).Order("sort_order").First(&next).Error; err != nil {
			return err
		}
		return tx.Model(&next).Update("is_cover", true).Error
	})
}
func (r *Reponsitory) FoodExist(foodID uint) (bool, error) {
	var n int64
	err := r.db.Model(&Food{}).Where("food_id = ?", foodID).Count(&n).Error
	return n > 0, err
}

// DishExist: món có thật và là món ăn (không phải nhóm để dạy AI)
func (r *Reponsitory) DishExist(foodID uint) (bool, error) {
	var n int64
	err := r.db.Model(&Food{}).Where("food_id = ? AND not_dish = ?", foodID, false).Count(&n).Error
	return n > 0, err
}
func (r *Reponsitory) ImageStats(foodID uint) (count int64, maxSort int64, err error) {
	var s struct {
		Count   int64
		MaxSort int64
	}
	err = r.db.Model(&FoodImage{}).Select("COUNT(*) AS count, COALESCE(MAX(sort_order), -1) AS max_sort").
		Where("food_id = ?", foodID).Scan(&s).Error
	return s.Count, s.MaxSort, err
}
func (r *Reponsitory) CreateImage(img *FoodImage) error {
	return r.db.Create(img).Error
}
func (r *Reponsitory) ListImages(foodID uint) ([]FoodImage, error) {
	var images []FoodImage
	err := r.db.Where("food_id = ?", foodID).Order("is_cover DESC, sort_order").Find(&images).Error
	return images, err
}
func (r *Reponsitory) ListSizes() ([]Size, error) {
	var sizes []Size
	err := r.db.Order("sort_order").Find(&sizes).Error
	return sizes, err
}

func SeedSizes(db *gorm.DB) error {
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&[]Size{
		{Code: "S", Name: "Nhỏ", SortOrder: 1},
		{Code: "M", Name: "Vừa", SortOrder: 2},
		{Code: "L", Name: "Lớn", SortOrder: 3},
	}).Error
}

// FoodsByCode: mọi món theo mã chuẩn của label (CanonicalLabel), chỉ có food_id, label, name, not_dish. AI trả mã chuẩn, nên scan
// và lượt train so theo mã này: dòng cũ lưu "Tau_Hu" vẫn khớp "tau_hu". Hai dòng cũ cùng mã: giữ dòng lưu đúng mã (món
// so label cũ khớp), không có thì món food_id nhỏ nhất; scan, lượt train, tên món và import chọn cùng 1 món.
// Label không còn chữ / số (mã rỗng) bị bỏ.
// ponytail: đọc cả bảng foods (vài chục món); danh mục lên hàng nghìn món thì lưu mã chuẩn thành cột có index.
func (r *Reponsitory) FoodsByCode() (map[string]Food, error) {
	var foods []Food
	if err := r.db.Select("food_id", "label", "name", "not_dish").Order("food_id").Find(&foods).Error; err != nil {
		return nil, err
	}
	byCode := make(map[string]Food, len(foods))
	for _, f := range foods {
		code := CanonicalLabel(f.Label)
		if prev, taken := byCode[code]; code != "" && (!taken || (prev.Label != code && f.Label == code)) {
			byCode[code] = f
		}
	}
	return byCode, nil
}

// FindByIDs lấy nhiều món kèm bản dịch + dị ứng: 3 query cho mọi số món (module scan cần tên món, đối tượng food)
func (r *Reponsitory) FindByIDs(ids []uint) ([]Food, error) {
	var foods []Food
	if len(ids) == 0 {
		return foods, nil
	}
	err := r.db.Preload("Translations").Preload("Allergens").Where("food_id IN ?", ids).Find(&foods).Error
	return foods, err
}
