package training

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"gorm.io/gorm"
)

// Duyệt ảnh scan người dùng đã xác nhận món (trang /training/): nhận thì ảnh thành ảnh huấn luyện của món đó
// (cùng đường POST /admin/foods/:id/training-samples -> AI /samples, nhóm "scan-<scan_id>"), bỏ thì đánh dấu rejected.
// scans.training_status: NULL = chưa duyệt.

const (
	candidateApproved = "approved"
	candidateRejected = "rejected"
)

type Candidate struct {
	ScanID      uint      `json:"scan_id"`
	FoodID      uint      `json:"food_id"`
	FoodName    string    `json:"food_name"`
	ImageURL    string    `json:"image_url"`
	Source      string    `json:"source"`
	ConfirmedAt time.Time `json:"confirmed_at"`
}

type candidateQuery struct {
	Page int `form:"page,default=1" binding:"min=1,max=1000000"`
	Size int `form:"size,default=12" binding:"min=1,max=50"`
}

// confirmedScans: scan đã xác nhận món, có ảnh (ứng viên khi training_status còn NULL).
// JOIN foods: món đã xoá thì không còn chỗ để nhận ảnh.
func confirmedScans(tx *gorm.DB) *gorm.DB {
	return tx.Table("scans").Joins("JOIN foods ON foods.food_id = scans.confirmed_food_id").
		Where("scans.confirmed_at IS NOT NULL AND scans.image_url <> ''")
}

// Candidates: GET /admin/training-candidates?page=&size=, xác nhận mới nhất trước
func (h *Handler) Candidates(c *gin.Context) {
	var q candidateQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	pending := func() *gorm.DB {
		return confirmedScans(h.svc.repo.db.WithContext(c.Request.Context())).Where("scans.training_status IS NULL")
	}
	out := struct {
		Items []Candidate `json:"items"`
		Total int64       `json:"total"`
	}{Items: []Candidate{}}
	if err := pending().Count(&out.Total).Error; err != nil {
		respondError(c, err)
		return
	}
	err := pending().
		Select("scans.scan_id, scans.confirmed_food_id AS food_id, foods.name AS food_name, scans.image_url, scans.source, scans.confirmed_at").
		Order("scans.confirmed_at DESC, scans.scan_id DESC").Offset((q.Page - 1) * q.Size).Limit(q.Size).Scan(&out.Items).Error
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// JudgeCandidate: POST /admin/training-candidates/:scan_id {"approve": bool}
func (h *Handler) JudgeCandidate(c *gin.Context) {
	id, ok := httpx.ParseID(c, "scan_id")
	if !ok {
		return
	}
	var req struct {
		Approve *bool `json:"approve" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	ctx := c.Request.Context()
	db := h.svc.repo.db.WithContext(ctx)
	var sc scan.Scan
	err := confirmedScans(db).Where("scans.scan_id = ?", id).
		Select("scans.scan_id, scans.confirmed_food_id, scans.image_url, scans.training_status").Take(&sc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "scan not found"})
		return
	}
	if err != nil {
		respondError(c, err)
		return
	}
	if sc.TrainingStatus != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "scan already reviewed"})
		return
	}
	status := candidateRejected
	if *req.Approve {
		status = candidateApproved
	}
	// Ghi trạng thái TRƯỚC khi gửi ảnh: admin khác bấm cùng lúc nhận 409 ngay, ảnh chỉ vào kho khi scan là approved (SV-TRAIN-044)
	res := db.Model(&scan.Scan{}).Where("scan_id = ? AND training_status IS NULL", id).Update("training_status", status)
	if res.Error != nil {
		respondError(c, res.Error)
		return
	}
	if res.RowsAffected == 0 { // admin khác vừa duyệt cùng lúc
		c.JSON(http.StatusConflict, gin.H{"error": "scan already reviewed"})
		return
	}
	if *req.Approve && !h.addScanSample(c, &sc) {
		// AI không nhận ảnh: trả scan về chờ duyệt (kể cả khi web đã ngắt kết nối)
		undo := h.svc.repo.db.WithContext(context.WithoutCancel(ctx)).Model(&scan.Scan{}).
			Where("scan_id = ? AND training_status = ?", id, candidateApproved).Update("training_status", nil)
		if undo.Error != nil {
			log.Printf("training: tra scan %d ve cho duyet: %v", id, undo.Error)
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"scan_id": id, "training_status": status})
}

// addScanSample đọc ảnh scan đã lưu (R2 / thư mục local) và gửi AI như ảnh admin tải lên; false = đã ghi lỗi.
func (h *Handler) addScanSample(c *gin.Context, sc *scan.Scan) bool {
	ctx := c.Request.Context()
	label, err := h.svc.repo.foodLabel(ctx, *sc.ConfirmedFoodID)
	if err != nil {
		respondError(c, err)
		return false
	}
	var body bytes.Buffer
	mp := multipart.NewWriter(&body)
	err = func() error {
		src, err := h.images.Open(ctx, sc.ImageURL)
		if err != nil {
			return err
		}
		defer src.Close()
		part, err := mp.CreateFormFile("image", fmt.Sprintf("scan-%d.jpg", sc.ScanID))
		if err == nil {
			_, err = io.Copy(part, io.LimitReader(src, maxSamplesBody))
		}
		if err == nil {
			err = mp.Close()
		}
		return err
	}()
	if err != nil {
		log.Printf("training: doc anh scan %d (%s): %v", sc.ScanID, sc.ImageURL, err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "cannot read scan image"})
		return false
	}
	group := fmt.Sprintf("scan-%d", sc.ScanID)
	out, err := h.svc.ai.AddSamples(ctx, *sc.ConfirmedFoodID, label, group, mp.FormDataContentType(), body.Bytes())
	if err != nil {
		respondError(c, err)
		return false
	}
	// AI trả 200 kể cả khi không đọc được ảnh ({"added":0,"invalid":1}): chỉ coi là nhận khi ảnh đã nằm trong bộ mẫu.
	var res struct {
		Added         int `json:"added"`
		Duplicate     int `json:"duplicate"`
		NearDuplicate int `json:"near_duplicate"`
	}
	if json.Unmarshal(out, &res) != nil || res.Added+res.Duplicate+res.NearDuplicate == 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "no valid image"})
		return false
	}
	return true
}
