// Command seed nạp dữ liệu mẫu quanh 30 món của model AI (30VNFoods) vào MySQL + MongoDB khai báo trong .env:
// món (ảnh, size), quán ở Đà Nẵng (ảnh, menu), yêu thích, lịch sử tìm kiếm, đề nghị quán, thiết bị ESP32-CAM,
// scan (top 3 kết quả), đánh giá món/quán (trả lời, react), bài đăng và bình luận.
//
// Không tạo user: nội dung gán cho các tài khoản đang có (ưu tiên role user), nên khởi động server ít nhất
// 1 lần trước (tạo bảng + admin). Ảnh món tải từ Wikimedia Commons rồi lưu như ảnh upload (R2, không có thì
// UPLOAD_DIR); tải lỗi thì dùng ảnh tạm. Không seed refresh_tokens / oauth_accounts (phiên đăng nhập) và bảng
// MySQL review_stores / review_foods cũ (đánh giá đã chuyển sang MongoDB).
//
//	cd Server && go run ./cmd/seed
//
// Chạy lại không tạo trùng: DB đã có quán seed hoặc dấu "seed_30vnfoods" trong collection migrations thì dừng.
// Món trùng label (vd đã nhập bằng seed_foods.py) được dùng lại, chỉ thêm size còn thiếu.
package main

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/favorite"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/history"
	"github.com/nguyenduythuankttk/PBL4/server/internal/menu"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/clock"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
)

// Wikimedia chặn user agent mặc định của Go
const userAgent = "PBL4-seed/1.0 (https://github.com/nguyenduythuankttk/PBL4; student project seed script)"

const maxImage = 5 << 20 // như POST /uploads

var imageExt = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// thứ tự ghi MongoDB
var collections = []string{"review_stores", "review_foods", "posts", "post_comments"}

// seedMarker: dấu "đã seed" trong collection migrations (server cũng đánh dấu việc chạy 1 lần ở đó).
// Muốn seed lại sau khi đã xoá dữ liệu seed thì xoá document này.
const seedMarker = "seed_30vnfoods"

var byLabel = func() map[string]seedFood {
	m := make(map[string]seedFood, len(foods))
	for _, f := range foods {
		m[f.Label] = f
	}
	return m
}()

type seeder struct {
	tx      *gorm.DB
	rng     *rand.Rand
	now     time.Time
	users   []uuid.UUID // tác giả nội dung
	admin   uuid.UUID   // người tải ảnh món/quán, chủ thiết bị đăng ký từ web admin
	pics    map[string][]string
	food    map[string]food.Food
	stores  []store.Store // cùng thứ tự với biến stores
	factor  []float64     // hệ số giá của từng quán
	devices []device.Device
	docs    map[string][]any           // collection -> document sẽ ghi
	ids     map[string][]bson.ObjectID // để xoá lại khi lỗi
	keys    []string
	counts  []string
}

func main() {
	cfg := config.Load()
	db, err := gorm.Open(mysql.Open(cfg.DB.DSN()), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Error)})
	must(err, "Kết nối MySQL")
	ctx := context.Background()
	mc, err := mongo.Connect(options.Client().ApplyURI(cfg.Mongo.URI).SetBSONOptions(&options.BSONOptions{UseLocalTimeZone: true}))
	if err == nil {
		err = mc.Ping(ctx, nil)
	}
	must(err, "Kết nối MongoDB")
	mdb := mc.Database(cfg.Mongo.DB)

	names, addrs := make([]string, len(stores)), make([]string, len(stores))
	for i, st := range stores {
		names[i], addrs[i] = st.Name, st.Address
	}
	var seeded int64
	must(db.Model(&store.Store{}).Where("name IN ? AND address IN ?", names, addrs).Count(&seeded).Error, "Đọc bảng stores (đã khởi động server lần nào chưa?)")
	marked, err := mdb.Collection("migrations").CountDocuments(ctx, bson.M{"_id": seedMarker})
	must(err, "Đọc MongoDB")
	if seeded > 0 || marked > 0 {
		log.Printf("DB này đã seed (%d quán seed, %d dấu %q trong migrations), không chạy lại.", seeded, marked, seedMarker)
		return
	}
	s := &seeder{
		rng: rand.New(rand.NewPCG(2026, 30)), now: time.Now().Truncate(time.Millisecond),
		food: map[string]food.Food{}, docs: map[string][]any{}, ids: map[string][]bson.ObjectID{},
	}
	s.loadUsers(db)
	images := imageStore(cfg)
	s.pics = uploadPhotos(ctx, images)

	err = db.Transaction(func(tx *gorm.DB) error {
		s.tx = tx
		return s.run(ctx, mdb)
	})
	if err != nil {
		for coll, ids := range s.ids {
			_, _ = mdb.Collection(coll).DeleteMany(ctx, bson.M{"_id": bson.M{"$in": ids}})
		}
		_, _ = mdb.Collection("migrations").DeleteOne(ctx, bson.M{"_id": seedMarker})
		removeAll(ctx, images, s.pics)
		log.Fatalf("Seed lỗi, đã hoàn tác MySQL, MongoDB và ảnh vừa tải: %v", err)
	}
	for _, coll := range collections {
		s.count(coll, len(s.docs[coll]))
	}
	log.Println("Seed xong: " + strings.Join(s.counts, ", "))
	log.Println("Device key cho header X-Device-Key (chỉ hiện lần này):")
	for _, k := range s.keys {
		log.Println("  " + k)
	}
}

func (s *seeder) run(ctx context.Context, mdb *mongo.Database) error {
	if err := food.SeedSizes(s.tx); err != nil {
		return err
	}
	for _, step := range []func() error{
		s.seedFoods, s.seedStores, s.seedFavorites, s.seedHistory, s.seedSuggestions,
		s.seedDevices, s.seedScans, s.seedReviews, s.seedPosts,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	// MongoDB ghi sau cùng, vẫn trong transaction MySQL: lỗi thì main xoá các document đã ghi
	for _, coll := range collections {
		if len(s.docs[coll]) == 0 {
			continue
		}
		// bỏ qua document trùng index unique (user đã đánh giá món có sẵn từ trước) thay vì dừng cả seed
		_, err := mdb.Collection(coll).InsertMany(ctx, s.docs[coll], options.InsertMany().SetOrdered(false))
		if err != nil && !mongo.IsDuplicateKeyError(err) {
			return fmt.Errorf("ghi %s: %w", coll, err)
		}
	}
	_, err := mdb.Collection("migrations").InsertOne(ctx, bson.M{"_id": seedMarker, "at": s.now})
	return err
}

func (s *seeder) loadUsers(db *gorm.DB) {
	var all []user.User
	must(db.Order("created_at").Find(&all).Error, "Đọc bảng users")
	for _, u := range all {
		if !middleware.IsAdminRole(u.Role) {
			s.users = append(s.users, u.UserID)
		} else if s.admin == uuid.Nil {
			s.admin = u.UserID
		}
	}
	if len(s.users) == 0 && s.admin != uuid.Nil {
		s.users = []uuid.UUID{s.admin} // chỉ có admin: admin viết hết
	}
	if len(s.users) == 0 {
		log.Fatal("Chưa có tài khoản nào: khởi động server 1 lần (tạo admin từ ADMIN_EMAIL) hoặc đăng ký user trước")
	}
	if s.admin == uuid.Nil {
		s.admin = s.users[0]
	}
	log.Printf("Gán nội dung cho %d tài khoản có sẵn", len(s.users))
}

func (s *seeder) seedFoods() error {
	labels := make([]string, len(foods))
	for i, f := range foods {
		labels[i] = f.Label
	}
	var have []food.Food
	if err := s.tx.Where("label IN ?", labels).Find(&have).Error; err != nil {
		return err
	}
	for _, f := range have {
		s.food[f.Label] = f
	}
	base := s.now.AddDate(0, 0, -120)
	for i, f := range foods {
		var variants []food.FoodVariant
		for _, code := range f.sizes() {
			variants = append(variants, food.FoodVariant{SizeCode: code})
		}
		if old, ok := s.food[f.Label]; ok {
			// món có sẵn: giữ nguyên, chỉ thêm size còn thiếu để gắn được menu
			for k := range variants {
				variants[k].FoodID = old.FoodID
			}
			if err := s.tx.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&variants).Error; err != nil {
				return err
			}
			continue
		}
		at := base.Add(time.Duration(i) * time.Hour)
		m := food.Food{Name: f.Name, Label: f.Label, SearchKey: f.searchKeys(), Description: &f.Desc,
			Variants: variants, CreatedAt: at, UpdatedAt: at}
		for k, url := range s.pics[f.Label] {
			m.Images = append(m.Images, food.FoodImage{UploaderID: &s.admin, URL: url, IsCover: k == 0, SortOrder: k, CreatedAt: at})
		}
		if err := s.tx.Create(&m).Error; err != nil {
			return fmt.Errorf("tạo món %s: %w", f.Label, err)
		}
		s.food[f.Label] = m
	}
	s.count("món ("+fmt.Sprint(len(have))+" có sẵn)", len(foods))
	return nil
}

func (s *seeder) seedStores() error {
	var menus []menu.Menu
	images := 0
	for i, sd := range stores {
		at := s.now.AddDate(0, 0, -110+2*i)
		open, err := clock.Parse(sd.Open)
		if err != nil {
			return err
		}
		closeAt, err := clock.Parse(sd.Close)
		if err != nil {
			return err
		}
		m := store.Store{Name: sd.Name, Address: sd.Address, Phone: nullable(sd.Phone), Latitude: sd.Lat, Longitude: sd.Lng,
			OpenTime: open, CloseTime: closeAt, CreatedAt: at, UpdatedAt: at}
		for k, url := range s.storePhotos(i) {
			m.Images = append(m.Images, store.StoreImage{UploaderID: &s.admin, URL: url, IsCover: k == 0, SortOrder: k, CreatedAt: at})
		}
		if err := s.tx.Create(&m).Error; err != nil {
			return fmt.Errorf("tạo quán %s: %w", sd.Name, err)
		}
		s.stores = append(s.stores, m)
		s.factor = append(s.factor, 0.9+0.3*s.rng.Float64())
		images += len(m.Images)
		for _, label := range sd.Foods {
			for _, code := range byLabel[label].sizes() {
				menus = append(menus, menu.Menu{FoodID: s.food[label].FoodID, StoreID: m.StoreID, Size: code,
					Price: decimal.NewFromInt(int64(s.price(i, label, code))), IsAvailable: s.rng.IntN(12) > 0, CreatedAt: at, UpdatedAt: at})
			}
		}
	}
	if err := s.tx.Omit(clause.Associations).Create(&menus).Error; err != nil {
		return err
	}
	s.count("quán", len(stores))
	s.count("ảnh quán", images)
	s.count("dòng menu", len(menus))
	return nil
}

// storePhotos: ảnh món chính (các quán cùng món lấy lần lượt từng ảnh) + ảnh bìa 2 món tiếp theo
func (s *seeder) storePhotos(i int) []string {
	main := s.pics[stores[i].Foods[0]]
	urls := []string{main[i%len(main)]}
	for _, label := range stores[i].Foods[1:min(3, len(stores[i].Foods))] {
		urls = append(urls, s.pics[label][0])
	}
	return urls
}

// price: giá gốc của món nhân hệ số của quán, làm tròn 5.000đ
func (s *seeder) price(i int, label, size string) int {
	p := float64(byLabel[label].Prices[size]) * s.factor[i]
	return max(5000, int(math.Round(p/5000))*5000)
}

func (s *seeder) seedFavorites() error {
	var favStores []favorite.FavoriteStore
	var favFoods []favorite.FavoriteFood
	for _, u := range s.users {
		for _, i := range s.rng.Perm(len(s.stores))[:3+s.rng.IntN(4)] {
			favStores = append(favStores, favorite.FavoriteStore{StoreID: s.stores[i].StoreID, UserID: u, CreatedAt: s.between(s.stores[i].CreatedAt, s.now)})
		}
		for _, i := range s.rng.Perm(len(foods))[:3+s.rng.IntN(4)] {
			f := s.food[foods[i].Label]
			favFoods = append(favFoods, favorite.FavoriteFood{FoodID: f.FoodID, UserID: u, CreatedAt: s.between(f.CreatedAt, s.now)})
		}
	}
	// món có sẵn có thể đã được yêu thích từ trước
	if err := s.tx.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&favStores).Error; err != nil {
		return err
	}
	if err := s.tx.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&favFoods).Error; err != nil {
		return err
	}
	s.count("quán yêu thích", len(favStores))
	s.count("món yêu thích", len(favFoods))
	return nil
}

func (s *seeder) seedHistory() error {
	var rows []history.SearchHistory
	for _, u := range s.users {
		for _, i := range s.rng.Perm(len(keywords))[:4+s.rng.IntN(5)] {
			// server giữ 1 dòng mỗi từ khoá, so theo collation MySQL ("pho" = "phở"): user đã tìm từ này rồi thì bỏ qua
			var n int64
			if err := s.tx.Model(&history.SearchHistory{}).Where("user_id = ? AND keyword = ?", u, keywords[i]).Count(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				rows = append(rows, history.SearchHistory{UserID: u, Keyword: keywords[i], CreatedAt: s.between(s.now.AddDate(0, 0, -30), s.now)})
			}
		}
	}
	s.count("lịch sử tìm kiếm", len(rows))
	if len(rows) == 0 {
		return nil
	}
	return s.tx.Omit(clause.Associations).Create(&rows).Error
}

func (s *seeder) seedSuggestions() error {
	var rows []store.Suggestion
	for i, sg := range suggestions {
		open, err := clock.Parse(sg.Open)
		if err != nil {
			return err
		}
		closeAt, err := clock.Parse(sg.Close)
		if err != nil {
			return err
		}
		rows = append(rows, store.Suggestion{UserID: s.users[i%len(s.users)], Name: sg.Name, Address: sg.Address, Phone: nullable(sg.Phone),
			Latitude: sg.Lat, Longitude: sg.Lng, OpenTime: open, CloseTime: closeAt, Images: jsonlist.Strings{s.pics[sg.Food][0]},
			CreatedAt: s.between(s.now.AddDate(0, 0, -14), s.now)})
	}
	s.count("đề nghị quán", len(rows))
	return s.tx.Omit(clause.Associations).Create(&rows).Error
}

func (s *seeder) seedDevices() error {
	for i, d := range devices {
		owner := s.admin
		if !d.Admin {
			owner = s.users[0]
		}
		b := make([]byte, 24) // như device.Service.Create
		_, _ = crand.Read(b)
		key := hex.EncodeToString(b)
		sum := sha256.Sum256([]byte(key))
		at := s.now.AddDate(0, 0, -40+10*i)
		seen := s.now.Add(-d.SeenAgo)
		m := device.Device{OwnerID: owner, Name: d.Name, Latitude: &d.Lat, Longitude: &d.Lng, KeyHash: hex.EncodeToString(sum[:]),
			LastSeenAt: &seen, CreatedAt: at, UpdatedAt: at}
		if err := s.tx.Create(&m).Error; err != nil {
			return err
		}
		s.devices = append(s.devices, m)
		s.keys = append(s.keys, fmt.Sprintf("#%d %s: %s", m.DeviceID, m.Name, key))
	}
	s.count("thiết bị", len(devices))
	return nil
}

func (s *seeder) seedScans() error {
	var scans []scan.Scan
	for i, d := range s.devices {
		// sau khi thiết bị chạy được ~1 tuần, trước lần cuối thiết bị online
		for range 3 + s.rng.IntN(4) {
			at := s.between(d.CreatedAt.AddDate(0, 0, 8), *d.LastSeenAt)
			scans = append(scans, s.newScan(d.OwnerID, &d.DeviceID, scan.ESP32, pick(s.rng, devices[i].Foods), *d.Latitude, *d.Longitude, at))
		}
	}
	for _, u := range s.users {
		for range 2 + s.rng.IntN(3) {
			i := s.rng.IntN(len(stores))
			at := s.between(s.now.AddDate(0, 0, -30), s.now.Add(-10*time.Minute))
			jitter := func() float64 { return (s.rng.Float64() - 0.5) * 0.0006 } // chụp quanh quán, ~30 m
			scans = append(scans, s.newScan(u, nil, scan.UPLOAD, pick(s.rng, stores[i].Foods), stores[i].Lat+jitter(), stores[i].Lng+jitter(), at))
		}
	}
	s.count("scan", len(scans))
	return s.tx.Create(&scans).Error
}

// newScan: top 3 như AI trả về (món còn lại cùng nhóm, dễ nhầm). 1/10 scan AI đoán sai, món đúng ở hạng 2 và người dùng sửa lại.
func (s *seeder) newScan(owner uuid.UUID, dev *uint, src scan.SourceType, label string, lat, lng float64, at time.Time) scan.Scan {
	var similar []string
	for _, f := range foods {
		if f.Group == byLabel[label].Group && f.Label != label {
			similar = append(similar, f.Label)
		}
	}
	s.rng.Shuffle(len(similar), func(i, j int) { similar[i], similar[j] = similar[j], similar[i] })
	ranked := []string{label, similar[0], similar[1]}
	wrong := s.rng.IntN(10) == 0
	top := 0.55 + 0.42*s.rng.Float64()
	if wrong {
		top = 0.42 + 0.13*s.rng.Float64()
		ranked[0], ranked[1] = ranked[1], ranked[0]
	}
	second := min(top-0.02, (1-top)*(0.45+0.35*s.rng.Float64()))
	conf := []float64{top, second, (1 - top - second) * (0.2 + 0.4*s.rng.Float64())}
	sc := scan.Scan{UserID: &owner, DeviceID: dev, ImageURL: pick(s.rng, s.pics[label]), Source: src,
		Latitude: &lat, Longitude: &lng, CreatedAt: at}
	for k, l := range ranked {
		sc.ScanResults = append(sc.ScanResults, scan.ScanResult{Rank: uint(k + 1), FoodID: s.food[l].FoodID, Confidence: math.Round(conf[k]*1e4) / 1e4})
	}
	if wrong || s.rng.IntN(10) < 6 {
		id := s.food[label].FoodID
		t := at.Add(time.Duration(1+s.rng.IntN(10)) * time.Minute)
		sc.ConfirmedFoodID, sc.ConfirmedAt = &id, &t
	}
	return sc
}

func (s *seeder) seedReviews() error {
	for i, st := range s.stores {
		sd := stores[i]
		sum, n := 0, 0
		for _, u := range s.someUsers(2 + s.rng.IntN(5)) {
			label := sd.Foods[0]
			if s.rng.IntN(5) < 2 {
				label = pick(s.rng, sd.Foods)
			}
			score := s.score(sd.Quality)
			at := s.between(st.CreatedAt.Add(24*time.Hour), s.now.Add(-time.Hour))
			doc := review.Response{ReviewID: bson.NewObjectIDFromTimestamp(at), StoreID: st.StoreID, UserID: u.String(), Score: score,
				Comment: s.comment(label, score, storeSays), Images: s.somePhotos(label), Reactions: s.reactions(u, 3),
				Replies: s.replies(u, at, storeReplies), CreatedAt: at, UpdatedAt: at}
			s.add("review_stores", doc.ReviewID, doc)
			sum += score
			n++
		}
		// như server: điểm quán = trung bình các đánh giá trong MongoDB
		if err := s.tx.Model(&store.Store{}).Where("store_id = ?", st.StoreID).
			Updates(map[string]any{"rating": float64(sum) / float64(n), "rating_count": n}).Error; err != nil {
			return err
		}
	}
	for _, f := range foods {
		m := s.food[f.Label]
		for _, u := range s.someUsers(1 + s.rng.IntN(4)) {
			score := s.score(4.3)
			at := s.between(m.CreatedAt.Add(24*time.Hour), s.now.Add(-time.Hour))
			doc := review.Response{ReviewID: bson.NewObjectIDFromTimestamp(at), FoodID: m.FoodID, UserID: u.String(), Score: score,
				Comment: s.comment(f.Label, score, foodSays), Images: s.somePhotos(f.Label), Reactions: s.reactions(u, 3),
				Replies: s.replies(u, at, foodReplies), CreatedAt: at, UpdatedAt: at}
			s.add("review_foods", doc.ReviewID, doc)
		}
	}
	return nil
}

func (s *seeder) seedPosts() error {
	for _, p := range posts {
		i := slices.IndexFunc(stores, func(st seedStore) bool { return st.Name == p.Store })
		sd := stores[i]
		author := pick(s.rng, s.users)
		at := s.between(s.now.AddDate(0, 0, -21), s.now.Add(-3*time.Hour))
		other := sd.Foods[0] // thêm 1 ảnh món khác của quán
		if other == p.Food {
			other = sd.Foods[1]
		}
		caption := p.Caption
		doc := post.Post{ID: bson.NewObjectIDFromTimestamp(at), UserID: author.String(), Caption: &caption,
			Images: append(slices.Clone(s.pics[p.Food]), s.pics[other][0]), Reactions: s.reactions(author, len(s.users)), CreatedAt: at}
		s.add("posts", doc.ID, doc)
		ct := at
		for range s.rng.IntN(5) {
			ct = s.between(ct.Add(10*time.Minute), s.now)
			u := s.otherUser(author)
			c := post.Comment{PostID: doc.ID}
			if s.rng.IntN(2) == 0 {
				q := pick(s.rng, questions) // chủ bài trả lời bằng thông tin của quán
				c.Reply = s.reply(u, q.Ask, ct)
				c.Replies = []post.Reply{s.reply(author, s.fill(q.Reply, i, p.Food), s.between(ct.Add(5*time.Minute), s.now))}
			} else {
				text := pick(s.rng, remarks)
				c.Reply = s.reply(u, text, ct)
				if text == remarkWithPhoto {
					c.Images = jsonlist.Strings{pick(s.rng, s.pics[p.Food])}
				}
				if s.rng.IntN(3) == 0 { // chủ bài đáp lại ("Cảm ơn bạn nha!" chỉ hợp khi chủ bài nói)
					c.Replies = []post.Reply{s.reply(author, pick(s.rng, remarkReplies), s.between(ct.Add(5*time.Minute), s.now))}
				}
			}
			s.add("post_comments", c.ID, c)
		}
	}
	return nil
}

func (s *seeder) fill(tpl string, i int, label string) string {
	sd := stores[i]
	size := "M"
	if byLabel[label].Prices[size] == 0 {
		size = byLabel[label].sizes()[0]
	}
	price := fmt.Sprintf("%d.000đ", s.price(i, label, size)/1000)
	return strings.NewReplacer("{address}", sd.Address, "{open}", sd.Open, "{close}", sd.Close, "{price}", price).Replace(tpl)
}

// comment: câu về món theo số sao, thêm câu về quán/món; 1/10 đánh giá chỉ chấm sao
func (s *seeder) comment(label string, score int, extra map[int][]string) *string {
	if s.rng.IntN(10) == 0 {
		return nil
	}
	says := byLabel[label].Says
	text := says[2]
	if score >= 4 {
		text = says[s.rng.IntN(2)]
	}
	if s.rng.IntN(3) > 0 {
		text += " " + pick(s.rng, extra[score])
	}
	return &text
}

func (s *seeder) score(avg float64) int {
	return min(5, max(1, int(math.Round(avg+0.8*s.rng.NormFloat64()))))
}

// somePhotos: 1/3 đánh giá có 1-2 ảnh món
func (s *seeder) somePhotos(label string) jsonlist.Strings {
	if s.rng.IntN(3) > 0 {
		return jsonlist.Strings{}
	}
	pics := s.pics[label]
	return slices.Clone(pics[:1+s.rng.IntN(len(pics))])
}

var kinds = []string{"like", "like", "like", "love", "love", "love", "haha", "wow"}

// reactions: tới k người (trừ tác giả) thả react
func (s *seeder) reactions(author uuid.UUID, k int) map[string]string {
	m := map[string]string{} // không để nil: bài đăng lưu reactions không omitempty, $set "reactions.<id>" trên null sẽ lỗi
	for _, u := range s.someUsers(s.rng.IntN(k + 1)) {
		if u != author {
			m[u.String()] = pick(s.rng, kinds)
		}
	}
	return m
}

// replies: 1/4 đánh giá có 1 trả lời, 1/10 có 2
func (s *seeder) replies(author uuid.UUID, after time.Time, pool []string) []post.Reply {
	n := 0
	if r := s.rng.IntN(20); r < 2 {
		n = 2
	} else if r < 7 {
		n = 1
	}
	var out []post.Reply
	for range n {
		after = s.between(after.Add(5*time.Minute), s.now)
		out = append(out, s.reply(s.otherUser(author), pick(s.rng, pool), after))
	}
	return out
}

func (s *seeder) reply(u uuid.UUID, text string, at time.Time) post.Reply {
	return post.Reply{ID: bson.NewObjectIDFromTimestamp(at), UserID: u.String(), Content: &text, Images: jsonlist.Strings{},
		Reactions: s.reactions(u, 2), CreatedAt: at, UpdatedAt: at}
}

func (s *seeder) someUsers(k int) []uuid.UUID {
	out := []uuid.UUID{}
	for _, i := range s.rng.Perm(len(s.users))[:min(k, len(s.users))] {
		out = append(out, s.users[i])
	}
	return out
}

func (s *seeder) otherUser(not uuid.UUID) uuid.UUID {
	for _, i := range s.rng.Perm(len(s.users)) {
		if s.users[i] != not {
			return s.users[i]
		}
	}
	return not
}

func (s *seeder) between(a, b time.Time) time.Time {
	if !b.After(a) {
		return b
	}
	return a.Add(time.Duration(s.rng.Int64N(int64(b.Sub(a))))).Truncate(time.Millisecond) // MongoDB lưu tới mili giây
}

func (s *seeder) add(coll string, id bson.ObjectID, doc any) {
	s.docs[coll] = append(s.docs[coll], doc)
	s.ids[coll] = append(s.ids[coll], id)
}

func (s *seeder) count(what string, n int) {
	s.counts = append(s.counts, fmt.Sprintf("%d %s", n, what))
}

func (f seedFood) sizes() []string {
	var out []string
	for _, code := range []string{"S", "M", "L"} {
		if f.Prices[code] > 0 {
			out = append(out, code)
		}
	}
	return out
}

// searchKeys: tên thường + mã không dấu ("bun bo hue", giống seed_foods.py) + từ khoá thêm
func (f seedFood) searchKeys() []string {
	keys := []string{strings.ToLower(f.Name), strings.ReplaceAll(f.Label, "_", " ")}
	for _, k := range f.Keys {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

// imageStore chọn nơi lưu ảnh giống routes.newUploader: R2 trước, không có thì UPLOAD_DIR
func imageStore(cfg *config.Config) upload.Store {
	if cfg.R2.Bucket != "" {
		r2, err := storage.NewR2(cfg.R2)
		must(err, "Khởi tạo R2")
		return r2
	}
	if cfg.Upload.Dir != "" {
		local, err := storage.NewLocal(cfg.Upload.Dir, cfg.Upload.PublicURL)
		must(err, "Tạo thư mục UPLOAD_DIR")
		return local
	}
	log.Fatal("Cần R2_BUCKET hoặc UPLOAD_DIR trong .env để lưu ảnh seed")
	return nil
}

// uploadPhotos tải ảnh Commons của từng món rồi lưu như ảnh upload; tải lỗi (vd không có mạng) thì dùng ảnh tạm.
// ponytail: quán, đánh giá, bài đăng, scan dùng chung link ảnh của món; server hiện không xoá file khi gỡ ảnh khỏi DB,
// nếu sau này có thì phải tải riêng mỗi chỗ một bản.
func uploadPhotos(ctx context.Context, st upload.Store) map[string][]string {
	client := &http.Client{Timeout: 30 * time.Second}
	pics := map[string][]string{}
	saved, fallback := 0, 0
	for i, f := range foods {
		srcs := photos[f.Label]
		if len(srcs) == 0 {
			srcs = []photo{{}} // chưa có ảnh: 1 ảnh tạm
		}
		for _, p := range srcs {
			b, err := download(ctx, client, p.URL)
			if err != nil {
				log.Printf("Ảnh %s (%s): %v, dùng ảnh tạm", f.Label, p.URL, err)
				b = placeholder(i)
				fallback++
			}
			ct := http.DetectContentType(b)
			url, err := st.Put(ctx, uuid.NewString()+imageExt[ct], bytes.NewReader(b), int64(len(b)), ct)
			if err != nil {
				removeAll(ctx, st, pics)
				log.Fatalf("Lưu ảnh lỗi (kiểm tra cấu hình R2/UPLOAD_DIR): %v", err)
			}
			pics[f.Label] = append(pics[f.Label], url)
			saved++
		}
	}
	log.Printf("Đã lưu %d ảnh món (%d ảnh tạm)", saved, fallback)
	return pics
}

// download: Wikimedia giới hạn tốc độ (429 + Retry-After vài giây khi tải liên tục) thì đợi rồi thử lại, tối đa 5 lần
func download(ctx context.Context, c *http.Client, url string) ([]byte, error) {
	if url == "" {
		return nil, errors.New("chưa có link ảnh")
	}
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		res, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, maxImage+1))
		res.Body.Close()
		busy := res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable
		if busy && attempt < 5 {
			wait, _ := strconv.Atoi(res.Header.Get("Retry-After")) // không có / dạng ngày thì đợi 5 giây
			wait = min(max(wait, 5), 60)
			log.Printf("Wikimedia báo quá tải, đợi %d giây rồi tải lại", wait)
			time.Sleep(time.Duration(wait) * time.Second)
			continue
		}
		switch {
		case err != nil:
			return nil, err
		case res.StatusCode != http.StatusOK:
			return nil, fmt.Errorf("HTTP %d", res.StatusCode)
		case len(b) > maxImage:
			return nil, errors.New("ảnh lớn hơn 5MB")
		case imageExt[http.DetectContentType(b)] == "":
			return nil, errors.New("không phải ảnh JPEG/PNG/WebP")
		}
		return b, nil
	}
}

// placeholder: ảnh tạm 1 màu theo thứ tự món (không vẽ chữ để khỏi thêm thư viện font)
func placeholder(i int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 960, 720))
	c := color.RGBA{uint8(200 - 3*i), uint8(120 + 4*i), uint8(80 + 5*i), 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, nil)
	return buf.Bytes()
}

func removeAll(ctx context.Context, st upload.Store, pics map[string][]string) {
	for _, urls := range pics {
		for _, u := range urls {
			_ = st.Remove(ctx, u)
		}
	}
}

func pick[T any](r *rand.Rand, xs []T) T { return xs[r.IntN(len(xs))] }

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("%s lỗi: %v", what, err)
	}
}
