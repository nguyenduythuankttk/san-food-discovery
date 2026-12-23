package store

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"gorm.io/gorm"
	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)
type Handler struct{
	svc *Service
	images *upload.Uploader
}
func NewHandler(svc *Service, images *upload.Uploader) (*Handler){
	return &Handler{svc: svc, images: images}
}
func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrStoreNotFound), errors.Is(err, ErrImageNotFound), errors.Is(err, ErrSuggestionNotFound),
		errors.Is(err, ErrClaimNotFound), errors.Is(err, ErrNoStore):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNotSeller):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrAlreadyOwner), errors.Is(err, ErrStoreOwned), errors.Is(err, ErrClaimPending),
		errors.Is(err, ErrStoreHidden), errors.Is(err, ErrTooManyImages):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrDuplicatedKey):
		c.JSON(http.StatusConflict, gin.H{"error": "place_id already exists"})
	default:
		log.Printf("store: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
// bindCreate đọc CreateRequest (admin tạo quán, chủ quán tự tạo, đề nghị quán), bỏ khoảng trắng 2 đầu tên/địa chỉ
// trước khi kiểm luật để "   " bị required chặn như chuỗi rỗng (SV-STORE-052). Lỗi thì đã ghi 400.
func bindCreate(c *gin.Context, req *CreateRequest) bool {
	return httpx.BindJSONAfter(c, req, func() {
		req.Name, req.Address = strings.TrimSpace(req.Name), strings.TrimSpace(req.Address)
	})
}
func(h *Handler) CreateStore(c *gin.Context) {
	var req CreateRequest
	if !bindCreate(c, &req) {
		return
	}
	res, err := h.svc.CreateStore(&req)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, res) 
}
func (h *Handler) ListStores(c *gin.Context) {
	var q ListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.ListStore(q)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// POST /stores/nearby {latitude, longitude, radius_m, food_id, limit} (JWT). GET cùng tham số trên URL: chỉ còn cho bản app cũ.
func (h *Handler) Nearby(c *gin.Context) {
	q := NearbyQuery{RadiusM: 100, Limit: 30}
	if err := httpx.BindInput(c, &q); err != nil {
		httpx.BindError(c, err)
		return
	}
	items, err := h.svc.Nearby(q)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// GetStore: GET /stores/:id (công khai) và GET /admin/stores/:id. Quán bị ẩn vì điểm thấp công khai coi như
// không có (QR pbl4://stores/<id> cũ, link cũ); admin xem ở route admin, chủ quán xem quán mình ở GET /users/me/store.
func (h *Handler) GetStore(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.GetStore(id)
	if err == nil && res.Hidden && !middleware.IsAdminRole(c.GetString(middleware.ContextRole)) {
		err = ErrStoreNotFound
	}
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpdateStore(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	var req UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if !middleware.IsAdminRole(c.GetString(middleware.ContextRole)) {
		req.PlaceID = nil // chủ quán (PATCH /users/me/store): place_id là mã quán bên ngoài do admin nhập (SV-STORE-064)
	}
	res, err := h.svc.UpdateStore(id, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) DeleteStore(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteStore(id); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListImages(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.ListImages(id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) AddImages(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	uploaderID, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	// JSON {"urls"} hoặc multipart field "image" (tối đa 10 file): server tự đẩy lên R2 rồi lưu link
	var req AddImagesRequest
	if upload.IsMultipart(c) {
		if req.URLs, ok = h.images.Images(c, 10); !ok {
			return
		}
	} else if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	} else if !middleware.IsAdminRole(c.GetString(middleware.ContextRole)) && !h.images.RequireOwned(c, req.URLs) {
		return // chủ quán (POST /users/me/store/images) chỉ gửi link ảnh đã tải lên qua /uploads
	}
	res, err := h.svc.AddImages(id, uploaderID, &req)
	if err != nil {
		if upload.IsMultipart(c) {
			h.images.Discard(c, req.URLs)
		}
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (h *Handler) DeleteImage(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	imageID, ok := httpx.ParseID(c, "image_id")
	if !ok {
		return
	}
	if err := h.svc.DeleteImage(id, imageID); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GET /admin/stores/:id/qr-token: xem mã (chưa có thì tạo). POST: tạo mã mới khi mã cũ bị lộ.
func (h *Handler) QRToken(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.QRToken(id, c.Request.Method == http.MethodPost)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
