package upload

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
)

var red, green, blue, white = color.RGBA{220, 0, 0, 255}, color.RGBA{0, 200, 0, 255}, color.RGBA{0, 0, 220, 255}, color.RGBA{255, 255, 255, 255}

// photo: ảnh w×h, 4 góc phần tư lần lượt đỏ, xanh lá / xanh dương, trắng
func photo(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, c := range []color.Color{red, green, blue, white} {
		x, y := i%2*w/2, i/2*h/2
		draw.Draw(m, image.Rect(x, y, x+w/2, y+h/2), image.NewUniform(c), image.Point{}, draw.Src)
	}
	return m
}

func jpegBytes(m image.Image) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, m, &jpeg.Options{Quality: 95})
	return b.Bytes()
}

// withEXIF chèn khối EXIF: hướng máy (tag 0x0112) và 1 chuỗi giả làm toạ độ chụp
func withEXIF(jpg []byte, orientation uint16) []byte {
	tiff := []byte("II*\x00\x08\x00\x00\x00\x01\x00")
	tiff = binary.LittleEndian.AppendUint16(tiff, 0x0112)
	tiff = binary.LittleEndian.AppendUint16(tiff, 3)
	tiff = binary.LittleEndian.AppendUint32(tiff, 1)
	tiff = binary.LittleEndian.AppendUint32(tiff, uint32(orientation))
	seg := append([]byte("Exif\x00\x00"), append(tiff, "\x00\x00\x00\x00GPS 16.0544 108.2022"...)...)
	out := append([]byte{0xFF, 0xD8, 0xFF, 0xE1}, byte((len(seg)+2)>>8), byte(len(seg)+2))
	return append(append(out, seg...), jpg[2:]...)
}

// save gửi POST /uploads, trả mã HTTP và file đã lưu (nil khi không lưu)
func save(t *testing.T, data []byte) (int, string, []byte) {
	t.Helper()
	dir := t.TempDir()
	local, err := storage.NewLocal(dir, "http://localhost/uploads")
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/uploads", New(local).Upload)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("image", "a.jpg")
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest("POST", "/uploads", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) == 0 {
		return w.Code, w.Body.String(), nil
	}
	saved, _ := os.ReadFile(files[0])
	return w.Code, filepath.Ext(files[0]), saved
}

func near(a, b color.Color) bool {
	r1, g1, b1, _ := a.RGBA()
	r2, g2, b2, _ := b.RGBA()
	d := func(x, y uint32) bool { return max(x, y)-min(x, y) < 40<<8 }
	return d(r1, r2) && d(g1, g2) && d(b1, b2)
}

// ASVS 14.2.8: ảnh chụp bằng điện thoại lưu lại không còn toạ độ, cạnh dài tối đa 1600, vẫn đúng chiều.
func TestUploadDropsEXIFAndShrinks(t *testing.T) {
	code, ext, saved := save(t, withEXIF(jpegBytes(photo(3200, 1600)), 6))
	if code != 201 || ext != ".jpg" || bytes.Contains(saved, []byte("Exif")) || bytes.Contains(saved, []byte("GPS")) {
		t.Fatalf("luu: %d %s, con EXIF = %v", code, ext, bytes.Contains(saved, []byte("GPS")))
	}
	m, err := jpeg.Decode(bytes.NewReader(saved))
	if err != nil || m.Bounds().Dx() != 800 || m.Bounds().Dy() != 1600 {
		t.Fatalf("anh luu: %v %v, muon 800x1600", m.Bounds(), err)
	}
}

func TestUploadKeepsOrientation(t *testing.T) {
	names := map[color.RGBA]string{red: "do", green: "la", blue: "duong", white: "trang"}
	for o, want := range map[uint16]string{1: "do la duong trang", 2: "la do trang duong", 3: "trang duong la do", 4: "duong trang do la",
		5: "do duong la trang", 6: "duong do trang la", 7: "trang la duong do", 8: "la trang do duong", 9: "do la duong trang"} {
		_, _, saved := save(t, withEXIF(jpegBytes(photo(128, 64)), o))
		m, err := jpeg.Decode(bytes.NewReader(saved))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		w, h := m.Bounds().Dx(), m.Bounds().Dy()
		for _, p := range []image.Point{{w / 4, h / 4}, {w * 3 / 4, h / 4}, {w / 4, h * 3 / 4}, {w * 3 / 4, h * 3 / 4}} {
			for c, n := range names {
				if near(m.At(p.X, p.Y), c) {
					got = append(got, n)
				}
			}
		}
		if strings.Join(got, " ") != want || (o >= 5 && o <= 8) != (h > w) {
			t.Errorf("huong %d: %v (%dx%d), muon %s", o, got, w, h, want)
		}
	}
}

func TestUploadFlattensPNG(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 40, 20)) // trong suốt, nửa trái đỏ
	draw.Draw(m, image.Rect(0, 0, 20, 20), image.NewUniform(red), image.Point{}, draw.Src)
	var b bytes.Buffer
	png.Encode(&b, m)
	code, ext, saved := save(t, b.Bytes())
	got, err := jpeg.Decode(bytes.NewReader(saved))
	if code != 201 || ext != ".jpg" || err != nil || !near(got.At(5, 10), red) || !near(got.At(35, 10), white) {
		t.Fatalf("png: %d %s %v", code, ext, err)
	}
}

func chunk(id string, payload []byte) []byte {
	out := binary.LittleEndian.AppendUint32([]byte(id), uint32(len(payload)))
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func webp(chunks ...[]byte) []byte {
	body := append([]byte("WEBP"), bytes.Join(chunks, nil)...)
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

// VP8X: cờ, 3 byte trống, rộng-1 và cao-1 mỗi số 24 bit
func vp8x(flags byte, w, h int) []byte {
	w, h = w-1, h-1
	return chunk("VP8X", []byte{flags, 0, 0, 0, byte(w), byte(w >> 8), byte(w >> 16), byte(h), byte(h >> 8), byte(h >> 16)})
}

// VP8L: 0x2f rồi rộng-1, cao-1 mỗi số 14 bit
func vp8l(w, h int) []byte {
	return chunk("VP8L", append(binary.LittleEndian.AppendUint32([]byte{0x2f}, uint32(w-1)|uint32(h-1)<<14), "diem anh"...))
}

// WebP (thư viện chuẩn không giải mã): giữ nguyên điểm ảnh, bỏ khối EXIF, XMP và khối lạ.
func TestUploadStripsWebP(t *testing.T) {
	code, ext, saved := save(t, webp(vp8x(0x0C, 40, 30), vp8l(40, 30), chunk("EXIF", []byte("GPS 16.05")), chunk("XMP ", []byte("<x/>")), chunk("LA  ", []byte("GPS"))))
	if want := webp(vp8x(0, 40, 30), vp8l(40, 30)); code != 201 || ext != ".webp" || !bytes.Equal(saved, want) {
		t.Fatalf("webp: %d %s\n%q\nmuon\n%q", code, ext, saved, want)
	}
}

// pngHeader: chỉ có phần đầu file, đủ để đọc cỡ ảnh. Ảnh thật cỡ này toàn 1 màu nén còn vài trăm KB.
func pngHeader(w, h uint32) []byte {
	ihdr := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), w), h)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	out := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
}

// ASVS 5.2.6: ảnh nhỏ về dung lượng nhưng cực lớn về điểm ảnh bị từ chối trước khi giải mã; file giả thì 415.
func TestUploadRejectsPixelBombs(t *testing.T) {
	jpg := jpegBytes(photo(16, 16)) // sửa cỡ trong khối SOF0 (FF C0 len len 8 cao cao rộng rộng) thành 65500x65500
	i := bytes.Index(jpg, []byte{0xFF, 0xC0})
	copy(jpg[i+5:], []byte{0xFF, 0xDC, 0xFF, 0xDC})
	for name, tc := range map[string]struct {
		data []byte
		want int
	}{
		"png 5001x5000":      {pngHeader(5001, 5000), 413},
		"png 2 ty x 2 ty":    {pngHeader(1<<31-1, 1<<31-1), 415}, // image/png tự từ chối
		"jpeg 65500x65500":   {jpg, 413},
		"webp vp8x":          {webp(vp8x(0, 16000, 16000), vp8l(10, 10)), 413},
		"webp vp8l":          {webp(vp8x(0, 10, 10), vp8l(16000, 16000)), 413},
		"png mat phan than":  {pngHeader(100, 100), 400},
		"jpeg mat phan than": {[]byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0, 0, 0}, 415},
		"webp cut ngang":     {webp(vp8l(10, 10))[:24], 415},
		"webp rong":          {webp(), 415},
		"chu":                {[]byte("xin chao"), 415},
	} {
		if code, body, saved := save(t, tc.data); code != tc.want || saved != nil {
			t.Errorf("%s: %d %s, muon %d va khong luu", name, code, body, tc.want)
		}
	}
}

// Khung camera ESP32 đôi khi hỏng vài byte: bộ giải mã Go từ chối nhưng trình duyệt, OpenCV vẫn xem được. Không để mất
// lượt quét, chỉ bỏ EXIF.
func TestUploadKeepsDamagedCameraFrame(t *testing.T) {
	clean := jpegBytes(photo(320, 240))
	clean = clean[:len(clean)-200]
	if _, err := jpeg.Decode(bytes.NewReader(clean)); err == nil {
		t.Fatal("anh thu phai hong")
	}
	code, ext, saved := save(t, withEXIF(clean, 1))
	if code != 201 || ext != ".jpg" || !bytes.Equal(saved, clean) {
		t.Fatalf("khung hong: %d %s, %d byte, muon %d", code, ext, len(saved), len(clean))
	}
}
