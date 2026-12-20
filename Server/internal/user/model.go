package user

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type User struct {
	UserID       uuid.UUID `gorm:"type:char(36);primaryKey"`
	UserName     string    `gorm:"type:varchar(255);not null" validate:"required,max=255"`
	PasswordHash *string   `gorm:"type:varchar(255)" json:"-"`
	TokenVersion uint      `gorm:"not null;default:0" json:"-"`
	Avatar       *string   `gorm:"type:varchar(512)" validate:"omitempty,url"`
	Email        string    `gorm:"type:varchar(255);not null;uniqueIndex" validate:"required,email"`
	Phone        *string   `gorm:"type:varchar(20);uniqueIndex" validate:"omitempty,e164"`
	Role         string    `gorm:"type:varchar(20);not null;default:user" validate:"omitempty,oneof=user seller admin superadmin"` // seller: chủ quán, dùng được mọi tính năng của user; superadmin: admin + thêm được admin
	CreatedAt    time.Time
	UpdatedAt    time.Time
	// Lúc chủ tài khoản chứng minh email là của mình: nhập đúng OTP gửi tới email đó (đăng ký, đổi email),
	// hoặc Google/Facebook xác nhận. NULL = chưa xác thực: đăng nhập Google/Facebook KHÔNG được tự gắn
	// vào tài khoản này, nếu không người khác đặt sẵn email của nạn nhân rồi chờ nạn nhân đăng nhập.
	EmailVerifiedAt *time.Time
	DeletedAt       gorm.DeletedAt `gorm:"index"`
}

func (User) TableName() string { return "users" }
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.UserID == uuid.Nil {
		u.UserID = uuid.New()
	}
	return nil
}
