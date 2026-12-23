package routes

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/auth"
	"github.com/nguyenduythuankttk/PBL4/server/internal/checkin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/favorite"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/history"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
)

// offlineMongo: Register cần 1 database MongoDB, test không đụng tới bài đăng / đánh giá nên không cần chạy thật
func offlineMongo(t *testing.T) *mongo.Database {
	t.Helper()
	client, err := mongo.Connect(options.Client().ApplyURI("mongodb://127.0.0.1:1").SetServerSelectionTimeout(50 * time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	return client.Database("x")
}

// raw gửi request kèm header tuỳ ý, trả nguyên response để đọc header (Retry-After, Set-Cookie).
func (a *otpAPI) raw(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	a.r.ServeHTTP(w, req)
	return w
}

// ASVS 6.2.1, 6.2.4: mật khẩu tối thiểu 8 ký tự, không nằm trong danh sách phổ biến, không phải tên dự án + số.
func TestPasswordPolicy(t *testing.T) {
	a := newOTPAPI(t)
	register := func(pw string, code int, msg string) {
		t.Helper()
		a.expect(nil, "POST", "/auth/register", `{"username":"moi","email":"moi@x.vn","password":"`+pw+`","otp":"123456"}`, code, msg)
	}
	register("ngan123", 400, "Key: 'Password' Error:Field validation for 'Password' failed on the 'min' tag")
	for _, pw := range []string{"12345678", "Password1", "iloveyou", "matkhau123", "MatKhau@2026", "pbl4-12345", "sanfood123", "Moi@123456"} {
		register(pw, 400, "password too common")
	}
	register("ba con meo den", 400, "invalid or expired otp") // qua được luật mật khẩu, dừng ở mã OTP
}

// ASVS 6.3.8: xin mã đăng ký, quên mật khẩu trả như nhau dù email đã có tài khoản hay chưa, kể cả lần xin lại.
func TestOTPDoesNotRevealAccounts(t *testing.T) {
	a := newOTPAPI(t)
	for _, path := range []string{"/auth/register/otp", "/auth/password/otp"} {
		for _, email := range []string{"me@x.vn", "chua-co@x.vn"} {
			a.expect(nil, "POST", path, `{"email":"`+email+`"}`, 204, "")
			a.expect(nil, "POST", path, `{"email":"`+email+`"}`, 429, "otp requested too recently")
		}
	}
	if strings.Contains(a.logs.String(), "OTP cho me@x.vn: ") == false {
		t.Fatal("me@x.vn phai nhan duoc ma quen mat khau")
	}
	// đăng ký bằng email đã có: chỉ người đọc được hộp thư (đúng mã) mới biết
	a.expect(nil, "POST", "/auth/register", `{"username":"moi","email":"me@x.vn","password":"ba con meo den","otp":"000000"}`, 400, "invalid or expired otp")
	// PATCH hồ sơ không cho dò email / SĐT của người khác
	a.expect(a.me, "PATCH", "/users/me", `{"email":"other@x.vn"}`, 400, "email change requires verification")
	a.expect(a.me, "PATCH", "/users/me", `{"phone":"+84901111111"}`, 400, "phone change requires verification")
}

// ASVS 6.3.8: email không tồn tại cũng phải mất công băm mật khẩu như email có thật.
func TestLoginTimingDoesNotRevealAccounts(t *testing.T) {
	a := newOTPAPI(t)
	took := func(email string) time.Duration {
		best := time.Hour
		for i := range 3 {
			start := time.Now()
			a.raw("POST", "/auth/login", `{"email":"`+email+`","password":"sai mat khau"}`, nil)
			if d := time.Since(start); d < best {
				best = d
			}
			_ = i
		}
		return best
	}
	// other@x.vn: tài khoản chỉ đăng nhập Google, không có mật khẩu
	for _, email := range []string{"khong-co@x.vn", "other@x.vn"} {
		if d := took(email); d < 20*time.Millisecond { // bcrypt cost 10 ~ 40-60ms
			t.Errorf("%s: tra loi sau %v, khong bam mat khau", email, d)
		}
	}
}

// ASVS 10.4.5: dùng lại refresh token cũ -> huỷ cả chuỗi token của lần đăng nhập đó, lần đăng nhập khác vẫn sống.
func TestRefreshReuseRevokesFamily(t *testing.T) {
	a := newOTPAPI(t)
	login := func() string {
		t.Helper()
		return a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456"}`, 200, "")["refresh_token"].(string)
	}
	refresh := func(tok string, code int) string {
		t.Helper()
		out := a.expect(nil, "POST", "/auth/refresh", `{"refresh_token":"`+tok+`"}`, code, "")
		s, _ := out["refresh_token"].(string)
		return s
	}
	first, laptop := login(), login()
	second := refresh(first, 200)
	// 2 tab cùng gia hạn, mạng chập phải gửi lại: trong vài giây đầu chỉ từ chối, không huỷ chuỗi
	refresh(first, 401)
	second = refresh(second, 200)
	// token đầu đã đổi từ lâu mà lại xuất hiện: bị lộ
	a.db.Model(&auth.RefreshToken{}).Where("revoked_at IS NOT NULL").Update("revoked_at", time.Now().Add(-time.Minute))
	refresh(first, 401)
	refresh(second, 401)
	refresh(laptop, 200)
}

// ASVS 7.4.3 / 7.5.2: đăng xuất mọi nơi.
func TestLogoutEverywhere(t *testing.T) {
	a := newOTPAPI(t)
	var sessions []map[string]any
	for range 2 {
		sessions = append(sessions, a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456"}`, 200, ""))
	}
	a.expect(nil, "POST", "/auth/logout-all", "", 401, "")
	bearer := map[string]string{"Authorization": "Bearer " + sessions[0]["access_token"].(string)}
	if w := a.raw("POST", "/auth/logout-all", "", bearer); w.Code != 204 {
		t.Fatalf("logout-all: %d %s", w.Code, w.Body)
	}
	for _, s := range sessions {
		a.expect(nil, "POST", "/auth/refresh", `{"refresh_token":"`+s["refresh_token"].(string)+`"}`, 401, "")
		if w := a.raw("GET", "/users/me", "", map[string]string{"Authorization": "Bearer " + s["access_token"].(string)}); w.Code != 401 {
			t.Fatalf("access token cu con dung duoc: %d", w.Code)
		}
	}
}

// ASVS 7.3.2: gia hạn mãi cũng phải đăng nhập lại: quản trị 12 giờ, người dùng 90 ngày kể từ lần đăng nhập.
func TestSessionHasAbsoluteLifetime(t *testing.T) {
	a := newOTPAPI(t)
	for _, tc := range []struct {
		role string
		age  time.Duration
		code int
	}{{"user", 13 * time.Hour, 200}, {"user", 91 * 24 * time.Hour, 401}, {"admin", 11 * time.Hour, 200}, {"admin", 13 * time.Hour, 401}} {
		a.db.Model(a.me).Update("role", tc.role)
		tok := a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456"}`, 200, "")["refresh_token"].(string)
		a.db.Model(&auth.RefreshToken{}).Where("revoked_at IS NULL").Update("session_started_at", time.Now().Add(-tc.age))
		a.expect(nil, "POST", "/auth/refresh", `{"refresh_token":"`+tok+`"}`, tc.code, "")
	}
}

// totpCode tính mã 6 số như app Google Authenticator (RFC 6238, SHA-1, 30 giây)
func totpCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, uint64(at.Unix()/30))
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[19]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// ASVS 6.3.3, 6.5: tài khoản quản trị bật xác thực 2 lớp (TOTP); đăng nhập phải có mã, mỗi mã dùng 1 lần.
func TestAdminTOTP(t *testing.T) {
	a := newOTPAPI(t)
	const pw = `"password":"cu123456"`
	login := func(extra string, code int, msg string) map[string]any {
		t.Helper()
		return a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn",`+pw+extra+`}`, code, msg)
	}
	bearer := func(session map[string]any) map[string]string {
		return map[string]string{"Authorization": "Bearer " + session["access_token"].(string)}
	}
	call := func(s map[string]any, method, path, body string, want int, msg string) map[string]any {
		t.Helper()
		w := a.raw(method, path, body, bearer(s))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		if got, _ := out["error"].(string); w.Code != want || got != msg {
			t.Fatalf("%s %s: %d %q, muon %d %q", method, path, w.Code, got, want, msg)
		}
		return out
	}
	// chỉ tài khoản quản trị
	call(login("", 200, ""), "GET", "/users/me/totp", "", 403, "forbidden")
	a.db.Model(a.me).Update("role", "admin")

	s := login("", 200, "")
	if st := call(s, "GET", "/users/me/totp", "", 200, ""); st["enabled"] != false {
		t.Fatalf("chua bat: %v", st)
	}
	call(s, "POST", "/users/me/totp/setup", `{"password":"sai"}`, 400, "wrong password") // cầm được phiên vẫn phải biết mật khẩu
	setup := call(s, "POST", "/users/me/totp/setup", `{`+pw+`}`, 200, "")
	secret := setup["secret"].(string)
	if !strings.HasPrefix(setup["otpauth_url"].(string), "otpauth://totp/") || !strings.Contains(setup["otpauth_url"].(string), "secret="+secret) {
		t.Fatalf("otpauth_url: %v", setup)
	}
	login("", 200, "") // mới tạo khoá, chưa nhập mã xác nhận: chưa bật, không tự khoá mình ở ngoài
	now := time.Now()
	call(s, "POST", "/users/me/totp/enable", `{"code":"`+wrongOTP(totpCode(t, secret, now))+`"}`, 400, "invalid totp code")
	recovery := call(s, "POST", "/users/me/totp/enable", `{"code":"`+totpCode(t, secret, now)+`"}`, 200, "")["recovery_codes"].([]any)
	if len(recovery) != 8 {
		t.Fatalf("ma du phong: %v", recovery)
	}
	call(s, "GET", "/users/me", "", 401, "invalid or expired token") // bật xong thì mọi phiên cũ phải đăng nhập lại

	login("", 401, "totp required")
	login(`,"code":"`+totpCode(t, secret, now)+`"`, 401, "invalid totp code") // mã vừa dùng để bật
	next := totpCode(t, secret, now.Add(30*time.Second))                      // đồng hồ điện thoại nhanh 30 giây
	s = login(`,"code":"`+next+`"`, 200, "")
	login(`,"code":"`+next+`"`, 401, "invalid totp code")
	if st := call(s, "GET", "/users/me/totp", "", 200, ""); st["enabled"] != true || st["recovery_codes_left"] != 8.0 {
		t.Fatalf("da bat: %v", st)
	}
	// mã dự phòng: gõ thường, bỏ gạch vẫn nhận; dùng 1 lần
	code := strings.ToLower(strings.ReplaceAll(recovery[0].(string), "-", ""))
	s = login(`,"code":"`+code+`"`, 200, "")
	login(`,"code":"`+code+`"`, 401, "invalid totp code")

	// khoá bí mật không nằm rõ trong DB
	var row auth.TOTP
	if err := a.db.First(&row, "user_id = ?", a.me.UserID).Error; err != nil || strings.Contains(row.Secret, secret) {
		t.Fatalf("khoa TOTP trong DB: %q %v", row.Secret, err)
	}
	// tắt: cần mật khẩu + mã
	call(s, "POST", "/users/me/totp/disable", `{`+pw+`,"code":"000000"}`, 400, "invalid totp code")
	call(s, "POST", "/users/me/totp/disable", `{`+pw+`,"code":"`+recovery[1].(string)+`"}`, 204, "")
	login("", 200, "")
}

// Mã TOTP sai tính vào hạn đăng nhập sai như mật khẩu; thiếu mã thì không tính.
func TestTOTPGuessingIsLimited(t *testing.T) {
	a := newOTPAPI(t)
	a.db.Model(a.me).Update("role", "superadmin")
	s := a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456"}`, 200, "")
	a.enableTOTP(t, s["access_token"].(string), "cu123456")
	for range 10 {
		a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456"}`, 401, "totp required")
	}
	for range 5 {
		a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456","code":"000000"}`, 401, "invalid totp code")
	}
	a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456","code":"000000"}`, 429, "too many requests")
}

// Web quản trị (ASVS 14.3.3): refresh token nằm trong cookie HttpOnly, JavaScript không đọc được.
func TestCookieSession(t *testing.T) {
	a := newOTPAPI(t)
	const web = "https://admin.example.org"
	const login = `{"email":"me@x.vn","password":"cu123456","cookie_session":true}`
	post := func(path, body, origin, fetchSite, cookie string, want int) *http.Cookie {
		t.Helper()
		hdr := map[string]string{"Origin": origin, "Sec-Fetch-Site": fetchSite}
		if cookie != "" {
			hdr["Cookie"] = "pbl4_refresh=" + cookie
		}
		w := a.raw("POST", path, body, hdr)
		if w.Code != want {
			t.Fatalf("%s (origin %q): %d %s, muon %d", path, origin, w.Code, w.Body, want)
		}
		if strings.Contains(w.Body.String(), "refresh_token") {
			t.Fatalf("%s: refresh token lo ra JSON: %s", path, w.Body)
		}
		for _, ck := range w.Result().Cookies() {
			return ck
		}
		return nil
	}
	post("/auth/login", login, "https://ke-xau.example", "cross-site", "", 403) // trang lạ không đăng nhập hộ được
	ck := post("/auth/login", login, web, "same-site", "", 200)
	if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode || ck.Path != "/api/v1/auth" || ck.MaxAge <= 0 {
		t.Fatalf("cookie: %+v", ck)
	}
	// web ở tên miền khác (GitHub Pages): trình duyệt chỉ nhận SameSite=None + Secure, ngăn riêng theo trang (Partitioned)
	if x := post("/auth/login", login, web, "cross-site", "", 200); x.SameSite != http.SameSiteNoneMode || !x.Secure || !x.Partitioned {
		t.Fatalf("cookie khac site: %+v", x)
	}
	post("/auth/refresh", `{}`, "https://ke-xau.example", "cross-site", ck.Value, 403) // CSRF
	post("/auth/refresh", `{}`, web, "same-site", "", 401)
	next := post("/auth/refresh", `{}`, web, "same-site", ck.Value, 200)
	if next.Value == ck.Value {
		t.Fatal("gia han phai doi token")
	}
	if out := post("/auth/logout", `{}`, web, "same-site", next.Value, 204); out == nil || out.MaxAge >= 0 {
		t.Fatalf("dang xuat phai xoa cookie: %+v", out)
	}
	post("/auth/refresh", `{}`, web, "same-site", next.Value, 401)
}

// enableTOTP bật xác thực 2 lớp qua API, trả khoá bí mật
func (a *otpAPI) enableTOTP(t *testing.T, access, password string) string {
	t.Helper()
	hdr := map[string]string{"Authorization": "Bearer " + access}
	var setup map[string]string
	json.Unmarshal(a.raw("POST", "/users/me/totp/setup", `{"password":"`+password+`"}`, hdr).Body.Bytes(), &setup)
	if w := a.raw("POST", "/users/me/totp/enable", `{"code":"`+totpCode(t, setup["secret"], time.Now())+`"}`, hdr); w.Code != 200 {
		t.Fatalf("bat TOTP: %d %s", w.Code, w.Body)
	}
	return setup["secret"]
}

// ADMIN_TOTP_REQUIRED (production luôn bật): chưa bật 2 lớp thì tài khoản quản trị chỉ có quyền như người dùng thường.
// Superadmin gỡ được 2 lớp cho admin mất điện thoại, không tự gỡ của mình bằng đường đó.
func TestAdminTOTPRequired(t *testing.T) {
	a := newOTPAPI(t)
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test", Access: time.Minute, Refesh: time.Hour}, AdminTOTPRequired: true}
	a.r = gin.New()
	Register(a.r, a.db, offlineMongo(t), cfg)
	a.db.Model(a.me).Update("role", "superadmin")
	h := a.me.PasswordHash
	a.db.Model(a.other).Updates(map[string]any{"role": "admin", "password_hash": *h})
	login := func(email, extra string) string {
		t.Helper()
		w := a.raw("POST", "/auth/login", `{"email":"`+email+`","password":"cu123456"`+extra+`}`, nil)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != 200 {
			t.Fatalf("login %s: %d %s", email, w.Code, w.Body)
		}
		return out["access_token"].(string)
	}
	call := func(tok, method, path string, want int, body string) {
		t.Helper()
		if w := a.raw(method, path, "", map[string]string{"Authorization": "Bearer " + tok}); w.Code != want || !strings.Contains(w.Body.String(), body) {
			t.Fatalf("%s %s: %d %s, muon %d %s", method, path, w.Code, w.Body, want, body)
		}
	}
	other := login("other@x.vn", "")
	call(other, "GET", "/admin/admins", 403, "totp setup required")
	a.enableTOTP(t, other, "cu123456")

	boss := login("me@x.vn", "")
	call(boss, "GET", "/admin/admins", 403, "totp setup required")
	secret := a.enableTOTP(t, boss, "cu123456")
	boss = login("me@x.vn", `,"code":"`+totpCode(t, secret, time.Now().Add(30*time.Second))+`"`)
	call(boss, "GET", "/admin/admins", 200, `"totp_enabled":true`)

	call(boss, "DELETE", "/admin/admins/"+a.me.UserID.String()+"/totp", 403, "forbidden")
	call(boss, "DELETE", "/admin/admins/"+a.other.UserID.String()+"/totp", 204, "")
	call(login("other@x.vn", ""), "GET", "/admin/admins", 403, "totp setup required")
}

// Web ở tên miền khác gửi cookie phiên: CORS phải cho credentials với đúng trang đã khai, và cho đọc Retry-After.
func TestCORSAllowsCredentialsForAdminWebOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.CORS([]string{"https://admin.example.org"}))
	r.GET("/x", func(c *gin.Context) { c.Status(204) })
	for origin, want := range map[string]string{"https://admin.example.org": "true", "https://ke-xau.example": ""} {
		req := httptest.NewRequest("GET", "/x", nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if got := w.Header().Get("Access-Control-Allow-Credentials"); got != want {
			t.Errorf("%s: Allow-Credentials %q, muon %q", origin, got, want)
		}
		if want != "" && !strings.Contains(w.Header().Get("Access-Control-Expose-Headers"), "Retry-After") {
			t.Errorf("%s: khong doc duoc Retry-After", origin)
		}
	}
}

// Ảnh đại diện (ASVS 5.x / checklist V8): chỉ nhận ảnh server tự lưu; gửi lại đúng ảnh đang có (vd ảnh Google) thì được.
func TestAvatarMustBeStoredByServer(t *testing.T) {
	a := newOTPAPI(t)
	google := "https://lh3.googleusercontent.com/a/x"
	a.db.Model(a.me).Update("avatar", google)
	a.expect(a.me, "PATCH", "/users/me", `{"username":"me2","avatar_url":"`+google+`"}`, 200, "")
	a.expect(a.me, "PATCH", "/users/me", `{"username":"me3","avatar_url":"https://ke-xau.example/theo-doi.gif"}`, 400, "images must be uploaded via /uploads")
	var u user.User
	if err := a.db.First(&u, "user_id = ?", a.me.UserID).Error; err != nil || *u.Avatar != google || u.UserName != "me2" {
		t.Fatalf("ho so sau khi bi tu choi: %+v %v", u, err)
	}
}

// ASVS 7.5.1, 14.2.x: xoá tài khoản phải nhập OTP; xoá xong không còn dữ liệu nhận ra được người đó, email dùng lại được.
func TestDeleteAccountNeedsOTPAndErasesPersonalData(t *testing.T) {
	a := newOTPAPI(t)
	if err := a.db.AutoMigrate(&store.Store{}, &store.Claim{}, &store.Suggestion{}, &food.Food{}, &food.Suggestion{}, &favorite.FavoriteStore{}, &favorite.FavoriteFood{},
		&history.SearchHistory{}, &checkin.Checkin{}, &scan.Scan{}, &device.Device{}); err != nil {
		t.Fatal(err)
	}
	id, phone, lat := a.me.UserID, "+84907777777", 16.05
	a.db.Model(a.me).Updates(map[string]any{"phone": phone, "avatar": "http://img/a.jpg"})
	for _, row := range []any{
		&auth.OAuthAccount{UserID: id, Provider: "google", ProviderUserID: "g1"},
		&auth.RefreshToken{UserID: id, TokenHash: "h1", ExpiresAt: time.Now()},
		&favorite.FavoriteStore{StoreID: 1, UserID: id}, &favorite.FavoriteFood{FoodID: 1, UserID: id},
		&history.SearchHistory{UserID: id, Keyword: "phở"},
		&checkin.Checkin{UserID: id, StoreID: 1, Method: "qr", Latitude: lat, Longitude: 108},
		&scan.Scan{UserID: &id, ImageURL: "http://img/s.jpg", Source: scan.PHONE, Latitude: &lat, Longitude: &lat},
		&store.Suggestion{UserID: id, Name: "Quán", Address: "x"},
		&device.Device{OwnerID: id, Name: "cam", KeyHash: "k1"},
	} {
		if err := a.db.Omit("Store", "User", "Food").Create(row).Error; err != nil {
			t.Fatalf("%T: %v", row, err)
		}
	}
	a.expect(a.me, "DELETE", "/users/me", ``, 400, "")
	a.expect(a.me, "DELETE", "/users/me", `{"otp":"123456"}`, 400, "invalid or expired otp")
	a.expect(a.me, "POST", "/users/me/otp", ``, 204, "")
	code := a.otpFor("me@x.vn")
	a.expect(a.other, "DELETE", "/users/me", `{"otp":"`+code+`"}`, 400, "invalid or expired otp")
	a.expect(a.me, "DELETE", "/users/me", `{"otp":"`+code+`"}`, 204, "")
	a.expect(a.me, "GET", "/users/me", ``, 401, "")

	var u user.User
	if err := a.db.Unscoped().First(&u, "user_id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if !u.DeletedAt.Valid || strings.Contains(u.Email, "me@x.vn") || u.UserName == "me" || u.Phone != nil || u.Avatar != nil || u.PasswordHash != nil {
		t.Fatalf("dong users con du lieu ca nhan: %+v", u)
	}
	for table, col := range map[string]string{"oauth_accounts": "user_id", "refresh_tokens": "user_id", "favorite_stores": "user_id", "favorite_foods": "user_id",
		"search_histories": "user_id", "checkins": "user_id", "scans": "user_id", "store_suggestions": "user_id", "devices": "owner_id"} {
		var n int64
		if err := a.db.Table(table).Where(col+" = ?", id).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%s con %d dong cua nguoi da xoa (%v)", table, n, err)
		}
	}
	var s scan.Scan
	if err := a.db.First(&s).Error; err != nil || s.Latitude != nil || s.Longitude != nil {
		t.Errorf("luot quet giu lai cho thong ke thi khong duoc giu vi tri: %+v %v", s, err)
	}
	// email, SĐT cũ đăng ký lại được
	a.logs.Reset()
	a.expect(nil, "POST", "/auth/register/otp", `{"email":"me@x.vn"}`, 204, "")
	a.expect(nil, "POST", "/auth/register", `{"username":"lai la toi","email":"me@x.vn","phone":"`+phone+`","password":"ba con meo den","otp":"`+a.otpFor("me@x.vn")+`"}`, 201, "")
}

// Đăng ký với mã sai bị từ chối trước khi băm mật khẩu: mỗi lần băm tốn ~50 ms CPU mà ai cũng gọi được.
func TestRegisterChecksOTPBeforeHashing(t *testing.T) {
	a := newOTPAPI(t)
	best := time.Hour
	for range 3 {
		start := time.Now()
		a.expect(nil, "POST", "/auth/register", `{"username":"moi","email":"moi@x.vn","password":"ba con meo den","otp":"000000"}`, 400, "invalid or expired otp")
		best = min(best, time.Since(start))
	}
	if best > 15*time.Millisecond {
		t.Errorf("ma sai ma mat %v, da bam mat khau", best)
	}
}

// Tự đăng ký chỉ được làm người dùng hoặc chủ quán.
func TestRegisterCannotPickAdminRole(t *testing.T) {
	a := newOTPAPI(t)
	for role, msg := range map[string]string{
		"admin":      "Key: 'Role' Error:Field validation for 'Role' failed on the 'oneof' tag",
		"superadmin": "Key: 'Role' Error:Field validation for 'Role' failed on the 'oneof' tag",
		"seller":     "invalid or expired otp", // qua được luật vai trò, dừng ở mã OTP
	} {
		a.expect(nil, "POST", "/auth/register", `{"username":"moi","email":"moi@x.vn","password":"ba con meo den","otp":"000000","role":"`+role+`"}`, 400, msg)
	}
}

// Kho nonce Google và state OAuth chứa tối đa 10.000 mã: 1 máy không được lấp đầy làm người khác hết đăng nhập được.
func TestOneMachineCannotFillLoginStores(t *testing.T) {
	a := newOTPAPI(t)
	for _, rt := range [][2]string{{"POST", "/auth/google/nonce"}, {"GET", "/auth/oauth/google/login"}} {
		n := 0
		for n < 1000 && a.raw(rt[0], rt[1], "", nil).Code != 429 {
			n++
		}
		if n < 100 || n == 1000 {
			t.Errorf("%s: bi chan sau %d lan", rt[1], n)
		}
	}
}

// Email dùng làm khoá đếm trong RAM nên phải có hạn độ dài.
func TestLoginEmailIsBounded(t *testing.T) {
	a := newOTPAPI(t)
	a.expect(nil, "POST", "/auth/login", `{"email":"a@`+strings.Repeat("b.", 200)+`vn","password":"x"}`, 400,
		"Key: 'Email' Error:Field validation for 'Email' failed on the 'max' tag")
}

// Token hết hạn của người đó được dọn mỗi lần đăng nhập / gia hạn, bảng không phình mãi.
func TestExpiredRefreshTokensArePruned(t *testing.T) {
	a := newOTPAPI(t)
	dead, alive := time.Now().Add(-91*24*time.Hour), time.Now().Add(-8*24*time.Hour)
	for i, tk := range []auth.RefreshToken{
		{UserID: a.me.UserID, SessionStartedAt: &dead},
		{UserID: a.other.UserID, SessionStartedAt: &dead},
		{UserID: a.me.UserID, SessionStartedAt: &alive}, // kẻ chép token có thể đang gia hạn phiên này: mất dòng này là không nhận ra
	} {
		tk.TokenHash, tk.ExpiresAt = fmt.Sprint("het-han-", i), time.Now().Add(-time.Hour)
		if err := a.db.Create(&tk).Error; err != nil {
			t.Fatal(err)
		}
	}
	a.expect(nil, "POST", "/auth/login", `{"email":"me@x.vn","password":"cu123456"}`, 200, "")
	var left []string
	a.db.Model(&auth.RefreshToken{}).Order("token_id").Pluck("token_hash", &left)
	if len(left) != 3 || left[0] != "het-han-1" || left[1] != "het-han-2" {
		t.Errorf("con lai %q, muon token cua nguoi khac, token cua phien chua qua 90 ngay va token vua cap", left)
	}
}
