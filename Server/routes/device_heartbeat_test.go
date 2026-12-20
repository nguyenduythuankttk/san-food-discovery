package routes

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// ESP32 báo IP trong mạng LAN qua POST /devices/heartbeat để app (chủ + thành viên, cùng WiFi)
// mở thẳng http://<lan_ip>:81/stream và http://<lan_ip>/scan. Chỉ nhận IPv4 nội bộ.
func TestDeviceHeartbeatStoresLanIP(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &device.Device{}); err != nil {
		t.Fatal(err)
	}
	owner := &user.User{UserName: "owner", Email: "owner@x.vn"}
	outsider := &user.User{UserName: "outsider", Email: "outsider@x.vn"}
	for _, u := range []*user.User{owner, outsider} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	registerDevice(api, api.Group("/admin"), db, &config.Config{JWT: config.JWTConfig{Secert: "test"}})

	token := func(u *user.User) string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
			Subject: u.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}).SignedString([]byte("test"))
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	call := func(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	asUser := func(u *user.User) map[string]string { return map[string]string{"Authorization": "Bearer " + token(u)} }
	decode := func(w *httptest.ResponseRecorder, v any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("decode %d %s: %v", w.Code, w.Body, err)
		}
	}

	// chủ tạo thiết bị, nhận device key
	w := call("POST", "/devices", `{"name":"Cam test"}`, asUser(owner))
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var created struct {
		DeviceID  uint   `json:"device_id"`
		DeviceKey string `json:"device_key"`
	}
	decode(w, &created)
	esp := map[string]string{device.KeyHeader: created.DeviceKey}

	// ESP báo IP hợp lệ
	if w = call("POST", "/devices/heartbeat", `{"ip":"10.206.16.168"}`, esp); w.Code != 204 {
		t.Fatalf("heartbeat: %d %s", w.Code, w.Body)
	}

	// chủ thấy lan_ip + last_seen_at
	w = call("GET", fmt.Sprintf("/devices/%d", created.DeviceID), "", asUser(owner))
	var got map[string]any
	decode(w, &got)
	if got["lan_ip"] != "10.206.16.168" || got["last_seen_at"] == nil {
		t.Fatalf("owner GET: lan_ip=%v last_seen_at=%v, want 10.206.16.168 and a time", got["lan_ip"], got["last_seen_at"])
	}

	// chủ thấy lan_ip trong danh sách; người ngoài: danh sách trống, GET 404
	w = call("GET", "/devices", "", asUser(owner))
	var list []map[string]any
	decode(w, &list)
	if len(list) != 1 || list[0]["lan_ip"] != "10.206.16.168" || list[0]["role"] != "owner" {
		t.Fatalf("owner GET /devices: %s", w.Body)
	}
	w = call("GET", "/devices", "", asUser(outsider))
	if decode(w, &list); len(list) != 0 {
		t.Fatalf("outsider GET /devices: %s", w.Body)
	}
	if w = call("GET", fmt.Sprintf("/devices/%d", created.DeviceID), "", asUser(outsider)); w.Code != 404 {
		t.Fatalf("outsider GET: %d, want 404", w.Code)
	}

	// IP không phải IPv4 nội bộ, hoặc thiếu IP: 400 và giữ IP cũ
	for _, body := range []string{`{"ip":"8.8.8.8"}`, `{"ip":"abc"}`, `{"ip":"fe80::1"}`, `{"ip":"10.0.0.1:80"}`, `{}`} {
		if w = call("POST", "/devices/heartbeat", body, esp); w.Code != 400 {
			t.Errorf("heartbeat %s: %d, want 400", body, w.Code)
		}
	}
	w = call("GET", fmt.Sprintf("/devices/%d", created.DeviceID), "", asUser(owner))
	decode(w, &got)
	if got["lan_ip"] != "10.206.16.168" {
		t.Errorf("lan_ip after bad heartbeats = %v, want unchanged", got["lan_ip"])
	}

	// sai key hoặc thiếu key: 401
	if w = call("POST", "/devices/heartbeat", `{"ip":"10.0.0.2"}`, map[string]string{device.KeyHeader: "wrong"}); w.Code != 401 {
		t.Errorf("wrong key: %d, want 401", w.Code)
	}
	if w = call("POST", "/devices/heartbeat", `{"ip":"10.0.0.2"}`, nil); w.Code != 401 {
		t.Errorf("missing key: %d, want 401", w.Code)
	}

	// tên 100 ký tự kèm khoảng trắng 2 đầu: cắt rồi mới kiểm max (SV-DEV-005); 101 ký tự hay toàn khoảng trắng vẫn 400
	name100 := strings.Repeat("ệ", 100)
	w = call("POST", "/devices", `{"name":" `+name100+` "}`, asUser(outsider))
	var other struct {
		DeviceID  uint   `json:"device_id"`
		Name      string `json:"name"`
		DeviceKey string `json:"device_key"`
	}
	if decode(w, &other); w.Code != 201 || other.Name != name100 {
		t.Fatalf("ten 100 ky tu kem khoang trang: %d %s", w.Code, w.Body)
	}
	if w = call("POST", "/devices", `{"name":"`+name100+`ệ"}`, asUser(outsider)); w.Code != 400 {
		t.Errorf("ten 101 ky tu: %d, want 400", w.Code)
	}
	if w = call("POST", "/devices", `{"name":"    "}`, asUser(outsider)); w.Code != 400 || !strings.Contains(w.Body.String(), "device name must contain") {
		t.Errorf("ten toan khoang trang: %d %s", w.Code, w.Body)
	}
	// thiết bị của tài khoản đã xoá: 401 và không được tính online, last_seen_at giữ nguyên (SV-DEV-044)
	if err := db.Delete(outsider).Error; err != nil {
		t.Fatal(err)
	}
	if w = call("POST", "/devices/heartbeat", `{"ip":"10.0.0.3"}`, map[string]string{device.KeyHeader: other.DeviceKey}); w.Code != 401 {
		t.Fatalf("thiet bi cua tai khoan da xoa: %d %s", w.Code, w.Body)
	}
	var seen sql.NullTime
	if err := db.Raw("SELECT last_seen_at FROM devices WHERE device_id = ?", other.DeviceID).Row().Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen.Valid {
		t.Fatalf("thiet bi bi chan van duoc ghi last_seen_at = %v", seen.Time)
	}
}
