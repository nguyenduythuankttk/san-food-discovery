package auth

import (
	"time"

	"github.com/google/uuid"
)

type RefreshToken struct {
	TokenID      uint      `gorm:"primaryKey"`
	UserID       uuid.UUID `gorm:"type:char(36);not null;index"`
	TokenVersion uint      `gorm:"not null;default:0"`
	TokenHash    string    `gorm:"type:char(64);not null;uniqueIndex"`
	ExpiresAt    time.Time `gorm:"not null"`
	RevokedAt    *time.Time
	CreatedAt    time.Time
}

type OAuthAccount struct {
	ID             uint      `gorm:"primaryKey"`
	UserID         uuid.UUID `gorm:"type:char(36);not null;index"`
	Provider       string    `gorm:"type:varchar(20);not null;uniqueIndex:idx_oauth_provider_uid"`
	ProviderUserID string    `gorm:"type:varchar(255);not null;uniqueIndex:idx_oauth_provider_uid"`
	CreatedAt      time.Time
}

func (OAuthAccount) TableName() string { return "oauth_accounts" }
