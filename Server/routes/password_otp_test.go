package routes

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/auth"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

type otpAPI struct {
	db     *gorm.DB
	r      *gin.Engine
	me     *user.User
	other  *user.User
	logs   *bytes.Buffer
	expect func(u *user.User, method, path, body string, code int, errMsg string) map[string]any
	otpFor func(email string) string
}

// me@x.vn (mật khẩu cu123456), other@x.vn (SĐT +84901111111); SMTP trống nên mã in ra log, test đọc ở đó
func newOTPAPI(t *testing.T) *otpAPI {
	t.Helper()
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &auth.RefreshToken{}, &auth.OAuthAccount{}, &auth.TOTP{}); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("cu123456"), bcrypt.MinCost)
	h := string(hash)
	me := &user.User{UserName: "me", Email: "me@x.vn", PasswordHash: &h}
	otherPhone := "+84901111111"
	other := &user.User{UserName: "other", Email: "other@x.vn", Phone: &otherPhone}
	for _, u := range []*user.User{me, other} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test", Access: time.Minute, Refesh: time.Hour},
		AdminWebURLs: []string{"https://admin.example.org"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	account := registerAuth(api, api.Group("/admin"), db, cfg)
	registerUser(api, db, nil, cfg, nil)
	registerDeleteMe(api, db, nil, cfg, nil, account.ConfirmOTP)

	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	a := &otpAPI{db: db, r: r, me: me, other: other, logs: &logs}
	a.otpFor = func(email string) string {
		t.Helper()
		m := regexp.MustCompile(`OTP cho `+regexp.QuoteMeta(email)+`: (\d{6})`).FindAllStringSubmatch(logs.String(), -1)
		if len(m) == 0 {
			t.Fatalf("khong thay ma OTP cho %s trong log", email)
		}
		return m[len(m)-1][1]
	}
	a.expect = func(u *user.User, method, path, body string, code int, errMsg string) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if u != nil {
			tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, middleware.Claims{Role: "user", TokenVersion: u.TokenVersion, RegisteredClaims: jwt.RegisteredClaims{
				Subject: u.UserID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			}}).SignedString([]byte("test"))
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		msg, _ := out["error"].(string)
		if w.Code != code || (errMsg != "" && msg != errMsg) {
			t.Fatalf("%s %s %s: %d %q, want %d %q", method, path, body, w.Code, msg, code, errMsg)
		}
		return out
	}
	return a
}

func wrongOTP(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

// Quên mật khẩu, thêm/đổi SĐT, đổi mật khẩu: đều phải nhập mã gửi tới email của tài khoản.
func TestPasswordResetAndAccountChangesNeedOTP(t *testing.T) {
	a := newOTPAPI(t)
	me, other, expect, otpFor, logs := a.me, a.other, a.expect, a.otpFor, a.logs
	login := func(pw string, code int) map[string]any {
		t.Helper()
		return expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"`+pw+`"}`, code, "")
	}

	// ---- quên mật khẩu ----
	session := login("cu123456", 200)
	// email không có tài khoản: vẫn 204, không gửi gì
	expect(nil, "POST", "/auth/password/otp", `{"email":"ai@x.vn"}`, 204, "")
	if regexp.MustCompile(`OTP cho ai@x.vn`).MatchString(logs.String()) {
		t.Fatal("khong duoc gui ma toi email khong co tai khoan")
	}
	expect(nil, "POST", "/auth/password/otp", `{"email":"me@x.vn"}`, 204, "")
	code := otpFor("me@x.vn")
	expect(nil, "POST", "/auth/password/otp", `{"email":"me@x.vn"}`, 429, "otp requested too recently")
	expect(nil, "POST", "/auth/password/otp/verify", `{"email":"me@x.vn","otp":"`+wrongOTP(code)+`"}`, 400, "invalid or expired otp")
	// kiểm mã đúng không làm mất mã: bước đặt mật khẩu vẫn dùng được
	expect(nil, "POST", "/auth/password/otp/verify", `{"email":"me@x.vn","otp":"`+code+`"}`, 204, "")
	// mã quên mật khẩu không dùng được cho việc khác của tài khoản
	expect(me, "POST", "/users/me/password", `{"password":"moi123456","otp":"`+code+`"}`, 400, "invalid or expired otp")
	expect(nil, "POST", "/auth/password/reset", `{"email":"me@x.vn","otp":"`+code+`","password":"123"}`, 400, "")
	expect(nil, "POST", "/auth/password/reset", `{"email":"me@x.vn","otp":"`+code+`","password":"moi123456"}`, 204, "")
	expect(nil, "POST", "/auth/password/reset", `{"email":"me@x.vn","otp":"`+code+`","password":"lan2-123456"}`, 400, "invalid or expired otp")
	login("cu123456", 401)
	login("moi123456", 200)
	// đặt lại mật khẩu thì phiên cũ ở mọi máy bị đăng xuất
	expect(nil, "POST", "/auth/refresh", `{"refresh_token":"`+session["refresh_token"].(string)+`"}`, 401, "")

	expect(me, "GET", "/users/me", "", 401, "invalid or expired token")
	if err := a.db.First(me, "user_id = ?", me.UserID).Error; err != nil {
		t.Fatal(err)
	}

	// ---- thêm / đổi SĐT ----
	expect(nil, "POST", "/users/me/otp", ``, 401, "")
	expect(me, "PATCH", "/users/me", `{"phone":"+84902222222"}`, 400, "phone change requires verification")
	expect(me, "POST", "/users/me/phone", `{"phone":"+84902222222","otp":"123456"}`, 400, "invalid or expired otp") // chưa xin mã
	logs.Reset()
	expect(me, "POST", "/users/me/otp", ``, 204, "")
	code = otpFor("me@x.vn") // gửi tới email hiện tại
	expect(other, "POST", "/users/me/phone", `{"phone":"+84902222222","otp":"`+code+`"}`, 400, "invalid or expired otp")
	expect(me, "POST", "/users/me/phone", `{"phone":"+84901111111","otp":"`+code+`"}`, 409, "phone already in use")
	expect(me, "POST", "/users/me/phone", `{"phone":"0902222222","otp":"`+code+`"}`, 400, "")
	out := expect(me, "POST", "/users/me/phone", `{"phone":"+84902222222","otp":"`+code+`"}`, 200, "")
	if out["phone"] != "+84902222222" || out["username"] != "me" {
		t.Fatalf("ho so sau khi doi SDT: %v", out)
	}
	expect(me, "PATCH", "/users/me", `{"username":"me2","phone":"+84902222222"}`, 200, "") // gửi lại SĐT đang có thì được

	// ---- đổi mật khẩu ----
	expect(me, "POST", "/users/me/password", `{"password":"doi123456","otp":"`+code+`"}`, 400, "invalid or expired otp") // mã SĐT đã dùng rồi
	expect(me, "POST", "/users/me/otp", ``, 204, "")                                                                     // mã cũ đã dùng thì xin mã mới được ngay
	code = otpFor("me@x.vn")
	// app kiểm mã trước rồi mới cho nhập mật khẩu mới: kiểm xong mã vẫn còn cho bước đổi
	expect(me, "POST", "/users/me/otp/verify", `{"otp":"`+wrongOTP(code)+`"}`, 400, "invalid or expired otp")
	expect(me, "POST", "/users/me/otp/verify", `{"otp":"`+code+`"}`, 204, "")
	expect(me, "POST", "/users/me/password", `{"password":"doi123456","otp":"`+wrongOTP(code)+`"}`, 400, "invalid or expired otp")
	second := login("moi123456", 200)
	third := login("moi123456", 200)
	expect(me, "POST", "/users/me/password", `{"password":"doi123456","otp":"`+code+`"}`, 204, "")
	expect(me, "GET", "/users/me", "", 401, "invalid or expired token")
	for _, old := range []map[string]any{second, third} {
		expect(nil, "POST", "/auth/refresh", `{"refresh_token":"`+old["refresh_token"].(string)+`"}`, 401, "")
	}
	login("moi123456", 401)
	login("doi123456", 200)
}

// Kiểm trùng SĐT xong thì tài khoản khác chen vào lấy mất trước lúc lưu: unique index chặn, vẫn 409 chứ không 500.
func TestChangePhoneRacingAnotherAccountIs409(t *testing.T) {
	a := newOTPAPI(t)
	phone := "+84904444444"
	rival := user.User{UserName: "rival", Email: "rival@x.vn", Phone: &phone}
	err := a.db.Callback().Update().Before("gorm:update").Register("test:rival", func(tx *gorm.DB) {
		if rival.UserID == uuid.Nil {
			tx.Session(&gorm.Session{NewDB: true}).Create(&rival)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	a.expect(a.me, "POST", "/users/me/otp", ``, 204, "")
	a.expect(a.me, "POST", "/users/me/phone", `{"phone":"+84904444444","otp":"`+a.otpFor("me@x.vn")+`"}`, 409, "email or phone already in use")
}
