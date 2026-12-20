package scan

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Create lưu scan và toàn bộ ScanResults (GORM tự insert association)
func (r *Repository) Create(s *Scan) error {
	return r.db.Create(s).Error
}

// preloadResults: "rank" là từ khoá của MySQL 8+, phải để GORM tự quote tên cột
func preloadResults(db *gorm.DB) *gorm.DB {
	return db.Preload("ScanResults", func(tx *gorm.DB) *gorm.DB {
		return tx.Order(clause.OrderByColumn{Column: clause.Column{Name: "rank"}})
	})
}

// visible: user chỉ xem scan của chính mình (lượt quét kiosk thì sau khi quét QR nhận về)
func visible(db *gorm.DB, userID uuid.UUID) *gorm.DB {
	return db.Where("scans.user_id = ?", userID)
}

func (r *Repository) FindByClaimCode(code string) (*Scan, error) {
	var s Scan
	if err := preloadResults(r.db).Where("claim_code = ?", code).First(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

// Claim gán scan chưa ai nhận cho user; false = người khác vừa nhận trước (không ghi đè)
func (r *Repository) Claim(id uint, userID uuid.UUID) (bool, error) {
	res := r.db.Model(&Scan{}).Where("scan_id = ? AND user_id IS NULL", id).Update("user_id", userID)
	return res.RowsAffected == 1, res.Error
}

func (r *Repository) FindVisible(id uint, userID uuid.UUID) (*Scan, error) {
	var s Scan
	if err := visible(preloadResults(r.db), userID).First(&s, id).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

// List: scan user xem được; userID = nil thì mọi scan (web admin, GET /admin/scans)
func (r *Repository) List(userID *uuid.UUID, deviceID *uint, offset, limit int) ([]Scan, int64, error) {
	// tạo query mới mỗi lần dùng: gọi Count rồi dùng lại cùng 1 *gorm.DB cho Find sẽ bị dính điều kiện
	filter := func() *gorm.DB {
		tx := r.db.Model(&Scan{})
		if userID != nil {
			tx = visible(tx, *userID)
		}
		if deviceID != nil {
			tx = tx.Where("scans.device_id = ?", *deviceID)
		}
		return tx
	}
	var total int64
	if err := filter().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var scans []Scan
	err := preloadResults(filter()).Order("scans.created_at DESC").
		Offset(offset).Limit(limit).Find(&scans).Error
	return scans, total, err
}

// FirstByDeviceBetween: scan đầu tiên thiết bị lưu trong [from, to]; không có thì nil (máy quét hỏi trạng thái)
func (r *Repository) FirstByDeviceBetween(deviceID uint, from, to time.Time) (*Scan, error) {
	var s []Scan
	err := preloadResults(r.db).Where("device_id = ? AND created_at BETWEEN ? AND ?", deviceID, from, to).
		Order("created_at").Limit(1).Find(&s).Error
	if err != nil || len(s) == 0 {
		return nil, err
	}
	return &s[0], nil
}

func (r *Repository) Confirm(id, foodID uint) error {
	return r.db.Model(&Scan{}).Where("scan_id = ?", id).Updates(map[string]any{
		"confirmed_food_id": foodID,
		"confirmed_at":      time.Now(),
	}).Error
}
