package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/translate"
	"github.com/nguyenduythuankttk/PBL4/server/internal/translation"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// C6-3: POST /translate dịch bài / bình luận / trả lời / đánh giá theo id, Google giả.
//
//	PBL4_TEST_MONGO_URI=mongodb://localhost:27017 go test ./routes -run TestMongoTranslate -v
func TestMongoTranslate(t *testing.T) {
	uri := os.Getenv("PBL4_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("đặt PBL4_TEST_MONGO_URI để chạy")
	}
	ctx := context.Background()
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	mdb := client.Database("pbl4_test_" + uuid.NewString()[:8])
	t.Cleanup(func() { mdb.Drop(ctx); client.Disconnect(ctx) })

	// Google giả: "Nice!" là tiếng Anh sẵn, còn lại tiếng Việt -> "EN:" + chữ. Khoá phải ở header, không ở URL.
	var calls, fail atomic.Int32
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("X-Goog-Api-Key") != "khoa-thu" || r.URL.RawQuery != "" || fail.Load() == 1 {
			http.Error(w, `{"error":{"message":"bad key"}}`, http.StatusForbidden)
			return
		}
		var in struct {
			Q      []string `json:"q"`
			Target string   `json:"target"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		var tr []map[string]string
		for _, q := range in.Q {
			if q == "Nice!" {
				tr = append(tr, map[string]string{"translatedText": q, "detectedSourceLanguage": "en"})
			} else {
				tr = append(tr, map[string]string{"translatedText": strings.ToUpper(in.Target) + ":" + q, "detectedSourceLanguage": "vi"})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"translations": tr}})
	}))
	defer google.Close()
	old := translate.GoogleURL
	translate.GoogleURL = google.URL
	t.Cleanup(func() { translate.GoogleURL = old })

	post, comment, reply, rev, gone := bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID()
	mustM := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mustM(mdb.Collection("posts").InsertOne(ctx, bson.M{"_id": post, "caption": "Bún bò ở đây ngon"}))
	mustM(mdb.Collection("post_comments").InsertOne(ctx, bson.M{"_id": comment, "content": "Nice!",
		"replies": []bson.M{{"_id": reply, "content": "Cảm ơn bạn"}}}))
	mustM(mdb.Collection("review_stores").InsertOne(ctx, bson.M{"_id": rev, "score": 5, "comment": "Quán sạch sẽ"}))

	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}); err != nil {
		t.Fatal(err)
	}
	me := user.User{UserName: "me", Email: "me@x.vn"}
	if err := db.Create(&me).Error; err != nil {
		t.Fatal(err)
	}
	tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
		Subject: me.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte("test"))
	gin.SetMode(gin.TestMode)
	router := func(key string) *gin.Engine {
		r := gin.New()
		Register(r, db, mdb, &config.Config{JWT: config.JWTConfig{Secert: "test"}, TranslationGoogleKey: key})
		return r
	}
	r := router("khoa-thu")
	call := func(r *gin.Engine, token, body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/translate", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	all := `{"lang":"en","items":[{"type":"post","id":"` + post.Hex() + `"},{"type":"comment","id":"` + comment.Hex() +
		`"},{"type":"reply","parent_id":"` + comment.Hex() + `","id":"` + reply.Hex() + `"},{"type":"store_review","id":"` + rev.Hex() +
		`"},{"type":"post","id":"` + gone.Hex() + `"},{"type":"food_review","id":"khong-phai-id"}]}`

	code, got := call(r, tok, all)
	items, _ := got["items"].([]any)
	if code != 200 || got["lang"] != "en" || len(items) != 4 {
		t.Fatalf("dich: %d %v", code, got)
	}
	want := []struct{ typ, text, src string }{
		{"post", "EN:Bún bò ở đây ngon", "vi"}, {"comment", "Nice!", "en"}, {"reply", "EN:Cảm ơn bạn", "vi"}, {"store_review", "EN:Quán sạch sẽ", "vi"},
	}
	for i, w := range want {
		it := items[i].(map[string]any)
		if it["type"] != w.typ || it["text"] != w.text || it["source_lang"] != w.src || it["machine_translated"] != (w.src != "en") {
			t.Errorf("phan tu %d: %v, want %+v", i, it, w)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("Google bi goi %d lan, want 1 (ca lo 1 request)", calls.Load())
	}
	// cache theo (nội dung, ngôn ngữ): gọi lại không tới Google; đổi ngôn ngữ thì tới
	if code, got := call(r, tok, all); code != 200 || len(got["items"].([]any)) != 4 || calls.Load() != 1 {
		t.Fatalf("cache: %d %v, Google %d lan", code, got, calls.Load())
	}
	if code, got := call(r, tok, strings.Replace(all, `"lang":"en"`, `"lang":"ja"`, 1)); code != 200 ||
		got["items"].([]any)[0].(map[string]any)["text"] != "JA:Bún bò ở đây ngon" || calls.Load() != 2 {
		t.Fatalf("doi ngon ngu: %d %v", code, got)
	}

	// Google lỗi (khoá sai, hết hạn mức) -> 503, không 500
	mustM(mdb.Collection("posts").InsertOne(ctx, bson.M{"_id": gone, "caption": "Bài mới"}))
	fail.Store(1)
	one := `{"lang":"en","items":[{"type":"post","id":"` + gone.Hex() + `"}]}`
	if code, got := call(r, tok, one); code != 503 || got["error"] != "translation unavailable" {
		t.Fatalf("Google loi: %d %v", code, got)
	}
	fail.Store(0)

	for _, tc := range []struct {
		name, token, body string
		code              int
		err               string
	}{
		{"chua dang nhap", "", one, 401, ""},
		{"ngon ngu la", tok, `{"lang":"fr","items":[{"type":"post","id":"x"}]}`, 400, "unsupported language"},
		{"json hong", tok, `{"lang":`, 400, "malformed request"},
		{"items rong", tok, `{"lang":"en","items":[]}`, 400, ""},
		{"type la", tok, `{"lang":"en","items":[{"type":"food","id":"x"}]}`, 400, ""},
		{"qua 20 phan tu", tok, `{"lang":"en","items":[` + strings.Repeat(`{"type":"post","id":"x"},`, 20) + `{"type":"post","id":"x"}]}`, 400, ""},
	} {
		code, got := call(r, tc.token, tc.body)
		if code != tc.code || (tc.err != "" && got["error"] != tc.err) {
			t.Errorf("%s: %d %v, want %d %q", tc.name, code, got, tc.code, tc.err)
		}
	}
	// chưa có khoá -> 503 rõ ràng
	if code, got := call(router(""), tok, one); code != 503 || got["error"] != "translation unavailable" {
		t.Fatalf("thieu khoa: %d %v", code, got)
	}
	// 20 request / người / phút: request 21 bị 429 (router mới, đếm từ 0)
	r2 := router("khoa-thu")
	for i := 1; i <= 21; i++ {
		code, got := call(r2, tok, one)
		if (i <= 20 && code != 200) || (i == 21 && (code != 429 || got["error"] != "too many requests")) {
			t.Fatalf("lan %d: %d %v", i, code, got)
		}
	}
	// người này đã dùng hết ngân sách ký tự trong ngày (chung với POST /translations): không gọi Google nữa
	for translation.Spend(me.UserID.String(), 1) {
	}
	before := calls.Load()
	if code, got := call(router("khoa-thu"), tok, one); code != 503 || got["error"] != "translation unavailable" || calls.Load() != before {
		t.Fatalf("het ngan sach: %d %v, them %d lan goi Google", code, got, calls.Load()-before)
	}
}
