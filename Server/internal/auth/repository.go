package auth

import (
	"time"

	"github.com/google/uuid"

	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateRefreshToken(t *RefreshToken) error {
	return r.db.Create(t).Error
}

func (r *Repository) ConsumeRefreshToken(hash string, now time.Time) (*RefreshToken, error) {
	var t RefreshToken
	err := r.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", hash, now).First(&t).Error
		if err != nil {
			return err
		}
		res := tx.Model(&t).Where("revoked_at IS NULL").Update("revoked_at", now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *Repository) RevokeRefreshToken(hash string, now time.Time) error {
	return r.db.Model(&RefreshToken{}).
		Where("token_hash = ? AND revoked_at IS NULL", hash).
		Update("revoked_at", now).Error
}

// RevokeAllRefreshTokens: đăng xuất mọi máy (sau khi đặt lại mật khẩu).
func (r *Repository) RevokeAllRefreshTokens(userID uuid.UUID, now time.Time) error {
	return r.db.Model(&RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now).Error
}

// Password and both token generations change atomically. A concurrent login or
// refresh using the previous generation cannot mint a usable session.
func (r *Repository) ChangePasswordAndRevoke(id uuid.UUID, hash string, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&user.User{}).Where("user_id = ?", id).Updates(map[string]any{
			"password_hash": hash, "token_version": gorm.Expr("token_version + 1"),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", id).
			Update("revoked_at", now).Error
	})
}

func (r *Repository) FindOAuthAccount(provider, providerUserID string) (*OAuthAccount, error) {
	var acc OAuthAccount
	err := r.db.Where("provider = ? AND provider_user_id = ?", provider, providerUserID).First(&acc).Error
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func (r *Repository) CreateOAuthAccount(acc *OAuthAccount) error {
	return r.db.Create(acc).Error
}

func (r *Repository) CreateUserWithOAuth(u *user.User, acc *OAuthAccount) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		acc.UserID = u.UserID
		return tx.Create(acc).Error
	})
}
