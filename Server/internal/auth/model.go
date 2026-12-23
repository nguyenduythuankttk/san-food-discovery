package auth

import (
	"time"

	"github.com/google/uuid"
)

// RefreshToken: mỗi lần gia hạn đổi sang token mới cùng FamilyID. Token cũ xuất hiện lại nghĩa là bị lộ -> huỷ cả
// chuỗi (Service.Refresh). Token tạo trước khi có 2 cột này: FamilyID trống, SessionStartedAt NULL.
type RefreshToken struct {
	TokenID          uint       `gorm:"primaryKey"`
	UserID           uuid.UUID  `gorm:"type:char(36);not null;index"`
	TokenVersion     uint       `gorm:"not null;default:0"`
	TokenHash        string     `gorm:"type:char(64);not null;uniqueIndex"`
	FamilyID         string     `gorm:"type:char(36);not null;default:'';index"`
	SessionStartedAt *time.Time // lúc đăng nhập bằng mật khẩu / Google
	ExpiresAt        time.Time  `gorm:"not null"`
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

type OAuthAccount struct {
	ID             uint      `gorm:"primaryKey"`
	UserID         uuid.UUID `gorm:"type:char(36);not null;index"`
	Provider       string    `gorm:"type:varchar(20);not null;uniqueIndex:idx_oauth_provider_uid"`
	ProviderUserID string    `gorm:"type:varchar(255);not null;uniqueIndex:idx_oauth_provider_uid"`
	CreatedAt      time.Time
}

func (OAuthAccount) TableName() string { return "oauth_accounts" }
