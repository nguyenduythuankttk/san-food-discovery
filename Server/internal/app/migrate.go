// Package app: phần khởi động dùng chung giữa server (cmd/api) và test tích hợp (Server/integration).
package app

import (
	"context"
	"fmt"
	"log"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/internal/auth"
	"github.com/nguyenduythuankttk/PBL4/server/internal/checkin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/favorite"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/history"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/training"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
)

// Migrate: dọn menu mồ côi, tạo / cập nhật bảng MySQL theo đúng thứ tự, chép dữ liệu cũ, index MongoDB, tạo admin.
// Chạy lại nhiều lần không lỗi, không nhân bản.
func Migrate(ctx context.Context, db *gorm.DB, mdb *mongo.Database, cfg *config.Config) error {
	if n, err := menu.DeleteOrphans(db); err != nil {
		return fmt.Errorf("Don dep bang menus loi: %w", err)
	} else if n > 0 {
		log.Printf("Da xoa %d dong menu tro toi quan/mon khong con ton tai", n)
	}

	// bảng users đi trước và đi riêng: lần đầu thêm cột email_verified_at cần đánh dấu tài khoản đang có
	if err := user.Migrate(db); err != nil {
		return fmt.Errorf("Migrate bang users loi: %w", err)
	}
	if err := db.AutoMigrate(
		&auth.RefreshToken{}, &auth.OAuthAccount{}, &auth.TOTP{},
		&store.Store{}, &store.StoreImage{},
	); err != nil {
		return fmt.Errorf("Migrate loi: %w", err)
	}
	// lần đầu có cột topic thì điền chủ đề cho món gốc đang có
	if err := food.Migrate(db); err != nil {
		return fmt.Errorf("Migrate bang mon loi: %w", err)
	}
	if err := food.SeedSizes(db); err != nil {
		return fmt.Errorf("Tao bang size loi: %w", err)
	}
	// N2: món cũ chưa có bản vi trong food_translations thì chép từ foods.name / description (lần 2 không thêm gì)
	if err := food.BackfillVI(db); err != nil {
		return fmt.Errorf("Chep ban vi cua mon loi: %w", err)
	}
	if err := menu.BackfillVariants(db); err != nil {
		return fmt.Errorf("Them size cho menu cu loi: %w", err)
	}
	if err := db.AutoMigrate(&menu.Menu{}); err != nil {
		return fmt.Errorf("Migrate loi: %w", err)
	}
	if err := db.AutoMigrate(
		&favorite.FavoriteStore{}, &favorite.FavoriteFood{},
		&history.SearchHistory{},
		&store.Suggestion{}, &store.Claim{}, &food.Suggestion{},
		&device.Device{},
		&scan.Scan{}, &scan.ScanResult{},
		&checkin.Checkin{},
		&training.TrainingJob{}, &training.TrainingPhoto{}, &training.PhotoCall{},
		&audit.Entry{},
	); err != nil {
		return fmt.Errorf("Migrate loi: %w", err)
	}
	if err := review.Migrate(ctx, db, mdb); err != nil {
		return fmt.Errorf("Chuyen danh gia sang MongoDB loi: %w", err)
	}
	if err := post.Migrate(ctx, mdb); err != nil {
		return fmt.Errorf("Tao index bai dang loi: %w", err)
	}
	if err := auth.SeedAdmin(user.NewRepository(db), cfg.Admin); err != nil {
		return fmt.Errorf("Tao tai khoan admin loi: %w", err)
	}
	return nil
}
