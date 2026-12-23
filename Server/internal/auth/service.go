package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"slices"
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
	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

const oauthTimeout = 10 * time.Second

var (
	ErrEmailTaken         = errors.New("email already in use")
	ErrPhoneTaken         = errors.New("phone already in use")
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
	tries     *ratelimit.Limiter
}

func NewService(repo *Repository, users *user.Repository, jwt config.JWTConfig, providers []oauth.Provider, mail config.SMTPConfig) *Service {
	m := make(map[string]oauth.Provider, len(providers))
	for _, p := range providers {
		m[p.Name()] = p
	}
	s := &Service{repo: repo, users: users, jwt: jwt, providers: m, mail: mail, otps: newOTPStore(),
		mailQueue: make(chan mailJob, mailQueueSize), tries: ratelimit.New()}
	if mail.Host != "" {
		go s.sendLoop()
	}
	return s
}

// SendRegisterOTP: email đã có tài khoản vẫn trả như thường (không để người lạ dò ai đã đăng ký, ASVS 6.3.8);
// chủ hộp thư nhận thư báo thay cho mã.
func (s *Service) SendRegisterOTP(email string) error {
	taken, err := s.users.EmailTaken(email, uuid.Nil)
	if err != nil {
		return err
	}
	return s.sendOwnershipOTP(strings.ToLower(email), email, taken)
}

func (s *Service) Register(req *RegisterRequest) (*TokenResponse, error) {
	verifiedAt := time.Now()
	u := &user.User{
		UserName:        req.Username,
		Email:           req.Email,
		Phone:           req.Phone,
		Role:            "user",
		EmailVerifiedAt: &verifiedAt, // đúng OTP gửi tới email này, kiểm ở dưới
	}
	if req.Role == "seller" {
		u.Role = "seller"
	}
	if err := checkPolicy(req.Password, u); err != nil {
		return nil, err
	}
	// kiểm mã trước khi báo email / SĐT đã dùng: chỉ người đọc được hộp thư mới biết
	key := strings.ToLower(req.Email)
	if !s.otps.peek(key, req.OTP, verifiedAt) {
		return nil, ErrInvalidOTP
	}
	if taken, err := s.users.EmailTaken(req.Email, uuid.Nil); err != nil {
		return nil, err
	} else if taken {
		return nil, ErrEmailTaken
	}
	if req.Phone != nil {
		if taken, err := s.users.PhoneTaken(*req.Phone, uuid.Nil); err != nil {
			return nil, err
		} else if taken {
			s.otps.strike(key) // 1 mã không dò được quá 5 số điện thoại
			return nil, ErrPhoneTaken
		}
	}
	if !s.otps.check(key, req.OTP, verifiedAt) {
		return nil, ErrInvalidOTP
	}
	hash, err := hashPassword(req.Password, u)
	if err != nil {
		return nil, err
	}
	u.PasswordHash = &hash
	if err := s.users.Create(u); err != nil {
		return nil, err
	}
	return s.issueTokens(u, nil)
}

// noPasswordHash: email không có tài khoản, hoặc tài khoản chỉ dùng Google, vẫn so với băm này cho thời gian trả lời
// như email có thật (ASVS 6.3.8).
var noPasswordHash, _ = bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)

func (s *Service) checkPassword(u *user.User, password string) bool {
	hash, ok := noPasswordHash, false
	if u != nil && u.PasswordHash != nil {
		hash, ok = []byte(*u.PasswordHash), true
	}
	return bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil && ok
}

// Login trả cả tài khoản đang thử đăng nhập (nil khi email không có), kể cả lúc lỗi: nhật ký quản trị cần biết là ai.
func (s *Service) Login(req *LoginRequest) (*TokenResponse, *user.User, error) {
	u, err := s.users.FindByEmail(req.Email)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, err
	}
	if !s.checkPassword(u, req.Password) {
		return nil, u, ErrInvalidCredentials
	}
	if middleware.IsAdminRole(u.Role) {
		if err := s.checkTOTP(u.UserID, req.Code); err != nil {
			return nil, u, err
		}
	}
	res, err := s.issueTokens(u, nil)
	return res, u, err
}

// Gia hạn mãi vẫn phải đăng nhập lại sau khoảng này kể từ lần đăng nhập (ASVS 7.3.2).
const (
	maxSession      = 90 * 24 * time.Hour
	maxAdminSession = 12 * time.Hour
)

func sessionEnd(u *user.User, started time.Time) time.Time {
	if middleware.IsAdminRole(u.Role) {
		return started.Add(maxAdminSession)
	}
	return started.Add(maxSession)
}

func (s *Service) Refresh(raw string) (*TokenResponse, error) {
	now := time.Now()
	t, reused, err := s.repo.ConsumeRefreshToken(hashToken(raw), now)
	if reused {
		log.Printf("auth: refresh token cu bi dung lai, da huy phien cua tai khoan %s", t.UserID)
	}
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
	if t.TokenVersion != u.TokenVersion || !now.Before(sessionEnd(u, *t.SessionStartedAt)) {
		return nil, ErrInvalidRefresh
	}
	return s.issueTokens(u, t)
}

func (s *Service) Logout(raw string) error {
	return s.repo.RevokeRefreshToken(hashToken(raw), time.Now())
}

// LogoutAll: đăng xuất mọi máy, kể cả máy đang gọi.
func (s *Service) LogoutAll(id uuid.UUID) error {
	return s.repo.RevokeSessions(id, time.Now())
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
	res, err := s.issueTokens(u, nil)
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

// SeedAdmin: chưa có superadmin nào thì tài khoản ADMIN_EMAIL trong .env thành superadmin (mọi quyền của admin, thêm quyền
// thêm admin). Server bản cũ đã tạo nó với role admin: nâng lên superadmin, giữ nguyên mật khẩu.
// Đã có superadmin thì không đụng gì: superadmin đổi email rồi mà vẫn tạo theo .env là có thêm 1 tài khoản đủ quyền, mang
// email và mật khẩu cũ, không ai để ý.
func SeedAdmin(users *user.Repository, a config.AdminSeed) error {
	if a.Email == "" {
		return nil
	}
	supers, err := users.ListByRoles("superadmin")
	if err != nil {
		return err
	}
	if len(supers) > 0 {
		if !slices.ContainsFunc(supers, func(u user.User) bool { return strings.EqualFold(u.Email, a.Email) }) {
			log.Print("ADMIN_EMAIL: da co superadmin khac, bo qua (mat tai khoan do thi xem muc Xu ly su co trong docs/production.md)")
		}
		return nil
	}
	u, err := users.FindByEmail(a.Email)
	if err == nil {
		if u.Role == "admin" {
			log.Print("ADMIN_EMAIL: nang role admin len superadmin")
			return users.SetRole(u.UserID, "superadmin")
		}
		return fmt.Errorf("ADMIN_EMAIL đã thuộc tài khoản role %q", u.Role)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	// superadmin đã tự xoá tài khoản: khởi động lại không được làm nó sống lại (SV-ACC-066). EmailTaken: tài khoản xoá từ
	// bản cũ, chưa ẩn danh, dòng users còn giữ email.
	taken, err := users.EmailTaken(a.Email, uuid.Nil)
	if err != nil {
		return err
	}
	gone, err := users.DeletedAdmin(a.Email)
	if err != nil {
		return err
	}
	if taken || gone {
		log.Print("ADMIN_EMAIL thuoc tai khoan da xoa, bo qua tao superadmin (doi ADMIN_EMAIL de tao tai khoan moi)")
		return nil
	}
	verifiedAt := time.Now() // email admin do người cài server khai trong .env
	u = &user.User{UserName: a.Name, Email: a.Email, Role: "superadmin", EmailVerifiedAt: &verifiedAt}
	hash, err := hashPassword(a.Password, u)
	if err != nil {
		return fmt.Errorf("ADMIN_PASSWORD: %w", err)
	}
	u.PasswordHash = &hash
	return users.Create(u)
}

// issueTokens: from = token vừa đổi (gia hạn, giữ nguyên chuỗi và mốc đăng nhập), nil = lần đăng nhập mới
func (s *Service) issueTokens(u *user.User, from *RefreshToken) (*TokenResponse, error) {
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

	family, started := uuid.NewString(), now
	if from != nil {
		family, started = from.FamilyID, *from.SessionStartedAt
	}
	expires := now.Add(s.jwt.Refesh)
	if end := sessionEnd(u, started); end.Before(expires) {
		expires = end
	}
	raw := rand.Text()
	err = s.repo.CreateRefreshToken(&RefreshToken{
		UserID:           u.UserID,
		TokenVersion:     u.TokenVersion,
		TokenHash:        hashToken(raw),
		FamilyID:         family,
		SessionStartedAt: &started,
		ExpiresAt:        expires,
	})
	if err != nil {
		return nil, err
	}

	return &TokenResponse{
		AccessToken:  access,
		RefreshToken: raw,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.jwt.Access.Seconds()),
		refreshFor:   expires.Sub(now),
	}, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
