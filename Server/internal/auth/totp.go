package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

// Xác thực 2 lớp cho tài khoản quản trị: mã 6 số từ app xác thực (RFC 6238), dùng được với Google Authenticator,
// Microsoft Authenticator, 1Password…
//
//	GET  /users/me/totp                              -> {"enabled","recovery_codes_left"}
//	POST /users/me/totp/setup   {"password"}         -> {"secret","otpauth_url"}: vẽ mã QR, CHƯA bật
//	POST /users/me/totp/enable  {"code"}             -> {"recovery_codes"}: đúng mã thì bật, mọi phiên phải đăng nhập lại
//	POST /users/me/totp/disable {"password","code"}  -> 204
//	POST /auth/login            {…,"code"}           -> thiếu mã: 401 "totp required"
//	DELETE /admin/admins/:id/totp                    -> 204: superadmin gỡ cho admin mất điện thoại
//
// Superadmin mất cả điện thoại lẫn mã dự phòng: chạy server với --reset-totp <email> (cmd/api).

// TOTP: 1 dòng cho mỗi tài khoản quản trị đã tạo khoá.
type TOTP struct {
	UserID    uuid.UUID  `gorm:"type:char(36);primaryKey"`
	Secret    string     `gorm:"type:varchar(255);not null"` // đã mã hoá (sealTOTP)
	EnabledAt *time.Time // NULL: đã tạo khoá nhưng chưa nhập mã xác nhận
	LastStep  int64      `gorm:"not null;default:0"` // bước 30 giây của mã dùng gần nhất, để mỗi mã chỉ dùng 1 lần
	Recovery  string     `gorm:"type:text;not null"` // băm các mã dự phòng chưa dùng, cách nhau dấu phẩy
	CreatedAt time.Time
}

func (TOTP) TableName() string { return "admin_totps" }

var (
	ErrTOTPRequired  = errors.New("totp required")
	ErrInvalidTOTP   = errors.New("invalid totp code")
	ErrTOTPEnabled   = errors.New("totp already enabled")
	ErrTOTPNotSetUp  = errors.New("totp not set up")
	ErrWrongPassword = errors.New("wrong password")
	ErrForbidden     = errors.New("forbidden")
)

const (
	totpPeriod     = 30
	recoveryCodes  = 8
	totpIssuer     = "SAN"
	totpSetupError = "khong mo duoc khoa TOTP (JWT_SECERT da doi?), dat lai bang --reset-totp"
)

// totpTries: 10 mã / 15 phút cho 1 tài khoản, từ mọi IP. Tới bước này là đã đúng mật khẩu nên chặn theo tài khoản được.
var totpTries = ratelimit.Rule{Max: 10, Per: 15 * time.Minute}

var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// totpAEAD: khoá mã hoá suy ra từ JWT_SECERT, không thêm biến môi trường. Đổi JWT_SECERT thì phải bật lại TOTP.
func (s *Service) totpAEAD() (cipher.AEAD, error) {
	mac := hmac.New(sha256.New, []byte(s.jwt.Secert))
	mac.Write([]byte("pbl4 totp v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func totpCode(key []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[19]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// useTOTP: code đúng (mã 6 số lệch tối đa 1 bước, hoặc mã dự phòng) thì đánh dấu đã dùng. Hai request cùng mã: 1 được.
func (s *Service) useTOTP(t *TOTP, code string, now time.Time) error {
	if s.tries.Take("totp|"+t.UserID.String(), totpTries) > 0 {
		return ErrTooManyRequests
	}
	code = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	used := func(col string, was, val any) error {
		res := s.repo.db.Model(&TOTP{}).Where("user_id = ? AND "+col+" = ?", t.UserID, was).Update(col, val)
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrInvalidTOTP
		}
		return res.Error
	}
	if len(code) != 6 {
		left := strings.Split(t.Recovery, ",")
		i := slices.Index(left, hashToken(code))
		if code == "" || i < 0 {
			return ErrInvalidTOTP
		}
		return used("recovery", t.Recovery, strings.Join(slices.Delete(left, i, i+1), ","))
	}
	aead, err := s.totpAEAD()
	if err != nil {
		return err
	}
	sealed, err := base64.StdEncoding.DecodeString(t.Secret)
	if err != nil {
		return err
	}
	key, err := aead.Open(nil, nil, sealed, t.UserID[:])
	if err != nil {
		return errors.New(totpSetupError)
	}
	for step := now.Unix()/totpPeriod - 1; step <= now.Unix()/totpPeriod+1; step++ {
		if step > t.LastStep && subtle.ConstantTimeCompare([]byte(totpCode(key, step)), []byte(code)) == 1 {
			return used("last_step", t.LastStep, step)
		}
	}
	return ErrInvalidTOTP
}

func findTOTP(db *gorm.DB, id uuid.UUID) (*TOTP, error) {
	var rows []TOTP
	if err := db.Where("user_id = ?", id).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// TOTPEnabled: tài khoản đã bật xác thực 2 lớp chưa (routes chặn quyền quản trị khi cấu hình bắt buộc)
func TOTPEnabled(db *gorm.DB, id uuid.UUID) (bool, error) {
	t, err := findTOTP(db, id)
	return t != nil && t.EnabledAt != nil, err
}

// checkTOTP: bước 2 của đăng nhập, sau khi đúng mật khẩu
func (s *Service) checkTOTP(id uuid.UUID, code string) error {
	t, err := findTOTP(s.repo.db, id)
	if err != nil || t == nil || t.EnabledAt == nil {
		return err
	}
	if code == "" {
		return ErrTOTPRequired
	}
	return s.useTOTP(t, code, time.Now())
}

func (s *Service) adminUser(id uuid.UUID) (*user.User, error) {
	u, err := s.users.FindByID(id)
	if err == nil && !middleware.IsAdminRole(u.Role) {
		return nil, ErrForbidden
	}
	return u, err
}

type TOTPStatus struct {
	Enabled           bool `json:"enabled"`
	RecoveryCodesLeft int  `json:"recovery_codes_left"`
}

func (s *Service) TOTPStatus(id uuid.UUID) (*TOTPStatus, error) {
	if _, err := s.adminUser(id); err != nil {
		return nil, err
	}
	t, err := findTOTP(s.repo.db, id)
	if err != nil || t == nil || t.EnabledAt == nil {
		return &TOTPStatus{}, err
	}
	left := 0
	if t.Recovery != "" {
		left = strings.Count(t.Recovery, ",") + 1
	}
	return &TOTPStatus{Enabled: true, RecoveryCodesLeft: left}, nil
}

type TOTPSetup struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
}

// SetupTOTP tạo khoá mới. Đòi mật khẩu: người mượn được máy đang đăng nhập không tự gắn điện thoại của mình vào được.
func (s *Service) SetupTOTP(id uuid.UUID, password string) (*TOTPSetup, error) {
	u, err := s.adminUser(id)
	if err != nil {
		return nil, err
	}
	if !s.checkPassword(u, password) {
		return nil, ErrWrongPassword
	}
	if on, err := TOTPEnabled(s.repo.db, id); err != nil {
		return nil, err
	} else if on {
		return nil, ErrTOTPEnabled
	}
	key := make([]byte, 20)
	rand.Read(key)
	aead, err := s.totpAEAD()
	if err != nil {
		return nil, err
	}
	row := TOTP{UserID: id, Secret: base64.StdEncoding.EncodeToString(aead.Seal(nil, nil, key, id[:]))}
	if err := s.repo.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
		return nil, err
	}
	secret := totpBase32.EncodeToString(key)
	link := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + totpIssuer + ":" + u.Email,
		RawQuery: url.Values{"secret": {secret}, "issuer": {totpIssuer}}.Encode()}
	return &TOTPSetup{Secret: secret, OTPAuthURL: link.String()}, nil
}

// EnableTOTP: nhập đúng mã từ điện thoại thì bật, trả mã dự phòng (chỉ hiện 1 lần, DB lưu bản băm).
func (s *Service) EnableTOTP(id uuid.UUID, code string) ([]string, error) {
	u, err := s.adminUser(id)
	if err != nil {
		return nil, err
	}
	t, err := findTOTP(s.repo.db, id)
	switch {
	case err != nil:
		return nil, err
	case t == nil:
		return nil, ErrTOTPNotSetUp
	case t.EnabledAt != nil:
		return nil, ErrTOTPEnabled
	}
	now := time.Now()
	if err := s.useTOTP(t, code, now); err != nil {
		return nil, err
	}
	codes, hashes := make([]string, recoveryCodes), make([]string, recoveryCodes)
	for i := range codes {
		raw := rand.Text()[:12] // 60 bit
		codes[i], hashes[i] = raw[:4]+"-"+raw[4:8]+"-"+raw[8:], hashToken(raw)
	}
	err = s.repo.db.Model(&TOTP{}).Where("user_id = ?", id).
		Updates(map[string]any{"enabled_at": now, "recovery": strings.Join(hashes, ",")}).Error
	if err != nil {
		return nil, err
	}
	s.notify(u.Email, "Đã bật xác thực 2 lớp", "Tài khoản quản trị của bạn vừa bật xác thực 2 lớp."+notMe)
	return codes, s.repo.RevokeSessions(id, now)
}

func (s *Service) DisableTOTP(id uuid.UUID, password, code string) error {
	u, err := s.adminUser(id)
	if err != nil {
		return err
	}
	if !s.checkPassword(u, password) {
		return ErrWrongPassword
	}
	t, err := findTOTP(s.repo.db, id)
	if err != nil {
		return err
	}
	if t == nil || t.EnabledAt == nil {
		return ErrTOTPNotSetUp
	}
	if err := s.useTOTP(t, code, time.Now()); err != nil {
		return err
	}
	return s.removeTOTP(u)
}

// removeTOTP: gỡ xác thực 2 lớp thì mọi phiên của tài khoản đó phải đăng nhập lại, và báo cho chủ tài khoản.
func (s *Service) removeTOTP(u *user.User) error {
	if err := s.repo.db.Delete(&TOTP{}, "user_id = ?", u.UserID).Error; err != nil {
		return err
	}
	s.notify(u.Email, "Đã tắt xác thực 2 lớp", "Xác thực 2 lớp của tài khoản quản trị vừa bị tắt."+notMe)
	return s.repo.RevokeSessions(u.UserID, time.Now())
}

// ResetAdminTOTP: superadmin gỡ cho admin khác bị mất điện thoại. Của mình thì phải đi đường có mật khẩu + mã.
func (s *Service) ResetAdminTOTP(caller, id uuid.UUID) error {
	if caller == id {
		return ErrForbidden
	}
	u, err := s.adminUser(id)
	if err != nil {
		return err
	}
	return s.removeTOTP(u)
}

// ResetTOTP: đường thoát cho superadmin (cmd/api --reset-totp), cần quyền chạy lệnh trên máy chủ.
func ResetTOTP(db *gorm.DB, email string) error {
	u, err := user.NewRepository(db).FindByEmail(email)
	if err != nil {
		return err
	}
	if err := db.Delete(&TOTP{}, "user_id = ?", u.UserID).Error; err != nil {
		return err
	}
	return NewRepository(db).RevokeSessions(u.UserID, time.Now())
}

// ---------- handler ----------

type totpRequest struct {
	Password string `json:"password" binding:"max=72"`
	Code     string `json:"code" binding:"max=32"`
}

// withPassword: thao tác hỏi lại mật khẩu cũng bị giới hạn số lần sai như đăng nhập
func (h *Handler) withPassword(c *gin.Context, id uuid.UUID, do func() error) error {
	key := "reauth|" + id.String()
	if h.logins.take(key) > 0 {
		return ErrTooManyRequests
	}
	err := do()
	if err == nil {
		h.logins.reset(key)
	}
	return err
}

// GET /users/me/totp
func (h *Handler) TOTPStatus(c *gin.Context) {
	if id, ok := me(c); ok {
		res, err := h.svc.TOTPStatus(id)
		answer(c, res, err)
	}
}

// POST /users/me/totp/setup
func (h *Handler) SetupTOTP(c *gin.Context) {
	id, ok := me(c)
	if !ok {
		return
	}
	if req, ok := bind[totpRequest](c); ok {
		var res *TOTPSetup
		err := h.withPassword(c, id, func() (err error) { res, err = h.svc.SetupTOTP(id, req.Password); return })
		answer(c, res, err)
	}
}

// POST /users/me/totp/enable
func (h *Handler) EnableTOTP(c *gin.Context) {
	if id, ok := me(c); ok {
		if req, ok := bind[totpRequest](c); ok {
			codes, err := h.svc.EnableTOTP(id, req.Code)
			answer(c, gin.H{"recovery_codes": codes}, err)
		}
	}
}

// POST /users/me/totp/disable
func (h *Handler) DisableTOTP(c *gin.Context) {
	id, ok := me(c)
	if !ok {
		return
	}
	if req, ok := bind[totpRequest](c); ok {
		reply(c, h.withPassword(c, id, func() error { return h.svc.DisableTOTP(id, req.Password, req.Code) }))
	}
}

// DELETE /admin/admins/:id/totp
func (h *Handler) ResetAdminTOTP(c *gin.Context) { h.onAdmin(c, h.svc.ResetAdminTOTP) }

// onAdmin: superadmin (caller) làm do với tài khoản quản trị :id
func (h *Handler) onAdmin(c *gin.Context, do func(caller, id uuid.UUID) error) {
	caller, ok := me(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}
	reply(c, do(caller, id))
}

func answer(c *gin.Context, res any, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
