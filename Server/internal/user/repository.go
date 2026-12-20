package user

import (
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

func (r *Repository) Create(u *User) error {
	return r.db.Create(u).Error
}

func (r *Repository) Delete(id uuid.UUID) error {
	result := r.db.Delete(&User{}, "user_id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func (r *Repository) FindByID(id uuid.UUID) (*User, error) {
	var u User
	if err := r.db.First(&u, "user_id = ?", id).Error; err != nil {
		return nil, err
	}
	return &u, nil
}
func (r *Repository) FindByEmail(email string) (*User, error) {
	var u User
	if err := r.db.First(&u, "email = ?", email).Error; err != nil {
		return nil, err
	}
	return &u, nil
}
func (r *Repository) EmailTaken(email string, exceptID uuid.UUID) (bool, error) {
	var n int64
	err := r.db.Unscoped().Model(&User{}).Where("email = ? AND user_id <> ?", email, exceptID).Count(&n).Error
	return n > 0, err
}
func (r *Repository) PhoneTaken(phone string, exceptID uuid.UUID) (bool, error) {
	var n int64
	err := r.db.Unscoped().Model(&User{}).Where("phone = ? AND user_id <> ?", phone, exceptID).Count(&n).Error
	return n > 0, err
}
func (r *Repository) Update(u *User) error {
	// Profile edits must not overwrite a concurrent password/token/role change.
	return r.db.Model(&User{}).Where("user_id = ?", u.UserID).
		Updates(map[string]any{"user_name": u.UserName, "avatar": u.Avatar}).Error
}

// SetEmail đổi email sau khi chủ tài khoản đã nhập đúng OTP gửi tới email mới (verifiedAt = lúc nhập đúng).
// Chỉ ghi 2 cột này, không Save cả dòng: tránh ghi đè thay đổi khác vừa diễn ra song song.
func (r *Repository) SetEmail(id uuid.UUID, email string, verifiedAt time.Time) error {
	res := r.db.Model(&User{}).Where("user_id = ?", id).
		Updates(map[string]any{"email": email, "email_verified_at": verifiedAt})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// SetPhone: chỉ ghi 1 cột (như SetEmail), gọi sau khi chủ tài khoản đã nhập đúng OTP.
func (r *Repository) SetPhone(id uuid.UUID, phone string) error {
	return r.setColumn(id, "phone", phone)
}

func (r *Repository) SetRole(id uuid.UUID, role string) error {
	return r.setColumn(id, "role", role)
}

// ListByRoles: tài khoản có role thuộc roles, cũ nhất trước
func (r *Repository) ListByRoles(roles ...string) ([]User, error) {
	var users []User
	err := r.db.Where("role IN ?", roles).Order("created_at").Find(&users).Error
	return users, err
}

func (r *Repository) setColumn(id uuid.UUID, col string, v any) error {
	res := r.db.Model(&User{}).Where("user_id = ?", id).Update(col, v)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
