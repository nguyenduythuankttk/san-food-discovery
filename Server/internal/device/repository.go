package device

import (
	"github.com/nguyenduythuankttk/PBL4/server/pkg/like"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(d *Device) error {
	return r.db.Create(d).Error
}

func (r *Repository) FindByID(id uint) (*Device, error) {
	var d Device
	if err := r.db.First(&d, id).Error; err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Repository) FindByKeyHash(hash string) (*Device, error) {
	var d Device
	if err := r.db.Where("key_hash = ?", hash).First(&d).Error; err != nil {
		return nil, err
	}
	return &d, nil
}

// ListByUser: thiết bị user sở hữu
func (r *Repository) ListByUser(userID uuid.UUID) ([]Device, error) {
	var devices []Device
	err := r.db.Where("owner_id = ?", userID).Order("created_at DESC").Find(&devices).Error
	return devices, err
}

// ListAll chỉ được dùng bởi API quản trị; tìm tên hoặc ID chính xác (có thể nhập #ID).
func (r *Repository) ListAll(q string, offset, limit int) ([]Device, int64, error) {
	filter := func() *gorm.DB {
		tx := r.db.Model(&Device{})
		if q = strings.TrimSpace(q); q != "" {
			if id, err := strconv.ParseUint(strings.TrimPrefix(q, "#"), 10, 64); err == nil {
				tx = tx.Where("name LIKE ? ESCAPE '!' OR device_id = ?", like.Contains(q), id)
			} else {
				tx = tx.Where("name LIKE ? ESCAPE '!'", like.Contains(q))
			}
		}
		return tx
	}
	var total int64
	if err := filter().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []Device
	err := filter().Order("device_id DESC").Offset(offset).Limit(limit).Find(&items).Error
	return items, total, err
}

// Không ghi đè key hay last_seen_at khi admin sửa thông tin.
func (r *Repository) UpdateDetails(d *Device, req *UpdateRequest) error {
	values := map[string]any{}
	if req.Name != nil {
		values["name"] = d.Name
	}
	if req.Latitude != nil {
		values["latitude"] = d.Latitude
	}
	if req.Longitude != nil {
		values["longitude"] = d.Longitude
	}
	if req.Enabled != nil {
		values["disabled"] = !*req.Enabled
	}
	return r.db.Model(&Device{}).Where("device_id = ?", d.DeviceID).Updates(values).Error
}

func (r *Repository) Delete(id uint) error {
	return r.db.Delete(&Device{}, id).Error
}

// SetKey thay hash device key. Xoá luôn lan_ip: IP đó có thể do người giữ key cũ báo lên
// (vd trỏ app sang thiết bị khác trong mạng); ESP32 nạp key mới sẽ báo lại IP thật trong vòng 60 giây.
func (r *Repository) SetKey(id uint, keyHash string) error {
	res := r.db.Model(&Device{}).Where("device_id = ?", id).Updates(map[string]any{
		"key_hash": keyHash,
		"lan_ip":   nil,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDeviceNotFound
	}
	return nil
}

func (r *Repository) Touch(id uint) error {
	return r.db.Model(&Device{}).Where("device_id = ?", id).
		UpdateColumn("last_seen_at", time.Now()).Error
}

func (r *Repository) SetLanIP(id uint, ip string) error {
	return r.db.Model(&Device{}).Where("device_id = ?", id).
		UpdateColumn("lan_ip", ip).Error
}
