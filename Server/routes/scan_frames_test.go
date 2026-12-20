package routes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Luồng camera nhiều cam: ESP32 ở WiFi bất kỳ gửi từng khung JPEG lên POST /devices/frames (X-Device-Key).
// Go chuyển khung sang AI POST /frames/:device_id (AI giả ở đây), AI chốt sau 6 khung liền cùng món; đúng khung đó
// Go lưu 1 scan (frames_confirmed = 6, source ESP32, không thuộc ai + mã nhận) và trả scan_id; các khung khác chỉ trả
// trạng thái, không lưu gì.
func TestDeviceFramesConfirmOnceViaAI(t *testing.T) {
	const confirmFrames = 6
	var mu sync.Mutex
	counts := map[string]int{} // số khung AI giả nhận, theo đường dẫn /frames/<device_id>
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/frames/") || r.Header.Get("Content-Type") != "image/jpeg" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		counts[r.URL.Path]++ // đếm mọi khung tới được AI, kể cả khung hỏng
		n := counts[r.URL.Path]
		mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		if !bytes.HasPrefix(body, []byte{0xFF, 0xD8}) {
			http.Error(w, `{"error":"cannot decode image"}`, http.StatusBadRequest)
			return
		}
		out := map[string]any{"status": "confirming", "streak": n, "just_confirmed": false,
			"top": []map[string]any{{"label": "mi_quang", "confidence": 0.9}}}
		if n >= confirmFrames {
			out["status"] = "confirmed"
		}
		if n == confirmFrames {
			out["just_confirmed"] = true
			out["result"] = []map[string]any{{"label": "mi_quang", "confidence": 0.93}, {"label": "cao_lau", "confidence": 0.03}}
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer ai.Close()

	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &device.Device{}, &food.Food{}, &food.FoodTranslation{}, &food.FoodAllergen{}, &scan.Scan{}, &scan.ScanResult{}); err != nil {
		t.Fatal(err)
	}
	owner := &user.User{UserName: "owner", Email: "owner@x.vn"}
	if err := db.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	for _, f := range []food.Food{{Name: "Mì Quảng", Label: "mi_quang"}, {Name: "Cao lầu", Label: "cao_lau"}} {
		if err := db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	created, err := device.NewService(device.NewRepository(db)).Create(owner.UserID, &device.CreateRequest{Name: "Cam quán A"})
	if err != nil {
		t.Fatal(err)
	}
	uploadDir := t.TempDir()
	local, err := storage.NewLocal(uploadDir, "http://img")
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := func(aiURL string) *gin.Engine {
		r := gin.New()
		api := r.Group("/api/v1")
		cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}, AIURL: aiURL, AIMinConfidence: 0.6}
		registerScan(api, api.Group("/admin"), db, cfg, upload.New(local), newAIClient(cfg))
		return r
	}
	r := router(ai.URL)
	post := func(r *gin.Engine, key string, frame []byte) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/devices/frames", bytes.NewReader(frame))
		req.Header.Set("Content-Type", "image/jpeg")
		if key != "" {
			req.Header.Set(device.KeyHeader, key)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	savedImages := func() int {
		t.Helper()
		files, err := os.ReadDir(uploadDir)
		if err != nil {
			t.Fatal(err)
		}
		return len(files)
	}
	scans := func() int64 {
		t.Helper()
		var n int64
		if err := db.Model(&scan.Scan{}).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{0}, 64)...)

	// 5 khung đầu: AI đang gom, Go chỉ trả trạng thái cho ESP, không lưu gì
	for i := 1; i < confirmFrames; i++ {
		code, got := post(r, created.DeviceKey, jpeg)
		if code != 200 || got["status"] != "confirming" || got["streak"] != float64(i) || got["label"] != "mi_quang" || got["scan_id"] != nil {
			t.Fatalf("khung %d: %d %v", i, code, got)
		}
	}
	if scans() != 0 || savedImages() != 0 {
		t.Fatalf("chua chot ma da luu: %d scan, %d anh", scans(), savedImages())
	}
	// khung thứ 6: AI chốt -> Go lưu đúng result AI gửi, trả scan_id
	code, got := post(r, created.DeviceKey, jpeg)
	// N2-S4: kèm food (tên 3 thứ tiếng) để kiosk khỏi gọi thêm; chưa có bản en/ja thì lùi vi
	if f, _ := got["food"].(map[string]any); f == nil || f["label"] != "mi_quang" || fmt.Sprint(f["names"]) != "map[en:Mì Quảng ja:Mì Quảng vi:Mì Quảng]" {
		t.Fatalf("food trong phan hoi /devices/frames: %v", got["food"])
	}
	if code != 200 || got["status"] != "confirmed" || got["scan_id"] == nil {
		t.Fatalf("khung chot: %d %v", code, got)
	}
	var sc scan.Scan
	if err := db.Preload("ScanResults").First(&sc, uint(got["scan_id"].(float64))).Error; err != nil {
		t.Fatal(err)
	}
	if sc.Source != scan.ESP32 || sc.DeviceID == nil || *sc.DeviceID != created.DeviceID || sc.UserID != nil || sc.ClaimCode == nil ||
		sc.FramesConfirmed == nil || *sc.FramesConfirmed != confirmFrames || len(sc.ScanResults) != 2 || sc.ScanResults[0].Confidence != 0.93 {
		t.Fatalf("scan da luu: %+v", sc)
	}
	if scans() != 1 || savedImages() != 1 {
		t.Fatalf("sau khi chot: %d scan, %d anh, want 1 va 1", scans(), savedImages())
	}
	// món vẫn nằm đó: AI báo confirmed nhưng không just_confirmed -> không lưu thêm
	if code, got := post(r, created.DeviceKey, jpeg); code != 200 || got["status"] != "confirmed" || got["scan_id"] != nil || scans() != 1 {
		t.Fatalf("khung sau khi chot: %d %v, %d scan", code, got, scans())
	}
	// Go gọi AI đúng đường theo device_id, mỗi khung 1 lần
	if n := counts[fmt.Sprintf("/frames/%d", created.DeviceID)]; n != confirmFrames+1 {
		t.Fatalf("AI nhan %d khung, want %d", n, confirmFrames+1)
	}
	// mỗi khung cũng là 1 heartbeat: app thấy camera online qua last_seen_at
	var d device.Device
	if err := db.First(&d, created.DeviceID).Error; err != nil || d.LastSeenAt == nil {
		t.Fatalf("last_seen_at chua duoc cap nhat: %v %+v", err, d)
	}

	// lỗi: key sai thì AI không được gọi; ảnh hỏng 400; body rỗng 400; AI tắt 502. Không lưu thêm gì.
	before := counts[fmt.Sprintf("/frames/%d", created.DeviceID)]
	for _, tc := range []struct {
		name  string
		r     *gin.Engine
		key   string
		frame []byte
		want  int
	}{
		{"thieu device key", r, "", jpeg, 401},
		{"sai device key", r, "wrong", jpeg, 401},
		{"body rong", r, created.DeviceKey, nil, 400},
		{"anh hong", r, created.DeviceKey, []byte("khong phai anh"), 400},
		{"AI tat", router("http://127.0.0.1:1"), created.DeviceKey, jpeg, 502},
	} {
		if code, got := post(tc.r, tc.key, tc.frame); code != tc.want {
			t.Errorf("%s: %d %v, want %d", tc.name, code, got, tc.want)
		}
	}
	if n := counts[fmt.Sprintf("/frames/%d", created.DeviceID)]; n != before+1 { // chỉ "anh hong" tới được AI
		t.Errorf("AI nhan them %d khung tu cac request loi, want 1", n-before)
	}
	if scans() != 1 || savedImages() != 1 {
		t.Fatalf("sau cac request loi: %d scan, %d anh, want 1 va 1", scans(), savedImages())
	}
}
