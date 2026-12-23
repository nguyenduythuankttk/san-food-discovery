package routes

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Sửa hồ sơ sang email/SĐT đã thuộc tài khoản khác (kể cả tài khoản đã xoá vẫn giữ unique index)
// phải trả 409 kèm đúng chuỗi lỗi app đang dịch, không phải 500.
func TestUpdateMeRejectsTakenEmailAndPhone(t *testing.T) {
	db, patch, me := newUserAPI(t)
	myPhone, otherPhone, gonePhone := "+84902222222", "+84901111111", "+84903333333"
	other := user.User{UserName: "other", Email: "other@x.vn", Phone: &otherPhone}
	gone := user.User{UserName: "gone", Email: "gone@x.vn", Phone: &gonePhone}
	for _, u := range []*user.User{&other, &gone} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&gone).Error; err != nil { // xoá mềm
		t.Fatal(err)
	}
	if err := db.Model(me).Update("phone", myPhone).Error; err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, body string
		code       int
		errMsg     string
	}{
		// email / SĐT của người khác: trả như email / SĐT chưa ai dùng, không cho dò ai có tài khoản (ASVS 6.3.8)
		{"email of another account", `{"email":"other@x.vn"}`, 400, "email change requires verification"},
		{"email of a deleted account", `{"email":"gone@x.vn"}`, 400, "email change requires verification"},
		{"phone of another account", `{"phone":"+84901111111"}`, 400, "phone change requires verification"},
		{"phone of a deleted account", `{"phone":"+84903333333"}`, 400, "phone change requires verification"},
		// app luôn gửi lại email + SĐT hiện tại khi lưu hồ sơ
		{"own email and phone kept", `{"username":"me2","email":"me@x.vn","phone":"+84902222222"}`, 200, ""},
		{"own email in another letter case kept", `{"email":"ME@X.VN"}`, 200, ""},
		// email mới (chưa ai dùng): PATCH không đổi được, phải qua OTP ở POST /users/me/email
		{"new email needs OTP", `{"email":"moi@x.vn"}`, 400, "email change requires verification"},
		// SĐT mới (thêm hoặc đổi): cũng phải qua OTP ở POST /users/me/phone (password_otp_test.go)
		{"new phone needs OTP", `{"phone":"+84905555555"}`, 400, "phone change requires verification"},
		{"new email needs OTP even with other valid fields", `{"username":"me3","email":"moi@x.vn"}`, 400, "email change requires verification"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, errMsg := patch(tc.body)
			if code != tc.code || errMsg != tc.errMsg {
				t.Fatalf("got %d %q, want %d %q", code, errMsg, tc.code, tc.errMsg)
			}
		})
	}
	// request bị từ chối vì email thì không field nào được lưu: email giữ nguyên, tên vẫn là lần lưu hợp lệ cuối
	var saved user.User
	if err := db.First(&saved, "user_id = ?", me.UserID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Email != "me@x.vn" || saved.UserName != "me2" {
		t.Fatalf("sau cac request: email=%q username=%q, want me@x.vn me2", saved.Email, saved.UserName)
	}
}

// Router chỉ có nhóm /users như production; patch gửi PATCH /users/me bằng token của tài khoản me
func newUserAPI(t *testing.T) (*gorm.DB, func(body string) (int, string), *user.User) {
	t.Helper()
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}); err != nil {
		t.Fatal(err)
	}
	me := &user.User{UserName: "me", Email: "me@x.vn"}
	if err := db.Create(me).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerUser(r.Group("/api/v1"), db, nil, cfg, nil)
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
		Subject: me.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	patch := func(body string) (int, string) {
		req := httptest.NewRequest("PATCH", "/api/v1/users/me", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var got struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		return w.Code, got.Error
	}
	return db, patch, me
}
