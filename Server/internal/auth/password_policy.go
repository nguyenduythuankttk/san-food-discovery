package auth

import (
	_ "embed"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
)

// Luật mật khẩu (ASVS 6.2.1, 6.2.4, 6.2.11): ít nhất 8 ký tự (tài khoản quản trị 12), không phổ biến, không phải tên
// mình hay tên dự án thêm vài con số. Không bắt có chữ hoa / ký tự đặc biệt. Chỉ xét lúc ĐẶT mật khẩu, không xét lúc
// đăng nhập: tài khoản cũ có mật khẩu ngắn vẫn vào được để đổi.
const (
	adminMinPassword = 12
	maxPasswordBytes = 72 // bcrypt bỏ phần sau byte 72
)

var (
	ErrPasswordTooLong  = errors.New("password must be at most 72 bytes")
	ErrPasswordTooShort = errors.New("password must be at least 8 characters")
	ErrAdminPassword    = errors.New("admin password must be at least 12 characters")
	ErrPasswordCommon   = errors.New("password too common")
)

// Các mật khẩu bị lộ nhiều nhất, dài từ 8 ký tự, chữ thường, xếp theo byte. Lấy từ zxcvbn
// (https://github.com/dropbox/zxcvbn, giấy phép MIT, Copyright (c) 2012-2016 Dan Wheeler and Dropbox, Inc.).
//
//go:embed common_passwords.txt
var commonPasswordFile string

var commonPasswords = passwordList(commonPasswordFile)

// passwordList: mỗi dòng 1 mật khẩu. Dùng Fields, không Split theo "\n": git trên Windows lấy file về thành CRLF,
// còn sót "\r" cuối dòng thì không khớp mật khẩu nào.
func passwordList(file string) []string { return strings.Fields(file) }

// từ dễ đoán khi chỉ thêm số hoặc ký tự vào: "matkhau123", "SanFood@2026"
var weakWords = []string{"password", "matkhau", "quenmatkhau", "admin", "administrator", "superadmin", "quantri",
	"san", "sanfood", "sanfooddiscovery", "pbl", "pblfood", "bump", "food", "vietnam", "danang", "hanoi", "saigon",
	"anhyeuem", "emyeuanh", "iloveyou", "khongbiet", "nguyen"}

// checkPolicy kiểm luật mật khẩu mới của u (dùng vai trò, tên, email của u). Băm tốn ~50 ms CPU nên API ai cũng gọi được
// phải kiểm mã OTP giữa hai bước này.
func checkPolicy(p string, u *user.User) error {
	switch n := utf8.RuneCountInString(p); {
	case len(p) > maxPasswordBytes:
		return ErrPasswordTooLong
	case middleware.IsAdminRole(u.Role) && n < adminMinPassword:
		return ErrAdminPassword
	case n < 8:
		return ErrPasswordTooShort
	}
	letters := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	word := letters(p)
	mailbox, _, _ := strings.Cut(u.Email, "@")
	if _, common := slices.BinarySearch(commonPasswords, strings.ToLower(p)); common || slices.Contains(weakWords, word) ||
		word != "" && (word == letters(mailbox) || word == letters(u.UserName)) {
		return ErrPasswordCommon
	}
	return nil
}

// hashPassword kiểm luật rồi băm.
func hashPassword(p string, u *user.User) (string, error) {
	if err := checkPolicy(p, u); err != nil {
		return "", err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}
