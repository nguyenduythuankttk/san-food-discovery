package device

import (
	"time"

	"github.com/google/uuid"
)

const (
	RoleOwner = "owner"
	RoleAdmin = "admin"
)

type CreateRequest struct {
	Name      string   `json:"name" binding:"required,max=100"`
	Latitude  *float64 `json:"latitude" binding:"omitempty,latitude"`
	Longitude *float64 `json:"longitude" binding:"omitempty,longitude"`
}

// Admin bắt buộc khai báo vị trí khi đăng ký ESP từ web.
type AdminCreateRequest struct {
	Name      string   `json:"name" binding:"required,max=100"`
	Latitude  *float64 `json:"latitude" binding:"required,latitude"`
	Longitude *float64 `json:"longitude" binding:"required,longitude"`
}

type UpdateRequest struct {
	Enabled   *bool    `json:"enabled"`
	Name      *string  `json:"name" binding:"omitempty,min=1,max=100"`
	Latitude  *float64 `json:"latitude" binding:"omitempty,latitude"`
	Longitude *float64 `json:"longitude" binding:"omitempty,longitude"`
}

type ListQuery struct {
	Page int    `form:"page,default=1" binding:"min=1,max=1000000"`
	Size int    `form:"size,default=10" binding:"min=1,max=30"`
	Q    string `form:"q" binding:"max=100"`
}

type ListResponse struct {
	Items []Response `json:"items"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}

type Response struct {
	Enabled    bool       `json:"enabled"`
	DeviceID   uint       `json:"device_id"`
	Name       string     `json:"name"`
	Latitude   *float64   `json:"latitude"`
	Longitude  *float64   `json:"longitude"`
	OwnerID    uuid.UUID  `json:"owner_id"`
	Role       string     `json:"role"` // owner; admin trong API quản trị (thiết bị của người khác)
	LastSeenAt *time.Time `json:"last_seen_at"`
	LanIP      *string    `json:"lan_ip"` // chỉ chủ (và admin) thấy, người ngoài nhận 404
	CreatedAt  time.Time  `json:"created_at"`
}

// HeartbeatRequest: ESP32 báo IPv4 trong mạng LAN của nó
type HeartbeatRequest struct {
	IP string `json:"ip" binding:"required"`
}

// CreatedResponse chỉ trả 1 lần lúc tạo: chủ thiết bị nạp DeviceKey vào firmware ESP32.
type CreatedResponse struct {
	Response
	DeviceKey string `json:"device_key"`
}
