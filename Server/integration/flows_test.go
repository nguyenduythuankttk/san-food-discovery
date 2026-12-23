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
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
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

func (l *logBuf) count(sub string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Count(l.b.String(), sub)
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

// nextOTP: mã gửi sau mã old (cùng 1 email xin mã 2 lần, thư gửi nền)
func (l *logBuf) nextOTP(t *testing.T, email, old string) string {
	for i := 0; i < 50; i++ {
		if code := l.otp(t, email); code != old {
			return code
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s khong nhan ma moi", email)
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

const adminPassword = "Admin-kiem-thu-2026"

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
		Admin:           config.AdminSeed{Email: "admin@it.local", Password: adminPassword, Name: "Admin IT"},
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
	admin := e.login("admin@it.local", adminPassword)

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
		e.want(e.do("POST", "/auth/register", "", map[string]string{"username": "khach", "email": "khach@it.local", "password": "Pho-bo-tai-chin", "otp": code}), 201, "dang ky")
		user = e.login("khach@it.local", "Pho-bo-tai-chin")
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

	t.Run("3b nhieu check-in cung luc o cac quan xa nhau chi duoc 1", func(t *testing.T) {
		e.t = t
		e.want(e.do("POST", "/auth/register/otp", "", map[string]string{"email": "nhanh@it.local"}), 204, "xin OTP")
		e.want(e.do("POST", "/auth/register", "", map[string]string{"username": "nhanh", "email": "nhanh@it.local",
			"password": "Mi-quang-ga-ta", "otp": e.log.otp(t, "nhanh@it.local")}), 201, "dang ky")
		tok := e.login("nhanh@it.local", "Mi-quang-ga-ta")
		var bodies []map[string]any
		for i := range 12 { // mỗi quán cách nhau ~100 km
			at := lat - 1 - float64(i)
			st := e.do("POST", "/admin/stores", admin, map[string]any{"name": fmt.Sprint("Quán xa ", i), "address": "Xa", "latitude": at, "longitude": lng, "open_time": "00:00", "close_time": "23:59"})
			e.want(st, 201, "tao quan xa")
			qr := e.do("GET", fmt.Sprintf("/admin/stores/%d/qr-token", num(st.body["store_id"])), admin, nil)
			bodies = append(bodies, map[string]any{"store_id": st.body["store_id"], "method": "qr", "qr_token": qr.body["qr_token"], "latitude": at, "longitude": lng})
		}
		codes, start := make(chan int, len(bodies)), make(chan struct{})
		for _, body := range bodies {
			go func() {
				e.do("GET", "/checkins", tok, nil) // mở sẵn kết nối
				<-start
				codes <- e.do("POST", "/checkins", tok, body).code
			}()
		}
		time.Sleep(200 * time.Millisecond)
		close(start)
		got := map[int]int{}
		for range bodies {
			got[<-codes]++
		}
		if got[201] != 1 || got[403] != 9 || got[429] != 2 { // tài khoản mới: 10 lần / phút
			t.Errorf("12 check-in cung luc: %v, muon 1 lan 201, 9 lan 403, 2 lan 429", got)
		}
	})

	t.Run("3b2 them anh quan cung luc khong vuot 30", func(t *testing.T) {
		e.t = t
		st := e.do("POST", "/admin/stores", admin, map[string]any{"name": "Quán nhiều ảnh", "address": "Xa", "latitude": lat, "longitude": lng, "open_time": "00:00", "close_time": "23:59"})
		e.want(st, 201, "tao quan")
		path := fmt.Sprintf("/stores/%d", num(st.body["store_id"]))
		urls := make([]string, 10)
		for i := range urls {
			urls[i] = fmt.Sprintf("http://img.local/%d.jpg", i)
		}
		codes, start := make(chan int, 12), make(chan struct{})
		for range cap(codes) {
			go func() {
				e.do("GET", path, "", nil) // mở sẵn kết nối
				<-start
				codes <- e.do("POST", "/admin"+path+"/images", admin, map[string]any{"urls": urls}).code
			}()
		}
		time.Sleep(200 * time.Millisecond)
		close(start)
		got := map[int]int{}
		for range cap(codes) {
			got[<-codes]++
		}
		if n := len(e.do("GET", path, "", nil).body["images"].([]any)); n != 30 || got[201] != 3 || got[409] != 9 {
			t.Errorf("12 lan x 10 anh: %d anh, %v, muon 30 anh, 3 lan 201, 9 lan 409", n, got)
		}
	})

	// MySQL so sánh email không phân biệt dấu và bỏ qua ký tự ẩn: "khách@it.local" = "khach@it.local"
	t.Run("3c email co dau khong phai email cua nguoi khac", func(t *testing.T) {
		e.t = t
		for _, email := range []string{"kháCh@it.local", "khach\u00ad@it.local"} {
			e.want(e.do("POST", "/auth/login", "", map[string]string{"email": email, "password": "Pho-bo-tai-chin"}), 401, "dang nhap "+email)
			sent := e.log.count("OTP cho khach@it.local")
			e.want(e.do("POST", "/auth/password/otp", "", map[string]string{"email": email}), 204, "quen mat khau "+email)
			if e.log.count("OTP cho khach@it.local") != sent {
				t.Errorf("%s: gui ma toi khach@it.local", email)
			}
		}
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
		e.want(e.do("POST", "/auth/register", "", map[string]string{"username": "tamthoi", "email": "tam@it.local", "password": "Bun-cha-Ha-Noi", "otp": code}), 201, "dang ky")
		tok := e.login("tam@it.local", "Bun-cha-Ha-Noi")
		url := e.form("/uploads", tok, "image").body["url"].(string)
		pid := e.do("POST", "/posts", tok, map[string]any{"caption": "Sẽ bị xoá", "image_urls": []string{url}}).body["post_id"].(string)
		e.want(e.do("DELETE", "/users/me", tok, nil), 400, "xoa tai khoan khong co OTP")
		e.want(e.do("POST", "/users/me/otp", tok, nil), 204, "xin OTP xoa tai khoan")
		e.want(e.do("DELETE", "/users/me", tok, map[string]string{"otp": e.log.nextOTP(t, "tam@it.local", code)}), 204, "xoa tai khoan")
		var left int64
		e.db.Raw("SELECT COUNT(*) FROM users WHERE email = ? OR user_name = ?", "tam@it.local", "tamthoi").Scan(&left)
		if left != 0 {
			t.Fatal("tai khoan da xoa van con email, ten trong MySQL")
		}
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
		e.want(e.do("POST", "/auth/register", "", map[string]string{"username": "khoa", "email": "khoa@it.local", "password": "Cao-lau-Hoi-An", "otp": code}), 201, "dang ky")
		for i := 1; i <= 5; i++ {
			e.want(e.do("POST", "/auth/login", "", map[string]string{"email": "khoa@it.local", "password": "sai-mat-khau"}), 401, fmt.Sprintf("sai lan %d", i))
		}
		r := e.do("POST", "/auth/login", "", map[string]string{"email": "khoa@it.local", "password": "Cao-lau-Hoi-An"})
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
		r := e.do("POST", fmt.Sprintf("/foods/%d/recommend-stores", phoID), "", map[string]any{"lat": lat + 0.001, "lng": lng, "limit": 3})
		items, _ := r.body["items"].([]any)
		if r.code != 200 || len(items) != 1 {
			t.Fatalf("goi y: %d %s", r.code, r.raw)
		}
		it := items[0].(map[string]any)
		if num(it["store_id"]) != storeID || it["reason"] != "nearest" || it["distance_m"] == nil || it["open_now"] != true {
			t.Fatalf("quan goi y: %v", it)
		}
	})
	t.Run("10 quan diem thap vao hang doi, admin an / giu lai", func(t *testing.T) {
		e.t = t
		e.db.Exec("UPDATE stores SET rating = 2.1, rating_count = 12 WHERE store_id = ?", storeID)
		queue := func() float64 { return e.do("GET", "/admin/stores?low_rated=true", admin, nil).body["total"].(float64) }
		shown := func(code int, what string) {
			t.Helper()
			e.want(e.do("GET", fmt.Sprintf("/stores/%d", storeID), "", nil), code, what)
		}
		if n := queue(); n != 1 {
			t.Fatalf("hang doi co %v quan, muon 1", n)
		}
		shown(200, "quan diem thap khong tu bi an")
		e.want(e.do("POST", fmt.Sprintf("/admin/stores/%d/hide", storeID), admin, nil), 200, "an quan")
		shown(404, "quan da an")
		e.want(e.do("POST", fmt.Sprintf("/admin/stores/%d/unhide", storeID), admin, nil), 200, "mo lai quan")
		shown(200, "quan da mo lai")
		if n := queue(); n != 0 {
			t.Fatalf("vua giu lai ma van trong hang doi: %v", n)
		}
	})

	t.Run("11 xac thuc 2 lop va nhat ky quan tri", func(t *testing.T) {
		e.t = t
		setup := e.do("POST", "/users/me/totp/setup", admin, map[string]string{"password": adminPassword})
		e.want(setup, 200, "lay khoa")
		secret := setup.body["secret"].(string)
		on := e.do("POST", "/users/me/totp/enable", admin, map[string]string{"code": totp(t, secret, 0)})
		e.want(on, 200, "bat")
		if codes, _ := on.body["recovery_codes"].([]any); len(codes) != 8 {
			t.Fatalf("ma du phong: %s", on.raw)
		}
		cred := map[string]string{"email": "admin@it.local", "password": adminPassword}
		if r := e.do("POST", "/auth/login", "", cred); r.code != 401 || r.body["error"] != "totp required" {
			t.Fatalf("dang nhap thieu ma: %d %s", r.code, r.raw)
		}
		cred["code"] = totp(t, secret, 1) // mã của 30 giây kế tiếp: mã đang chạy đã dùng để bật
		again := e.do("POST", "/auth/login", "", cred)
		e.want(again, 200, "dang nhap co ma")
		admin = again.body["access_token"].(string)
		e.want(e.do("GET", "/admin/audit-logs", user, nil), 403, "khach xem nhat ky")
		page := e.do("GET", "/admin/audit-logs?size=100", admin, nil)
		e.want(page, 200, "xem nhat ky")
		seen := map[string]bool{}
		for _, it := range page.body["items"].([]any) {
			row := it.(map[string]any)
			seen[fmt.Sprintf("%v %v %v", row["method"], row["path"], row["status"])] = true
		}
		for _, want := range []string{"POST /api/v1/admin/foods 201", "POST /api/v1/auth/login 401", "POST /api/v1/users/me/totp/enable 200",
			fmt.Sprintf("POST /api/v1/admin/stores/%d/hide 200", storeID)} {
			if !seen[want] {
				t.Errorf("nhat ky thieu %q", want)
			}
		}
	})

	t.Run("12 dang xuat moi noi", func(t *testing.T) {
		e.t = t
		cred := map[string]string{"email": "khach@it.local", "password": "Pho-bo-tai-chin"}
		a, b := e.do("POST", "/auth/login", "", cred), e.do("POST", "/auth/login", "", cred)
		e.want(e.do("POST", "/auth/logout-all", a.body["access_token"].(string), nil), 204, "dang xuat moi noi")
		e.want(e.do("GET", "/users/me", b.body["access_token"].(string), nil), 401, "may kia con dung access token")
		e.want(e.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": b.body["refresh_token"]}), 401, "may kia con refresh")
	})
}

// totp: mã 6 số RFC 6238 của khoá base32, lệch step khoảng 30 giây so với hiện tại
func totp(t *testing.T, secret string, step int64) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, time.Now().Unix()/30+step)
	sum := mac.Sum(nil)
	at := sum[19] & 15
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[at:at+4])&0x7fffffff%1_000_000)
}
