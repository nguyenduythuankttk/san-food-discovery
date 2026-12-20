package auth

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/oauth"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

func newTestService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db := testdb.Open(t)
	if err := db.AutoMigrate(&user.User{}, &RefreshToken{}, &OAuthAccount{}); err != nil {
		t.Fatal(err)
	}
	jwt := config.JWTConfig{Secert: "test", Access: time.Minute, Refesh: time.Hour}
	return NewService(NewRepository(db), user.NewRepository(db), jwt, nil, config.SMTPConfig{}), db
}

// Kịch bản chiếm tài khoản: kẻ xấu có sẵn 1 tài khoản mang email của nạn nhân (email chưa từng được xác thực).
// Nạn nhân đăng nhập Google bằng email đó KHÔNG được gắn vào tài khoản của kẻ xấu.
func TestOAuthLinksOnlyVerifiedEmail(t *testing.T) {
	svc, db := newTestService(t)
	squatter := &user.User{UserName: "ke-xau", Email: "victim@x.vn"} // EmailVerifiedAt = nil
	now := time.Now()
	owner := &user.User{UserName: "chinh-chu", Email: "owner@x.vn", EmailVerifiedAt: &now}
	for _, u := range []*user.User{squatter, owner} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	accounts := func() int64 {
		t.Helper()
		var n int64
		if err := db.Model(&OAuthAccount{}).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}

	_, _, err := svc.findOrCreateUser("google", &oauth.UserInfo{ProviderUserID: "g-victim", Email: "victim@x.vn", EmailVerified: true}, "user")
	if !errors.Is(err, ErrEmailTaken) || accounts() != 0 {
		t.Fatalf("email chua xac thuc: err=%v, so lien ket=%d, want ErrEmailTaken va 0", err, accounts())
	}

	// email đã xác thực: gắn vào đúng tài khoản đang có, lần sau đăng nhập vẫn ra tài khoản đó
	for i := 0; i < 2; i++ {
		u, created, err := svc.findOrCreateUser("google", &oauth.UserInfo{ProviderUserID: "g-owner", Email: "owner@x.vn", EmailVerified: true}, "user")
		if err != nil || created || u.UserID != owner.UserID || accounts() != 1 {
			t.Fatalf("lan %d, email da xac thuc: user=%v err=%v so lien ket=%d", i+1, u, err, accounts())
		}
	}

	// email chưa có tài khoản: tạo mới (created = true để app hỏi khách hàng/chủ quán), coi là đã xác thực
	u, created, err := svc.findOrCreateUser("google", &oauth.UserInfo{ProviderUserID: "g-new", Email: "new@x.vn", EmailVerified: true}, "user")
	if err != nil || !created || u.Role != "user" || u.EmailVerifiedAt == nil {
		t.Fatalf("tai khoan moi tu Google: user=%+v created=%v err=%v, want tai khoan user moi, email da xac thuc", u, created, err)
	}
	// lần sau đăng nhập lại: không còn là tài khoản mới
	if _, created, err := svc.findOrCreateUser("google", &oauth.UserInfo{ProviderUserID: "g-new", Email: "new@x.vn", EmailVerified: true}, "user"); err != nil || created {
		t.Fatalf("dang nhap lai: created=%v err=%v, want false", created, err)
	}
}

// Đăng ký bằng OTP và tài khoản admin tạo từ .env đều là email đã xác thực.
func TestRegisterAndSeedAdminMarkEmailVerified(t *testing.T) {
	svc, db := newTestService(t)
	code, err := svc.otps.issue("reg@x.vn", "reg@x.vn", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(&RegisterRequest{Username: "reg", Email: "reg@x.vn", Password: "matkhau1", OTP: code}); err != nil {
		t.Fatal(err)
	}
	// đăng ký với tư cách chủ quán
	code, err = svc.otps.issue("seller@x.vn", "seller@x.vn", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(&RegisterRequest{Username: "seller", Email: "seller@x.vn", Password: "matkhau1", OTP: code, Role: "seller"}); err != nil {
		t.Fatal(err)
	}
	if err := SeedAdmin(user.NewRepository(db), config.AdminSeed{Email: "admin@x.vn", Password: "matkhau1", Name: "admin"}); err != nil {
		t.Fatal(err)
	}
	for email, role := range map[string]string{"reg@x.vn": "user", "seller@x.vn": "seller", "admin@x.vn": "superadmin"} {
		var u user.User
		if err := db.First(&u, "email = ?", email).Error; err != nil {
			t.Fatal(err)
		}
		if u.EmailVerifiedAt == nil {
			t.Errorf("%s: email_verified_at dang NULL", email)
		}
		if u.Role != role {
			t.Errorf("%s: role %q, want %q", email, u.Role, role)
		}
	}
}

// Server bản cũ tạo tài khoản ADMIN_EMAIL với role admin: chạy lại thì nâng lên superadmin, không đụng tài khoản khác.
func TestSeedAdminPromotesOldAdmin(t *testing.T) {
	_, db := newTestService(t)
	users := user.NewRepository(db)
	for _, u := range []*user.User{{UserName: "cu", Email: "cu@x.vn", Role: "admin"}, {UserName: "khac", Email: "khac@x.vn", Role: "admin"},
		{UserName: "khach", Email: "khach@x.vn", Role: "user"}} {
		if err := users.Create(u); err != nil {
			t.Fatal(err)
		}
	}
	seed := func(email string) error {
		return SeedAdmin(users, config.AdminSeed{Email: email, Password: "matkhau1", Name: "x"})
	}
	for range 2 { // lần 2: đã là superadmin thì thôi
		if err := seed("cu@x.vn"); err != nil {
			t.Fatal(err)
		}
	}
	if err := seed("khach@x.vn"); err == nil {
		t.Error("ADMIN_EMAIL trung tai khoan khach: muon bao loi, khong nang quyen")
	}
	for email, role := range map[string]string{"cu@x.vn": "superadmin", "khac@x.vn": "admin", "khach@x.vn": "user"} {
		if u, err := users.FindByEmail(email); err != nil || u.Role != role {
			t.Errorf("%s: %+v %v, want role %q", email, u, err, role)
		}
	}
}

// SV-ACC-066: superadmin (ADMIN_EMAIL) tự xoá tài khoản, dòng users còn giữ email: khởi động lại không được lỗi trùng email.
func TestSeedAdminSkipsDeletedAccount(t *testing.T) {
	_, db := newTestService(t)
	users := user.NewRepository(db)
	seed := config.AdminSeed{Email: "sa@x.vn", Password: "matkhau1", Name: "sa"}
	if err := SeedAdmin(users, seed); err != nil {
		t.Fatal(err)
	}
	u, err := users.FindByEmail("sa@x.vn")
	if err != nil {
		t.Fatal(err)
	}
	if err := users.Delete(u.UserID); err != nil {
		t.Fatal(err)
	}
	if err := SeedAdmin(users, seed); err != nil {
		t.Fatalf("khoi dong lai sau khi superadmin tu xoa: %v", err)
	}
	if _, err := users.FindByEmail("sa@x.vn"); err == nil {
		t.Error("tai khoan da xoa khong duoc tu song lai")
	}
}
