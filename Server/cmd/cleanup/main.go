// Dọn dữ liệu mồ côi giữa MySQL và MongoDB (N5-H8). Mặc định CHỈ LIỆT KÊ, không xoá gì:
//
//	cd Server && go run ./cmd/cleanup           liệt kê
//	cd Server && go run ./cmd/cleanup --apply   xoá đúng những thứ vừa liệt kê
//
// Mồ côi:
//   - bài, bình luận, trả lời, react, đánh giá của người dùng đã xoá / không có trong MySQL;
//   - bình luận của bài không còn; đánh giá của quán / món không còn;
//   - file ảnh trong R2 / UPLOAD_DIR không chỗ nào dùng, cũ hơn 24 giờ (ảnh vừa tải lên có thể chưa kịp gắn vào bài);
//   - email, tên, SĐT còn giữ trong tài khoản xoá trước khi DELETE /users/me biết ẩn danh.
//
// Đọc Server/.env như cmd/api. Xoá người dùng mồ côi bằng đúng hàm của DELETE /users/me (tính lại điểm quán).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
)

func main() {
	apply := flag.Bool("apply", false, "xoá những thứ liệt kê (mặc định chỉ liệt kê)")
	flag.Parse()
	cfg := config.Load()
	db, err := gorm.Open(mysql.Open(cfg.DB.DSN()), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatalf("Khong ket noi duoc MySQL: %v", err)
	}
	mclient, err := mongo.Connect(options.Client().ApplyURI(cfg.Mongo.URI))
	if err != nil {
		log.Fatalf("Khong ket noi duoc MongoDB: %v", err)
	}
	ctx := context.Background()
	defer mclient.Disconnect(ctx)
	c := newCleaner(db, mclient.Database(cfg.Mongo.DB))
	if cfg.R2.Bucket != "" {
		r2, err := storage.NewR2(cfg.R2)
		if err != nil {
			log.Fatalf("R2: %v", err)
		}
		c.stores = append(c.stores, r2)
	}
	if cfg.Upload.Dir != "" {
		local, err := storage.NewLocal(cfg.Upload.Dir, cfg.Upload.PublicURL)
		if err != nil {
			log.Fatalf("UPLOAD_DIR: %v", err)
		}
		c.stores = append(c.stores, local)
	}
	if err := c.scan(ctx); err != nil {
		log.Fatal(err)
	}
	for _, line := range c.report {
		fmt.Println(line)
	}
	fmt.Printf("Tổng: %d mục mồ côi.\n", len(c.report))
	if !*apply || len(c.report) == 0 {
		if len(c.report) > 0 {
			fmt.Println("Chưa xoá gì. Kiểm danh sách rồi chạy lại với --apply để xoá.")
		}
		return
	}
	if err := c.apply(ctx); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Đã xoá xong.")
}

// fileStore: storage.R2 hoặc storage.Local
type fileStore interface {
	List(ctx context.Context) ([]storage.Object, error)
	Remove(ctx context.Context, url string) error
}

type cleaner struct {
	db     *gorm.DB
	mdb    *mongo.Database
	stores []fileStore
	now    time.Time

	report      []string
	users       map[string]bool          // người dùng mồ côi gặp trong MongoDB
	comments    []bson.ObjectID          // bình luận của bài không còn
	targets     map[string]map[uint]bool // collection đánh giá -> quán / món không còn
	images      []string                 // ảnh của document sẽ xoá
	unusedFiles []string
}

func newCleaner(db *gorm.DB, mdb *mongo.Database) *cleaner {
	return &cleaner{db: db, mdb: mdb, now: time.Now(), users: map[string]bool{}, targets: map[string]map[uint]bool{}}
}

func (c *cleaner) add(format string, args ...any) {
	c.report = append(c.report, fmt.Sprintf(format, args...))
}

func short(s *string) string {
	if s == nil {
		return ""
	}
	r := []rune(*s)
	if len(r) > 50 {
		r = append(r[:50], '…')
	}
	return string(r)
}

func set[T comparable](db *gorm.DB, query string) (map[T]bool, error) {
	var ids []T
	err := db.Raw(query).Scan(&ids).Error
	out := make(map[T]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

func each[T any](ctx context.Context, coll *mongo.Collection, fn func(T)) error {
	cur, err := coll.Find(ctx, bson.M{})
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc T
		if err := cur.Decode(&doc); err != nil {
			return err
		}
		fn(doc)
	}
	return cur.Err()
}

func (c *cleaner) scan(ctx context.Context) error {
	users, err := set[string](c.db, "SELECT user_id FROM users WHERE deleted_at IS NULL")
	if err != nil {
		return err
	}
	stores, err := set[uint](c.db, "SELECT store_id FROM stores")
	if err != nil {
		return err
	}
	foods, err := set[uint](c.db, "SELECT food_id FROM foods")
	if err != nil {
		return err
	}
	used := map[string]bool{} // mọi link ảnh còn được dùng (kể cả của document mồ côi: ảnh đó đi theo document)
	use := func(urls []string) {
		for _, u := range urls {
			used[u] = true
		}
	}
	gone := func(uid string) bool {
		if users[uid] {
			return false
		}
		c.users[uid] = true
		return true
	}
	// react + trả lời của người dùng mồ côi trong 1 document
	extras := func(what string, reactions map[string]string, replies []post.Reply) {
		for uid := range reactions {
			if gone(uid) {
				c.add("[react] %s: react của người dùng không còn %s", what, uid)
			}
		}
		for _, rp := range replies {
			use(rp.Images)
			for uid := range rp.Reactions {
				if gone(uid) {
					c.add("[react] trả lời %s trong %s: react của người dùng không còn %s", rp.ID.Hex(), what, uid)
				}
			}
			if gone(rp.UserID) {
				c.add("[trả lời] %s trong %s: người viết không còn %s: %q", rp.ID.Hex(), what, rp.UserID, short(rp.Content))
				c.images = append(c.images, rp.Images...)
			}
		}
	}

	posts := map[bson.ObjectID]bool{}
	err = each(ctx, c.mdb.Collection("posts"), func(p post.Post) {
		posts[p.ID] = true
		use(p.Images)
		what := "bài " + p.ID.Hex()
		if gone(p.UserID) {
			c.add("[bài] %s: người đăng không còn %s (xoá cả bình luận dưới bài): %q", p.ID.Hex(), p.UserID, short(p.Caption))
			c.images = append(c.images, p.Images...)
		}
		extras(what, p.Reactions, nil)
	})
	if err != nil {
		return err
	}
	err = each(ctx, c.mdb.Collection("post_comments"), func(cm post.Comment) {
		use(cm.Images)
		what := "bình luận " + cm.ID.Hex()
		switch {
		case !posts[cm.PostID]:
			c.add("[bình luận] %s: bài %s không còn: %q", cm.ID.Hex(), cm.PostID.Hex(), short(cm.Content))
			c.comments = append(c.comments, cm.ID)
			c.images = append(c.images, cm.Images...)
			for _, rp := range cm.Replies {
				use(rp.Images)
				c.images = append(c.images, rp.Images...)
			}
			return
		case gone(cm.UserID):
			c.add("[bình luận] %s: người viết không còn %s: %q", cm.ID.Hex(), cm.UserID, short(cm.Content))
			c.images = append(c.images, cm.Images...)
		}
		extras(what, cm.Reactions, cm.Replies)
	})
	if err != nil {
		return err
	}
	for _, t := range []struct {
		coll, name string
		alive      map[uint]bool
	}{{"review_stores", "quán", stores}, {"review_foods", "món", foods}} {
		err = each(ctx, c.mdb.Collection(t.coll), func(rv review.Response) {
			use(rv.Images)
			id := rv.StoreID
			if t.coll == "review_foods" {
				id = rv.FoodID
			}
			what := fmt.Sprintf("đánh giá %s %s", t.name, rv.ReviewID.Hex())
			switch {
			case !t.alive[id]:
				c.add("[đánh giá] %s: %s %d không còn: %q", rv.ReviewID.Hex(), t.name, id, short(rv.Comment))
				if c.targets[t.coll] == nil {
					c.targets[t.coll] = map[uint]bool{}
				}
				c.targets[t.coll][id] = true
				c.images = append(c.images, rv.Images...)
				for _, rp := range rv.Replies {
					use(rp.Images)
					c.images = append(c.images, rp.Images...)
				}
				return
			case gone(rv.UserID):
				c.add("[đánh giá] %s (%s %d): người viết không còn %s: %q", rv.ReviewID.Hex(), t.name, id, rv.UserID, short(rv.Comment))
				c.images = append(c.images, rv.Images...)
			}
			extras(what, rv.Reactions, rv.Replies)
		})
		if err != nil {
			return err
		}
	}
	n, err := user.NewRepository(c.db).AnonymizeDeleted(false)
	if err != nil {
		return err
	}
	if n > 0 {
		c.add("[tài khoản] %d tài khoản đã xoá còn giữ email, tên, SĐT", n)
	}
	return c.scanFiles(ctx, used)
}

// scanFiles: file trong R2 / UPLOAD_DIR mà MySQL lẫn MongoDB không chỗ nào dùng
func (c *cleaner) scanFiles(ctx context.Context, used map[string]bool) error {
	if len(c.stores) == 0 {
		return nil
	}
	var urls []string
	err := c.db.Raw(`SELECT avatar FROM users WHERE avatar IS NOT NULL AND deleted_at IS NULL
		UNION ALL SELECT url FROM food_images UNION ALL SELECT url FROM store_images UNION ALL SELECT image_url FROM scans
		UNION ALL SELECT image_url FROM training_photos`).Scan(&urls).Error
	if err != nil {
		return err
	}
	var lists []jsonlist.Strings
	if err := c.db.Raw(`SELECT images FROM store_suggestions UNION ALL SELECT images FROM store_claims
		UNION ALL SELECT images FROM food_suggestions`).Scan(&lists).Error; err != nil {
		return err
	}
	for _, l := range lists {
		urls = append(urls, l...)
	}
	for _, u := range urls {
		used[u] = true
	}
	for _, s := range c.stores {
		objects, err := s.List(ctx)
		if err != nil {
			return err
		}
		for _, o := range objects {
			if !used[o.URL] && c.now.Sub(o.Modified) > 24*time.Hour {
				c.add("[ảnh] %s: không chỗ nào dùng (lưu lúc %s)", o.URL, o.Modified.Format("2006-01-02 15:04"))
				c.unusedFiles = append(c.unusedFiles, o.URL)
			}
		}
	}
	return nil
}

func (c *cleaner) apply(ctx context.Context) error {
	posts := post.NewRepository(c.db, c.mdb)
	reviews := map[string]*review.Repository{
		"review_stores": review.NewRepository(c.db, c.mdb, review.StoreTarget),
		"review_foods":  review.NewRepository(c.db, c.mdb, review.FoodTarget),
	}
	drop := append([]string{}, c.images...) // ảnh đi theo document bị xoá
	for uid := range c.users {
		images, err := posts.DeleteByUser(ctx, uid)
		if err != nil {
			return fmt.Errorf("xoá bài của %s: %w", uid, err)
		}
		drop = append(drop, images...)
		for _, r := range reviews {
			images, err := r.DeleteByUser(ctx, uid)
			if err != nil {
				return fmt.Errorf("xoá đánh giá của %s: %w", uid, err)
			}
			drop = append(drop, images...)
		}
	}
	if len(c.comments) > 0 {
		if _, err := c.mdb.Collection("post_comments").DeleteMany(ctx, bson.M{"_id": bson.M{"$in": c.comments}}); err != nil {
			return err
		}
	}
	for coll, ids := range c.targets {
		for id := range ids {
			if err := reviews[coll].DeleteTarget(ctx, id); err != nil {
				return err
			}
		}
	}
	if _, err := user.NewRepository(c.db).AnonymizeDeleted(true); err != nil {
		return err
	}
	// đã xoá xong document: ảnh còn được chỗ khác dùng (ảnh quán gắn vào đánh giá…) thì giữ file (SV-SOCIAL-080)
	used, err := upload.InUse(ctx, c.db, c.mdb, drop)
	if err != nil {
		return err
	}
	files := c.unusedFiles
	for _, url := range drop {
		if !used[url] {
			files = append(files, url)
		}
	}
	for _, url := range files {
		for _, s := range c.stores { // mỗi nơi lưu bỏ qua link không phải của nó
			if err := s.Remove(ctx, url); err != nil {
				log.Printf("xoá ảnh %s: %v", url, err)
			}
		}
	}
	return nil
}
