package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/crypto/bcrypt"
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
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// fullAPI: router đủ mọi module, MySQL thay bằng SQLite. MongoDB thật khi có PBL4_TEST_MONGO_URI, không thì trỏ vào chỗ trống.
type fullAPI struct {
	t   *testing.T
	db  *gorm.DB
	mdb *mongo.Database
	r   *gin.Engine
	dir string // UPLOAD_DIR, link ảnh là http://img/<tên file>
}

func newFullAPI(t *testing.T, needMongo bool) *fullAPI {
	t.Helper()
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &auth.RefreshToken{}, &auth.OAuthAccount{}, &auth.TOTP{}, &audit.Entry{},
		&store.Store{}, &store.StoreImage{}, &store.Suggestion{}, &store.Claim{}, &food.Food{}, &food.FoodImage{},
		&food.FoodTranslation{}, &food.FoodAllergen{}, &food.Suggestion{}, &menu.Menu{}, &favorite.FavoriteStore{}, &favorite.FavoriteFood{},
		&history.SearchHistory{}, &scan.Scan{}, &scan.ScanResult{}, &checkin.Checkin{}, &device.Device{},
		&training.TrainingPhoto{}, &training.PhotoCall{}); err != nil {
		t.Fatal(err)
	}
	mdb := offlineMongo(t)
	if uri := os.Getenv("PBL4_TEST_MONGO_URI"); needMongo {
		if uri == "" {
			t.Skip("đặt PBL4_TEST_MONGO_URI để chạy")
		}
		client, err := mongo.Connect(options.Client().ApplyURI(uri))
		if err != nil {
			t.Fatal(err)
		}
		mdb = client.Database("pbl4_test_" + uuid.NewString()[:8])
		t.Cleanup(func() { mdb.Drop(context.Background()); client.Disconnect(context.Background()) })
		if err := review.Migrate(context.Background(), db, mdb); err != nil {
			t.Fatal(err)
		}
		if err := post.Migrate(context.Background(), mdb); err != nil {
			t.Fatal(err)
		}
	}
	gin.SetMode(gin.TestMode)
	r, dir := gin.New(), t.TempDir()
	Register(r, db, mdb, &config.Config{JWT: config.JWTConfig{Secert: "test", Access: time.Minute, Refesh: time.Hour},
		Upload: config.UploadConfig{Dir: dir, PublicURL: "http://img"}})
	return &fullAPI{t: t, db: db, mdb: mdb, r: r, dir: dir}
}

// user tạo tài khoản (age = tuổi tài khoản) và trả token của nó
func (a *fullAPI) user(name, role string, age time.Duration) (uuid.UUID, string) {
	a.t.Helper()
	u := user.User{UserName: name, Email: name + "@x.vn", Role: role, CreatedAt: time.Now().Add(-age)}
	if err := a.db.Create(&u).Error; err != nil {
		a.t.Fatal(err)
	}
	return a.token(u.UserID, role)
}

func (a *fullAPI) token(id uuid.UUID, role string) (uuid.UUID, string) {
	a.t.Helper()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: role, RegisteredClaims: jwt.RegisteredClaims{
		Subject: id.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte("test"))
	if err != nil {
		a.t.Fatal(err)
	}
	return id, tok
}

// send: header = tên, giá trị, tên, giá trị...
func (a *fullAPI) send(tok, method, path string, body any, header ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			a.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/api/v1"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	a.r.ServeHTTP(w, req)
	return w
}

func (a *fullAPI) call(want int, tok, method, path string, body any) map[string]any {
	a.t.Helper()
	w := a.send(tok, method, path, body)
	if w.Code != want {
		a.t.Fatalf("%s %s: %d %s, muon %d", method, path, w.Code, w.Body, want)
	}
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

// ASVS 2.4.1: đăng bài hàng loạt bị chặn; tài khoản mới dưới 24 giờ chặt hơn; quản trị viên không bị giới hạn.
func TestPostingIsRateLimited(t *testing.T) {
	a := newFullAPI(t, true)
	burst := func(tok string) (ok int, retry string) {
		for i := range 100 {
			w := a.send(tok, "POST", "/posts", map[string]any{"caption": fmt.Sprint("bài ", i), "image_urls": []string{"http://img/a.jpg"}})
			switch w.Code {
			case 201:
				ok++
			case 429:
				retry = w.Header().Get("Retry-After")
			default:
				t.Fatalf("POST /posts: %d %s", w.Code, w.Body)
			}
		}
		return ok, retry
	}
	_, old := a.user("cu", "user", 48*time.Hour)
	_, fresh := a.user("moi", "user", time.Hour)
	_, admin := a.user("sep", "admin", time.Hour)
	oldOK, retry := burst(old)
	freshOK, _ := burst(fresh)
	adminOK, _ := burst(admin)
	if oldOK == 0 || oldOK > 10 || retry == "" {
		t.Errorf("tai khoan cu dang duoc %d/100 bai trong 1 phut, Retry-After %q", oldOK, retry)
	}
	if freshOK == 0 || freshOK >= oldOK {
		t.Errorf("tai khoan moi dang duoc %d bai, muon it hon tai khoan cu (%d)", freshOK, oldOK)
	}
	if adminOK != 100 {
		t.Errorf("quan tri vien bi chan sau %d bai", adminOK)
	}
}

// Mọi API người dùng tạo nội dung / tốn tài nguyên đều có giới hạn: gọi liên tục thì sớm muộn phải nhận 429.
func TestEveryCreateRouteIsRateLimited(t *testing.T) {
	a := newFullAPI(t, false)
	for i, path := range []string{"/posts", "/posts/000000000000000000000000/comments",
		"/posts/000000000000000000000000/comments/000000000000000000000000/replies", "/stores/1/reviews", "/foods/1/reviews",
		"/stores/1/reviews/000000000000000000000000/replies", "/uploads", "/scans", "/scan-sessions", "/checkins",
		"/store-suggestions", "/food-suggestions", "/stores/1/claim", "/translate", "/stores/along-route"} {
		_, tok := a.user(fmt.Sprint("u", i), "user", 48*time.Hour)
		limited := false
		for range 100 {
			w := a.send(tok, "POST", path, nil)
			if w.Code == 404 && strings.Contains(w.Body.String(), "page not found") {
				t.Fatalf("%s: khong co route nay", path)
			}
			if limited = w.Code == 429; limited {
				break
			}
		}
		if !limited {
			t.Errorf("POST %s: goi 100 lan khong bi chan", path)
		}
	}
}

// Khoá máy quét cũng có hạn: ai có tài khoản đều tự tạo được khoá, và khoá có thể bị lộ. Máy của người dùng tính chung
// theo chủ (tạo thêm khoá không được thêm lượt), máy của quản trị viên tính riêng từng máy.
func TestDeviceKeyIsRateLimited(t *testing.T) {
	a := newFullAPI(t, false)
	newKey := func(tok string) string {
		t.Helper()
		return a.call(201, tok, "POST", "/devices", map[string]any{"name": "may"})["device_key"].(string)
	}
	blocked := func(key, path string, n int) bool {
		t.Helper()
		for range n {
			switch w := a.send("", "POST", path, nil, device.KeyHeader, key); w.Code {
			case 429:
				return true
			case 401, 403, 404:
				t.Fatalf("%s: %d %s", path, w.Code, w.Body)
			}
		}
		return false
	}
	for i, path := range []string{"/devices/frames", "/devices/scans", "/devices/recognitions", "/devices/scan-start", "/devices/heartbeat"} {
		_, tok := a.user(fmt.Sprint("chu", i), "user", 48*time.Hour)
		key := newKey(tok)
		if path == "/devices/frames" && blocked(key, path, 240) { // camera gửi nhanh nhất 4 khung/giây
			t.Errorf("%s: camera binh thuong cung bi chan", path)
		}
		if !blocked(key, path, 400) {
			t.Errorf("%s: goi lien tuc khong bi chan", path)
		}
		if !blocked(newKey(tok), path, 1) {
			t.Errorf("%s: tao them khoa thi lai co luot moi", path)
		}
		a.call(200, tok, "PATCH", "/users/me", map[string]any{"username": "ten moi"}) // máy hết lượt, chủ vẫn dùng app được
	}
	if day := 4 * 24 * 60 * 60; cameraQ.day < day || cameraQ.newDay < day {
		t.Errorf("camera quet ca ngay (4 khung/giay = %d) bi chan: %+v", day, cameraQ)
	}
	_, admin := a.user("sep", "admin", 48*time.Hour)
	one, two := newKey(admin), newKey(admin)
	if !blocked(one, "/devices/frames", 640) {
		t.Error("khoa may cua quan tri vien bi lo thi gui bao nhieu cung duoc")
	}
	if blocked(two, "/devices/frames", 240) {
		t.Error("may nay het luot lam may khac cua quan tri vien bi chan theo")
	}
}

// Link ảnh dài bất thường: bảng tin trả cả danh sách nên 1 bài có link 1 MB làm mọi người tải nặng theo.
func TestLongImageLinksAreRejected(t *testing.T) {
	a := newFullAPI(t, false)
	_, tok := a.user("cu", "user", 48*time.Hour)
	long := []string{"http://img/" + strings.Repeat("a", 600) + ".jpg"}
	for _, r := range []struct{ method, path string }{
		{"POST", "/posts"}, {"POST", "/posts/000000000000000000000000/comments"}, {"POST", "/stores/1/reviews"},
		{"PATCH", "/stores/1/reviews/000000000000000000000000"}, {"POST", "/store-suggestions"}, {"POST", "/food-suggestions"},
	} {
		w := a.send(tok, r.method, r.path, map[string]any{"image_urls": long, "score": 5, "name": "Bún", "address": "Đà Nẵng",
			"latitude": 16.0, "longitude": 108.2, "open_time": "08:00", "close_time": "22:00"})
		if w.Code != 400 || !strings.Contains(w.Body.String(), "failed on the 'max' tag") {
			t.Errorf("%s %s: %d %s", r.method, r.path, w.Code, w.Body)
		}
	}
}

// ASVS 2.3 / checklist V2: đánh giá của người chưa từng tới quán vẫn hiện nhưng không tính điểm; check-in sau thì được tính.
func TestOnlyVisitorsCountTowardsStoreScore(t *testing.T) {
	a := newFullAPI(t, true)
	st := store.Store{Name: "Quán", Address: "Đà Nẵng", Latitude: 16.05, Longitude: 108.2}
	a.db.Create(&st)
	path := fmt.Sprintf("/stores/%d/reviews", st.StoreID)
	// đánh giá có trước khi có luật này (không có cờ) vẫn tính
	a.mdb.Collection("review_stores").InsertOne(context.Background(), bson.M{"store_id": st.StoreID, "user_id": uuid.NewString(), "score": 5})
	score := func(rating float64, count, total int) {
		t.Helper()
		out := a.call(200, "", "GET", path, nil)
		var saved store.Store
		a.db.First(&saved, st.StoreID)
		if out["rating"] != rating || out["rating_count"] != float64(count) || out["total"] != float64(total) {
			t.Fatalf("GET %s: diem %v/%v, tong %v (muon %v/%d, %d)", path, out["rating"], out["rating_count"], out["total"], rating, count, total)
		}
		if saved.RatingCount != count || saved.Rating != rating {
			t.Fatalf("bang stores: %v/%d, muon %v/%d", saved.Rating, saved.RatingCount, rating, count)
		}
	}
	for i := range 3 { // 3 tài khoản ảo
		_, tok := a.user(fmt.Sprint("ao", i), "user", 48*time.Hour)
		if out := a.call(201, tok, "POST", path, map[string]any{"score": 1}); out["uncounted"] != true {
			t.Fatalf("nguoi viet phai biet danh gia chua duoc tinh: %v", out)
		}
	}
	score(5, 1, 4)

	// toạ độ của lượt quét do người gọi tự khai, không có luật đi quá nhanh: không chứng minh được là đã tới quán
	liar, tok := a.user("khai-bua", "user", 48*time.Hour)
	lat, lng := 16.0501, 108.2001
	a.db.Create(&scan.Scan{UserID: &liar, ImageURL: "http://img/x.jpg", Source: scan.PHONE, Latitude: &lat, Longitude: &lng})
	if out := a.call(201, tok, "POST", path, map[string]any{"score": 1}); out["uncounted"] != true {
		t.Fatalf("luot quet kem toa do tu khai: %v", out)
	}
	score(5, 1, 5)

	// người đã check-in: tính ngay
	diner, tok := a.user("khach", "user", 48*time.Hour)
	a.db.Create(&checkin.Checkin{UserID: diner, StoreID: st.StoreID, Method: "qr", Latitude: lat, Longitude: lng})
	if out := a.call(201, tok, "POST", path, map[string]any{"score": 3}); out["uncounted"] != nil {
		t.Fatalf("khach da check-in: %v", out)
	}
	score(4, 2, 6)

	// viết trước, check-in sau: từ lúc check-in được tính
	late, tok := a.user("den-sau", "user", 48*time.Hour)
	far := 10.0
	s := scan.Scan{UserID: &late, ImageURL: "http://img/y.jpg", Source: scan.PHONE, Latitude: &far, Longitude: &lng} // quét ở nơi khác
	a.db.Create(&s)
	a.call(201, tok, "POST", path, map[string]any{"score": 1})
	score(4, 2, 7)
	a.call(201, tok, "POST", "/checkins", map[string]any{"store_id": st.StoreID, "method": "scan", "scan_id": s.ScanID, "latitude": 16.05, "longitude": 108.2})
	score(3, 3, 7)

	// chủ quán không tự chấm điểm quán mình, kể cả đánh giá viết trước khi nhận quán (khách cũ, 3 sao) và khi check-in về sau
	a.db.Model(&user.User{}).Where("user_id IN ?", []uuid.UUID{diner, liar}).Update("role", "seller")
	_, boss := a.user("sep", "admin", 48*time.Hour)
	own := func(id uuid.UUID, tok string) {
		t.Helper()
		a.db.Model(&store.Store{}).Where("store_id = ?", st.StoreID).Update("owner_id", nil)
		cl := a.call(201, tok, "POST", fmt.Sprintf("/stores/%d/claim", st.StoreID), map[string]any{"phone": "0905", "image_urls": []string{"http://img/a.jpg"}})
		a.call(200, boss, "POST", fmt.Sprintf("/admin/store-claims/%v/approve", cl["claim_id"]), nil)
	}
	_, dinerTok := a.token(diner, "seller")
	own(diner, dinerTok)
	score(3, 2, 7)
	a.call(200, dinerTok, "DELETE", "/users/me/store", nil) // nhận nhầm quán rồi bỏ: lại là khách như trước
	score(3, 3, 7)
	_, liarTok := a.token(liar, "seller")
	own(liar, liarTok)
	a.call(201, liarTok, "POST", "/checkins", map[string]any{"store_id": st.StoreID, "method": "scan", "scan_id": 1, "latitude": 16.05, "longitude": 108.2})
	score(3, 3, 7)
}

// Trả lời nằm trong document của bình luận (MongoDB tối đa 16 MB) và lần nào mở bài cũng đọc hết: có trần.
func TestMongoRepliesAreBounded(t *testing.T) {
	a := newFullAPI(t, true)
	_, tok := a.user("an", "user", 48*time.Hour)
	p := a.call(201, tok, "POST", "/posts", map[string]any{"image_urls": []string{"http://img/a.jpg"}})
	c := a.call(201, tok, "POST", fmt.Sprintf("/posts/%v/comments", p["post_id"]), map[string]any{"content": "bình luận"})
	id, err := bson.ObjectIDFromHex(c["comment_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	many := make([]bson.M, 499)
	for i := range many {
		many[i] = bson.M{"_id": bson.NewObjectID(), "user_id": uuid.NewString(), "content": "x"}
	}
	res, err := a.mdb.Collection("post_comments").UpdateOne(context.Background(), bson.M{"_id": id}, bson.M{"$push": bson.M{"replies": bson.M{"$each": many}}})
	if err != nil || res.MatchedCount != 1 {
		t.Fatalf("chen tra loi: %+v %v", res, err)
	}
	path := fmt.Sprintf("/posts/%v/comments/%v/replies", p["post_id"], c["comment_id"])
	a.call(201, tok, "POST", path, map[string]any{"content": "thứ 500"})
	if out := a.call(409, tok, "POST", path, map[string]any{"content": "thứ 501"}); out["error"] != "too many replies" {
		t.Fatalf("tra loi thu 501: %v", out)
	}
	a.call(404, tok, "POST", fmt.Sprintf("/posts/%v/comments/%v/replies", p["post_id"], bson.NewObjectID().Hex()), map[string]any{"content": "x"})
}

// Danh sách lượt quét của mọi người cho trang quản trị chỉ có thứ trang cần: món, ảnh, máy, giờ. Không kèm ai quét, ở đâu.
func TestAdminScanListHidesPeople(t *testing.T) {
	a := newFullAPI(t, false)
	id, tok := a.user("khach", "user", 48*time.Hour)
	_, at := a.user("sep", "admin", 48*time.Hour)
	lat, lng := 16.0501, 108.2001
	a.db.Create(&scan.Scan{UserID: &id, ImageURL: "http://img/x.jpg", Source: scan.PHONE, Latitude: &lat, Longitude: &lng})
	it := a.call(200, at, "GET", "/admin/scans", nil)["items"].([]any)[0].(map[string]any)
	if it["user_id"] != nil || it["latitude"] != nil || it["longitude"] != nil || it["image_url"] != "http://img/x.jpg" {
		t.Errorf("admin thay: %v", it)
	}
	it = a.call(200, tok, "GET", "/scans", nil)["items"].([]any)[0].(map[string]any)
	if it["user_id"] != id.String() || it["latitude"] != lat {
		t.Errorf("chinh chu phai thay du: %v", it)
	}
}

// Đổi số trong địa chỉ để xem, sửa lượt quét của người khác: như không có lượt đó.
func TestScansOfOthersAreNotFound(t *testing.T) {
	a := newFullAPI(t, false)
	id, tok := a.user("khach", "user", 48*time.Hour)
	_, other := a.user("nguoikhac", "user", 48*time.Hour)
	f := food.Food{Name: "Phở", Label: "pho"}
	a.db.Create(&f)
	s := scan.Scan{UserID: &id, ImageURL: "http://img/x.jpg", Source: scan.PHONE}
	a.db.Create(&s)
	path, body := fmt.Sprint("/scans/", s.ScanID), map[string]any{"food_id": f.FoodID}
	a.call(404, other, "GET", path, nil)
	a.call(404, other, "POST", path+"/confirm", body)
	a.call(200, tok, "GET", path, nil)
	a.call(200, tok, "POST", path+"/confirm", body)
}

// Check-in 2 quán cách xa nhau trong thời gian không ai đi kịp: từ chối (vị trí do điện thoại gửi, sửa được).
func TestCheckinRejectsImpossibleTravel(t *testing.T) {
	a := newFullAPI(t, false)
	id, tok := a.user("khach", "user", 48*time.Hour)
	place := func(name string, lat, lng float64) uint {
		st := store.Store{Name: name, Address: "x", Latitude: lat, Longitude: lng}
		a.db.Create(&st)
		return st.StoreID
	}
	s := scan.Scan{UserID: &id, ImageURL: "http://img/x.jpg", Source: scan.PHONE}
	a.db.Create(&s)
	visit := func(want int, st uint, lat, lng float64) {
		t.Helper()
		out := a.call(want, tok, "POST", "/checkins", map[string]any{"store_id": st, "method": "scan", "scan_id": s.ScanID, "latitude": lat, "longitude": lng})
		if want == 403 && out["error"] != "impossible travel since last check-in" {
			t.Fatalf("loi: %v", out)
		}
	}
	last := func(ago time.Duration) {
		a.db.Model(&checkin.Checkin{}).Where("1 = 1").Update("created_at", time.Now().Add(-ago))
	}
	daNang, nextDoor := place("Đà Nẵng", 16.05, 108.2), place("Sát bên", 16.055, 108.2)
	hoiAn, saiGon := place("Hội An", 15.88, 108.33), place("Sài Gòn", 10.77, 106.7)
	visit(201, daNang, 16.05, 108.2)
	visit(201, nextDoor, 16.055, 108.2) // 550 m, đi bộ qua ngay: bình thường
	visit(403, hoiAn, 15.88, 108.33)    // 24 km trong vài giây
	last(5 * time.Minute)
	visit(403, hoiAn, 15.88, 108.33)
	last(30 * time.Minute)
	visit(201, hoiAn, 15.88, 108.33)
	last(30 * time.Minute)
	visit(403, saiGon, 10.77, 106.7) // 600 km trong 30 phút
	last(2 * time.Hour)
	visit(201, saiGon, 10.77, 106.7) // đi máy bay
	visit(200, daNang, 16.05, 108.2) // quán đã check-in: chỉ trả dòng cũ, không ghi gì
}

// ASVS 16.3: mọi thao tác quản trị để lại dấu vết: ai, làm gì, lúc nào, từ đâu, kết quả; kể cả đăng nhập sai và thao tác
// nằm ngoài /admin. Chỉ superadmin đọc được, không API nào sửa / xoá được.
func TestAdminActionsAreAudited(t *testing.T) {
	a := newFullAPI(t, false)
	admin, at := a.user("sep", "admin", 48*time.Hour)
	_, bt := a.user("boss", "superadmin", 48*time.Hour)
	_, ut := a.user("khach", "user", 48*time.Hour)
	a.call(200, at, "GET", "/admin/stores", nil) // đọc thì không ghi
	a.call(400, at, "POST", "/admin/stores", map[string]any{"name": ""})
	a.call(400, at, "DELETE", "/posts/khong-hop-le", nil) // kiểm duyệt bài của người khác
	a.call(400, ut, "DELETE", "/posts/khong-hop-le", nil) // người dùng thường không vào nhật ký quản trị
	a.call(401, "", "POST", "/auth/login", map[string]any{"email": "sep@x.vn", "password": "doan mo"})
	a.call(401, "", "POST", "/auth/login", map[string]any{"email": "khach@x.vn", "password": "doan mo"})
	// tự thêm header của máy quét không né được nhật ký
	a.send("", "POST", "/auth/login", map[string]any{"email": "sep@x.vn", "password": "doan mo"}, device.KeyHeader, "x")
	a.call(200, at, "GET", "/admin/feedback/export", nil) // đọc nhưng mang ảnh của mọi người ra ngoài
	a.call(403, at, "GET", "/admin/audit-logs", nil)
	// biết mật khẩu mà sai mã 2 lớp: nhật ký nói rõ, vì mật khẩu đã lộ
	hash, _ := bcrypt.GenerateFromPassword([]byte("ba con meo den"), bcrypt.MinCost)
	a.db.Model(&user.User{}).Where("user_id = ?", admin).Update("password_hash", string(hash))
	setup := a.call(200, at, "POST", "/users/me/totp/setup", map[string]any{"password": "ba con meo den"})
	a.call(200, at, "POST", "/users/me/totp/enable", map[string]any{"code": totpCode(t, setup["secret"].(string), time.Now())})
	a.call(401, "", "POST", "/auth/login", map[string]any{"email": "sep@x.vn", "password": "ba con meo den", "code": "000000"})

	var got []string
	for _, it := range a.call(200, bt, "GET", "/admin/audit-logs", nil)["items"].([]any) {
		m := it.(map[string]any)
		if m["actor_id"] != admin.String() || m["username"] != "sep" || m["ip"] != "192.0.2.1" || m["created_at"] == nil {
			t.Fatalf("dong nhat ky: %v", m)
		}
		got = append(got, strings.TrimSpace(fmt.Sprintf("%v %v %v %v", m["method"], m["path"], m["status"], m["detail"])))
	}
	want := "POST /api/v1/auth/login 401 đúng mật khẩu, sai mã 2 lớp, POST /api/v1/users/me/totp/enable 200, POST /api/v1/users/me/totp/setup 200, " +
		"GET /api/v1/admin/feedback/export 200, POST /api/v1/auth/login 401, POST /api/v1/auth/login 401, DELETE /api/v1/posts/khong-hop-le 400, POST /api/v1/admin/stores 400"
	if strings.Join(got, ", ") != want {
		t.Fatalf("nhat ky (moi truoc):\n %s\nmuon\n %s", strings.Join(got, ", "), want)
	}
	for _, rt := range a.r.Routes() {
		if strings.Contains(rt.Path, "audit") && rt.Method != "GET" {
			t.Errorf("nhat ky sua duoc qua %s %s", rt.Method, rt.Path)
		}
	}
}
