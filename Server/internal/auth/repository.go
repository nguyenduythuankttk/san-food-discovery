package auth

import (
	"errors"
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

// CreateRefreshToken dọn luôn token thuộc các phiên đã quá hạn dài nhất của người đó, để lại chỉ làm bảng phình. Token hết
// hạn của phiên mới hơn thì giữ: token bị chép và gia hạn ở máy khác chỉ lộ ra khi máy cũ gửi lại nó (ConsumeRefreshToken).
func (r *Repository) CreateRefreshToken(t *RefreshToken) error {
	if err := r.db.Where("user_id = ? AND COALESCE(session_started_at, created_at) < ?", t.UserID, time.Now().Add(-maxSession)).Delete(&RefreshToken{}).Error; err != nil {
		return err
	}
	return r.db.Create(t).Error
}

// refreshReuseGrace: 2 tab cùng gia hạn, hoặc mất mạng lúc nhận token mới rồi gửi lại token cũ, là chuyện bình thường:
// token vừa đổi trong khoảng này chỉ bị từ chối. Lâu hơn thì coi là token bị lộ.
const refreshReuseGrace = 10 * time.Second

// ConsumeRefreshToken: mỗi token đổi được 1 lần. Token đã đổi rồi mà dùng lại -> huỷ mọi token cùng chuỗi (ASVS 10.4.5),
// reused = true.
func (r *Repository) ConsumeRefreshToken(hash string, now time.Time) (t *RefreshToken, reused bool, err error) {
	t = &RefreshToken{}
	if err := r.db.Where("token_hash = ?", hash).Take(t).Error; err != nil {
		return nil, false, err
	}
	if t.RevokedAt != nil {
		if now.Sub(*t.RevokedAt) < refreshReuseGrace {
			return nil, false, gorm.ErrRecordNotFound
		}
		n, err := r.revokeFamily(t, now)
		if err != nil {
			return nil, false, err
		}
		return t, n > 0, gorm.ErrRecordNotFound // n = 0: cả chuỗi đã đăng xuất từ trước, không phải token bị lộ
	}
	if !now.Before(t.ExpiresAt) {
		return nil, false, gorm.ErrRecordNotFound
	}
	if t.FamilyID == "" { // token của bản cũ: bắt đầu chuỗi từ đây
		t.FamilyID = uuid.NewString()
	}
	if t.SessionStartedAt == nil {
		t.SessionStartedAt = &t.CreatedAt
	}
	res := r.db.Model(&RefreshToken{}).Where("token_id = ? AND revoked_at IS NULL", t.TokenID).
		Updates(map[string]any{"revoked_at": now, "family_id": t.FamilyID})
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected == 0 { // request song song vừa đổi trước
		return nil, false, gorm.ErrRecordNotFound
	}
	return t, false, nil
}

func (r *Repository) revokeFamily(t *RefreshToken, now time.Time) (int64, error) {
	q := r.db.Model(&RefreshToken{}).Where("revoked_at IS NULL")
	if t.FamilyID == "" {
		q = q.Where("token_id = ?", t.TokenID)
	} else {
		q = q.Where("family_id = ?", t.FamilyID)
	}
	res := q.Update("revoked_at", now)
	return res.RowsAffected, res.Error
}

// RevokeRefreshToken (đăng xuất 1 máy): huỷ cả chuỗi, kể cả khi máy đó đang giữ token đã đổi.
func (r *Repository) RevokeRefreshToken(hash string, now time.Time) error {
	var t RefreshToken
	err := r.db.Where("token_hash = ?", hash).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = r.revokeFamily(&t, now)
	return err
}

// Password and both token generations change atomically. A concurrent login or
// refresh using the previous generation cannot mint a usable session.
func (r *Repository) ChangePasswordAndRevoke(id uuid.UUID, hash string, now time.Time) error {
	return r.revokeSessions(id, map[string]any{"password_hash": hash}, now)
}

// RevokeSessions: đăng xuất mọi nơi. Tăng token_version để access token còn hạn cũng hết dùng được ngay.
func (r *Repository) RevokeSessions(id uuid.UUID, now time.Time) error {
	return r.revokeSessions(id, map[string]any{}, now)
}

func (r *Repository) revokeSessions(id uuid.UUID, set map[string]any, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		set["token_version"] = gorm.Expr("token_version + 1")
		res := tx.Model(&user.User{}).Where("user_id = ?", id).Updates(set)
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
