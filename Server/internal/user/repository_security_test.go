package user

import (
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
	"testing"

	"gorm.io/gorm"
)

func TestProfileEditPreservesNewTokenVersionAndRole(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&User{}); err != nil {
		t.Fatal(err)
	}
	u := User{UserName: "Before", Email: "profile@example.test", Role: "admin"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&User{}).Where("user_id = ?", u.UserID).Updates(map[string]any{"token_version": 2, "role": "user"}).Error; err != nil {
		t.Fatal(err)
	}
	u.UserName = "After"
	repo := NewRepository(db)
	if err := repo.Update(&u, "UserName"); err != nil {
		t.Fatal(err)
	}
	saved, err := repo.FindByID(u.UserID)
	if err != nil || saved.TokenVersion != 2 || saved.Role != "user" || saved.UserName != "After" {
		t.Fatalf("profile changed security state: %+v %v", saved, err)
	}
}

// Lưu tên đúng lúc ảnh đại diện vừa được đổi: không được ghi lại link ảnh cũ, file đó đã bị xoá.
func TestNameEditKeepsConcurrentAvatarChange(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&User{}); err != nil {
		t.Fatal(err)
	}
	old := "http://img/cu.jpg"
	u := User{UserName: "Trước", Email: "anh@example.test", Avatar: &old}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	changed := false
	db.Callback().Query().After("gorm:query").Register("doi_anh", func(tx *gorm.DB) { // hồ sơ vừa đọc xong thì request khác đổi ảnh
		if !changed {
			changed = true
			tx.Session(&gorm.Session{NewDB: true}).Exec("UPDATE users SET avatar = 'http://img/moi.jpg'")
		}
	})
	repo, name := NewRepository(db), "Sau"
	if _, err := NewService(repo).UpdateMe(u.UserID, UpdateRequest{Username: &name}); err != nil {
		t.Fatal(err)
	}
	if saved, err := repo.FindByID(u.UserID); err != nil || saved.UserName != "Sau" || *saved.Avatar != "http://img/moi.jpg" {
		t.Fatalf("ten %q, anh %q, loi %v", saved.UserName, *saved.Avatar, err)
	}
}
