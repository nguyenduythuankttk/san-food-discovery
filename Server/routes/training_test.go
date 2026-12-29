package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/training"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/gorm"
)

type trainingFixture struct {
	router   *gin.Engine
	db       *gorm.DB
	operator user.User
	dish     food.Food
	jwt      map[string]string
	uploads  string // UPLOAD_DIR: ảnh lưu local, link http://img.test/<tên file>
}

func newTrainingFixture(t *testing.T, aiURL string) *trainingFixture {
	t.Helper()
	f := &trainingFixture{
		db:       testdb.Open(t),
		operator: user.User{UserName: "operator", Email: "operator@example.test", Role: "admin"},
		dish:     food.Food{Name: "Tàu hũ", Label: "Tau-Hu"}, // dòng cũ lưu nguyên văn: Go vẫn gửi AI mã "tau_hu", đọc tên theo mã
		jwt:      make(map[string]string),
		uploads:  t.TempDir(),
	}
	for range 2 {
		if err := f.db.AutoMigrate(&user.User{}, &food.Food{}, &training.TrainingJob{}, &scan.Scan{}, &scan.ScanResult{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.db.Create(&f.operator).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&f.dish).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{AIURL: aiURL, JWT: config.JWTConfig{Secert: "test"}, Upload: config.UploadConfig{Dir: f.uploads, PublicURL: "http://img.test"}}
	ordinary := user.User{UserName: "ordinary", Email: "ordinary@example.test", Role: "user"}
	if err := f.db.Create(&ordinary).Error; err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"user", "admin"} {
		subject := f.operator.UserID
		if role == "user" {
			subject = ordinary.UserID
		}
		claims := middleware.Claims{Role: role, RegisteredClaims: jwt.RegisteredClaims{
			Subject: subject.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}
		signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(cfg.JWT.Secert))
		if err != nil {
			t.Fatal(err)
		}
		f.jwt[role] = signed
	}
	client, err := mongo.Connect(options.Client().ApplyURI("mongodb://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	gin.SetMode(gin.TestMode)
	f.router = gin.New()
	Register(f.router, f.db, client.Database("test"), cfg)
	return f
}

func (f *trainingFixture) call(role, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/admin"+path, body)
	if f.jwt[role] != "" {
		req.Header.Set("Authorization", "Bearer "+f.jwt[role])
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func trainingJSON[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	var out T
	if rec.Code != want {
		t.Fatalf("HTTP %d, muốn %d. Body: %s", rec.Code, want, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func trainingError(t *testing.T, rec *httptest.ResponseRecorder, want int, message string) {
	t.Helper()
	if got := trainingJSON[map[string]string](t, rec, want)["error"]; got != message {
		t.Fatalf("lỗi %q, muốn %q", got, message)
	}
}

func TestTrainingModelsAndSamples(t *testing.T) {
	const digest = "0123456789abcdef0123456789abcdef01234567"
	var upload bytes.Buffer
	mp := multipart.NewWriter(&upload)
	for _, name := range []string{"one.jpg", "two.jpg"} {
		p, err := mp.CreateFormFile("image", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(p, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := mp.Close(); err != nil {
		t.Fatal(err)
	}
	const group = "video số 1 & 2"
	const report = `{"version":1,"sets":[{"id":"all","n":2515,"now":{"top1":0.8728}}],"truong_moi":[1,null]}`
	jpeg := []byte{0xff, 0xd8, 0xff, 0xd9}
	var requests atomic.Int32
	var foodID atomic.Uint64
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		samplePath := fmt.Sprintf("/samples/%d", foodID.Load())
		switch r.Method + " " + r.URL.Path {
		case "GET /models":
			fmt.Fprintf(w, `{"current":1,"versions":[{"version":1,"source":"system","threshold":0.7,"foods":[{"food_id":%d,"label":"tau_hu","top1":0.9,"test_images":25}]}],"base_labels":["banh_beo","pho"]}`, foodID.Load())
		case "POST /models/1/activate":
			fmt.Fprint(w, `{"current":1}`)
		case "POST /models/99/activate":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"model version not found"}`)
		case "GET /models/1/report":
			fmt.Fprint(w, report)
		case "GET /models/2/report":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"model report not available"}`)
		case "GET " + samplePath:
			fmt.Fprintf(w, `{"food_id":%d,"count":2,"groups":1,"min_images":100,"min_groups":5,"ready":false,"reason":"có 2 ảnh (cần ≥ 100)","samples":[]}`, foodID.Load())
		case "POST " + samplePath:
			body, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Equal(body, upload.Bytes()) || r.ContentLength != int64(upload.Len()) || r.Header.Get("Content-Type") != mp.FormDataContentType() {
				t.Error("multipart tới AI khác dữ liệu đã gửi")
			}
			if q := r.URL.Query(); q.Get("label") != "tau_hu" || q.Get("group") != group {
				t.Errorf("query tới AI: %v", q)
			}
			fmt.Fprint(w, `{"added":2,"duplicate":0,"near_duplicate":0,"invalid":0,"count":2,"groups":1}`)
		case "GET " + samplePath + "/" + digest + ".jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpeg)
		case "DELETE " + samplePath + "/" + digest:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("route AI ngoài dự kiến: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"not found"}`)
		}
	}))
	defer ai.Close()
	f := newTrainingFixture(t, ai.URL)
	foodID.Store(uint64(f.dish.FoodID))
	samples := fmt.Sprintf("/foods/%d/training-samples", f.dish.FoodID)
	for _, route := range []struct{ method, path string }{
		{"GET", "/models"}, {"POST", "/models/1/activate"}, {"GET", "/models/1/report"},
		{"GET", "/training-jobs"}, {"POST", "/training-jobs"},
		{"GET", samples}, {"POST", samples}, {"GET", samples + "/" + digest + ".jpg"}, {"DELETE", samples + "/" + digest},
	} {
		trainingError(t, f.call("user", route.method, route.path, nil, ""), 403, "forbidden")
	}
	trainingError(t, f.call("", "GET", "/models", nil, ""), 401, "missing Authorization header")
	if requests.Load() != 0 {
		t.Fatal("request thiếu quyền đã tới AI")
	}

	models := trainingJSON[aiclient.TrainingModels](t, f.call("admin", "GET", "/models", nil, ""), 200)
	if models.Current != 1 || len(models.Versions) != 1 || len(models.Versions[0].Foods) != 1 ||
		models.Versions[0].Foods[0].Name != f.dish.Name || models.Versions[0].Threshold == nil || *models.Versions[0].Threshold != 0.7 {
		t.Fatalf("models: %+v", models)
	}
	// mã 30 món gốc AI trả đi nguyên tới web (trang Huấn luyện AI chỉ cho thêm ảnh món ngoài danh sách này)
	if len(models.BaseLabels) != 2 || models.BaseLabels[1] != "pho" {
		t.Fatalf("base_labels: %+v", models.BaseLabels)
	}
	if result := trainingJSON[map[string]int](t, f.call("admin", "POST", "/models/1/activate", nil, ""), 200); result["current"] != 1 {
		t.Fatalf("activate: %v", result)
	}
	trainingError(t, f.call("admin", "POST", "/models/99/activate", nil, ""), 404, "model version not found")
	// báo cáo của AI tới web nguyên vẹn, kể cả trường Go chưa biết
	if rec := f.call("admin", "GET", "/models/1/report", nil, ""); rec.Code != 200 || rec.Body.String() != report {
		t.Fatalf("báo cáo: %d %s", rec.Code, rec.Body)
	}
	trainingError(t, f.call("admin", "GET", "/models/2/report", nil, ""), 404, "model report not available")
	trainingError(t, f.call("admin", "GET", "/models/x/report", nil, ""), 400, "invalid version")
	// ready / reason của AI tới web nguyên vẹn (web không tự tính lại điều kiện đủ ảnh)
	if result := trainingJSON[map[string]any](t, f.call("admin", "GET", samples, nil, ""), 200); result["min_images"] != float64(100) ||
		result["ready"] != false || result["reason"] != "có 2 ảnh (cần ≥ 100)" {
		t.Fatalf("ảnh: %v", result)
	}
	if result := trainingJSON[map[string]int](t, f.call("admin", "POST", samples+"?group=video+s%E1%BB%91+1+%26+2", bytes.NewReader(upload.Bytes()), mp.FormDataContentType()), 200); result["added"] != 2 {
		t.Fatalf("upload: %v", result)
	}
	rec := f.call("admin", "GET", samples+"/"+digest+".jpg", nil, "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(rec.Body.Bytes(), jpeg) {
		t.Fatalf("ảnh JPEG: %d %v %v", rec.Code, rec.Header(), rec.Body.Bytes())
	}
	if rec := f.call("admin", "DELETE", samples+"/"+digest, nil, ""); rec.Code != 204 || rec.Body.Len() != 0 {
		t.Fatalf("xoá ảnh: %d %s", rec.Code, rec.Body)
	}

	before := requests.Load()
	trainingError(t, f.call("admin", "GET", "/foods/9000/training-samples", nil, ""), 404, "food not found")
	trainingError(t, f.call("admin", "GET", samples+"/"+digest, nil, ""), 404, "sample not found")
	trainingError(t, f.call("admin", "POST", samples, strings.NewReader(strings.Repeat("a", (8<<20)+1)), mp.FormDataContentType()), 413, "request too large (max 8MB)")
	if requests.Load() != before {
		t.Fatal("request không hợp lệ đã tới AI")
	}
}

func TestTrainingJobs(t *testing.T) {
	var polls atomic.Int32
	var starts atomic.Int32
	var foodID, legacyID atomic.Uint64
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/train" {
			var in struct {
				JobID     uint                    `json:"job_id"`
				Foods     []aiclient.TrainingFood `json:"foods"`
				ExpiresAt float64                 `json:"expires_at"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.JobID == 0 || len(in.Foods) != 1 ||
				in.Foods[0] != (aiclient.TrainingFood{FoodID: uint(foodID.Load()), Label: "tau_hu", Name: "Tàu hũ nước đường"}) {
				t.Errorf("payload /train: %+v, %v", in, err)
			}
			// hạn chót của lệnh (SV-TRAIN-017): sau lúc gửi, trước khi Go hết hạn chờ 15 s
			if left := time.Until(time.UnixMilli(int64(in.ExpiresAt * 1000))); left < 10*time.Second || left > 15*time.Second {
				t.Errorf("expires_at còn %v, muốn 10–15 s", left)
			}
			switch starts.Add(1) {
			case 3:
				w.WriteHeader(409)
				fmt.Fprint(w, `{"error":"training already running"}`)
				return
			case 4:
				w.WriteHeader(500)
				fmt.Fprint(w, `{"error":"boom"}`)
				return
			}
			w.WriteHeader(201)
			fmt.Fprintf(w, `{"job_id":%d,"status":"Running","skipped":[]}`, in.JobID)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/train/1" {
			polls.Add(1)
			id := foodID.Load()
			fmt.Fprintf(w, `{"job_id":1,"status":"Done","version":2,"finished_at":%q,"skipped":[{"food_id":%d,"label":"tau_hu","images":10,"groups":1,"reason":"chưa đủ ảnh"}],"metrics":{"base_top1":0.91,"foods":[{"food_id":%d,"top1":0.85},{"food_id":null,"label":"tau_hu","top1":0.84},{"food_id":%d,"top1":0.5}]}}`, time.Now().Format(time.RFC3339), id, id, legacyID.Load())
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/train/4" {
			fmt.Fprint(w, `{"job_id":4,"status":"Running","skipped":[]}`)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/train/2" {
			polls.Add(1)
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":"training job not found"}`)
			return
		}
		t.Errorf("request AI ngoài dự kiến: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(500)
	}))
	defer ai.Close()
	f := newTrainingFixture(t, ai.URL)
	// dòng lưu đúng mã "tau_hu" (tạo sau) thắng dòng cũ "Tau-Hu" của fixture, như scan: /train gửi món này, tên theo mã
	// cũng lấy món này; tên theo food_id vẫn đúng cho dòng cũ (version / lượt cũ có thể còn food_id đó)
	exact := food.Food{Name: "Tàu hũ nước đường", Label: "tau_hu"}
	if err := f.db.Create(&exact).Error; err != nil {
		t.Fatal(err)
	}
	foodID.Store(uint64(exact.FoodID))
	legacyID.Store(uint64(f.dish.FoodID))
	create := func() *httptest.ResponseRecorder { return f.call("admin", "POST", "/training-jobs", nil, "") }
	list := func() []training.TrainingJob {
		return trainingJSON[[]training.TrainingJob](t, f.call("admin", "GET", "/training-jobs", nil, ""), 200)
	}
	if jobs := list(); jobs == nil || len(jobs) != 0 {
		t.Fatalf("lịch sử rỗng: %+v", jobs)
	}
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		wg.Go(func() { results <- create() })
	}
	wg.Wait()
	close(results)
	for rec := range results {
		switch rec.Code {
		case 201:
			job := trainingJSON[training.TrainingJob](t, rec, 201)
			if job.JobID != 1 || job.Status != training.Running || job.CreatedAt.IsZero() || job.FinishedAt != nil {
				t.Fatalf("job mới: %+v", job)
			}
		case 409:
			trainingError(t, rec, 409, "training already running")
		default:
			t.Fatalf("tạo job: %d %s", rec.Code, rec.Body)
		}
	}
	if starts.Load() != 1 {
		t.Fatalf("AI nhận %d lệnh train đồng thời", starts.Load())
	}
	for range 2 {
		jobs := list()
		if len(jobs) != 1 {
			t.Fatalf("lịch sử: %+v", jobs)
		}
		job := jobs[0]
		if job.Status != training.Done || job.Version == nil || *job.Version != 2 || job.FinishedAt == nil ||
			len(job.Skipped) != 1 || job.Skipped[0].Name != exact.Name || job.Skipped[0].Reason != "chưa đủ ảnh" ||
			job.Metrics == nil || len(job.Metrics.Foods) != 3 || job.Metrics.Foods[0].Name != exact.Name ||
			job.Metrics.Foods[1].Name != exact.Name || job.Metrics.Foods[1].FoodID != nil || job.Metrics.Foods[2].Name != f.dish.Name {
			t.Fatalf("job xong: %+v", job)
		}
	}
	var saved training.TrainingJob
	if err := f.db.First(&saved, 1).Error; err != nil || saved.StartedBy != f.operator.UserID || saved.Status != training.Done || polls.Load() != 1 {
		t.Fatalf("job đã lưu: %+v, %v, số lần hỏi AI: %d", saved, err, polls.Load())
	}

	job := trainingJSON[training.TrainingJob](t, create(), 201)
	if err := f.db.Model(&training.TrainingJob{}).Where("job_id = ?", job.JobID).Update("status", training.Pending).Error; err != nil {
		t.Fatal(err)
	}
	jobs := list()
	if len(jobs) != 2 || jobs[0].JobID != job.JobID || jobs[0].Status != training.Failed ||
		jobs[0].FinishedAt == nil || jobs[0].Error == nil || *jobs[0].Error != "AI khởi động lại giữa lượt, bấm Train lại" {
		t.Fatalf("AI mất job Pending: %+v", jobs)
	}
	// 4xx từ chối rõ ràng giữ dòng Failed; 5xx giữ Pending và GET cùng job_id đối soát.
	trainingError(t, create(), 409, "training already running")
	pending := trainingJSON[training.TrainingJob](t, create(), 201)
	if pending.Status != training.Pending || pending.Error == nil {
		t.Fatalf("pending: %+v", pending)
	}
	if jobs = list(); len(jobs) != 4 || jobs[0].JobID != pending.JobID || jobs[0].Status != training.Running || jobs[1].Status != training.Failed || starts.Load() != 4 {
		t.Fatalf("doi soat: %+v", jobs)
	}
}

// Train toàn bộ ảnh trên Kaggle: mode đi tới AI, tiến độ + link Kaggle đi tới web, huỷ được giữa chừng.
func TestTrainingFullMode(t *testing.T) {
	const page = "https://www.kaggle.com/code/ai-do/san-train-toan-bo"
	var modes []string
	var cancels atomic.Int32
	var aiDown, lost atomic.Bool
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if aiDown.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /train":
			var in struct {
				JobID uint   `json:"job_id"`
				Mode  string `json:"mode"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
			}
			modes = append(modes, in.Mode)
			w.WriteHeader(201)
			fmt.Fprintf(w, `{"job_id":%d,"status":"Running","mode":%q,"progress":null,"kaggle_url":null,"skipped":[]}`, in.JobID, in.Mode)
		case "GET /train/1", "GET /train/3":
			fmt.Fprintf(w, `{"job_id":%s,"status":"Running","progress":"Kaggle đang train, xong vòng 3/10","kaggle_url":%q,"skipped":[]}`, r.URL.Path[len("/train/"):], page)
		case "POST /train/1/cancel":
			cancels.Add(1)
			fmt.Fprintf(w, `{"job_id":1,"status":"Failed","error":"Đã dừng lượt này","finished_at":%q,"progress":null,"kaggle_url":%q,"skipped":[]}`, time.Now().Format(time.RFC3339), page)
		case "GET /train/2":
			fmt.Fprintf(w, `{"job_id":2,"status":"Done","version":2,"finished_at":%q,"progress":null,"kaggle_url":%q,"skipped":[],
				"metrics":{"base_top1":0.891,"base_top1_before":0.873,"foods":[],"added_base":{"images":40,"top1_before":0.6,"top1":0.85}}}`, time.Now().Format(time.RFC3339), page)
		case "POST /train/3/cancel":
			if !lost.Load() {
				t.Error("huỷ lượt 3 quá sớm")
			}
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":"training job not found"}`)
		default:
			t.Errorf("request AI ngoài dự kiến: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer ai.Close()
	f := newTrainingFixture(t, ai.URL)
	if err := f.db.AutoMigrate(&audit.Entry{}); err != nil {
		t.Fatal(err)
	}
	create := func(body string) *httptest.ResponseRecorder {
		return f.call("admin", "POST", "/training-jobs", strings.NewReader(body), "application/json")
	}
	cancel := func(role string, id int) *httptest.ResponseRecorder {
		return f.call(role, "POST", fmt.Sprintf("/training-jobs/%d/cancel", id), nil, "")
	}
	newest := func() training.TrainingJob {
		return trainingJSON[[]training.TrainingJob](t, f.call("admin", "GET", "/training-jobs", nil, ""), 200)[0]
	}

	// mode lạ, body hỏng: không tạo lượt, không gọi AI
	trainingError(t, create(`{"mode":"all"}`), 400, "Key: 'Mode' Error:Field validation for 'Mode' failed on the 'oneof' tag")
	if rec := create(`{"mode":`); rec.Code != 400 {
		t.Fatalf("body hỏng: %d %s", rec.Code, rec.Body)
	}
	if modes != nil {
		t.Fatalf("AI đã nhận lệnh từ request hỏng: %v", modes)
	}

	if job := trainingJSON[training.TrainingJob](t, create(`{"mode":"full"}`), 201); job.Mode != "full" || job.Status != training.Running || job.Progress != nil {
		t.Fatalf("lượt mới: %+v", job)
	}
	if job := newest(); job.Mode != "full" || job.Progress == nil || *job.Progress != "Kaggle đang train, xong vòng 3/10" || job.KaggleURL == nil || *job.KaggleURL != page {
		t.Fatalf("đang chạy: %+v", job)
	}
	var saved training.TrainingJob // tiến độ nằm trong DB: AI mất kết nối tạm thời thì web vẫn hiện câu gần nhất
	if err := f.db.First(&saved, 1).Error; err != nil || saved.Progress == nil || saved.KaggleURL == nil {
		t.Fatalf("lượt đang chạy trong DB: %+v, %v", saved, err)
	}
	var entry audit.Entry // nhật ký quản trị phân biệt được lượt gửi ảnh ra Kaggle
	if err := f.db.Order("entry_id DESC").First(&entry).Error; err != nil || entry.Detail != "cách train: full" {
		t.Fatalf("nhật ký: %+v, %v", entry, err)
	}

	trainingError(t, cancel("user", 1), 403, "forbidden")
	trainingError(t, cancel("admin", 9), 404, "training job not found")
	aiDown.Store(true) // AI không trả lời thì chưa chắc đã dừng: báo lỗi, lượt vẫn đang chạy
	trainingError(t, cancel("admin", 1), 503, "ai service unavailable")
	aiDown.Store(false)
	if job := newest(); job.Status != training.Running {
		t.Fatalf("huỷ hụt mà lượt đã đổi: %+v", job)
	}
	for range 2 { // lần 2: lượt đã kết thúc, trả nguyên lượt đó và không gọi AI nữa
		job := trainingJSON[training.TrainingJob](t, cancel("admin", 1), 200)
		if job.Status != training.Failed || job.Error == nil || *job.Error != "Đã dừng lượt này" || job.FinishedAt == nil || job.Progress != nil || job.KaggleURL == nil {
			t.Fatalf("huỷ: %+v", job)
		}
	}
	if cancels.Load() != 1 {
		t.Fatalf("AI nhận %d lệnh huỷ, muốn 1", cancels.Load())
	}

	// số đo riêng của cách train toàn bộ ảnh đi nguyên tới web
	trainingJSON[training.TrainingJob](t, create(`{"mode":"full"}`), 201)
	job := newest()
	if m := job.Metrics; job.Status != training.Done || m == nil || m.BaseTop1Before == nil || *m.BaseTop1Before != 0.873 ||
		m.AddedBase == nil || *m.AddedBase != (aiclient.TrainingAddedBase{Images: 40, Top1Before: 0.6, Top1: 0.85}) {
		t.Fatalf("lượt xong: %+v", job)
	}

	// body rỗng = cách nhanh như trước; AI không còn lượt cần huỷ (vừa khởi động lại) thì ghi Failed, không treo mãi
	if job := trainingJSON[training.TrainingJob](t, create(""), 201); job.Mode != "head" {
		t.Fatalf("body rỗng: %+v", job)
	}
	if job := newest(); job.JobID != 3 || job.Progress == nil {
		t.Fatalf("lượt 3: %+v", job)
	}
	lost.Store(true)
	if job := trainingJSON[training.TrainingJob](t, cancel("admin", 3), 200); job.Status != training.Failed || job.Progress != nil ||
		job.Error == nil || *job.Error != "AI khởi động lại giữa lượt, bấm Train lại" {
		t.Fatalf("AI mất lượt: %+v", job)
	}
	if fmt.Sprint(modes) != "[full full head]" {
		t.Fatalf("mode tới AI: %v", modes)
	}
}

// Làm lại cơ sở dữ liệu thì số lượt quay về 1, trùng với lượt cũ còn trong kho AI. Lệnh train không tới được AI mà GET đối soát gặp
// lượt cũ đó: không được ghi thành lượt mới đã xong.
func TestTrainingIgnoresOlderAIJob(t *testing.T) {
	const old = `{"job_id":1,"status":"Done","version":3,"finished_at":"2026-11-27T10:00:00+07:00","skipped":[]}`
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/train" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, old) // GET /train/1 và POST /train/1/cancel
	}))
	defer ai.Close()
	f := newTrainingFixture(t, ai.URL)
	list := func() training.TrainingJob {
		return trainingJSON[[]training.TrainingJob](t, f.call("admin", "GET", "/training-jobs", nil, ""), 200)[0]
	}
	trainingJSON[training.TrainingJob](t, f.call("admin", "POST", "/training-jobs", nil, ""), 201)
	if job := list(); job.Status != training.Pending || job.Version != nil {
		t.Fatalf("vừa gửi: %+v", job)
	}
	job := trainingJSON[training.TrainingJob](t, f.call("admin", "POST", "/training-jobs/1/cancel", nil, ""), 200)
	if job.Status != training.Failed || job.Version != nil || job.Error == nil || *job.Error != "AI khởi động lại giữa lượt, bấm Train lại" {
		t.Fatalf("huỷ: %+v", job)
	}
}

// Duyệt ảnh scan đã xác nhận: chỉ scan có món + ảnh + chưa duyệt; Nhận gửi ảnh tới AI /samples (nhóm scan-<id>),
// AI lỗi thì scan vẫn chờ duyệt; Bỏ chỉ đánh dấu.
func TestTrainingCandidates(t *testing.T) {
	jpeg := []byte{0xff, 0xd8, 0xff, 0xd9}
	var aiFail atomic.Bool
	var added atomic.Int32
	var onSample atomic.Pointer[func()] // chạy lúc AI đang nhận ảnh (giả lập admin khác bấm cùng lúc)
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hook := onSample.Load(); hook != nil {
			(*hook)()
		}
		if r.Method != "POST" || !strings.HasPrefix(r.URL.Path, "/samples/") {
			t.Errorf("route AI ngoài dự kiến: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if aiFail.Load() { // AI thật: ảnh không đọc được vẫn 200, chỉ đếm invalid
			fmt.Fprint(w, `{"added":0,"duplicate":0,"near_duplicate":0,"invalid":1,"count":0,"groups":0}`)
			return
		}
		file, _, err := r.FormFile("image")
		if err != nil {
			t.Errorf("multipart tới AI: %v", err)
		} else if got, _ := io.ReadAll(file); !bytes.Equal(got, jpeg) {
			t.Errorf("ảnh tới AI: %v", got)
		}
		if q := r.URL.Query(); q.Get("label") != "tau_hu" || !strings.HasPrefix(q.Get("group"), "scan-") {
			t.Errorf("query tới AI: %v", q)
		}
		added.Add(1)
		fmt.Fprint(w, `{"added":1,"duplicate":0,"near_duplicate":0,"count":1,"groups":1}`)
	}))
	defer ai.Close()
	f := newTrainingFixture(t, ai.URL)
	if err := os.WriteFile(filepath.Join(f.uploads, "s.jpg"), jpeg, 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	foodID := f.dish.FoodID
	scans := []scan.Scan{
		{ImageURL: "http://img.test/s.jpg", Source: scan.UPLOAD, ConfirmedFoodID: &foodID, ConfirmedAt: &now},                    // ứng viên mới nhất
		{ImageURL: "http://img.test/s.jpg", Source: scan.ESP32, ConfirmedFoodID: &foodID, ConfirmedAt: ptr(now.Add(-time.Hour))}, // ứng viên
		{ImageURL: "http://img.test/s.jpg", Source: scan.UPLOAD},                                                                 // chưa xác nhận
	}
	for i := range scans {
		scans[i].UserID = &f.operator.UserID
		if err := f.db.Create(&scans[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	list := func(query string, want ...uint) {
		t.Helper()
		got := trainingJSON[struct {
			Items []training.Candidate `json:"items"`
			Total int64                `json:"total"`
		}](t, f.call("admin", "GET", "/training-candidates"+query, nil, ""), 200)
		ids := []uint{}
		for _, c := range got.Items {
			ids = append(ids, c.ScanID)
			if c.FoodName != f.dish.Name || c.ImageURL == "" {
				t.Fatalf("ứng viên: %+v", c)
			}
		}
		if fmt.Sprint(ids) != fmt.Sprint(want) {
			t.Fatalf("ứng viên %s: %v, muốn %v (total %d)", query, ids, want, got.Total)
		}
	}
	judge := func(id uint, approve bool) *httptest.ResponseRecorder {
		return f.call("admin", "POST", fmt.Sprintf("/training-candidates/%d", id), strings.NewReader(fmt.Sprintf(`{"approve":%v}`, approve)), "application/json")
	}
	first, second, unconfirmed := scans[0].ScanID, scans[1].ScanID, scans[2].ScanID

	trainingError(t, f.call("user", "GET", "/training-candidates", nil, ""), 403, "forbidden")
	list("", first, second)
	list("?page=2&size=1", second)
	trainingError(t, judge(unconfirmed, true), 404, "scan not found")
	trainingError(t, f.call("admin", "POST", fmt.Sprintf("/training-candidates/%d", first), strings.NewReader(`{}`), "application/json"), 400, "Key: 'Approve' Error:Field validation for 'Approve' failed on the 'required' tag")

	aiFail.Store(true)
	trainingError(t, judge(first, true), 422, "no valid image")
	list("", first, second) // AI không nhận thì còn chờ duyệt
	aiFail.Store(false)
	if res := trainingJSON[map[string]any](t, judge(first, true), 200); res["training_status"] != "approved" || res["scan_id"] != float64(first) {
		t.Fatalf("nhận: %v", res)
	}
	if res := trainingJSON[map[string]any](t, judge(second, false), 200); res["training_status"] != "rejected" {
		t.Fatalf("bỏ: %v", res)
	}
	trainingError(t, judge(first, false), 409, "scan already reviewed")
	list("")
	if added.Load() != 1 {
		t.Fatalf("AI nhận %d ảnh, muốn 1", added.Load())
	}

	// Nhận và Bỏ cùng lúc (SV-TRAIN-044): Bỏ chen vào lúc AI đang nhận ảnh -> Bỏ 409, scan approved khớp ảnh trong kho
	race := scan.Scan{UserID: &f.operator.UserID, ImageURL: "http://img.test/s.jpg", Source: scan.UPLOAD, ConfirmedFoodID: &foodID, ConfirmedAt: &now}
	if err := f.db.Create(&race).Error; err != nil {
		t.Fatal(err)
	}
	rejected := make(chan int, 1)
	onSample.Store(ptr(func() { onSample.Store(nil); rejected <- judge(race.ScanID, false).Code }))
	approve := judge(race.ScanID, true)
	var got scan.Scan
	f.db.First(&got, race.ScanID)
	if code := <-rejected; approve.Code != 200 || code != 409 || got.TrainingStatus == nil || *got.TrainingStatus != "approved" || added.Load() != 2 {
		t.Fatalf("nhận %d, bỏ %d, training_status %v, AI nhận %d ảnh", approve.Code, code, got.TrainingStatus, added.Load())
	}
}

func ptr[T any](v T) *T { return &v }

func TestTrainingAIUnavailable(t *testing.T) {
	ai := httptest.NewServer(http.NotFoundHandler())
	ai.Close()
	f := newTrainingFixture(t, ai.URL)
	trainingError(t, f.call("admin", "GET", "/models", nil, ""), 503, "ai service unavailable")
	pending := trainingJSON[training.TrainingJob](t, f.call("admin", "POST", "/training-jobs", nil, ""), 201)
	trainingError(t, f.call("admin", "POST", "/training-jobs", nil, ""), 409, "training already running")
	if jobs := trainingJSON[[]training.TrainingJob](t, f.call("admin", "GET", "/training-jobs", nil, ""), 200); len(jobs) != 1 || jobs[0].JobID != pending.JobID || jobs[0].Status != training.Pending {
		t.Fatalf("giu lich su khi AI tat: %+v", jobs)
	}
}

// Phiên quét điện thoại báo ngưỡng model AI đang chạy (app chỉ đọc ngưỡng lúc mở phiên). Go vừa chạy: hỏi AI GET /models.
// Admin đổi version qua trang Huấn luyện: scan và training dùng chung 1 aiclient nên phiên sau hỏi lại, không báo ngưỡng
// model cũ (live test: v2 dùng 0,4 mà app ghi 0,6).
func TestScanSessionThresholdFollowsModel(t *testing.T) {
	var current, models atomic.Int32
	current.Store(1)
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /models":
			models.Add(1)
			fmt.Fprintf(w, `{"current":%d,"versions":[{"version":2,"threshold":0.4,"foods":[]},{"version":1,"threshold":0.7,"foods":[]}]}`, current.Load())
		case "POST /models/2/activate":
			current.Store(2)
			fmt.Fprint(w, `{"current":2}`)
		default:
			t.Errorf("route AI ngoài dự kiến: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ai.Close()
	f := newTrainingFixture(t, ai.URL)
	open := func(want float64, calls int32) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/scan-sessions", nil)
		req.Header.Set("Authorization", "Bearer "+f.jwt["user"])
		rec := httptest.NewRecorder()
		f.router.ServeHTTP(rec, req)
		if got := trainingJSON[map[string]any](t, rec, 201)["threshold"]; got != want || models.Load() != calls {
			t.Fatalf("mở phiên: ngưỡng %v, GET /models %d lần (muốn %v, %d)", got, models.Load(), want, calls)
		}
	}
	open(0.7, 1)
	open(0.7, 1) // đã nhớ, không hỏi lại AI
	trainingJSON[map[string]int](t, f.call("admin", "POST", "/models/2/activate", nil, ""), 200)
	open(0.4, 2)
}
