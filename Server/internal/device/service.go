package device

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"net"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrDeviceNotFound  = errors.New("device not found")
	ErrDeviceDisabled  = errors.New("device disabled")
	ErrInvalidKey      = errors.New("invalid device key")
	ErrInvalidDetails  = errors.New("device name must contain 1 to 100 characters")
	ErrInvalidLocation = errors.New("provide both latitude (-90 to 90) and longitude (-180 to 180)")
	ErrInvalidLanIP    = errors.New("invalid lan ip")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashKey(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func toResponse(d *Device) Response {
	return Response{
		Enabled:    !d.Disabled,
		DeviceID:   d.DeviceID,
		Name:       d.Name,
		Latitude:   d.Latitude,
		Longitude:  d.Longitude,
		OwnerID:    d.OwnerID,
		Role:       RoleOwner,
		LastSeenAt: d.LastSeenAt,
		LanIP:      d.LanIP,
		CreatedAt:  d.CreatedAt,
	}
}

// owned trả thiết bị nếu user là chủ; người ngoài coi như không tồn tại (404)
func (s *Service) owned(id uint, userID uuid.UUID) (*Device, error) {
	d, err := s.repo.FindByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && d.OwnerID != userID {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) Create(ownerID uuid.UUID, req *CreateRequest) (*CreatedResponse, error) {
	name := strings.TrimSpace(req.Name)
	if err := validateDetails(name, req.Latitude, req.Longitude); err != nil {
		return nil, err
	}
	key, err := randomHex(24)
	if err != nil {
		return nil, err
	}
	d := &Device{OwnerID: ownerID, Name: name, KeyHash: hashKey(key), Latitude: req.Latitude, Longitude: req.Longitude}
	if err := s.repo.Create(d); err != nil {
		return nil, err
	}
	return &CreatedResponse{Response: toResponse(d), DeviceKey: key}, nil
}

func validateDetails(name string, lat, lng *float64) error {
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return ErrInvalidDetails
	}
	if (lat == nil) != (lng == nil) {
		return ErrInvalidLocation
	}
	if lat != nil && (math.IsNaN(*lat) || math.IsNaN(*lng) || math.IsInf(*lat, 0) || math.IsInf(*lng, 0) || math.Abs(*lat) > 90 || math.Abs(*lng) > 180) {
		return ErrInvalidLocation
	}
	return nil
}

func adminResponse(d *Device, userID uuid.UUID) Response {
	res := toResponse(d)
	if d.OwnerID != userID {
		res.Role = RoleAdmin
	}
	return res
}

func (s *Service) ListAll(userID uuid.UUID, q *ListQuery) (*ListResponse, error) {
	devices, total, err := s.repo.ListAll(q.Q, (q.Page-1)*q.Size, q.Size)
	if err != nil {
		return nil, err
	}
	items := make([]Response, len(devices))
	for i := range devices {
		items[i] = adminResponse(&devices[i], userID)
	}
	return &ListResponse{Items: items, Total: total, Page: q.Page, Size: q.Size}, nil
}

// GetByAdmin: admin xem mọi thiết bị, không cần là chủ (màn kiosk lớn trên web, N7)
func (s *Service) GetByAdmin(id uint, adminID uuid.UUID) (*Response, error) {
	d, err := s.repo.FindByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	res := adminResponse(d, adminID)
	return &res, nil
}

// UpdateByAdmin không thay đổi chủ sở hữu thiết bị.
func (s *Service) UpdateByAdmin(id uint, userID uuid.UUID, req *UpdateRequest) (*Response, error) {
	d, err := s.repo.FindByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	if req.Enabled != nil {
		d.Disabled = !*req.Enabled
	}
	if req.Name != nil {
		d.Name = strings.TrimSpace(*req.Name)
	}
	if req.Latitude != nil {
		d.Latitude = req.Latitude
	}
	if req.Longitude != nil {
		d.Longitude = req.Longitude
	}
	if err := validateDetails(d.Name, d.Latitude, d.Longitude); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateDetails(d, req); err != nil {
		return nil, err
	}
	res := adminResponse(d, userID)
	return &res, nil
}

func (s *Service) List(userID uuid.UUID) ([]Response, error) {
	devices, err := s.repo.ListByUser(userID)
	if err != nil {
		return nil, err
	}
	items := make([]Response, len(devices))
	for i := range devices {
		items[i] = toResponse(&devices[i])
	}
	return items, nil
}

func (s *Service) Get(id uint, userID uuid.UUID) (*Response, error) {
	d, err := s.owned(id, userID)
	if err != nil {
		return nil, err
	}
	res := toResponse(d)
	return &res, nil
}

func (s *Service) Delete(id uint, userID uuid.UUID) error {
	if _, err := s.owned(id, userID); err != nil {
		return err
	}
	return s.repo.Delete(id)
}

// RotateKey (chủ thiết bị) tạo device key mới, key cũ hết hiệu lực ngay. Dùng khi key bị lộ
// (vd lỡ commit lên GitHub). Lịch sử scan và vị trí giữ nguyên, chỉ phải nạp key mới vào firmware.
func (s *Service) RotateKey(id uint, userID uuid.UUID) (*CreatedResponse, error) {
	d, err := s.owned(id, userID)
	if err != nil {
		return nil, err
	}
	return s.rotate(d, toResponse(d))
}

// RotateKeyByAdmin: admin tạo lại key cho thiết bị bất kỳ (giống AdminCreate, admin nhận key để nạp firmware).
func (s *Service) RotateKeyByAdmin(id uint, adminID uuid.UUID) (*CreatedResponse, error) {
	d, err := s.repo.FindByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.rotate(d, adminResponse(d, adminID))
}

func (s *Service) rotate(d *Device, res Response) (*CreatedResponse, error) {
	key, err := randomHex(24)
	if err != nil {
		return nil, err
	}
	if err := s.repo.SetKey(d.DeviceID, hashKey(key)); err != nil {
		return nil, err
	}
	res.LanIP = nil // SetKey đã xoá lan_ip
	return &CreatedResponse{Response: res, DeviceKey: key}, nil
}

// Touch ghi thời điểm hoạt động gần nhất; RequireKey gọi sau khi request qua được kiểm tra tài khoản chủ.
func (s *Service) Touch(id uint) error { return s.repo.Touch(id) }

// Authenticate tìm thiết bị theo device key (chưa ghi last_seen_at, xem Touch)
func (s *Service) Authenticate(key string) (*Device, error) {
	if key == "" {
		return nil, ErrInvalidKey
	}
	d, err := s.repo.FindByKeyHash(hashKey(key))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidKey
	}
	if err != nil {
		return nil, err
	}
	if d.Disabled {
		return nil, ErrDeviceDisabled
	}
	return d, nil
}

// Heartbeat lưu IPv4 nội bộ ESP32 báo lên (10.x, 172.16-31.x, 192.168.x). App chỉ mở URL dựng từ IP này,
// nên không nhận IP công cộng, IPv6 hay chuỗi có cổng/đường dẫn.
func (s *Service) Heartbeat(deviceID uint, ip string) error {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil || parsed.To4() == nil || !parsed.IsPrivate() {
		return ErrInvalidLanIP
	}
	return s.repo.SetLanIP(deviceID, parsed.To4().String())
}
