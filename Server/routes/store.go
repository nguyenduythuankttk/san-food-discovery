package routes

import (
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
)

func registerStore(api, admin *gin.RouterGroup, db *gorm.DB, cfg *config.Config, images *upload.Uploader, reviews *review.Repository) {
	h := store.NewHandler(store.NewService(store.NewRepository(db)), images)

	pub := api.Group("/stores")
	{
		pub.GET("", h.ListStores)
		// quán gần (ghim Home, check-in khi quét món): cần đăng nhập như lúc còn ở routes/checkin.go
		pub.POST("/nearby", middleware.RequireAuth(cfg), requireActiveUser(db), h.Nearby) // vị trí nằm trong body
		// ponytail: bản app trước 12/2026 còn gọi GET với vị trí trên URL; bỏ dòng này khi không còn máy nào dùng bản đó
		pub.GET("/nearby", middleware.RequireAuth(cfg), requireActiveUser(db), h.Nearby)
		pub.GET("/:id", h.GetStore)
		pub.GET("/:id/images", h.ListImages)
	}

	stores := admin.Group("/stores")
	{
		stores.GET("", h.AdminListStores) // có cả quán bị ẩn và người chủ
		stores.GET("/:id", h.GetStore)    // cả quán bị ẩn (GET /stores/:id công khai trả 404)
		stores.POST("", h.CreateStore)
		stores.POST("/:id/hide", h.Hide)
		stores.POST("/:id/unhide", h.Unhide)
		stores.PATCH("/:id", h.UpdateStore)
		stores.DELETE("/:id", deleteReviews(reviews), h.DeleteStore)
		stores.POST("/:id/images", h.AddImages)
		stores.DELETE("/:id/images/:image_id", h.DeleteImage)
		stores.GET("/:id/qr-token", h.QRToken)
		stores.POST("/:id/qr-token", h.QRToken)
	}

	// chủ quán (role seller): 1 quán, tự tạo hoặc nhận quán có sẵn. Sửa quán, ảnh, QR dùng lại handler admin
	// với :id = quán của mình (ownStore); menu ở routes/menu.go.
	me := api.Group("/users/me/store", middleware.RequireAuth(cfg), requireActiveUser(db))
	{
		me.GET("", h.MyStore)
		me.POST("", h.CreateMyStore)
		me.DELETE("/claim", h.DeleteMyClaim) // huỷ yêu cầu nhận quán đang chờ / bỏ thông báo bị từ chối
		own := me.Group("", ownStore(db))
		own.PATCH("", h.UpdateStore)
		own.DELETE("", deleteReviews(reviews), recountLeaver(reviews), h.LeaveStore) // 204 = xoá quán thì xoá cả đánh giá
		own.POST("/images", h.AddImages)
		own.DELETE("/images/:image_id", h.DeleteImage)
		own.GET("/qr-token", h.QRToken)
		own.POST("/qr-token", h.QRToken)
	}
	api.POST("/stores/:id/claim", middleware.RequireAuth(cfg), requireActiveUser(db), h.ClaimStore)
	claims := admin.Group("/store-claims")
	{
		claims.GET("", h.ListClaims)
		claims.POST("/:id/approve", recountOwner(db, reviews), h.ApproveClaim)
		claims.POST("/:id/reject", h.RejectClaim) // giữ yêu cầu (rejected_at, reject_reason) cho chủ quán đọc
	}

	// đề nghị quán: user gửi, admin duyệt thành quán thật hoặc từ chối
	api.POST("/store-suggestions", middleware.RequireAuth(cfg), requireActiveUser(db), h.SuggestStore)
	suggestions := admin.Group("/store-suggestions")
	{
		suggestions.GET("", h.ListSuggestions)
		suggestions.POST("/:id/approve", h.ApproveSuggestion)
		suggestions.DELETE("/:id", h.RejectSuggestion)
	}
}

// ownStore gắn :id = quán của người gọi, để chủ quán dùng lại handler admin (sửa quán, ảnh, menu, QR)
// mà không sửa được quán người khác. Chưa có quán thì 404.
func ownStore(db *gorm.DB) gin.HandlerFunc {
	repo := store.NewRepository(db)
	return func(c *gin.Context) {
		userID, _ := middleware.UserID(c)
		id, err := repo.OwnedStoreID(userID)
		if err != nil {
			log.Printf("own store: %v", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			return
		}
		if id == 0 {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": store.ErrNoStore.Error()})
			return
		}
		c.Params = append(c.Params, gin.Param{Key: "id", Value: strconv.FormatUint(uint64(id), 10)})
		c.Next()
	}
}

// releaseStore đặt trước handler xoá tài khoản: xoá xong (204) thì quán của người đó thành quán không chủ
// và yêu cầu nhận quán đang chờ bị huỷ (store.ReleaseOwner).
func releaseStore(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Writer.Status() != http.StatusNoContent {
			return
		}
		id, _ := middleware.UserID(c)
		if err := store.ReleaseOwner(db, id); err != nil {
			log.Printf("xoa tai khoan %s: go chu quan: %v", id, err)
		}
	}
}

// recountOwner đặt trước handler duyệt nhận quán: duyệt xong thì đánh giá người đó viết từ trước thôi tính vào điểm quán.
func recountOwner(db *gorm.DB, reviews *review.Repository) gin.HandlerFunc {
	return func(c *gin.Context) {
		var cl store.Claim // đọc trước: duyệt xong thì dòng này bị xoá
		err := db.Take(&cl, "claim_id = ?", c.Param("id")).Error
		c.Next()
		if err == nil {
			recount(c, reviews, cl.StoreID, cl.UserID)
		}
	}
}

// recountLeaver đặt trước handler bỏ quán: chỉ gỡ chủ (200) thì đánh giá cũ của người đó lại được xét như khách.
func recountLeaver(reviews *review.Repository) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
		userID, _ := middleware.UserID(c)
		recount(c, reviews, uint(id), userID)
	}
}

func recount(c *gin.Context, reviews *review.Repository, storeID uint, userID uuid.UUID) {
	if reviews == nil || c.Writer.Status() != http.StatusOK { // nil: test dựng router không có MongoDB
		return
	}
	if err := reviews.Recount(c.Request.Context(), storeID, userID); err != nil {
		log.Printf("%s: tinh lai diem quan %d: %v", c.FullPath(), storeID, err)
	}
}

// notStoreOwner: chủ quán không đánh giá (hay sửa đánh giá) quán của mình, khỏi tự nâng điểm.
func notStoreOwner(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, _ := middleware.UserID(c)
		var n int64
		if err := db.Model(&store.Store{}).Where("store_id = ? AND owner_id = ?", c.Param("id"), userID).Count(&n).Error; err != nil {
			log.Printf("review: kiem tra chu quan: %v", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			return
		}
		if n > 0 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "owners cannot review their own store"})
			return
		}
		c.Next()
	}
}
