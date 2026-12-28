package auth

import (
	"slices"
	"strings"
	"testing"
)

// Git trên Windows (core.autocrlf=true) lấy common_passwords.txt về thành CRLF, go:embed nhúng y nguyên: còn sót "\r"
// cuối dòng thì không khớp mật khẩu nào, "12345678" đặt được. CI chạy Linux chỉ có bản LF nên test tự dựng bản CRLF.
func TestCommonPasswordsCRLF(t *testing.T) {
	lf := strings.ReplaceAll(commonPasswordFile, "\r\n", "\n")
	want := strings.Split(strings.TrimSpace(lf), "\n")
	got := passwordList(strings.ReplaceAll(lf, "\n", "\r\n"))
	if !slices.Equal(got, want) {
		t.Fatalf("file CRLF ra %d mật khẩu %.40q..., file LF ra %d %.40q...", len(got), got, len(want), want)
	}
}
