package routes

import (
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
)

// trustProxies: c.ClientIP() chỉ đọc X-Forwarded-For khi kết nối tới từ các IP này (TRUSTED_PROXIES), còn lại là IP
// của kết nối. Gin mặc định tin mọi nơi nên ai cũng tự khai IP để né giới hạn đăng nhập.
func trustProxies(r *gin.Engine, proxies []string) {
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := r.SetTrustedProxies(proxies); err != nil {
		log.Fatalf("TRUSTED_PROXIES sai (IP hoac dai IP, cach nhau dau phay): %v", err)
	}
	if len(proxies) > 0 {
		return
	}
	var once sync.Once
	r.Use(func(c *gin.Context) {
		if c.GetHeader("X-Forwarded-For") != "" {
			once.Do(func() {
				log.Printf("Request di qua proxy %s nhung chua khai TRUSTED_PROXIES: moi nguoi dung bi tinh chung 1 IP khi gioi han dang nhap", c.RemoteIP())
			})
		}
	})
}

// mdb (MongoDB): đánh giá món/quán và bài đăng; còn lại ở MySQL (db)
func Register(r *gin.Engine, db *gorm.DB, mdb *mongo.Database, cfg *config.Config) {
	trustProxies(r, cfg.TrustedProxies)
	r.Use(middleware.SecurityHeaders())
	r.GET("/health", health(db, mdb, strings.TrimRight(cfg.AIURL, "/")))
	r.GET("/privacy", privacy)
	// route lạ, sai method (Gin không bật 405), file không có ở /uploads: 404 JSON như mọi lỗi khác (SV-SYS-043).
	// Giữ chữ mặc định của Gin: web (training/index.js notWired) nhận "page not found" là backend chưa có route.
	r.NoRoute(func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"error": "404 page not found"}) })
	api := r.Group("/api/v1", audit.Record(db))
	// requireActiveUser: admin vừa bị xoá thì token còn hạn (15 phút) cũng không dùng được (N5-H7)
	admin := api.Group("/admin", middleware.RequireAuth(cfg), requireActiveUser(db), middleware.RequireAdmin())

	images := newUploader(r, cfg) // nil khi chưa cấu hình R2 hoặc UPLOAD_DIR
	storeReviews := review.NewRepository(db, mdb, review.StoreTarget)
	foodReviews := review.NewRepository(db, mdb, review.FoodTarget)

	account := registerAuth(api, admin, db, cfg)
	registerAudit(admin, db)
	registerTranslation(api, cfg)
	registerUser(api, db, mdb, cfg, images)
	registerDeleteMe(api, db, mdb, cfg, images, account.ConfirmOTP, storeReviews, foodReviews)
	registerFood(api, admin, db, cfg, images, foodReviews)
	registerRecommend(api, db, cfg)
	registerStore(api, admin, db, cfg, images, storeReviews)
	registerMenu(api, admin, db, cfg)
	registerReview(api, db, cfg, images, storeReviews, foodReviews)
	registerPost(api, db, mdb, cfg, images)
	registerFavorite(api, db, cfg)
	registerHistory(api, db, cfg)
	registerUpload(api, db, cfg, images)
	registerDevice(api, admin, db, cfg)
	ai := newAIClient(cfg) // scan và training dùng chung: aiclient nhớ ngưỡng model đang chạy (xem aiclient.Threshold)
	registerScan(api, admin, db, cfg, images, ai)
	registerTraining(api, admin, db, cfg, ai, images)
	registerStats(admin, db, cfg, images)
	registerCheckin(api, db, cfg, storeReviews)
	registerTranslate(api, db, mdb, cfg)
}
