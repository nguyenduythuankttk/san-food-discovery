package routes

import (
	"context"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
)

func registerUser(rg *gin.RouterGroup, db *gorm.DB, mdb *mongo.Database, cfg *config.Config, images *upload.Uploader, reviews ...*review.Repository) {
	repo := user.NewRepository(db)
	svc := user.NewService(repo)
	h := user.NewHandler(svc, images)

	users := rg.Group("/users")
	{
		users.GET("/:id", h.GetProfile)

		auth := users.Group("", middleware.RequireAuth(cfg), requireActiveUser(db))
		{
			auth.GET("/me", h.GetMe)
			auth.PATCH("/me", h.UpdateMe)
			auth.PUT("/me/avatar", h.UpdateAvatar)
			auth.POST("/me/seller", h.BecomeSeller)
			if mdb == nil { // test dựng router không có MongoDB
				auth.DELETE("/me", releaseStore(db), h.DeleteMe)
			} else {
				auth.DELETE("/me", releaseStore(db), deleteUserContent(db, mdb, post.NewRepository(db, mdb), reviews, images), h.DeleteMe)
			}
		}
	}
}

// deleteUserContent đặt trước handler xoá tài khoản: MySQL xoá xong (204) mới xoá bài, bình luận, đánh giá,
// trả lời, react của người đó trong MongoDB và file ảnh của chúng. Lỗi chỉ ghi log, không trả cho người dùng
// (tài khoản đã xoá rồi); phần còn sót thì go run ./cmd/cleanup dọn sau.
func deleteUserContent(db *gorm.DB, mdb *mongo.Database, posts *post.Repository, reviews []*review.Repository, images *upload.Uploader) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Writer.Status() != http.StatusNoContent {
			return
		}
		id, _ := middleware.UserID(c)
		ctx := context.WithoutCancel(c.Request.Context())
		urls, err := posts.DeleteByUser(ctx, id.String())
		if err != nil {
			log.Printf("xoa tai khoan %s: bai dang MongoDB: %v", id, err)
		}
		for _, r := range reviews {
			more, err := r.DeleteByUser(ctx, id.String())
			if err != nil {
				log.Printf("xoa tai khoan %s: danh gia MongoDB: %v", id, err)
			}
			urls = append(urls, more...)
		}
		if images == nil {
			return
		}
		// ảnh còn được chỗ khác dùng (vd ảnh quán người đó gắn vào đánh giá) thì giữ file (SV-SOCIAL-080);
		// không kiểm được thì giữ hết, go run ./cmd/cleanup dọn file không ai dùng sau
		used, err := upload.InUse(ctx, db, mdb, urls)
		if err != nil {
			log.Printf("xoa tai khoan %s: kiem tra anh con dung: %v", id, err)
			return
		}
		drop := urls[:0]
		for _, u := range urls {
			if !used[u] {
				drop = append(drop, u)
			}
		}
		images.Discard(c, drop)
	}
}
