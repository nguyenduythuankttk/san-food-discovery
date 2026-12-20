package routes

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Luồng stream: AI service chốt món qua nhiều khung rồi gửi POST /devices/recognitions (X-Device-Key).
// Go phải lưu ĐÚNG các con số AI service gửi và không gọi lại AI (AI_URL trong test trỏ vào cổng chết:
// nếu Go vẫn gọi AI thì request thành 502).
func TestDeviceRecognitionStoresConfirmedResultWithoutCallingAI(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &device.Device{},
		&food.Food{}, &food.FoodTranslation{}, &food.FoodAllergen{}, &scan.Scan{}, &scan.ScanResult{}); err != nil {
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
	created, err := device.NewService(device.NewRepository(db)).Create(owner.UserID, &device.CreateRequest{Name: "Cam test"})
	if err != nil {
		t.Fatal(err)
	}

	uploadDir := t.TempDir()
	local, err := storage.NewLocal(uploadDir, "http://img")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}, AIURL: "http://127.0.0.1:1", AIMinConfidence: 0.6}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	registerScan(api, api.Group("/admin"), db, cfg, upload.New(local), newAIClient(cfg))

	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{0}, 64)...)
	// form: field nào để "" thì không gửi
	post := func(path, key string, image []byte, predictions, frames string) (int, map[string]any) {
		t.Helper()
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		if image != nil {
			part, err := w.CreateFormFile("image", "frame.jpg")
			if err != nil {
				t.Fatal(err)
			}
			part.Write(image)
		}
		if predictions != "" {
			w.WriteField("predictions", predictions)
		}
		if frames != "" {
			w.WriteField("frames_confirmed", frames)
		}
		w.Close()
		req := httptest.NewRequest("POST", "/api/v1"+path, &body)
		req.Header.Set("Content-Type", w.FormDataContentType())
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

	// AI service gửi top-3: món đã chốt, 1 món phụ, và 1 label DB chưa có (bị bỏ qua)
	const preds = `[{"label":"mi_quang","confidence":0.93},{"label":"mon_la","confidence":0.04},{"label":"cao_lau","confidence":0.02}]`
	code, got := post("/devices/recognitions", created.DeviceKey, jpeg, preds, "5")
	if code != 201 {
		t.Fatalf("recognition: %d %v", code, got)
	}
	results, _ := got["results"].([]any)
	if got["recognized"] != true || got["threshold"] != 0.6 || got["frames_confirmed"] != 5.0 ||
		got["source"] != "ESP32" || got["device_id"] != float64(created.DeviceID) || len(results) != 2 {
		t.Fatalf("recognition body: %v", got)
	}
	top := results[0].(map[string]any)
	if top["food_name"] != "Mì Quảng" || top["confidence"] != 0.93 || top["rank"] != 1.0 {
		t.Fatalf("hang 1 = %v, want Mì Quảng 0.93 (dung con so AI service gui)", top)
	}
	if savedImages() != 1 {
		t.Fatalf("so anh da luu = %d, want 1", savedImages())
	}

	// chủ thiết bị đọc lại qua GET /scans (app, web) thấy đúng scan đó
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
		Subject: owner.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/v1/scans", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var list struct {
		Total int64           `json:"total"`
		Items []scan.Response `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 {
		t.Fatalf("GET /scans: %d %s", rec.Code, rec.Body)
	}
	if list.Total != 1 || !list.Items[0].Recognized || list.Items[0].FramesConfirmed == nil || *list.Items[0].FramesConfirmed != 5 {
		t.Fatalf("GET /scans: %s", rec.Body)
	}

	// dữ liệu sai: không lưu scan, không để lại ảnh mồ côi
	for _, tc := range []struct {
		name, key     string
		image         []byte
		preds, frames string
		want          int
	}{
		{"thieu device key", "", jpeg, preds, "5", 401},
		{"sai device key", "wrong", jpeg, preds, "5", 401},
		{"thieu anh", created.DeviceKey, nil, preds, "5", 400},
		{"thieu predictions", created.DeviceKey, jpeg, "", "5", 400},
		{"predictions khong phai JSON", created.DeviceKey, jpeg, "mi_quang", "5", 400},
		{"predictions rong", created.DeviceKey, jpeg, "[]", "5", 400},
		{"confidence lon hon 1", created.DeviceKey, jpeg, `[{"label":"mi_quang","confidence":1.5}]`, "5", 400},
		{"confidence am", created.DeviceKey, jpeg, `[{"label":"mi_quang","confidence":-0.1}]`, "5", 400},
		{"label rong", created.DeviceKey, jpeg, `[{"label":" ","confidence":0.9}]`, "5", 400},
		{"thieu frames_confirmed", created.DeviceKey, jpeg, preds, "", 400},
		{"frames_confirmed = 0", created.DeviceKey, jpeg, preds, "0", 400},
		{"anh khong phai anh", created.DeviceKey, []byte("khong phai anh"), preds, "5", 415},
	} {
		if code, got := post("/devices/recognitions", tc.key, tc.image, tc.preds, tc.frames); code != tc.want {
			t.Errorf("%s: %d %v, want %d", tc.name, code, got, tc.want)
		}
	}
	var scans int64
	if err := db.Model(&scan.Scan{}).Count(&scans).Error; err != nil {
		t.Fatal(err)
	}
	if scans != 1 || savedImages() != 1 {
		t.Fatalf("sau cac request sai: %d scan, %d anh, want 1 va 1", scans, savedImages())
	}

	// đường cũ /devices/scans (ảnh chụp 1 lần) vẫn phải gọi AI: AI chết thì 502 và ảnh vừa lưu bị xoá
	req = httptest.NewRequest("POST", "/api/v1/devices/scans", bytes.NewReader(jpeg))
	req.Header.Set("Content-Type", "image/jpeg")
	req.Header.Set(device.KeyHeader, created.DeviceKey)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != 502 || savedImages() != 1 {
		t.Fatalf("/devices/scans khi AI chet: %d, %d anh, want 502 va 1 anh", rec.Code, savedImages())
	}
}
