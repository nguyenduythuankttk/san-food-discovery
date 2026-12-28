// Package checkin: check-in quán bằng QR dán tại quán hoặc bằng lượt quét món (HOP-DONG-API.md mục 4).
// Tìm quán gần (GET /stores/nearby) ở gói store.
package checkin

import (
	"context"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/geo"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

const MaxDistanceM = 100 // phải đứng trong bán kính này quanh quán mới check-in được

var errTooFast = errors.New("impossible travel since last check-in")

// tooFast: từ lần check-in trước tới đây trong elapsed thì phải đi nhanh hơn xe (dưới 100 km) hay máy bay (xa hơn).
// Vị trí do điện thoại gửi nên sửa được; luật này chặn 1 tài khoản "có mặt" khắp nơi trong vài phút.
// ponytail: chỉ so với lần check-in ngay trước. Muốn chắc hơn phải kiểm tính toàn vẹn của máy (Play Integrity).
func tooFast(distanceM float64, elapsed time.Duration) bool {
	const near = 1000 // quán sát nhau, GPS lệch
	kmh := 120.0
	if distanceM > 100_000 {
		kmh = 900
	}
	return distanceM > near && distanceM/1000 > kmh*elapsed.Hours()
}

// Checkin: mỗi user chỉ có 1 dòng cho 1 quán (lần đầu). Check-in lại trả dòng cũ với first_time = false.
type Checkin struct {
	CheckinID uint      `gorm:"primaryKey"`
	UserID    uuid.UUID `gorm:"type:char(36);not null;uniqueIndex:idx_checkin_user_store"`
	StoreID   uint      `gorm:"not null;uniqueIndex:idx_checkin_user_store"`
	Method    string    `gorm:"type:varchar(10);not null"` // qr | scan
	ScanID    *uint
	Latitude  float64 `gorm:"not null"` // vị trí điện thoại lúc check-in
	Longitude float64 `gorm:"not null"`
	CreatedAt time.Time
	Store     store.Store `gorm:"constraint:OnDelete:CASCADE" json:"-"` // belongs-to như bảng menus
	User      user.User   `gorm:"constraint:OnDelete:CASCADE" json:"-"`
}

type Request struct {
	StoreID   uint     `json:"store_id"  binding:"required"`
	Method    string   `json:"method"    binding:"required,oneof=qr scan"`
	QRToken   *string  `json:"qr_token"`
	ScanID    *uint    `json:"scan_id"`
	Latitude  *float64 `json:"latitude"  binding:"required,latitude"`
	Longitude *float64 `json:"longitude" binding:"required,longitude"`
}

type Handler struct {
	db    *gorm.DB
	scans *scan.Repository
	// Visited chạy sau lần check-in đầu tiên ở 1 quán: đánh giá quán đó viết từ trước bắt đầu được tính điểm (routes/checkin.go)
	Visited func(ctx context.Context, storeID uint, userID uuid.UUID) error
}

func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db, scans: scan.NewRepository(db)}
}

func fail(c *gin.Context, code int, msg string) {
	c.JSON(code, gin.H{"error": msg})
}

func internal(c *gin.Context, err error) {
	log.Printf("checkin: %v", err)
	fail(c, http.StatusInternalServerError, "internal server error")
}

func toJSON(ck *Checkin, first bool) gin.H {
	return gin.H{"checkin_id": ck.CheckinID, "store_id": ck.StoreID, "first_time": first, "created_at": ck.CreatedAt}
}

// POST /checkins (JWT)
func (h *Handler) Create(c *gin.Context) {
	userID, _ := middleware.UserID(c) // RequireAuth đứng trước
	var req Request
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if req.Method == "qr" && (req.QRToken == nil || *req.QRToken == "") {
		fail(c, http.StatusBadRequest, "qr_token required")
		return
	}
	if req.Method == "scan" && req.ScanID == nil {
		fail(c, http.StatusBadRequest, "scan_id required")
		return
	}
	var st store.Store
	if err := h.db.First(&st, req.StoreID).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "store not found")
		return
	} else if err != nil {
		internal(c, err)
		return
	}
	if st.HiddenAt != nil {
		fail(c, http.StatusNotFound, "store not found")
		return
	}
	switch req.Method {
	case "qr":
		if st.QRToken == nil || subtle.ConstantTimeCompare([]byte(*st.QRToken), []byte(*req.QRToken)) != 1 {
			fail(c, http.StatusBadRequest, "invalid qr token")
			return
		}
	case "scan": // lượt quét phải là của user (hoặc từ máy quét user được chia sẻ)
		if _, err := h.scans.FindVisible(*req.ScanID, userID); errors.Is(err, gorm.ErrRecordNotFound) {
			fail(c, http.StatusNotFound, "scan not found")
			return
		} else if err != nil {
			internal(c, err)
			return
		}
	}
	if geo.DistanceM(*req.Latitude, *req.Longitude, st.Latitude, st.Longitude) > MaxDistanceM {
		fail(c, http.StatusForbidden, "too far from store")
		return
	}

	ck := Checkin{UserID: userID, StoreID: st.StoreID, Method: req.Method, Latitude: *req.Latitude, Longitude: *req.Longitude}
	if req.Method == "scan" {
		ck.ScanID = req.ScanID
	}
	first := true
	err := h.db.Transaction(func(tx *gorm.DB) error {
		// khoá dòng users của người gọi: nhiều check-in gửi cùng lúc chạy lần lượt, cái sau thấy cái trước nên không cái nào
		// né được luật đi quá nhanh, bấm 2 lần không ra 2 dòng. SQLite bỏ qua FOR UPDATE.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("user_id").Take(&user.User{}, "user_id = ?", userID).Error; err != nil {
			return err
		}
		var old []Checkin // mọi quán đã check-in, mới trước
		if err := tx.Where("user_id = ?", userID).Order("created_at DESC, checkin_id DESC").Find(&old).Error; err != nil {
			return err
		}
		for i := range old {
			if old[i].StoreID == st.StoreID {
				ck, first = old[i], false
				return nil
			}
		}
		if len(old) > 0 && tooFast(geo.DistanceM(ck.Latitude, ck.Longitude, old[0].Latitude, old[0].Longitude), time.Since(old[0].CreatedAt)) {
			return errTooFast
		}
		return tx.Create(&ck).Error
	})
	switch {
	case errors.Is(err, errTooFast):
		fail(c, http.StatusForbidden, err.Error())
	case err != nil:
		internal(c, err)
	case !first:
		c.JSON(http.StatusOK, toJSON(&ck, false))
	default:
		if h.Visited != nil {
			if err := h.Visited(c.Request.Context(), st.StoreID, userID); err != nil { // check-in đã lưu
				log.Printf("checkin: tinh lai diem quan %d: %v", st.StoreID, err)
			}
		}
		c.JSON(http.StatusCreated, toJSON(&ck, true))
	}
}

type listItem struct {
	StoreID   uint      `json:"store_id"`
	StoreName string    `json:"store_name"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Method    string    `json:"method"`
	CreatedAt time.Time `json:"created_at"`
	ScanID    *uint     `json:"scan_id"`    // null khi check-in bằng QR
	FoodLabel *string   `json:"food_label"` // món của lượt quét: món đã xác nhận, chưa có thì món hạng 1; null khi QR hoặc nhóm không phải món ăn
}

// GET /checkins (JWT): các quán đã check-in, cũ trước mới sau (vệt trên bản đồ). 1 truy vấn.
func (h *Handler) List(c *gin.Context) {
	userID, _ := middleware.UserID(c)
	items := []listItem{}
	err := h.db.Table("checkins").
		Select("checkins.store_id, stores.name AS store_name, stores.latitude, stores.longitude, checkins.method, checkins.created_at, "+
			"checkins.scan_id, foods.label AS food_label").
		Joins("JOIN stores ON stores.store_id = checkins.store_id").
		Joins("LEFT JOIN scans ON scans.scan_id = checkins.scan_id").
		Joins("LEFT JOIN scan_results ON scan_results.scan_id = scans.scan_id AND scan_results.`rank` = 1"). // rank là từ khoá MySQL 8
		Joins("LEFT JOIN foods ON foods.food_id = COALESCE(scans.confirmed_food_id, scan_results.food_id) AND NOT foods.not_dish").
		Where("checkins.user_id = ?", userID).Order("checkins.created_at, checkins.checkin_id").Scan(&items).Error
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}
