package user

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

var (
	// PATCH /users/me gửi email khác email hiện tại
	ErrEmailNeedsOTP = errors.New("email change requires verification")
	// PATCH /users/me gửi SĐT khác SĐT hiện tại: phải qua POST /users/me/otp + /users/me/phone
	ErrPhoneNeedsOTP = errors.New("phone change requires verification")
	// admin không làm chủ quán; chủ quán không đổi ngược lại thành khách hàng
	ErrRoleChange = errors.New("role cannot be changed")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func toProfile(u *User) *Profile {
	return &Profile{
		Username:      u.UserName,
		Email:         u.Email,
		EmailVerified: u.EmailVerifiedAt != nil,
		Phone:         u.Phone,
		AvatarURL:     u.Avatar,
		Role:          u.Role,
	}
}

// ProfileOf: hồ sơ trả cho chính chủ tài khoản (module auth dùng sau khi đổi email)
func ProfileOf(u *User) *Profile { return toProfile(u) }

func (s *Service) GetProfile(id uuid.UUID) (*Profile, error) {
	u, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	return toProfile(u), nil
}

func (s *Service) GetPublicProfile(id uuid.UUID) (*PublicProfile, error) {
	u, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	return &PublicProfile{Username: u.UserName, AvatarURL: u.Avatar}, nil
}

func (s *Service) UpdateMe(id uuid.UUID, req UpdateRequest) (*Profile, error) {
	u, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	var fields []string
	if req.Username != nil {
		u.UserName, fields = *req.Username, append(fields, "UserName")
	}
	// Email không đổi được ở đây. App/web luôn gửi lại email hiện tại khi lưu hồ sơ nên email trùng thì bỏ qua;
	// email khác thì từ chối: phải nhập OTP gửi tới email mới (POST /users/me/email/otp rồi POST /users/me/email).
	// Trước đây đổi thẳng được, ai cũng tự gán cho mình email của người khác rồi chờ người đó đăng nhập Google.
	// Không báo email / SĐT đã có người dùng: câu đó cho phép dò ai có tài khoản.
	if req.Email != nil && !strings.EqualFold(*req.Email, u.Email) {
		return nil, ErrEmailNeedsOTP
	}
	// SĐT (thêm mới hoặc đổi) cũng cần OTP gửi tới email: POST /users/me/otp rồi POST /users/me/phone. Gửi lại SĐT hiện tại thì bỏ qua.
	if req.Phone != nil && (u.Phone == nil || *req.Phone != *u.Phone) {
		return nil, ErrPhoneNeedsOTP
	}
	if req.AvatarURL != nil {
		u.Avatar, fields = req.AvatarURL, append(fields, "Avatar")
	}

	if err := s.repo.Update(u, fields...); err != nil {
		return nil, err
	}
	return toProfile(u), nil
}

// BecomeSeller: khách hàng thành chủ quán (vẫn dùng mọi tính năng khách hàng). Đã là chủ quán thì giữ nguyên.
// Token cũ còn role "user" tới lần gia hạn: API chủ quán đọc role trong DB nên không cần đăng nhập lại.
func (s *Service) BecomeSeller(id uuid.UUID) (*Profile, error) {
	u, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	switch u.Role {
	case "seller":
	case "user":
		if err := s.repo.setColumn(id, "role", "seller"); err != nil {
			return nil, err
		}
		u.Role = "seller"
	default:
		return nil, ErrRoleChange
	}
	return toProfile(u), nil
}

func (s *Service) DeleteMe(id uuid.UUID) error {
	return s.repo.Delete(id)
}
