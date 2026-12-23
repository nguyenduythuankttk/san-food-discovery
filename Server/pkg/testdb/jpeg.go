package testdb

import (
	"bytes"
	"image"
	"image/jpeg"
)

// JPEG trả 1 ảnh JPEG thật, nhỏ: server đọc cỡ ảnh và vẽ lại trước khi lưu nên vài byte đầu giả không qua được.
func JPEG() []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 16, 16)), nil); err != nil {
		panic(err)
	}
	return b.Bytes()
}
