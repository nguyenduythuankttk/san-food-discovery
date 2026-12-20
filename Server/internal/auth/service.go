package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/oauth"
)

const maxPasswordBytes = 72

const oauthTimeout = 10 * time.Second

var (
	ErrEmailTaken         = errors.New("email already in use")
	ErrPhoneTaken         = errors.New("phone already in use")
	ErrPasswordTooLong    = errors.New("password must be at most 72 bytes")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidRefresh     = errors.New("invalid or expired refresh token")

	ErrUnknownProvider  = errors.New("unsupported provider")
	ErrEmailMissing     = errors.New("provider account has no email")
	ErrEmailNotVerified = errors.New("email not verified")
	ErrExchangeFailed   = errors.New("cannot exchange authorization code")
	ErrAdminOAuth       = errors.New("admin must sign in with email and password")
)

type Service struct {
	repo      *Repository
	users     *user.Repository
	jwt       config.JWTConfig
	providers map[string]oauth.Provider
	mail      config.SMTPConfig
	otps      *otpStore
	mailQueue chan mailJob
}

func NewService(repo *Repository, users *user.Repository, jwt config.JWTConfig, providers []oauth.Provider, mail config.SMTPConfig) *Service {
	m := make(map[string]oauth.Provider, len(providers))
	for _, p := range providers {
		m[p.Name()] = p
	}
	s := &Service{repo: repo, users: users, jwt: jwt, providers: m, mail: mail, otps: newOTPStore(),
		mailQueue: make(chan mailJob, mailQueueSize)}
	if mail.Host != "" {
		go s.sendLoop()
	}
	return s
}

func (s *Service) SendRegisterOTP(email string) error {
	taken, err := s.users.EmailTaken(email, uuid.Nil)
	if err != nil {
		return err
	}
	if taken {
		return ErrEmailTaken
	}
	key := strings.ToLower(email)
	code, err := s.otps.issue(key, email, time.Now())
	if err != nil {
		return err
	}
	return s.sendOTP(key, email, code)
}

func (s *Service) Register(req *RegisterRequest) (*TokenResponse, error) {
	if len(req.Password) > maxPasswordBytes {
		return nil, ErrPasswordTooLong
	}
	taken, err := s.users.EmailTaken(req.Email, uuid.Nil)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrEmailTaken
	}
	if req.Phone != nil {
		taken, err := s.users.PhoneTaken(*req.Phone, uuid.Nil)
		if err != nil {
			return nil, err
		}
		if taken {
			return nil, ErrPhoneTaken
		}
	}
	if !s.otps.check(strings.ToLower(req.Email), req.OTP, time.Now()) {
		return nil, ErrInvalidOTP
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	passwordHash := string(hash)
	verifiedAt := time.Now() // vừa nhập đúng OTP gửi tới email này
	u := &user.User{
		UserName:        req.Username,
		Email:           req.Email,
		Phone:           req.Phone,
		PasswordHash:    &passwordHash,
		Role:            "user",
		EmailVerifiedAt: &verifiedAt,
	}
	if req.Role == "seller" {
		u.Role = "seller"
	}
	if err := s.users.Create(u); err != nil {
		return nil, err
	}
	return s.issueTokens(u)
}

func (s *Service) Login(req *LoginRequest) (*TokenResponse, error) {
	u, err := s.users.FindByEmail(req.Email)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if u.PasswordHash == nil ||
		bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(req.Password)) != nil {
		return nil, ErrInvalidCredentials
	}
	return s.issueTokens(u)
}

func (s *Service) Refresh(raw string) (*TokenResponse, error) {
	t, err := s.repo.ConsumeRefreshToken(hashToken(raw), time.Now())
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidRefresh
	}
	if err != nil {
		return nil, err
	}
	u, err := s.users.FindByID(t.UserID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidRefresh
	}
	if err != nil {
		return nil, err
	}
	if t.TokenVersion != u.TokenVersion {
		return nil, ErrInvalidRefresh
	}
	return s.issueTokens(u)
}

func (s *Service) Logout(raw string) error {
	return s.repo.RevokeRefreshToken(hashToken(raw), time.Now())
}

func (s *Service) provider(name string) (oauth.Provider, error) {
	p, ok := s.providers[name]
	if !ok {
		return nil, ErrUnknownProvider
	}
	return p, nil
}

func (s *Service) OAuthURL(providerName, state, verifier string) (string, error) {
	p, err := s.provider(providerName)
	if err != nil {
		return "", err
	}
	return p.AuthCodeURL(state, verifier), nil
}

func (s *Service) OAuthCallback(ctx context.Context, providerName, code, verifier string) (*TokenResponse, error) {
	p, err := s.provider(providerName)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, oauthTimeout)
	defer cancel()

	tok, err := p.Exchange(ctx, code, verifier)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrExchangeFailed, err)
	}
	info, err := p.FetchUser(ctx, tok)
	if err != nil {
		return nil, err
	}
	return s.signInOAuth(p.Name(), info, "user")
}

// Cả trình duyệt và Credential Manager đều dùng cùng liên kết (provider, sub).
func (s *Service) signInOAuth(provider string, info *oauth.UserInfo, role string) (*TokenResponse, error) {
	if info.Email == "" {
		return nil, ErrEmailMissing
	}
	if !info.EmailVerified {
		return nil, ErrEmailNotVerified
	}

	u, created, err := s.findOrCreateUser(provider, info, role)
	if err != nil {
		return nil, err
	}
	if middleware.IsAdminRole(u.Role) {
		return nil, ErrAdminOAuth
	}
	res, err := s.issueTokens(u)
	if res != nil {
		res.IsNew = created
	}
	return res, err
}

// Vai trò từ màn đăng ký chỉ áp dụng khi tạo mới.
func (s *Service) findOrCreateUser(provider string, info *oauth.UserInfo, role string) (*user.User, bool, error) {
	acc, err := s.repo.FindOAuthAccount(provider, info.ProviderUserID)
	if err == nil {
		u, err := s.users.FindByID(acc.UserID)
		return u, false, err
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}
	// Email bên thứ ba cần xác minh thêm. Vẫn có thể đăng nhập bằng sub đã liên kết ở trên.
	if info.NeedsEmailProof {
		return nil, false, ErrEmailNotVerified
	}
	acc = &OAuthAccount{Provider: provider, ProviderUserID: info.ProviderUserID}

	u, err := s.users.FindByEmail(info.Email)
	if err == nil {
		if middleware.IsAdminRole(u.Role) {
			return nil, false, ErrAdminOAuth
		}
		// Chỉ gắn Google/Facebook vào tài khoản đã chứng minh email là của mình. Tài khoản chưa xác thực
		// có thể do người khác tạo với email của nạn nhân: gắn vào là nạn nhân đăng nhập thẳng vào tài khoản của kẻ đó.
		if u.EmailVerifiedAt == nil {
			return nil, false, ErrEmailTaken
		}
		acc.UserID = u.UserID
		if err := s.repo.CreateOAuthAccount(acc); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return nil, false, ErrEmailTaken
			}
			return nil, false, err
		}
		return u, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}

	verifiedAt := time.Now() // signInOAuth đã kiểm tra email
	u = &user.User{
		UserName:        displayName(info),
		Email:           info.Email,
		Role:            "user",
		EmailVerifiedAt: &verifiedAt,
	}
	if role == "seller" {
		u.Role = "seller"
	}
	if info.AvatarURL != "" {
		avatar := info.AvatarURL
		u.Avatar = &avatar
	}
	if err := s.repo.CreateUserWithOAuth(u, acc); err != nil {
		if !errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, false, err
		}
		if acc, err2 := s.repo.FindOAuthAccount(provider, info.ProviderUserID); err2 == nil {
			u, err := s.users.FindByID(acc.UserID)
			return u, false, err
		}
		return nil, false, ErrEmailTaken
	}
	return u, true, nil
}

func displayName(info *oauth.UserInfo) string {
	if info.UserName != "" {
		return info.UserName
	}
	name, _, _ := strings.Cut(info.Email, "@")
	return name
}

// SeedAdmin: tài khoản ADMIN_EMAIL trong .env là superadmin (mọi quyền của admin, thêm quyền thêm admin).
// Server bản cũ đã tạo nó với role admin: nâng lên superadmin, giữ nguyên mật khẩu.
func SeedAdmin(users *user.Repository, a config.AdminSeed) error {
	if a.Email == "" {
		return nil
	}
	u, err := users.FindByEmail(a.Email)
	if err == nil {
		switch u.Role {
		case "superadmin":
			return nil
		case "admin":
			log.Printf("ADMIN_EMAIL %s: nang role admin len superadmin", a.Email)
			return users.SetRole(u.UserID, "superadmin")
		}
		return fmt.Errorf("ADMIN_EMAIL %s đã thuộc tài khoản role %q", a.Email, u.Role)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	// tài khoản đã xoá vẫn giữ email (xoá mềm): tạo mới sẽ trùng khoá, server không khởi động được (SV-ACC-066)
	if taken, err := users.EmailTaken(a.Email, uuid.Nil); err != nil {
		return err
	} else if taken {
		log.Printf("ADMIN_EMAIL %s thuoc tai khoan da xoa, bo qua tao superadmin (doi ADMIN_EMAIL de tao tai khoan moi)", a.Email)
		return nil
	}
	if len(a.Password) < 6 {
		return errors.New("ADMIN_PASSWORD phải có ít nhất 6 ký tự")
	}
	if len(a.Password) > maxPasswordBytes {
		return ErrPasswordTooLong
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(a.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	passwordHash := string(hash)
	verifiedAt := time.Now() // email admin do người cài server khai trong .env
	return users.Create(&user.User{
		UserName:        a.Name,
		Email:           a.Email,
		PasswordHash:    &passwordHash,
		Role:            "superadmin",
		EmailVerifiedAt: &verifiedAt,
	})
}

func (s *Service) issueTokens(u *user.User) (*TokenResponse, error) {
	now := time.Now()
	claims := middleware.Claims{
		Role:         u.Role,
		TokenVersion: u.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.jwt.Access)),
		},
	}
	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.jwt.Secert))
	if err != nil {
		return nil, err
	}

	raw := rand.Text()
	err = s.repo.CreateRefreshToken(&RefreshToken{
		UserID:       u.UserID,
		TokenVersion: u.TokenVersion,
		TokenHash:    hashToken(raw),
		ExpiresAt:    now.Add(s.jwt.Refesh),
	})
	if err != nil {
		return nil, err
	}

	return &TokenResponse{
		AccessToken:  access,
		RefreshToken: raw,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.jwt.Access.Seconds()),
	}, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
