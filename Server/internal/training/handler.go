package training

import (
	"cmp"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"gorm.io/gorm"
)

const maxSamplesBody = 8 << 20

var sampleSHA1 = regexp.MustCompile(`^[0-9a-f]{40}$`)

type Handler struct {
	svc    *Service
	images *upload.Uploader // đọc ảnh scan khi admin nhận làm ảnh huấn luyện (candidates.go)
}

func NewHandler(svc *Service, images *upload.Uploader) *Handler {
	return &Handler{svc: svc, images: images}
}

func (h *Handler) Models(c *gin.Context) {
	out, err := h.svc.Models(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) ActivateModel(c *gin.Context) {
	version, ok := httpx.ParseID(c, "version")
	if !ok {
		return
	}
	out, err := h.svc.ai.ActivateModel(c.Request.Context(), version)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", out)
}

func (h *Handler) ModelReport(c *gin.Context) {
	version, ok := httpx.ParseID(c, "version")
	if !ok {
		return
	}
	out, err := h.svc.ai.ModelReport(c.Request.Context(), version)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", out)
}

type startJobRequest struct {
	Mode string `json:"mode" binding:"omitempty,oneof=head full"`
}

// StartJob: POST /admin/training-jobs {"mode"?: "head" | "full"}
func (h *Handler) StartJob(c *gin.Context) {
	startedBy, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var req startJobRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) { // không gửi body = cách nhanh như trước
		httpx.BindError(c, err)
		return
	}
	mode := cmp.Or(req.Mode, ModeHead)
	c.Set(audit.ContextDetail, "cách train: "+mode) // "full" gửi ảnh huấn luyện ra Kaggle
	out, err := h.svc.StartJob(c.Request.Context(), startedBy, mode)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

// CancelJob: POST /admin/training-jobs/:id/cancel
func (h *Handler) CancelJob(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.CancelJob(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) Jobs(c *gin.Context) {
	out, err := h.svc.Jobs(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) Samples(c *gin.Context) {
	id, _, ok := h.sampleFood(c)
	if !ok {
		return
	}
	out, err := h.svc.ai.Samples(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", out)
}

func (h *Handler) AddSamples(c *gin.Context) {
	id, label, ok := h.sampleFood(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSamplesBody)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request too large (max 8MB)"})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "malformed request"})
		}
		return
	}
	out, err := h.svc.ai.AddSamples(c.Request.Context(), id, label, c.Query("group"), c.GetHeader("Content-Type"), body)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", out)
}

func (h *Handler) SampleImage(c *gin.Context) {
	id, _, ok := h.sampleFood(c)
	if !ok {
		return
	}
	// Gin coi cả hậu tố .jpg là một phần của tên tham số.
	sha1, hasSuffix := strings.CutSuffix(c.Param("sha1.jpg"), ".jpg")
	if !hasSuffix || !sampleSHA1.MatchString(sha1) {
		c.JSON(http.StatusNotFound, gin.H{"error": "sample not found"})
		return
	}
	out, err := h.svc.ai.SampleImage(c.Request.Context(), id, sha1)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Data(http.StatusOK, "image/jpeg", out)
}

func (h *Handler) DeleteSample(c *gin.Context) {
	id, _, ok := h.sampleFood(c)
	if !ok {
		return
	}
	sha1 := c.Param("sha1")
	if !sampleSHA1.MatchString(sha1) {
		c.JSON(http.StatusNotFound, gin.H{"error": "sample not found"})
		return
	}
	if err := h.svc.ai.DeleteSample(c.Request.Context(), id, sha1); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) sampleFood(c *gin.Context) (uint, string, bool) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return 0, "", false
	}
	label, err := h.svc.repo.foodLabel(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "food not found"})
		} else {
			respondError(c, err)
		}
		return 0, "", false
	}
	return id, label, true
}

func respondError(c *gin.Context, err error) {
	var ai *aiclient.TrainingHTTPError
	switch {
	case errors.As(err, &ai):
		c.JSON(ai.Status, gin.H{"error": ai.Message})
	case errors.Is(err, aiclient.ErrTrainingUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": aiclient.ErrTrainingUnavailable.Error()})
	default:
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
