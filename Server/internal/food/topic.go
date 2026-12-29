package food

import (
	"log"

	"gorm.io/gorm"
)

// baseTopics: chủ đề của 30 món gốc, mỗi món 1 chủ đề. Chỉ dùng khi món chưa có chủ đề; admin đổi được ở form món. Thêm chủ đề
// mới thì sửa cả luật oneof ở dto.go, recommend/along.go, ô chọn trên web và chip trong app.
var baseTopics = topicMap(map[string][]string{
	"an_vat": {"banh_beo", "banh_bot_loc", "banh_can", "banh_duc", "banh_khot", "banh_pia", "banh_trang_nuong", "banh_xeo",
		"goi_cuon", "nem_chua"},
	"bun_pho_mi": {"banh_canh", "bun_bo_hue", "bun_dau_mam_tom", "bun_mam", "bun_rieu", "bun_thit_nuong", "cao_lau", "hu_tieu",
		"mi_quang", "pho"},
	"com_xoi_chao": {"ca_kho_to", "canh_chua", "chao_long", "com_tam", "xoi_xeo"},
	"banh":         {"banh_chung", "banh_cuon", "banh_gio", "banh_mi", "banh_tet"},
})

func topicMap(groups map[string][]string) map[string]string {
	out := map[string]string{}
	for topic, labels := range groups {
		for _, label := range labels {
			out[label] = topic
		}
	}
	return out
}

// BeforeCreate: món gốc tạo mới (form admin, nhập file, dữ liệu mẫu) mà không ghi chủ đề thì lấy theo baseTopics
func (f *Food) BeforeCreate(*gorm.DB) error {
	if topic, ok := baseTopics[CanonicalLabel(f.Label)]; ok && f.Topic == nil {
		f.Topic = &topic
	}
	return nil
}

// Migrate tạo / cập nhật các bảng món. Chưa món nào có chủ đề (vừa thêm cột topic, hoặc lần đó bị tắt ngang) thì điền cho các
// món gốc đang có. Điền rồi thì thôi, để admin bỏ trống chủ đề của món nào thì khởi động lại vẫn trống.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&Food{}, &FoodImage{}, &Size{}, &FoodVariant{}, &FoodTranslation{}, &FoodAllergen{}); err != nil {
		return err
	}
	var filled int64
	if err := db.Model(&Food{}).Where("topic IS NOT NULL").Count(&filled).Error; err != nil || filled > 0 {
		return err
	}
	var foods []Food
	if err := db.Select("food_id", "label").Find(&foods).Error; err != nil {
		return err
	}
	n := 0
	err := db.Transaction(func(tx *gorm.DB) error { // đủ cả lượt hoặc không món nào
		for i := range foods {
			topic, ok := baseTopics[CanonicalLabel(foods[i].Label)]
			if !ok {
				continue
			}
			if err := tx.Model(&foods[i]).UpdateColumn("topic", topic).Error; err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err == nil && n > 0 {
		log.Printf("foods: dien chu de cho %d mon goc", n)
	}
	return err
}
