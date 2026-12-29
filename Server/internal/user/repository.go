package user

import (
	"crypto/sha256"
	"encoding/hex"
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

func (r *Repository) Create(u *User) error {
	return r.db.Create(u).Error
}

// dữ liệu cá nhân nằm ở bảng của module khác: xoá theo tài khoản. Lượt quét giữ lại cho thống kê món nhưng gỡ tên và vị trí.
var erase = []struct{ table, sql string }{
	{"oauth_accounts", "DELETE FROM oauth_accounts WHERE user_id = ?"},
	{"refresh_tokens", "DELETE FROM refresh_tokens WHERE user_id = ?"},
	{"admin_totps", "DELETE FROM admin_totps WHERE user_id = ?"},
	{"favorite_stores", "DELETE FROM favorite_stores WHERE user_id = ?"},
	{"favorite_foods", "DELETE FROM favorite_foods WHERE user_id = ?"},
	{"search_histories", "DELETE FROM search_histories WHERE user_id = ?"},
	{"checkins", "DELETE FROM checkins WHERE user_id = ?"},
	{"store_suggestions", "DELETE FROM store_suggestions WHERE user_id = ?"},
	{"store_claims", "DELETE FROM store_claims WHERE user_id = ?"},
	{"food_suggestions", "DELETE FROM food_suggestions WHERE user_id = ?"},
	{"training_photos", "DELETE FROM training_photos WHERE user_id = ?"},
	{"devices", "DELETE FROM devices WHERE owner_id = ?"},
	{"scans", "UPDATE scans SET user_id = NULL, claim_code = NULL, latitude = NULL, longitude = NULL WHERE user_id = ?"},
}

// Delete xoá mềm và ẩn danh (ASVS 14.2.7): dòng users ở lại để lượt quét, nhật ký quản trị cũ còn trỏ tới 1 mã, nhưng
// không còn email, tên, SĐT, ảnh. Email và SĐT đăng ký lại được. Bài viết, đánh giá (MongoDB) xoá ở routes/user.go.
func (r *Repository) Delete(id uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var u User
		if err := tx.First(&u, "user_id = ?", id).Error; err != nil {
			return err
		}
		return anonymize(tx, &u)
	})
}

func anonymize(tx *gorm.DB, u *User) error {
	set := map[string]any{"user_name": "Người dùng đã xoá", "email": deletedEmail(u), "phone": nil, "avatar": nil,
		"password_hash": nil, "email_verified_at": nil, "token_version": gorm.Expr("token_version + 1")}
	if !u.DeletedAt.Valid {
		set["deleted_at"] = time.Now()
	}
	if err := tx.Unscoped().Model(&User{}).Where("user_id = ?", u.UserID).Updates(set).Error; err != nil {
		return err
	}
	for _, e := range erase {
		if !tx.Migrator().HasTable(e.table) { // test chỉ tạo vài bảng
			continue
		}
		if err := tx.Exec(e.sql, u.UserID).Error; err != nil {
			return err
		}
	}
	return nil
}

const deletedDomain = "@deleted.invalid"

// deletedEmail: chỗ giữ cho cột email (NOT NULL, unique). Tài khoản quản trị giữ bản băm của email để server khởi động lại
// với ADMIN_EMAIL cũ không tạo lại tài khoản vừa xoá (SV-ACC-066); người dùng thường thì không giữ gì.
func deletedEmail(u *User) string {
	if u.Role == "admin" || u.Role == "superadmin" {
		return deletedAdminEmail(u.Email)
	}
	return u.UserID.String() + deletedDomain
}

func deletedAdminEmail(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(email)))
	return hex.EncodeToString(sum[:]) + deletedDomain
}

// DeletedAdmin: email này từng là tài khoản quản trị đã bị xoá
func (r *Repository) DeletedAdmin(email string) (bool, error) {
	var n int64
	err := r.db.Unscoped().Model(&User{}).Where("email = ?", deletedAdminEmail(email)).Count(&n).Error
	return n > 0, err
}

// AnonymizeDeleted: tài khoản xoá trước khi có bước ẩn danh vẫn còn email, SĐT, tên trong bảng users (cmd/cleanup).
// apply = false chỉ đếm.
func (r *Repository) AnonymizeDeleted(apply bool) (int, error) {
	var users []User
	err := r.db.Unscoped().Where("deleted_at IS NOT NULL AND email NOT LIKE ?", "%"+deletedDomain).Find(&users).Error
	if err != nil || !apply {
		return len(users), err
	}
	return len(users), r.db.Transaction(func(tx *gorm.DB) error {
		for i := range users {
			if err := anonymize(tx, &users[i]); err != nil {
				return err
			}
		}
		return nil
	})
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
	// MySQL (utf8mb4_0900_ai_ci) coi "é" = "e" và bỏ qua ký tự ẩn: "mé@x.vn" ra tài khoản me@x.vn, trong khi bộ đếm chống dò
	// mật khẩu và mã OTP khoá theo chữ người gõ. So như các khoá đó (ToLower), không dùng EqualFold vì nó coi "ſ" = "s".
	if strings.ToLower(u.Email) != strings.ToLower(email) {
		return nil, gorm.ErrRecordNotFound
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

// Update chỉ ghi các trường fields: ghi cả dòng là đè mất thay đổi khác vừa diễn ra song song (mật khẩu, vai trò, ảnh đại diện).
func (r *Repository) Update(u *User, fields ...string) error {
	if len(fields) == 0 {
		return nil
	}
	return r.db.Model(&User{}).Where("user_id = ?", u.UserID).Select(fields).Updates(u).Error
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
