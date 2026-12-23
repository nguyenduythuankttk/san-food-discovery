package user

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"gorm.io/gorm"
)

type Handler struct {
	svc    *Service
	images *upload.Uploader
}

func NewHandler(svc *Service, images *upload.Uploader) *Handler {
	return &Handler{svc: svc, images: images}
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
	case errors.Is(err, gorm.ErrDuplicatedKey): // tài khoản khác lấy mất ngay sau bước kiểm tra
		c.JSON(http.StatusConflict, gin.H{"error": "email or phone already in use"})
	case errors.Is(err, ErrRoleChange):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrEmailNeedsOTP), errors.Is(err, ErrPhoneNeedsOTP):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		log.Printf("user: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

func (h *Handler) GetProfile(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	p, err := h.svc.GetPublicProfile(id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *Handler) GetMe(c *gin.Context) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	p, err := h.svc.GetProfile(id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}
func (h *Handler) UpdateMe(c *gin.Context) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}

	if req.AvatarURL != nil { // chỉ nhận ảnh server đã lưu; app/web gửi lại cả hồ sơ nên ảnh đang có (vd ảnh Google) được giữ
		old, err := h.svc.GetProfile(id)
		if err != nil {
			respondError(c, err)
			return
		}
		if (old.AvatarURL == nil || *old.AvatarURL != *req.AvatarURL) && !h.images.RequireOwned(c, []string{*req.AvatarURL}) {
			return
		}
	}
	p, err := h.svc.UpdateMe(id, req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// UpdateAvatar: PUT /users/me/avatar, multipart field "image"; đẩy lên R2 rồi lưu link vào avatar_url.
func (h *Handler) UpdateAvatar(c *gin.Context) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	urls, ok := h.images.Images(c, 1)
	if !ok {
		return
	}
	p, err := h.svc.UpdateMe(id, UpdateRequest{AvatarURL: &urls[0]})
	if err != nil {
		h.images.Discard(c, urls)
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// BecomeSeller: POST /users/me/seller, trả hồ sơ mới (role "seller")
func (h *Handler) BecomeSeller(c *gin.Context) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	p, err := h.svc.BecomeSeller(id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *Handler) DeleteMe(c *gin.Context) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	if err := h.svc.DeleteMe(id); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
