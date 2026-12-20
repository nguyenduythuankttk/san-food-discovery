package menu

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrMenuNotFound), errors.Is(err, store.ErrStoreNotFound), errors.Is(err, food.ErrFoodNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidPrice), errors.Is(err, ErrPriceTooHigh), errors.Is(err, ErrInvalidSize), errors.Is(err, ErrInvalidFood):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrAmbiguousFoodName):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrDuplicatedKey):
		c.JSON(http.StatusConflict, gin.H{"error": "menu item already exists"})
	default:
		log.Printf("menu: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

func key(c *gin.Context) (storeID, foodID uint, size string, ok bool) {
	if storeID, ok = httpx.ParseID(c, "id"); !ok {
		return
	}
	if foodID, ok = httpx.ParseID(c, "food_id"); !ok {
		return
	}
	return storeID, foodID, c.Param("size"), true
}

func (h *Handler) Create(c *gin.Context) {
	storeID, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	var req CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.Create(storeID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (h *Handler) Get(c *gin.Context) {
	storeID, foodID, size, ok := key(c)
	if !ok {
		return
	}
	res, err := h.svc.Get(storeID, foodID, size)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) List(c *gin.Context) {
	storeID, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.List(storeID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Update(c *gin.Context) {
	storeID, foodID, size, ok := key(c)
	if !ok {
		return
	}
	var req UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.Update(storeID, foodID, size, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Delete(c *gin.Context) {
	storeID, foodID, size, ok := key(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(storeID, foodID, size); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
