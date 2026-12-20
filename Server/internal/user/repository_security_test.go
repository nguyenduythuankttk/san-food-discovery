package user

import (
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
	"testing"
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
	if err := repo.Update(&u); err != nil {
		t.Fatal(err)
	}
	saved, err := repo.FindByID(u.UserID)
	if err != nil || saved.TokenVersion != 2 || saved.Role != "user" || saved.UserName != "After" {
		t.Fatalf("profile changed security state: %+v %v", saved, err)
	}
}
