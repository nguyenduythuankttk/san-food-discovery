package training

import (
	"time"

	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
)

type StatusEnum string

const (
	Pending StatusEnum = "Pending"
	Running StatusEnum = "Running"
	Done    StatusEnum = "Done"
	Failed  StatusEnum = "Failed"
)

// Cách train: "head" chỉ học lớp cuối trên máy chủ (vài chục giây), "full" học lại từ toàn bộ ảnh trên Kaggle (khoảng 2 giờ).
const (
	ModeHead = "head"
	ModeFull = "full"
)

type TrainingJob struct {
	JobID      uint                           `gorm:"primaryKey" json:"job_id"`
	StartedBy  uuid.UUID                      `gorm:"type:char(36);not null;index" json:"-"`
	Mode       string                         `gorm:"type:varchar(10);not null;default:head" json:"mode"`
	Status     StatusEnum                     `gorm:"type:varchar(20);not null" validate:"required,oneof=Pending Running Done Failed" json:"status"`
	Error      *string                        `gorm:"type:text" json:"error"`
	Progress   *string                        `gorm:"type:text" json:"progress"`           // câu tiến độ của AI, null khi chưa có / đã xong
	KaggleURL  *string                        `gorm:"type:varchar(255)" json:"kaggle_url"` // trang của lượt trên Kaggle (ModeFull)
	CreatedAt  time.Time                      `json:"created_at"`
	FinishedAt *time.Time                     `json:"finished_at"`
	Version    *int                           `json:"version"`
	Skipped    []aiclient.TrainingSkippedFood `gorm:"type:json;serializer:json" json:"skipped"`
	Metrics    *aiclient.TrainingMetrics      `gorm:"type:json;serializer:json" json:"metrics"`
}
