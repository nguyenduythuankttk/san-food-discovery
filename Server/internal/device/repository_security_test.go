package device

import (
	"errors"
	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
	"testing"
)

func TestConcurrentDetailsEditCannotUnlockDevice(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&Device{}); err != nil {
		t.Fatal(err)
	}
	d := Device{OwnerID: uuid.New(), Name: "Before", KeyHash: hashKey("test-key")}
	if err := db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&d).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	// Another admin still holds the old enabled snapshot while editing only the name.
	d.Disabled, d.Name = false, "After"
	repo := NewRepository(db)
	if err := repo.UpdateDetails(&d, &UpdateRequest{Name: &d.Name}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewService(repo).Authenticate("test-key"); !errors.Is(err, ErrDeviceDisabled) {
		t.Fatalf("key accepted after stale edit: %v", err)
	}
}
