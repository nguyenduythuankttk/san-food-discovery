//go:build integration

// Test tích hợp toàn luồng (N10) trên MySQL 8 + MongoDB 7 thật, chạy trong CI (job server-integration):
//
//	PBL4_IT_MYSQL_DSN="root:test@tcp(127.0.0.1:3306)/pbl4_it?charset=utf8mb4&parseTime=True&loc=Local" \
//	PBL4_IT_MONGO_URI="mongodb://127.0.0.1:27017" go test -tags integration -count=1 -v ./integration/
//
// Server chạy trong test bằng httptest với đúng routes.Register + app.Migrate như cmd/api. AI là 1 httptest.Server
// trả kết quả cố định (luôn Phở 0,9; máy quét chốt ở khung 5). SMTP tắt nên mã OTP đọc từ log.
// Mỗi luồng là 1 subtest: hỏng luồng nào thì báo đúng tên luồng đó.
package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/app"
	"github.com/nguyenduythuankttk/PBL4/server/routes"
)

// ảnh JPEG 1×1 thật (POST /uploads kiểm loại file theo nội dung)
var jpeg, _ = base64.StdEncoding.DecodeString("/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=")

// logBuf giữ log server để đọc mã OTP ("OTP cho <email>: <mã>")
type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuf) otp(t *testing.T, email string) string {
	re := regexp.MustCompile(`OTP cho ` + regexp.QuoteMeta(email) + `: (\d{6})`)
	for i := 0; i < 50; i++ { // OTP gửi nền (N5-H2): chờ tối đa 5 giây
		l.mu.Lock()
		m := re.FindAllStringSubmatch(l.b.String(), -1)
		l.mu.Unlock()
		if len(m) > 0 {
			return m[len(m)-1][1]
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("khong thay OTP cua %s trong log", email)
	return ""
}

type env struct {
	t   *testing.T
	srv *httptest.Server
	db  *gorm.DB
	mdb *mongo.Database
	log *logBuf
}

// AI giả: /predict luôn Phở 0,9 (phiên quét điện thoại); /frames/:id đếm khung, khung 5 chốt Phở; /health ok
func fakeAI() *httptest.Server {
	var mu sync.Mutex
	frames := map[string]int{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/predict":
			io.WriteString(w, `{"predictions":[{"label":"pho","confidence":0.9},{"label":"bun_bo_hue","confidence":0.05}]}`)
		case strings.HasPrefix(r.URL.Path, "/frames/"):
			mu.Lock()
			frames[r.URL.Path]++
			n := frames[r.URL.Path]
			mu.Unlock()
			out := map[string]any{"status": "confirming", "streak": n, "just_confirmed": n == 5, "top": []map[string]any{{"label": "pho", "confidence": 0.9}}}
			if n >= 5 {
				out["status"] = "confirmed"
				out["result"] = []map[string]any{{"label": "pho", "confidence": 0.91}, {"label": "bun_bo_hue", "confidence": 0.04}}
			}
			json.NewEncoder(w).Encode(out)
		default:
			io.WriteString(w, `{"status":"ok"}`)
		}
	}))
}

func setup(t *testing.T) *env {
	dsn, muri := os.Getenv("PBL4_IT_MYSQL_DSN"), os.Getenv("PBL4_IT_MONGO_URI")
	if dsn == "" || muri == "" {
		t.Skip("can PBL4_IT_MYSQL_DSN va PBL4_IT_MONGO_URI (xem dau file)")
	}
	logs := &logBuf{}
	log.SetOutput(io.MultiWriter(os.Stderr, logs))
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	// test xoá sạch bảng trước khi chạy: chỉ chịu chạy trên DB thử (tên có _it hoặc test), không bao giờ DB thật
	var name string
	db.Raw("SELECT DATABASE()").Scan(&name)
	if !strings.Contains(name, "_it") && !strings.Contains(name, "test") {
		t.Fatalf("DB %q khong phai DB thu (ten phai co _it hoac test)", name)
	}
	var tables []string
	db.Raw("SHOW TABLES").Scan(&tables)
	db.Exec("SET FOREIGN_KEY_CHECKS = 0")
	for _, tb := range tables {
		db.Exec("DROP TABLE `" + tb + "`")
	}
	db.Exec("SET FOREIGN_KEY_CHECKS = 1")
	mc, err := mongo.Connect(options.Client().ApplyURI(muri))
	if err != nil {
		t.Fatal(err)
	}
	mdb := mc.Database(fmt.Sprintf("pbl4_it_%d", time.Now().UnixNano()))
	t.Cleanup(func() { mdb.Drop(context.Background()); mc.Disconnect(context.Background()) })
	ai := fakeAI()
	t.Cleanup(ai.Close)
	cfg := &config.Config{
		JWT:             config.JWTConfig{Secert: "integration-secret", Access: 15 * time.Minute, Refesh: time.Hour},
		Admin:           config.AdminSeed{Email: "admin@it.local", Password: "Admin12345", Name: "Admin IT"},
		Upload:          config.UploadConfig{Dir: t.TempDir(), PublicURL: "http://img.local/uploads"},
		AIURL:           ai.URL,
		AIMinConfidence: 0.6,
		AIConfirmFrames: 5,
	}
	if err := app.Migrate(context.Background(), db, mdb, cfg); err != nil {
		t.Fatal(err)
	}
	if err := app.Migrate(context.Background(), db, mdb, cfg); err != nil { // chạy lại không lỗi
		t.Fatalf("migrate lan 2: %v", err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	routes.Register(r, db, mdb, cfg)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, db: db, mdb: mdb, log: logs}
}

type res struct {
	code int
	body map[string]any
	raw  []byte
}

func (e *env) do(method, path, token string, body any, hdr ...string) res {
	e.t.Helper()
	var rd io.Reader
	ctype := "application/json"
	switch b := body.(type) {
	case nil:
	case []byte:
		rd, ctype = bytes.NewReader(b), "image/jpeg"
	case *multipart.Writer:
		panic("dung e.upload")
	default:
		data, _ := json.Marshal(b)
		rd = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, e.srv.URL+"/api/v1"+path, rd)
	req.Header.Set("Content-Type", ctype)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := res{code: resp.StatusCode, raw: raw}
	json.Unmarshal(raw, &out.body)
	return out
}

// form gửi multipart 1 file (ảnh) với tên field cho trước
func (e *env) form(path, token, field string) res {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile(field, "anh.jpg")
	part.Write(jpeg)
	w.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1"+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := res{code: resp.StatusCode, raw: raw}
	json.Unmarshal(raw, &out.body)
	return out
}

func (e *env) want(r res, code int, what string) {
	e.t.Helper()
	if r.code != code {
		e.t.Fatalf("%s: HTTP %d, muon %d: %s", what, r.code, code, r.raw)
	}
}

func (e *env) login(email, password string) string {
	e.t.Helper()
	r := e.do("POST", "/auth/login", "", map[string]string{"email": email, "password": password})
	e.want(r, 200, "dang nhap "+email)
	return r.body["access_token"].(string)
}

func num(v any) uint { return uint(v.(float64)) }

func TestFlows(t *testing.T) {
	e := setup(t)
	admin := e.login("admin@it.local", "Admin12345")

	// dữ liệu chung: món phở (+ bản en), quán ở Đà Nẵng bán phở, máy quét đặt tại quán
	food := e.do("POST", "/admin/foods", admin, map[string]any{"name": "Phở", "label": "pho", "search_key": []string{"pho"},
		"image_urls": []string{"http://img.local/pho.jpg"}, "sizes": []string{"M"}, "region": "bac", "vegetarian": "no"})
	e.want(food, 201, "tao mon pho")
	e.want(e.do("POST", "/admin/foods", admin, map[string]any{"name": "Bún bò Huế", "label": "bun_bo_hue", "search_key": []string{"bun bo"},
		"image_urls": []string{"http://img.local/bun.jpg"}, "sizes": []string{"M"}}), 201, "tao mon bun bo")
	phoID := num(food.body["food_id"])
	e.want(e.do("PUT", fmt.Sprintf("/admin/foods/%d/translations/en", phoID), admin, map[string]any{"name": "Pho (beef noodle soup)", "reviewed": true}), 200, "ban dich en")
	const lat, lng = 16.0600, 108.2200
	st := e.do("POST", "/admin/stores", admin, map[string]any{"name": "Quán phở IT", "address": "Đà Nẵng", "latitude": lat, "longitude": lng, "open_time": "00:00", "close_time": "23:59"})
	e.want(st, 201, "tao quan")
	storeID := num(st.body["store_id"])
	e.want(e.do("POST", fmt.Sprintf("/admin/stores/%d/menu", storeID), admin, map[string]any{"food_id": phoID, "size": "M", "price": 45000}), 201, "them menu")

	var user string
	t.Run("1 dang ky OTP roi dang nhap", func(t *testing.T) {
		e.t = t
		e.want(e.do("POST", "/auth/register/otp", "", map[string]string{"email": "khach@it.local"}), 204, "xin OTP")
		code := e.log.otp(t, "khach@it.local")
		e.want(e.do("POST", "/auth/register", "", map[string]string{"username": "khach", "email": "khach@it.local", "password": "Khach12345", "otp": code}), 201, "dang ky")
		user = e.login("khach@it.local", "Khach12345")
	})
	if user == "" {
		t.Fatal("khong co tai khoan khach, dung cac luong sau")
	}

	var scanID uint
	t.Run("2 phien quet dien thoai 5 khung -> confirmed", func(t *testing.T) {
		e.t = t
		open := e.do("POST", "/scan-sessions", user, nil)
		e.want(open, 201, "mo phien")
		id := open.body["session_id"].(string)
		var last res
		for i := 1; i <= 5; i++ {
			last = e.form("/scan-sessions/"+id+"/frames", user, "file")
			e.want(last, 200, fmt.Sprintf("khung %d", i))
			if i < 5 && last.body["status"] != "scanning" {
				t.Fatalf("khung %d da %v", i, last.body["status"])
			}
		}
		sc, _ := last.body["scan"].(map[string]any)
		if last.body["status"] != "confirmed" || sc == nil || sc["food"].(map[string]any)["label"] != "pho" {
			t.Fatalf("khung 5: %s", last.raw)
		}
		scanID = num(sc["scan_id"])
	})

	t.Run("3 check-in trong 100 m, ngoai 100 m bi chan", func(t *testing.T) {
		e.t = t
		far := e.do("POST", "/checkins", user, map[string]any{"store_id": storeID, "method": "scan", "scan_id": scanID, "latitude": lat + 0.005, "longitude": lng})
		if far.code != 403 || far.body["error"] != "too far from store" {
			t.Fatalf("cach ~550 m: %d %s", far.code, far.raw)
		}
		e.want(e.do("POST", "/checkins", user, map[string]any{"store_id": storeID, "method": "scan", "scan_id": scanID, "latitude": lat + 0.0003, "longitude": lng}), 201, "check-in cach ~33 m")
	})

	t.Run("4 bai dang, binh luan, sua, xoa", func(t *testing.T) {
		e.t = t
		up := e.form("/uploads", user, "image")
		e.want(up, 201, "tai anh")
		url := up.body["url"].(string)
		post := e.do("POST", "/posts", user, map[string]any{"caption": "Phở ngon", "image_urls": []string{url}})
		e.want(post, 201, "dang bai")
		pid := post.body["post_id"].(string)
		e.want(e.do("POST", "/posts/"+pid+"/comments", admin, map[string]any{"content": "Đúng vị!"}), 201, "binh luan")
		edit := e.do("PUT", "/posts/"+pid, user, map[string]any{"caption": "Phở rất ngon", "image_urls": []string{url}})
		if edit.code != 200 || edit.body["caption"] != "Phở rất ngon" {
			t.Fatalf("sua bai: %d %s", edit.code, edit.raw)
		}
		e.want(e.do("DELETE", "/posts/"+pid, user, nil), 204, "xoa bai")
		e.want(e.do("GET", "/posts/"+pid, user, nil), 404, "bai da xoa")
	})

	t.Run("5 xoa tai khoan xoa ca du lieu Mongo", func(t *testing.T) {
		e.t = t
		e.want(e.do("POST", "/auth/register/otp", "", map[string]string{"email": "tam@it.local"}), 204, "xin OTP")
		code := e.log.otp(t, "tam@it.local")
		e.want(e.do("POST", "/auth/register", "", map[string]string{"username": "tamthoi", "email": "tam@it.local", "password": "Tam123456", "otp": code}), 201, "dang ky")
		tok := e.login("tam@it.local", "Tam123456")
		url := e.form("/uploads", tok, "image").body["url"].(string)
		pid := e.do("POST", "/posts", tok, map[string]any{"caption": "Sẽ bị xoá", "image_urls": []string{url}}).body["post_id"].(string)
		e.want(e.do("DELETE", "/users/me", tok, nil), 204, "xoa tai khoan")
		var doc bson.M
		oid, _ := bson.ObjectIDFromHex(pid)
		if err := e.mdb.Collection("posts").FindOne(context.Background(), bson.M{"_id": oid}).Decode(&doc); err != mongo.ErrNoDocuments {
			t.Fatalf("bai cua tai khoan da xoa van con trong MongoDB: %v %v", err, doc)
		}
	})

	t.Run("6 chon ngon ngu", func(t *testing.T) {
		e.t = t
		en := e.do("GET", fmt.Sprintf("/foods/%d", phoID), "", nil, "Accept-Language", "en-US,en;q=0.9")
		if en.body["name"] != "Pho (beef noodle soup)" || en.body["lang"] != "en" || en.body["name_vi"] != "Phở" {
			t.Fatalf("en: %s", en.raw)
		}
		ja := e.do("GET", fmt.Sprintf("/foods/%d?lang=ja", phoID), "", nil, "Accept-Language", "en")
		if ja.body["name"] != "Phở" || ja.body["lang"] != "vi" { // chưa có ja -> lùi vi, ?lang thắng header
			t.Fatalf("ja: %s", ja.raw)
		}
	})

	t.Run("7 gioi han dang nhap sai", func(t *testing.T) {
		e.t = t
		e.want(e.do("POST", "/auth/register/otp", "", map[string]string{"email": "khoa@it.local"}), 204, "xin OTP")
		code := e.log.otp(t, "khoa@it.local")
		e.want(e.do("POST", "/auth/register", "", map[string]string{"username": "khoa", "email": "khoa@it.local", "password": "Dung12345", "otp": code}), 201, "dang ky")
		for i := 1; i <= 5; i++ {
			e.want(e.do("POST", "/auth/login", "", map[string]string{"email": "khoa@it.local", "password": "sai-mat-khau"}), 401, fmt.Sprintf("sai lan %d", i))
		}
		r := e.do("POST", "/auth/login", "", map[string]string{"email": "khoa@it.local", "password": "Dung12345"})
		if r.code != 429 || r.body["error"] != "too many requests" {
			t.Fatalf("lan 6 (dung mat khau) phai 429: %d %s", r.code, r.raw)
		}
	})

	t.Run("8 may quet muc 2 idle -> scanning -> confirmed / not_recognized", func(t *testing.T) {
		e.t = t
		dev := e.do("POST", "/admin/devices", admin, map[string]any{"name": "Máy quét IT", "latitude": lat, "longitude": lng})
		e.want(dev, 201, "tao may quet")
		key := dev.body["device_key"].(string)
		latest := func() map[string]any {
			return e.do("GET", "/devices/me/latest", "", nil, "X-Device-Key", key).body
		}
		if s := latest(); s["status"] != "idle" {
			t.Fatalf("chua bam: %v", s)
		}
		e.want(e.do("POST", "/devices/scan-start", "", nil, "X-Device-Key", key), 200, "bam Quet")
		if s := latest(); s["status"] != "scanning" || s["timeout_s"] != 10.0 {
			t.Fatalf("dang quet: %v", s)
		}
		for i := 1; i <= 5; i++ {
			fr := e.do("POST", "/devices/frames", "", jpeg, "X-Device-Key", key)
			e.want(fr, 200, fmt.Sprintf("khung %d", i))
			if i == 5 && (fr.body["status"] != "confirmed" || fr.body["scan_id"] == nil || fr.body["food"] == nil) {
				t.Fatalf("khung 5: %s", fr.raw)
			}
		}
		s := latest()
		if sc, _ := s["scan"].(map[string]any); s["status"] != "confirmed" || sc == nil || sc["food"].(map[string]any)["label"] != "pho" {
			t.Fatalf("da chot: %v", s)
		}
		// Bấm lại, đợi theo timeout do API trả về.
		e.want(e.do("POST", "/devices/scan-start", "", nil, "X-Device-Key", key), 200, "bam lai")
		time.Sleep(time.Duration(latest()["timeout_s"].(float64)*1000+500) * time.Millisecond)
		if s := latest(); s["status"] != "not_recognized" {
			t.Fatalf("het gio: %v", s)
		}
	})

	t.Run("9 goi y quan", func(t *testing.T) {
		e.t = t
		r := e.do("GET", fmt.Sprintf("/foods/%d/recommend-stores?lat=%f&lng=%f&limit=3", phoID, lat+0.001, lng), "", nil)
		items, _ := r.body["items"].([]any)
		if r.code != 200 || len(items) != 1 {
			t.Fatalf("goi y: %d %s", r.code, r.raw)
		}
		it := items[0].(map[string]any)
		if num(it["store_id"]) != storeID || it["reason"] != "nearest" || it["distance_m"] == nil || it["open_now"] != true {
			t.Fatalf("quan goi y: %v", it)
		}
	})
}
