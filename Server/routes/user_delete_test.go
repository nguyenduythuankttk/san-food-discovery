package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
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
	must(db.AutoMigrate(&user.User{}, &store.Store{}, &store.StoreImage{}, &store.Suggestion{}, &store.Claim{}, &food.Food{}, &food.FoodImage{}, &scan.Scan{}))
	alice, bob := user.User{UserName: "alice", Email: "a@x.vn"}, user.User{UserName: "bob", Email: "b@x.vn"}
	must(db.Create(&alice).Error)
	must(db.Create(&bob).Error)
	must(db.Create(&store.Store{Name: "Quán", Address: "Đà Nẵng"}).Error)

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

	call(204, a, "DELETE", "/users/me", nil)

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
		"a5.jpg": false, "b1.jpg": false, "b2.jpg": true, "q1.jpg": true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != kept {
			t.Fatalf("ảnh %s: còn = %v, muốn %v", name, err == nil, kept)
		}
	}
	// test bỏ qua hàm DeleteByUser của review cho món (không có dữ liệu): gọi thẳng để chắc không lỗi
	if _, err := review.NewRepository(db, mdb, review.FoodTarget).DeleteByUser(ctx, alice.UserID.String()); err != nil {
		t.Fatal(err)
	}
}
