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

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/checkin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/review"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Đánh giá + bài đăng (bình luận, trả lời lồng nhiều cấp, react) trên MongoDB thật, phần MySQL thay bằng SQLite (cần CGO):
//
//	docker run -d -p 27017:27017 mongo:7
//	PBL4_TEST_MONGO_URI=mongodb://localhost:27017 go test ./routes -run TestMongo -v
func TestMongoReviewsAndPosts(t *testing.T) {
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
	must(db.AutoMigrate(&user.User{}, &store.Store{}, &food.Food{}, &food.FoodTranslation{}, &food.FoodAllergen{}, &checkin.Checkin{}, &scan.Scan{}))
	week := time.Now().AddDate(0, 0, -7) // tài khoản dưới 1 ngày bị giới hạn chặt hơn (routes/limits.go)
	alice, bob := user.User{UserName: "alice", Email: "a@x.vn", CreatedAt: week}, user.User{UserName: "bob", Email: "b@x.vn", CreatedAt: week}
	must(db.Create(&alice).Error)
	must(db.Create(&bob).Error)
	root := user.User{UserName: "root", Email: "r@x.vn", Role: "admin"}
	must(db.Create(&root).Error)
	must(db.Create(&store.Store{Name: "Quán", Address: "Đà Nẵng"}).Error)
	must(db.Create(&food.Food{Name: "Phở", Label: "pho"}).Error)
	for _, u := range []user.User{alice, bob} { // đã tới quán thì đánh giá mới tính điểm (TestOnlyVisitorsCountTowardsStoreScore)
		must(db.Omit("Store", "User").Create(&checkin.Checkin{UserID: u.UserID, StoreID: 1, Method: "qr"}).Error)
	}

	// bảng đánh giá cũ bên MySQL: chép sang MongoDB đúng 1 lần dù Migrate chạy lại
	must(db.Exec(`CREATE TABLE review_stores (review_id INTEGER PRIMARY KEY, store_id INTEGER, user_id TEXT,
		score INTEGER, comment TEXT, images TEXT, created_at DATETIME, updated_at DATETIME)`).Error)
	must(db.Exec(`INSERT INTO review_stores VALUES (7, 1, ?, 2, 'cũ', NULL, ?, ?)`, bob.UserID.String(), time.Now(), time.Now()).Error)
	must(review.Migrate(ctx, db, mdb))
	must(review.Migrate(ctx, db, mdb))
	must(post.Migrate(ctx, mdb))

	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}, Upload: config.UploadConfig{Dir: t.TempDir(), PublicURL: "http://img"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Register(r, db, mdb, cfg)
	token := func(id uuid.UUID, role string) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: role, RegisteredClaims: jwt.RegisteredClaims{
			Subject: id.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}).SignedString([]byte("test"))
		must(err)
		return s
	}
	a, b, admin := token(alice.UserID, "user"), token(bob.UserID, "user"), token(root.UserID, "admin")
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
	check := func(ok bool, what string, got any) {
		t.Helper()
		if !ok {
			t.Fatalf("%s: %v", what, got)
		}
	}
	rating := func(want float64, count int) {
		t.Helper()
		var st store.Store
		must(db.First(&st, 1).Error)
		check(st.Rating == want && st.RatingCount == count, "điểm quán", st)
	}

	// ---------- đánh giá ----------
	// name: tên người viết trong author (lấy từ bảng users lúc trả về), nil khi author null
	name := func(res any) any {
		author, _ := res.(map[string]any)["author"].(map[string]any)
		return author["username"]
	}
	created := call(201, a, "POST", "/stores/1/reviews", map[string]any{"score": 4, "image_urls": []string{"http://img/1.jpg"}})
	check(name(created) == "alice", "người viết đánh giá", created)
	rid := created["review_id"].(string)
	call(409, a, "POST", "/stores/1/reviews", map[string]any{"score": 5})
	rating(3, 2) // gồm cả đánh giá 2 sao đã chép từ MySQL
	list := call(200, "", "GET", "/stores/1/reviews", nil)
	items := list["items"].([]any)
	check(list["total"] == 2.0 && name(items[0]) == "alice" && name(items[1]) == "bob", "tổng đánh giá + người viết", list)
	// thống kê trên mọi đánh giá (không theo trang), mine = đánh giá của người xem
	check(list["rating"] == 3.0 && list["rating_count"] == 2.0 && fmt.Sprint(list["score_counts"]) == "[0 1 0 1 0]" && list["mine"] == nil,
		"thống kê đánh giá (khách)", list)
	list = call(200, a, "GET", "/stores/1/reviews?size=1&page=2", nil)
	check(len(list["items"].([]any)) == 1 && list["rating_count"] == 2.0 && list["mine"].(map[string]any)["score"] == 4.0 && name(list["mine"]) == "alice",
		"mine của người viết", list)
	check(call(200, a, "GET", "/foods/1/reviews", nil)["mine"] == nil && fmt.Sprint(call(200, "", "GET", "/foods/1/reviews", nil)["score_counts"]) == "[0 0 0 0 0]",
		"món chưa có đánh giá", nil)
	check(name(call(200, "", "GET", "/stores/1/reviews/"+rid, nil)) == "alice", "xem 1 đánh giá", nil)
	call(404, b, "PATCH", "/stores/1/reviews/"+rid, map[string]any{"score": 1})
	got := call(200, a, "PATCH", "/stores/1/reviews/"+rid, map[string]any{"score": 2, "comment": " "})
	check(got["comment"] == nil && got["score"] == 2.0 && name(got) == "alice", "sửa đánh giá", got)
	stored, err := mdb.Collection("review_stores").CountDocuments(ctx, bson.M{"author": bson.M{"$exists": true}})
	must(err)
	check(stored == 0, "không lưu author vào MongoDB", stored)
	rating(2, 2)
	call(404, b, "DELETE", "/stores/1/reviews/"+rid, nil)     // người khác không xoá được
	call(204, admin, "DELETE", "/stores/1/reviews/"+rid, nil) // admin xoá được (kiểm duyệt), điểm quán tính lại
	rating(2, 1)
	call(400, a, "GET", "/stores/1/reviews/123", nil)
	check(call(201, a, "POST", "/foods/1/reviews", map[string]any{"score": 5})["food_id"] == 1.0, "đánh giá món", nil)
	call(404, a, "POST", "/foods/9/reviews", map[string]any{"score": 5})
	// tài khoản đã xoá (xoá mềm): đánh giá vẫn còn, author null
	carol := user.User{UserName: "carol", Email: "c@x.vn"}
	must(db.Create(&carol).Error)
	call(201, token(carol.UserID, "user"), "POST", "/foods/1/reviews", map[string]any{"score": 3})
	must(db.Delete(&carol).Error)
	foods := call(200, "", "GET", "/foods/1/reviews", nil)["items"].([]any)
	gone, ok := foods[0].(map[string]any)["author"]
	check(len(foods) == 2 && ok && gone == nil && name(foods[1]) == "alice", "tài khoản đã xoá: author null", foods)
	call(204, admin, "DELETE", "/admin/stores/1", nil)
	n, err := mdb.Collection("review_stores").CountDocuments(ctx, bson.M{})
	must(err)
	check(n == 0, "xoá quán xoá luôn đánh giá", n)

	// ---------- bài đăng ----------
	call(400, a, "POST", "/posts", map[string]any{"image_urls": []string{}})
	call(400, a, "POST", "/posts", map[string]any{"image_urls": []string{"https://evil.com/x.jpg"}})
	p := call(201, a, "POST", "/posts", map[string]any{"caption": " Bún chả ", "image_urls": []string{"http://img/1.jpg", "http://img/2.jpg"}})
	bobPost := call(201, b, "POST", "/posts", map[string]any{"caption": "Bài Bob", "image_urls": []string{"http://img/1.jpg"}})
	filtered := call(200, a, "GET", "/posts?user_id="+alice.UserID.String()+"&size=1&page=1", nil)
	check(filtered["total"] == float64(1) && len(filtered["items"].([]any)) == 1 && filtered["items"].([]any)[0].(map[string]any)["user_id"] == alice.UserID.String(), "lọc tác giả", filtered)
	empty := call(200, a, "GET", "/posts?user_id="+alice.UserID.String()+"&size=1&page=2", nil)
	check(empty["total"] == float64(1) && len(empty["items"].([]any)) == 0, "trang tiếp tác giả", empty)
	call(400, a, "GET", "/posts?user_id=invalid", nil)
	call(204, b, "DELETE", "/posts/"+bobPost["post_id"].(string), nil)
	pid := p["post_id"].(string)
	check(p["caption"] == "Bún chả" && p["author"].(map[string]any)["username"] == "alice" && p["my_reaction"] == nil, "tạo bài", p)
	call(200, b, "PUT", "/posts/"+pid+"/reaction", map[string]any{"type": "love"})
	p = call(200, b, "PUT", "/posts/"+pid+"/reaction", map[string]any{"type": "haha"}) // đổi react, không cộng thêm
	check(p["reaction_count"] == 1.0 && p["reactions"].(map[string]any)["haha"] == 1.0 && p["my_reaction"] == "haha", "react", p)
	call(400, b, "PUT", "/posts/"+pid+"/reaction", map[string]any{"type": "meh"})
	call(401, "", "PUT", "/posts/"+pid+"/reaction", map[string]any{"type": "love"})

	edit := map[string]any{"caption": "  ", "image_urls": []string{"http://img/2.jpg"}}
	call(404, b, "PUT", "/posts/"+pid, edit)     // bài người khác
	call(404, admin, "PUT", "/posts/"+pid, edit) // admin chỉ xoá, không sửa
	call(400, a, "PUT", "/posts/"+pid, map[string]any{"caption": "x"})
	p = call(200, a, "PUT", "/posts/"+pid, edit)
	check(p["caption"] == nil && len(p["images"].([]any)) == 1 && p["reaction_count"] == 1.0, "sửa bài giữ react", p)
	call(200, a, "PUT", "/posts/"+pid, map[string]any{"caption": "Bún chả", "image_urls": []string{"http://img/1.jpg", "http://img/2.jpg"}})

	call(400, b, "POST", "/posts/"+pid+"/comments", map[string]any{"content": "  "})
	cid := call(201, b, "POST", "/posts/"+pid+"/comments", map[string]any{"content": "Ngon!"})["comment_id"].(string)
	call(404, a, "PUT", "/posts/"+pid+"/comments/"+cid, map[string]any{"content": "sửa trộm"})
	c := call(200, b, "PUT", "/posts/"+pid+"/comments/"+cid, map[string]any{"image_urls": []string{"http://img/3.jpg"}})
	check(c["content"] == nil && len(c["images"].([]any)) == 1 && c["author"].(map[string]any)["username"] == "bob", "sửa bình luận", c)

	feed := call(200, "", "GET", "/posts", nil)
	item := feed["items"].([]any)[0].(map[string]any)
	check(feed["total"] == 1.0 && item["comment_count"] == 1.0 && item["my_reaction"] == nil, "khách xem bài", feed)
	check(call(200, b, "GET", "/posts/"+pid, nil)["my_reaction"] == "haha", "my_reaction", nil)
	call(401, "bad-token", "GET", "/posts", nil) // token hỏng: 401 để app gia hạn, không âm thầm thành khách
	call(204, b, "DELETE", "/posts/"+pid+"/reaction", nil)
	check(call(200, b, "GET", "/posts/"+pid, nil)["reaction_count"] == 0.0, "bỏ react", nil)

	// ---------- trả lời 1 lớp (kiểu Facebook) + react: bình luận bài đăng ----------
	// threadChecks dùng chung cho mọi document cha có /reaction + /replies (bình luận, đánh giá)
	threadChecks := func(base string, list func(tok string) map[string]any, parentGone string) {
		t.Helper()
		reply := func(tok, text string) string {
			t.Helper()
			res := call(201, tok, "POST", base+"/replies", map[string]any{"content": text})
			check(res["content"] == text && len(res["replies"].([]any)) == 0 && res["my_reaction"] == nil, "trả lời", res)
			return res["comment_id"].(string)
		}
		r1 := reply(a, "Trả lời 1")
		r2 := reply(b, "@alice trả lời của trả lời") // vẫn cùng 1 lớp, app chèn sẵn @tên
		call(400, a, "POST", base+"/replies", map[string]any{"content": " "})
		call(401, "", "POST", base+"/replies", map[string]any{"content": "x"})
		at := func(item map[string]any, i int) map[string]any { return item["replies"].([]any)[i].(map[string]any) }
		item := list(b)
		check(len(item["replies"].([]any)) == 2 && at(item, 0)["comment_id"] == r1 && at(item, 1)["comment_id"] == r2, "trả lời cũ trước, 1 lớp", item)
		check(at(item, 1)["author"].(map[string]any)["username"] == "bob" && len(at(item, 1)["replies"].([]any)) == 0, "người viết trả lời", item)

		// react trên document cha và trên 1 trả lời: mỗi người 1 react, đổi không cộng thêm
		got := call(200, b, "PUT", base+"/reaction", map[string]any{"type": "love"})
		check(got["reaction_count"] == 1.0 && got["my_reaction"] == "love", "react document cha", got)
		rr := base + "/replies/" + r1 + "/reaction"
		call(200, b, "PUT", rr, map[string]any{"type": "love"})
		call(200, a, "PUT", rr, map[string]any{"type": "haha"})
		got = call(200, b, "PUT", rr, map[string]any{"type": "wow"})
		counts := got["reactions"].(map[string]any)
		check(got["reaction_count"] == 2.0 && counts["wow"] == 1.0 && counts["haha"] == 1.0 && counts["love"] == nil && got["my_reaction"] == "wow", "react trả lời", got)
		call(400, b, "PUT", rr, map[string]any{"type": "meh"})
		call(401, "", "PUT", rr, map[string]any{"type": "love"})
		call(404, b, "PUT", base+"/replies/"+bson.NewObjectID().Hex()+"/reaction", map[string]any{"type": "love"})
		item = list(b)
		check(item["my_reaction"] == "love" && at(item, 0)["my_reaction"] == "wow", "my_reaction của b", item)
		check(list("")["my_reaction"] == nil && at(list(a), 0)["my_reaction"] == "haha", "my_reaction của khách và a", nil)
		call(204, b, "DELETE", rr, nil)
		call(204, b, "DELETE", rr, nil) // chưa thả vẫn 204
		call(204, b, "DELETE", base+"/reaction", nil)
		item = list(b)
		check(item["reaction_count"] == 0.0 && at(item, 0)["reaction_count"] == 1.0 && at(item, 0)["my_reaction"] == nil, "bỏ react", item)

		// sửa/xoá: chỉ chủ trả lời, admin xoá được (kiểm duyệt)
		call(404, b, "PUT", base+"/replies/"+r1, map[string]any{"content": "sửa trộm"})
		got = call(200, a, "PUT", base+"/replies/"+r1, map[string]any{"content": " Đã sửa ", "image_urls": []string{"http://img/7.jpg"}})
		check(got["content"] == "Đã sửa" && len(got["images"].([]any)) == 1 && got["reaction_count"] == 1.0, "sửa trả lời giữ react", got)
		call(404, b, "DELETE", base+"/replies/"+r1, nil)
		call(204, a, "DELETE", base+"/replies/"+r1, nil)
		call(204, admin, "DELETE", base+"/replies/"+r2, nil)
		call(404, a, "DELETE", base+"/replies/"+r1, nil)
		check(len(list("")["replies"].([]any)) == 0, "đã xoá hết trả lời", nil)
		reply(a, "Còn lại") // để kiểm tra xoá document cha xoá luôn trả lời
		gone := base[:strings.LastIndex(base, "/")+1] + bson.NewObjectID().Hex()
		call(404, a, "POST", gone+"/replies", map[string]any{"content": "x"})
		check(call(404, a, "PUT", gone+"/reaction", map[string]any{"type": "love"})["error"] == parentGone, "document cha không còn", nil)
	}
	first := func(path string) func(string) map[string]any {
		return func(tok string) map[string]any {
			return call(200, tok, "GET", path, nil)["items"].([]any)[0].(map[string]any)
		}
	}
	threadChecks("/posts/"+pid+"/comments/"+cid, first("/posts/"+pid+"/comments"), "comment not found")
	check(call(200, "", "GET", "/posts/"+pid, nil)["comment_count"] == 2.0, "số bình luận gồm cả trả lời", nil)

	// ---------- đánh giá cũng có react + trả lời 1 lớp ----------
	fid := call(201, b, "POST", "/foods/1/reviews", map[string]any{"score": 4})["review_id"].(string)
	threadChecks("/foods/1/reviews/"+fid, func(tok string) map[string]any {
		return call(200, tok, "GET", "/foods/1/reviews/"+fid, nil)
	}, "review not found")
	call(404, a, "POST", "/foods/2/reviews/"+fid+"/replies", map[string]any{"content": "sai món"})
	call(204, b, "DELETE", "/foods/1/reviews/"+fid, nil)

	// kiểm duyệt: chủ bài thường không xoá được bình luận người khác, admin thì xoá được bài/bình luận của bất kỳ ai
	call(404, a, "DELETE", "/posts/"+pid+"/comments/"+cid, nil)
	call(204, admin, "DELETE", "/posts/"+pid+"/comments/"+cid, nil)
	call(201, b, "POST", "/posts/"+pid+"/comments", map[string]any{"content": "Lần nữa"})
	call(404, b, "DELETE", "/posts/"+pid, nil)
	call(204, a, "DELETE", "/posts/"+pid, nil)
	other := call(201, b, "POST", "/posts", map[string]any{"image_urls": []string{"http://img/9.jpg"}})["post_id"].(string)
	call(204, admin, "DELETE", "/posts/"+other, nil)
	call(404, "", "GET", "/posts/"+other, nil)
	call(404, "", "GET", "/posts/"+pid+"/comments", nil)
	n, err = mdb.Collection("post_comments").CountDocuments(ctx, bson.M{})
	must(err)
	check(n == 0, "xoá bài xoá luôn bình luận", n)
}
