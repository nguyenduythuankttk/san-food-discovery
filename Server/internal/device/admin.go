package device

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// POST /admin/devices: admin đăng ký thiết bị và nhận key đúng một lần.
func (h *Handler) AdminCreate(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var req AdminCreateRequest
	if !httpx.BindJSONAfter(c, &req, func() { trimName(&req.Name) }) {
		return
	}
	res, err := h.svc.Create(userID, &CreateRequest{Name: req.Name, Latitude: req.Latitude, Longitude: req.Longitude})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// GET /admin/devices?q=&page=&size=: bao gồm thiết bị của tất cả chủ sở hữu.
func (h *Handler) AdminList(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var q ListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	res, err := h.svc.ListAll(userID, &q)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// POST /admin/devices/:id/rotate-key: tạo lại device key (key cũ hết hiệu lực), admin nhận key mới đúng một lần.
func (h *Handler) AdminRotateKey(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.RotateKeyByAdmin(id, userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// PATCH /admin/devices/:id: cập nhật tên và vị trí lắp đặt.
func (h *Handler) AdminUpdate(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	var req UpdateRequest
	if !httpx.BindJSONAfter(c, &req, func() {
		if req.Name != nil {
			trimName(req.Name)
		}
	}) {
		return
	}
	res, err := h.svc.UpdateByAdmin(id, userID, &req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
