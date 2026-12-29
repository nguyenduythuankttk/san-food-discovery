package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/training"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Liệt kê đúng dữ liệu mồ côi, --apply xoá hết, chạy lại thì danh sách rỗng. Cần MongoDB:
//
//	PBL4_TEST_MONGO_URI=mongodb://localhost:27017 go test ./cmd/cleanup -v
func TestCleanup(t *testing.T) {
	uri := os.Getenv("PBL4_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("đặt PBL4_TEST_MONGO_URI để chạy")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	must(err)
	mdb := client.Database("pbl4_test_" + uuid.NewString()[:8])
	t.Cleanup(func() { mdb.Drop(ctx); client.Disconnect(ctx) })

	db := testdb.Open(t)
	must(db.AutoMigrate(&user.User{}, &store.Store{}, &store.StoreImage{}, &store.Suggestion{}, &store.Claim{}, &food.Food{}, &food.FoodImage{}, &food.Suggestion{}, &scan.Scan{}, &training.TrainingPhoto{}))
	phone := "0900000001"
	bob, carol := user.User{UserName: "bob", Email: "b@x.vn"}, user.User{UserName: "carol", Email: "c@x.vn", Phone: &phone}
	must(db.Create(&bob).Error)
	must(db.Create(&carol).Error)
	must(db.Delete(&carol).Error) // xoá mềm, như tài khoản xoá trước khi có N5-H1
	quan := store.Store{Name: "Quán", Address: "Đà Nẵng"}
	must(db.Create(&quan).Error)
	must(db.Create(&food.Food{Name: "Phở", Label: "pho"}).Error)

	dir := t.TempDir()
	local, err := storage.NewLocal(dir, "http://img")
	must(err)
	file := func(name string, age time.Duration) string {
		path := filepath.Join(dir, name)
		must(os.WriteFile(path, []byte("x"), 0o644))
		must(os.Chtimes(path, time.Now().Add(-age), time.Now().Add(-age)))
		return "http://img/" + name
	}
	used, carolImg := file("dung.jpg", 48*time.Hour), file("carol.jpg", 48*time.Hour)
	file("le.jpg", 48*time.Hour) // không ai dùng, cũ -> xoá
	// ảnh minh chứng yêu cầu nhận quán (cả yêu cầu bị từ chối vẫn giữ để chủ quán xem lý do)
	must(db.Create(&store.Claim{StoreID: quan.StoreID, UserID: bob.UserID, Phone: "0900", Images: []string{file("claim.jpg", 48*time.Hour)}}).Error)
	must(db.Create(&food.Suggestion{UserID: bob.UserID, Key: "bun_mam", Name: "Bún mắm", Images: []string{file("goi-y-mon.jpg", 48*time.Hour)}}).Error)
	must(db.Create(&training.TrainingPhoto{UserID: bob.UserID, ImageURL: file("gop.jpg", 48*time.Hour)}).Error)
	file("moi.jpg", time.Minute) // không ai dùng nhưng vừa tải lên -> giữ

	text := func(s string) *string { return &s }
	now := time.Now()
	bobPost := post.Post{ID: bson.NewObjectID(), UserID: bob.UserID.String(), Images: []string{used},
		Reactions: map[string]string{"ghost": "love", bob.UserID.String(): "love"}, CreatedAt: now}
	carolPost := post.Post{ID: bson.NewObjectID(), UserID: carol.UserID.String(), Images: []string{carolImg}, CreatedAt: now}
	insert := func(coll string, doc any) {
		_, err := mdb.Collection(coll).InsertOne(ctx, doc)
		must(err)
	}
	insert("posts", bobPost)
	insert("posts", carolPost)
	reply := post.Reply{ID: bson.NewObjectID(), UserID: carol.UserID.String(), Content: text("carol trả lời"), CreatedAt: now}
	insert("post_comments", post.Comment{Reply: post.Reply{ID: bson.NewObjectID(), UserID: carol.UserID.String(),
		Content: text("Claude thu binh luan"), CreatedAt: now}, PostID: bobPost.ID})
	insert("post_comments", post.Comment{Reply: post.Reply{ID: bson.NewObjectID(), UserID: bob.UserID.String(),
		Content: text("bình luận còn lại"), CreatedAt: now}, PostID: bobPost.ID, Replies: []post.Reply{reply}})
	insert("post_comments", post.Comment{Reply: post.Reply{ID: bson.NewObjectID(), UserID: bob.UserID.String(),
		Content: text("bài đã mất"), CreatedAt: now}, PostID: bson.NewObjectID()})
	insert("review_stores", review.Response{ReviewID: bson.NewObjectID(), StoreID: 99, UserID: bob.UserID.String(), Score: 4, CreatedAt: now})
	insert("review_foods", review.Response{ReviewID: bson.NewObjectID(), FoodID: 1, UserID: carol.UserID.String(), Score: 2, CreatedAt: now})

	c := newCleaner(db, mdb)
	c.stores = []fileStore{local}
	must(c.scan(ctx))
	all := strings.Join(c.report, "\n")
	t.Log("danh sách:\n" + all)
	for _, want := range []string{"Claude thu binh luan", "carol trả lời", "bài đã mất", "quán 99 không còn", "món 1",
		"react của người dùng không còn ghost", "[bài] " + carolPost.ID.Hex(), "le.jpg",
		"[tài khoản] 1 tài khoản đã xoá còn giữ email, tên, SĐT"} {
		if !strings.Contains(all, want) {
			t.Errorf("danh sách thiếu %q:\n%s", want, all)
		}
	}
	for _, not := range []string{"moi.jpg", "dung.jpg", "goi-y-mon.jpg", "gop.jpg", "bình luận còn lại"} {
		if strings.Contains(all, not) {
			t.Errorf("danh sách không được có %q:\n%s", not, all)
		}
	}
	// chỉ liệt kê: chưa xoá gì
	if n, _ := mdb.Collection("post_comments").CountDocuments(ctx, bson.M{}); n != 3 {
		t.Fatalf("chưa --apply mà đã xoá: còn %d bình luận", n)
	}

	must(c.apply(ctx))
	again := newCleaner(db, mdb)
	again.stores = []fileStore{local}
	must(again.scan(ctx))
	if len(again.report) != 0 {
		t.Fatalf("sau --apply vẫn còn:\n%s", strings.Join(again.report, "\n"))
	}
	for name, kept := range map[string]bool{"dung.jpg": true, "moi.jpg": true, "claim.jpg": true, "goi-y-mon.jpg": true, "le.jpg": false, "carol.jpg": false} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != kept {
			t.Errorf("ảnh %s: còn = %v, muốn %v", name, err == nil, kept)
		}
	}
	var left user.User
	must(db.Unscoped().First(&left, "user_id = ?", carol.UserID).Error)
	if left.Email == "c@x.vn" || left.UserName == "carol" || left.Phone != nil {
		t.Errorf("tài khoản đã xoá vẫn còn %s, %s, %v", left.Email, left.UserName, left.Phone)
	}
	if n, _ := mdb.Collection("post_comments").CountDocuments(ctx, bson.M{}); n != 1 {
		t.Fatalf("còn %d bình luận, muốn 1 (bình luận của bob dưới bài của bob)", n)
	}
}
