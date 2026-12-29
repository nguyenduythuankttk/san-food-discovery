package routes

import (
	"context"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
)

func registerUser(rg *gin.RouterGroup, db *gorm.DB, mdb *mongo.Database, cfg *config.Config, images *upload.Uploader) {
	h := user.NewHandler(user.NewService(user.NewRepository(db)), images)

	users := rg.Group("/users")
	{
		users.GET("/:id", h.GetProfile)

		auth := users.Group("", middleware.RequireAuth(cfg), requireActiveUser(db))
		{
			auth.GET("/me", h.GetMe)
			auth.PATCH("/me", dropOldAvatar(db, mdb, images), h.UpdateMe)
			auth.PUT("/me/avatar", dropOldAvatar(db, mdb, images), h.UpdateAvatar)
			auth.POST("/me/seller", h.BecomeSeller)
		}
	}
}

// registerDeleteMe: DELETE /users/me {"otp"}. confirm kiểm mã OTP trước mọi bước xoá (auth.Handler.ConfirmOTP).
func registerDeleteMe(rg *gin.RouterGroup, db *gorm.DB, mdb *mongo.Database, cfg *config.Config, images *upload.Uploader, confirm gin.HandlerFunc, reviews ...*review.Repository) {
	h := user.NewHandler(user.NewService(user.NewRepository(db)), images)
	me := rg.Group("/users/me", middleware.RequireAuth(cfg), requireActiveUser(db))
	if mdb == nil { // test dựng router không có MongoDB
		me.DELETE("", confirm, releaseStore(db), h.DeleteMe)
		return
	}
	me.DELETE("", confirm, releaseStore(db), deleteUserContent(db, mdb, post.NewRepository(db, mdb), reviews, images), h.DeleteMe)
}

// dropOldAvatar đặt trước handler sửa hồ sơ: đổi ảnh đại diện xong thì xoá file cũ. Để lại thì không còn dòng nào nhắc tới
// nó, xoá tài khoản cũng không tìm ra.
func dropOldAvatar(db *gorm.DB, mdb *mongo.Database, images *upload.Uploader) gin.HandlerFunc {
	repo := user.NewRepository(db)
	return func(c *gin.Context) {
		id, _ := middleware.UserID(c)
		old, err := repo.FindByID(id)
		c.Next()
		if err != nil || old.Avatar == nil || c.Writer.Status() != http.StatusOK {
			return
		}
		if now, err := repo.FindByID(id); err == nil && now.Avatar != nil && *now.Avatar != *old.Avatar {
			dropUnused(c, db, mdb, images, []string{*old.Avatar})
		}
	}
}

// dropUnused xoá file ảnh của nội dung vừa xoá. Ảnh còn được chỗ khác dùng (vd ảnh quán người đó gắn vào đánh giá, SV-SOCIAL-080)
// thì giữ; không kiểm được thì giữ hết, go run ./cmd/cleanup dọn file không ai dùng sau.
func dropUnused(c *gin.Context, db *gorm.DB, mdb *mongo.Database, images *upload.Uploader, urls []string) {
	if images == nil || mdb == nil { // test dựng router không có nơi lưu ảnh, MongoDB
		return
	}
	// MongoDB chết thì mặc định đợi 30 giây, app chỉ đợi trả lời 15 giây
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
	defer cancel()
	used, err := upload.InUse(ctx, db, mdb, urls)
	if err != nil {
		log.Printf("%s: kiem tra anh con dung: %v", c.FullPath(), err)
		return
	}
	images.Discard(c, slices.DeleteFunc(urls, func(u string) bool { return used[u] }))
}

// accountImages: ảnh của tài khoản có link nằm ở MySQL (ảnh đại diện, ảnh góp dạy AI gửi riêng, ảnh xác minh nhận quán,
// đề nghị quán, gợi ý món).
func accountImages(db *gorm.DB, id uuid.UUID) ([]string, error) {
	var urls []string
	if err := db.Raw(`SELECT avatar FROM users WHERE user_id = ? AND avatar IS NOT NULL
		UNION ALL SELECT image_url FROM training_photos WHERE user_id = ? AND scan_id IS NULL AND image_url <> ''`, id, id).Scan(&urls).Error; err != nil {
		return nil, err
	}
	var lists []jsonlist.Strings
	err := db.Raw(`SELECT images FROM store_claims WHERE user_id = ? UNION ALL SELECT images FROM store_suggestions WHERE user_id = ?
		UNION ALL SELECT images FROM food_suggestions WHERE user_id = ?`, id, id, id).Scan(&lists).Error
	for _, l := range lists {
		urls = append(urls, l...)
	}
	return urls, err
}

// deleteUserContent đặt trước handler xoá tài khoản: MySQL xoá xong (204) mới xoá bài, bình luận, đánh giá, trả lời, react
// của người đó trong MongoDB, rồi mọi file ảnh của tài khoản. Lỗi chỉ ghi log, không trả cho người dùng (tài khoản đã xoá
// rồi); phần còn sót thì go run ./cmd/cleanup dọn sau.
func deleteUserContent(db *gorm.DB, mdb *mongo.Database, posts *post.Repository, reviews []*review.Repository, images *upload.Uploader) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, _ := middleware.UserID(c)
		urls, err := accountImages(db, id) // đọc trước: xoá xong là hết dòng để tra
		if err != nil {
			log.Printf("xoa tai khoan %s: tim anh: %v", id, err)
		}
		c.Next()
		if c.Writer.Status() != http.StatusNoContent {
			return
		}
		ctx := context.WithoutCancel(c.Request.Context())
		more, err := posts.DeleteByUser(ctx, id.String())
		if err != nil {
			log.Printf("xoa tai khoan %s: bai dang MongoDB: %v", id, err)
		}
		urls = append(urls, more...)
		for _, r := range reviews {
			more, err := r.DeleteByUser(ctx, id.String())
			if err != nil {
				log.Printf("xoa tai khoan %s: danh gia MongoDB: %v", id, err)
			}
			urls = append(urls, more...)
		}
		dropUnused(c, db, mdb, images, urls)
	}
}
