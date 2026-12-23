package upload

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"slices"
)

// Ảnh người dùng gửi được vẽ lại thành JPEG mới trước khi lưu: mất hết EXIF (toạ độ chụp, đời máy), byte lạ gắn sau ảnh,
// và nhẹ hơn (ASVS 5.2.6, 14.2.8). Cỡ ảnh đọc ở phần đầu file trước khi giải mã, vì file vài trăm KB có thể nở ra nhiều GB.
const (
	maxPixels = 25_000_000
	maxSide   = 1600      // cạnh dài sau khi thu nhỏ
	bigImage  = 4_000_000 // ảnh app và camera gửi đều nhỏ hơn mức này
)

var errPixels = errors.New("image too large (max 25 megapixels)")

// ponytail: ảnh lớn giải mã từng cái một, vì 1 ảnh 25 triệu điểm có thể tốn 400 MB. Admin tải nhiều ảnh gốc cùng lúc mà
// thấy chậm thì tăng số chỗ theo RAM của máy chủ.
var bigSlot = make(chan struct{}, 1)

// checkSize trả định dạng và số điểm ảnh, chỉ đọc phần đầu file
func checkSize(data []byte) (contentType string, pixels int, err error) {
	contentType = http.DetectContentType(data)
	var w, h int
	switch contentType {
	case "image/jpeg", "image/png":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return "", 0, errType
		}
		w, h = cfg.Width, cfg.Height
	case "image/webp":
		_, w, h = cleanWebP(data)
	}
	if w <= 0 || h <= 0 {
		return "", 0, errType
	}
	if w > maxPixels/h {
		return "", 0, errPixels
	}
	return contentType, w * h, nil
}

func clean(data []byte) (out []byte, contentType string, err error) {
	contentType, pixels, err := checkSize(data)
	if err != nil {
		return nil, "", err
	}
	if contentType == "image/webp" { // thư viện chuẩn không giải mã được webp: giữ điểm ảnh, bỏ các khối thông tin kèm
		out, _, _ = cleanWebP(data)
		return out, contentType, nil
	}
	if pixels > bigImage {
		bigSlot <- struct{}{}
		defer func() { <-bigSlot }()
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		// khung camera ESP32 hỏng vài byte: Go không giải mã nhưng trình duyệt, OpenCV vẫn xem được
		if contentType == "image/jpeg" {
			if out = stripJPEG(data); out != nil {
				return out, contentType, nil
			}
		}
		return nil, "", errRead
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, orient(shrink(img), orientation(data)), &jpeg.Options{Quality: 85}); err != nil {
		return nil, "", errRead
	}
	return buf.Bytes(), "image/jpeg", nil
}

// shrink vẽ ảnh lên nền trắng (JPEG không có trong suốt), thu nhỏ còn cạnh dài maxSide: mỗi điểm mới là trung bình các
// điểm cũ nó phủ lên. Đọc từng dải vài hàng nên không phải giữ thêm 1 bản ảnh gốc trong RAM.
func shrink(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if long := max(w, h); long > maxSide {
		dw, dh = max(1, w*maxSide/long), max(1, h*maxSide/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	strip := image.NewRGBA(image.Rect(0, 0, w, h/dh+1))
	for y := range dh {
		y0, y1 := y*h/dh, (y+1)*h/dh
		r := image.Rect(0, 0, w, y1-y0)
		draw.Draw(strip, r, image.White, image.Point{}, draw.Src)
		draw.Draw(strip, r, src, image.Pt(b.Min.X, b.Min.Y+y0), draw.Over)
		for x := range dw {
			x0, x1 := x*w/dw, (x+1)*w/dw
			var sum [3]int
			for sy := range y1 - y0 {
				for px := strip.Pix[strip.PixOffset(x0, sy):strip.PixOffset(x1, sy)]; len(px) > 0; px = px[4:] {
					sum[0] += int(px[0])
					sum[1] += int(px[1])
					sum[2] += int(px[2])
				}
			}
			n, to := (x1-x0)*(y1-y0), dst.Pix[dst.PixOffset(x, y):]
			to[0], to[1], to[2], to[3] = uint8(sum[0]/n), uint8(sum[1]/n), uint8(sum[2]/n), 255
		}
	}
	return dst
}

// orient xoay / lật theo hướng máy lúc chụp (EXIF, 1..8), vì EXIF bị bỏ thì trình duyệt không tự xoay nữa
func orient(img *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	dst := image.NewRGBA(img.Rect)
	if o >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	}
	for y := range dst.Rect.Dy() {
		for x := range dst.Rect.Dx() {
			from := [...]image.Point{2: {w - 1 - x, y}, 3: {w - 1 - x, h - 1 - y}, 4: {x, h - 1 - y},
				5: {y, x}, 6: {y, h - 1 - x}, 7: {w - 1 - y, h - 1 - x}, 8: {w - 1 - y, x}}[o]
			copy(dst.Pix[dst.PixOffset(x, y):][:4], img.Pix[img.PixOffset(from.X, from.Y):][:4])
		}
	}
	return dst
}

// jpegHead gọi visit cho từng khối trước dữ liệu điểm ảnh của file JPEG (seg gồm cả 4 byte đầu), trả phần còn lại.
// nil: file không đúng cấu trúc.
func jpegHead(data []byte, visit func(marker byte, seg []byte)) []byte {
	if len(data) < 2 {
		return nil
	}
	for data = data[2:]; len(data) >= 4 && data[0] == 0xFF; {
		n := 2 + int(binary.BigEndian.Uint16(data[2:]))
		if data[1] == 0xDA { // SOS: từ đây là điểm ảnh
			return data
		}
		if n < 4 || n > len(data) {
			return nil
		}
		visit(data[1], data[:n])
		data = data[n:]
	}
	return nil
}

// stripJPEG bỏ các khối thông tin kèm (APP1..APP15, chú thích), giữ APP0 (JFIF) và APP14 (cách đọc màu của Adobe)
func stripJPEG(data []byte) []byte {
	out := []byte{0xFF, 0xD8}
	rest := jpegHead(data, func(marker byte, seg []byte) {
		if marker == 0xFE || marker > 0xE0 && marker <= 0xEF && marker != 0xEE {
			return
		}
		out = append(out, seg...)
	})
	if rest == nil {
		return nil
	}
	return append(out, rest...)
}

// orientation đọc tag 0x0112 trong khối EXIF của JPEG; không có hay đọc không được thì 1 (đúng chiều)
func orientation(data []byte) int {
	o := 1
	jpegHead(data, func(marker byte, seg []byte) {
		tiff, ok := bytes.CutPrefix(seg[4:], []byte("Exif\x00\x00"))
		if marker != 0xE1 || !ok || len(tiff) < 8 {
			return
		}
		var order binary.ByteOrder = binary.LittleEndian
		if tiff[0] == 'M' {
			order = binary.BigEndian
		}
		at := order.Uint32(tiff[4:])
		if uint64(at)+2 > uint64(len(tiff)) {
			return
		}
		for ifd := tiff[at+2:]; len(ifd) >= 12; ifd = ifd[12:] { // mỗi mục 12 byte: tag, kiểu, số lượng, giá trị
			if order.Uint16(ifd) == 0x0112 {
				o = int(order.Uint16(ifd[8:]))
				return
			}
		}
	})
	return o
}

// cleanWebP trả file chỉ còn các khối cần để vẽ ảnh, và cỡ ảnh lớn nhất ghi trong đó. File là RIFF: 12 byte đầu rồi các
// khối <4 chữ><cỡ><dữ liệu>, cỡ lẻ thì đệm 1 byte. w = 0: file hỏng.
func cleanWebP(data []byte) (out []byte, w, h int) {
	if len(data) < 12 {
		return nil, 0, 0
	}
	out = append(out, data[:12]...)
	size := func(cw, ch int) { w, h = max(w, cw), max(h, ch) }
	for p := data[12:]; len(p) > 0; {
		if len(p) < 8 {
			return nil, 0, 0
		}
		id, n := string(p[:4]), uint64(binary.LittleEndian.Uint32(p[4:]))
		if 8+n > uint64(len(p)) {
			return nil, 0, 0
		}
		body, end := p[8:8+n], min(8+n+n%2, uint64(len(p)))
		keep := slices.Clone(p[:end])
		p = p[end:]
		switch {
		case id == "VP8X" && n >= 10:
			keep[8] &^= 0x08 | 0x04 // cờ "có EXIF", "có XMP"
			size(1+int(body[4])|int(body[5])<<8|int(body[6])<<16, 1+int(body[7])|int(body[8])<<8|int(body[9])<<16)
		case id == "VP8 " && n >= 10:
			size(int(binary.LittleEndian.Uint16(body[6:]))&0x3FFF, int(binary.LittleEndian.Uint16(body[8:]))&0x3FFF)
		case id == "VP8L" && n >= 5:
			bits := binary.LittleEndian.Uint32(body[1:])
			size(1+int(bits&0x3FFF), 1+int(bits>>14&0x3FFF))
		case id == "ALPH", id == "ANIM", id == "ANMF", id == "ICCP":
		default:
			continue
		}
		out = append(out, keep...)
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out, w, h
}
