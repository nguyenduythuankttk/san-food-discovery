package routes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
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

// Key bị lộ (vd lỡ commit lên GitHub): chủ thiết bị hoặc admin tạo key mới, key cũ hết hiệu lực ngay.
// lan_ip bị xoá vì có thể do người giữ key cũ báo lên.
func TestRotateDeviceKeyInvalidatesOldKey(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &device.Device{}); err != nil {
		t.Fatal(err)
	}
	owner := &user.User{UserName: "owner", Email: "owner@x.vn"}
	other := &user.User{UserName: "other", Email: "other@x.vn"}
	root := &user.User{UserName: "root", Email: "root@x.vn", Role: "admin"}
	for _, u := range []*user.User{owner, other, root} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	// nhóm admin giống production (routes.Register): cần JWT + role admin
	registerDevice(api, api.Group("/admin", middleware.RequireAuth(cfg), middleware.RequireRole("admin")), db, cfg)

	token := func(u *user.User) map[string]string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: u.Role, RegisteredClaims: jwt.RegisteredClaims{
			Subject: u.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}).SignedString([]byte("test"))
		if err != nil {
			t.Fatal(err)
		}
		return map[string]string{"Authorization": "Bearer " + tok}
	}
	call := func(method, path, body string, headers map[string]string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	heartbeat := func(key string) int {
		t.Helper()
		code, _ := call("POST", "/devices/heartbeat", `{"ip":"192.168.1.20"}`, map[string]string{device.KeyHeader: key})
		return code
	}

	code, created := call("POST", "/devices", `{"name":"Cam 4"}`, token(owner))
	if code != 201 {
		t.Fatalf("create: %d %v", code, created)
	}
	id := uint(created["device_id"].(float64))
	oldKey := created["device_key"].(string)
	if heartbeat(oldKey) != 204 {
		t.Fatal("heartbeat bang key cu truoc khi doi phai thanh cong")
	}

	// người khác không đổi được key, admin đi đường /devices thường cũng không (404)
	path := fmt.Sprintf("/devices/%d/rotate-key", id)
	if code, _ := call("POST", path, "", token(other)); code != 404 {
		t.Fatalf("nguoi khac doi key: %d, want 404", code)
	}
	if code, _ := call("POST", path, "", token(root)); code != 404 {
		t.Fatalf("admin goi /devices/:id/rotate-key: %d, want 404 (admin dung /admin/devices)", code)
	}
	if code, _ := call("POST", path, "", nil); code != 401 {
		t.Fatalf("chua dang nhap: %d, want 401", code)
	}

	// chủ thiết bị đổi key
	code, rotated := call("POST", path, "", token(owner))
	newKey, _ := rotated["device_key"].(string)
	if code != 200 || len(newKey) != 48 || newKey == oldKey || rotated["lan_ip"] != nil || rotated["role"] != "owner" {
		t.Fatalf("rotate: %d %v", code, rotated)
	}
	if heartbeat(oldKey) != 401 {
		t.Fatal("key cu van dung duoc sau khi doi")
	}
	if heartbeat(newKey) != 204 {
		t.Fatal("key moi khong dung duoc")
	}
	// admin đổi key qua API quản trị; user thường gọi API quản trị bị 403; thiết bị không tồn tại 404
	adminPath := fmt.Sprintf("/admin/devices/%d/rotate-key", id)
	if code, _ := call("POST", adminPath, "", token(owner)); code != 403 {
		t.Fatalf("user thuong goi API admin: %d, want 403", code)
	}
	if code, _ := call("POST", "/admin/devices/9999/rotate-key", "", token(root)); code != 404 {
		t.Fatalf("thiet bi khong ton tai: %d, want 404", code)
	}
	code, byAdmin := call("POST", adminPath, "", token(root))
	adminKey, _ := byAdmin["device_key"].(string)
	if code != 200 || adminKey == "" || adminKey == newKey || byAdmin["role"] != "admin" {
		t.Fatalf("admin rotate: %d %v", code, byAdmin)
	}
	if heartbeat(newKey) != 401 || heartbeat(adminKey) != 204 {
		t.Fatal("sau khi admin doi: key truoc phai het hieu luc, key admin vua tao phai dung duoc")
	}
	updatePath := fmt.Sprintf("/admin/devices/%d", id)
	if code, _ := call("PATCH", updatePath, `{"enabled":false}`, token(owner)); code != 403 {
		t.Fatalf("owner disables: %d", code)
	}
	if code, out := call("PATCH", updatePath, `{"enabled":false}`, token(root)); code != 200 || out["enabled"] != false {
		t.Fatalf("disable: %d %v", code, out)
	}
	if heartbeat(adminKey) != 403 {
		t.Fatal("disabled key accepted")
	}
	if code, out := call("PATCH", updatePath, `{"enabled":true}`, token(root)); code != 200 || out["enabled"] != true {
		t.Fatalf("enable: %d %v", code, out)
	}
	if heartbeat(adminKey) != 204 {
		t.Fatal("reenabled original key rejected")
	}

}
