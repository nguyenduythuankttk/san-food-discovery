// Package like dựng mẫu LIKE "chứa chuỗi" từ chữ người dùng gõ.
package like

import "strings"

// Contains trả "%q%" với % _ ! trong q được thoát bằng '!', để tìm "%" ra đúng chữ "%" chứ không ra mọi dòng (SV-FOOD-012).
// Câu SQL phải ghi kèm ESCAPE '!' sau mỗi LIKE: '!' chứ không phải '\' vì MySQL và SQLite (test) hiểu '\\' khác nhau.
func Contains(q string) string {
	return "%" + Prefix(q)
}

// Prefix trả "q%" (bắt đầu bằng q), thoát ký tự như Contains.
func Prefix(q string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(q) + "%"
}
