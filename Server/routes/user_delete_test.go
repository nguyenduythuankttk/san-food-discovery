package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"log"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/checkin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/training"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Xoá tài khoản xoá luôn dữ liệu MongoDB + ảnh của người đó (N5-H1). Cần MongoDB như TestMongoReviewsAndPosts:
//
//	PBL4_TEST_MONGO_URI=mongodb://localhost:27017 go test ./routes -run TestMongoDeleteAccount -v
func TestMongoDeleteAccount(t *testing.T) {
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
	must(post.Migrate(ctx, mdb))

	db := testdb.Open(t)
	must(db.AutoMigrate(&user.User{}, &store.Store{}, &store.StoreImage{}, &store.Suggestion{}, &store.Claim{}, &food.Food{}, &food.FoodImage{}, &food.Suggestion{}, &scan.Scan{}, &checkin.Checkin{}, &training.TrainingPhoto{}))
	alice, bob := user.User{UserName: "alice", Email: "a@x.vn"}, user.User{UserName: "bob", Email: "b@x.vn"}
	must(db.Create(&alice).Error)
	must(db.Create(&bob).Error)
	must(db.Create(&store.Store{Name: "Quán", Address: "Đà Nẵng"}).Error)
	for _, u := range []user.User{alice, bob} {
		must(db.Omit("Store", "User").Create(&checkin.Checkin{UserID: u.UserID, StoreID: 1, Method: "qr"}).Error)
	}

	dir := t.TempDir()
	file := func(name string) string { // ảnh thật trong UPLOAD_DIR để kiểm file bị xoá
		must(os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644))
		return "http://img/" + name
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}, Upload: config.UploadConfig{Dir: dir, PublicURL: "http://img"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Register(r, db, mdb, cfg)
	token := func(id uuid.UUID) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
			Subject: id.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}).SignedString([]byte("test"))
		must(err)
		return s
	}
	a, b := token(alice.UserID), token(bob.UserID)
	call := func(want int, tok, method, path string, body any) map[string]any {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			must(json.NewEncoder(&buf).Encode(body))
		}
		req := httptest.NewRequest(method, "/api/v1"+path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: muốn %d, nhận %d %s", method, path, want, w.Code, w.Body)
		}
		var res map[string]any
		json.Unmarshal(w.Body.Bytes(), &res)
		return res
	}
	love := map[string]any{"type": "love"}

	// bài của alice + bình luận của bob dưới bài đó: đi cùng bài
	p1 := call(201, a, "POST", "/posts", map[string]any{"image_urls": []string{file("a1.jpg")}})["post_id"].(string)
	call(201, b, "POST", "/posts/"+p1+"/comments", map[string]any{"content": "ngon", "image_urls": []string{file("b1.jpg")}})
	// bài của bob: alice bình luận, trả lời, react ở mọi chỗ
	p2 := call(201, b, "POST", "/posts", map[string]any{"image_urls": []string{file("b2.jpg")}})["post_id"].(string)
	call(201, a, "POST", "/posts/"+p2+"/comments", map[string]any{"content": "của alice", "image_urls": []string{file("a2.jpg")}})
	c2 := call(201, b, "POST", "/posts/"+p2+"/comments", map[string]any{"content": "của bob"})["comment_id"].(string)
	base := "/posts/" + p2 + "/comments/" + c2
	call(201, a, "POST", base+"/replies", map[string]any{"content": "alice trả lời", "image_urls": []string{file("a3.jpg")}})
	r2 := call(201, b, "POST", base+"/replies", map[string]any{"content": "bob trả lời"})["comment_id"].(string)
	call(200, a, "PUT", "/posts/"+p2+"/reaction", love)
	call(200, a, "PUT", base+"/reaction", love)
	call(200, a, "PUT", base+"/replies/"+r2+"/reaction", love)
	// đánh giá quán: điểm tính lại sau khi xoá. alice gắn cả ảnh quán q1.jpg (người khác tải): file đó phải còn (SV-SOCIAL-080)
	q1 := file("q1.jpg")
	must(db.Create(&store.StoreImage{StoreID: 1, URL: q1, IsCover: true}).Error)
	call(201, a, "POST", "/stores/1/reviews", map[string]any{"score": 5, "image_urls": []string{file("a4.jpg"), q1}})
	rb := call(201, b, "POST", "/stores/1/reviews", map[string]any{"score": 3})["review_id"].(string)
	call(201, a, "POST", "/stores/1/reviews/"+rb+"/replies", map[string]any{"content": "x", "image_urls": []string{file("a5.jpg")}})
	call(200, a, "PUT", "/stores/1/reviews/"+rb+"/reaction", love)

	// ảnh nằm ở MySQL: ảnh đại diện, ảnh xin nhận quán, đề nghị quán, gợi ý món. bob dùng lại 1 ảnh của alice thì ảnh đó phải còn
	shared := file("a10.jpg")
	must(db.Model(&alice).Update("avatar", file("a6.jpg")).Error)
	must(db.Create(&store.Claim{StoreID: 1, UserID: alice.UserID, Phone: "0900", Images: []string{file("a7.jpg")}}).Error)
	must(db.Create(&store.Suggestion{UserID: alice.UserID, Name: "x", Address: "y", Images: []string{file("a8.jpg"), shared}}).Error)
	must(db.Create(&food.Suggestion{UserID: alice.UserID, Key: "bun_mam", Name: "Bún mắm", Images: []string{file("a9.jpg")}}).Error)
	must(db.Create(&food.Suggestion{UserID: bob.UserID, Key: "bun_mam", Name: "Bún mắm", Images: []string{shared}}).Error)

	// ảnh góp dạy AI: ảnh gửi riêng xoá theo tài khoản, ảnh của lượt quét ở lại cùng lượt quét, ảnh người khác góp thì giữ
	quet := scan.Scan{UserID: &alice.UserID, ImageURL: file("quet.jpg"), Source: scan.PHONE}
	must(db.Create(&quet).Error)
	must(db.Create(&[]training.TrainingPhoto{{UserID: alice.UserID, ImageURL: file("gop1.jpg")},
		{UserID: alice.UserID, ScanID: &quet.ScanID, ImageURL: quet.ImageURL}, {UserID: bob.UserID, ImageURL: file("gop2.jpg")}}).Error)
	call(201, a, "POST", "/posts", map[string]any{"image_urls": []string{"http://img/gop2.jpg"}})

	var logs bytes.Buffer // SMTP trống nên mã OTP in ra log
	log.SetOutput(&logs)
	call(204, a, "POST", "/users/me/otp", nil)
	log.SetOutput(os.Stderr)
	call(204, a, "DELETE", "/users/me", map[string]any{"otp": regexp.MustCompile(`: (\d{6})`).FindStringSubmatch(logs.String())[1]})

	feed := call(200, "", "GET", "/posts", nil)
	item := feed["items"].([]any)[0].(map[string]any)
	if feed["total"] != 1.0 || item["post_id"] != p2 || item["reaction_count"] != 0.0 || item["comment_count"] != 2.0 {
		t.Fatalf("bảng tin sau khi xoá alice: %v", feed)
	}
	comments := call(200, "", "GET", "/posts/"+p2+"/comments", nil)["items"].([]any)
	c := comments[0].(map[string]any)
	reply := c["replies"].([]any)[0].(map[string]any)
	if len(comments) != 1 || c["reaction_count"] != 0.0 || len(c["replies"].([]any)) != 1 || reply["reaction_count"] != 0.0 {
		t.Fatalf("bình luận sau khi xoá alice: %v", comments)
	}
	var st store.Store
	must(db.First(&st, 1).Error)
	if st.Rating != 3 || st.RatingCount != 1 {
		t.Fatalf("điểm quán phải tính lại: %v / %d", st.Rating, st.RatingCount)
	}
	for _, coll := range []string{"posts", "post_comments", "review_stores", "review_foods"} {
		n, err := mdb.Collection(coll).CountDocuments(ctx, bson.M{"$or": bson.A{
			bson.M{"user_id": alice.UserID.String()}, bson.M{"replies.user_id": alice.UserID.String()},
			bson.M{"reactions." + alice.UserID.String(): bson.M{"$exists": true}},
			bson.M{"replies.reactions." + alice.UserID.String(): bson.M{"$exists": true}},
		}})
		must(err)
		if n != 0 {
			t.Fatalf("%s còn %d document của alice", coll, n)
		}
	}
	for name, kept := range map[string]bool{"a1.jpg": false, "a2.jpg": false, "a3.jpg": false, "a4.jpg": false,
		"a5.jpg": false, "a6.jpg": false, "a7.jpg": false, "a8.jpg": false, "a9.jpg": false, "a10.jpg": true,
		"b1.jpg": false, "b2.jpg": true, "q1.jpg": true, "gop1.jpg": false, "gop2.jpg": true, "quet.jpg": true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != kept {
			t.Fatalf("ảnh %s: còn = %v, muốn %v", name, err == nil, kept)
		}
	}
	var photos []training.TrainingPhoto
	must(db.Find(&photos).Error)
	if len(photos) != 1 || photos[0].UserID != bob.UserID {
		t.Fatalf("ảnh góp còn lại sau khi xoá alice: %+v", photos)
	}
	// test bỏ qua hàm DeleteByUser của review cho món (không có dữ liệu): gọi thẳng để chắc không lỗi
	if _, err := review.NewRepository(db, mdb, review.FoodTarget).DeleteByUser(ctx, alice.UserID.String()); err != nil {
		t.Fatal(err)
	}
}

// Chỉ đổi tên thì không tra ảnh trong MongoDB: MongoDB chết thì mỗi lần lưu hồ sơ phải đợi hết giờ kết nối.
func TestNameEditDoesNotNeedMongo(t *testing.T) {
	a := newFullAPI(t, false)
	id, tok := a.user("an", "user", 48*time.Hour)
	a.db.Model(&user.User{}).Where("user_id = ?", id).Update("avatar", "http://img/a.jpg")
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	a.call(200, tok, "PATCH", "/users/me", map[string]any{"username": "ten moi"})
	if strings.Contains(logs.String(), "kiem tra anh") {
		t.Errorf("van tra anh trong MongoDB: %s", logs.String())
	}
}

// Đổi ảnh đại diện xong thì file cũ bị xoá: không còn dòng nào nhắc tới nó, để lại thì xoá tài khoản cũng không tìm ra.
// Ảnh cũ còn dùng ở chỗ khác thì giữ.
func TestMongoReplacedAvatarIsDeleted(t *testing.T) {
	a := newFullAPI(t, true)
	_, tok := a.user("an", "user", 48*time.Hour)
	send := func(want int, method, path string) map[string]any {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, _ := w.CreateFormFile("image", "a.jpg")
		if err := jpeg.Encode(part, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
			t.Fatal(err)
		}
		w.Close()
		req := httptest.NewRequest(method, "/api/v1"+path, &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		a.r.ServeHTTP(rec, req)
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return out
	}
	first := send(200, "PUT", "/users/me/avatar")["avatar_url"].(string)
	second := send(200, "PUT", "/users/me/avatar")["avatar_url"].(string)
	posted, last := send(201, "POST", "/uploads")["url"].(string), send(201, "POST", "/uploads")["url"].(string)
	a.call(201, tok, "POST", "/posts", map[string]any{"image_urls": []string{posted}})
	for _, url := range []string{posted, last} {
		a.call(200, tok, "PATCH", "/users/me", map[string]any{"avatar_url": url})
		a.call(200, tok, "PATCH", "/users/me", map[string]any{"username": "ten moi", "avatar_url": url}) // lưu lại hồ sơ, ảnh không đổi
	}
	for url, kept := range map[string]bool{first: false, second: false, posted: true, last: true} {
		if _, err := os.Stat(filepath.Join(a.dir, filepath.Base(url))); (err == nil) != kept {
			t.Errorf("%s: con = %v, muon %v", url, err == nil, kept)
		}
	}
}
