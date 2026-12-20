package history

import (
	"os"
	"sync"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
)

// 2 request lưu cùng từ khoá chạy song song: cả 2 thành công, lịch sử chỉ 1 dòng (SV-MENU-059).
// SQLite không có khoá khoảng như InnoDB nên test chạy trên MySQL thật, database riêng sẽ bị ghi:
//
//	PBL4_TEST_MYSQL_DSN='user:pass@tcp(127.0.0.1:3329)/db_thu?parseTime=true&loc=Local' go test ./internal/history -run Parallel
func TestCreateParallelSameKeyword(t *testing.T) {
	dsn := os.Getenv("PBL4_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("PBL4_TEST_MYSQL_DSN chua dat")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{TranslateError: true, Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&user.User{}, &SearchHistory{}); err != nil {
		t.Fatal(err)
	}
	u := user.User{UserName: "song-song", Email: "song-song@history.test"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&u) })

	repo := NewRepository(db)
	for i := 0; i < 30; i++ {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for j := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[j] = repo.Create(&SearchHistory{UserID: u.UserID, Keyword: "cơm tấm"})
			}()
		}
		wg.Wait()
		var n int64
		db.Model(&SearchHistory{}).Where("user_id = ? AND keyword = ?", u.UserID, "cơm tấm").Count(&n)
		if errs[0] != nil || errs[1] != nil || n != 1 {
			t.Fatalf("lan %d: loi %v, %v; %d dong", i, errs[0], errs[1], n)
		}
		db.Where("user_id = ?", u.UserID).Delete(&SearchHistory{})
	}
}
