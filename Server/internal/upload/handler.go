package upload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxSize = 5 << 20 // 5MB mỗi ảnh

// đuôi file lưu, theo định dạng sau khi làm sạch (PNG thành JPEG, xem clean.go)
var exts = map[string]string{
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
}

var (
	errRead = errors.New("cannot read image")
	errType = errors.New("only jpeg, png, webp are allowed")
	errPut  = errors.New("upload failed")
)

// Uploader đẩy ảnh trong request multipart (field "image") lên Cloudflare R2 (hoặc thư mục local) và trả link public.
// Dùng chung cho POST /uploads và các endpoint ảnh của món, quán, ảnh đại diện.
// nil nghĩa là chưa cấu hình nơi lưu ảnh.
type Uploader struct {
	put    func(ctx context.Context, key string, r io.Reader, size int64, contentType string) (string, error)
	remove func(ctx context.Context, url string) error
	owns   func(url string) bool
	get    func(ctx context.Context, url string) (io.ReadCloser, error)
}

// Store là nơi lưu ảnh: storage.R2 hoặc storage.Local
type Store interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (string, error)
	Remove(ctx context.Context, url string) error
	Owns(url string) bool
	Get(ctx context.Context, url string) (io.ReadCloser, error)
}

func New(s Store) *Uploader {
	return &Uploader{put: s.Put, remove: s.Remove, owns: s.Owns, get: s.Get}
}

// Open đọc lại ảnh đã lưu (link do server tải lên); u = nil (chưa cấu hình nơi lưu) -> lỗi
func (u *Uploader) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	if u == nil {
		return nil, errors.New("image upload is not configured")
	}
	return u.get(ctx, url)
}

// RequireOwned: mọi link phải do server tải lên R2 (POST /uploads), chặn user gửi link ảnh bên ngoài.
// Sai thì đã ghi 400, caller chỉ cần return. Danh sách rỗng luôn hợp lệ, kể cả khi chưa cấu hình R2.
func (u *Uploader) RequireOwned(c *gin.Context, urls []string) bool {
	for _, url := range urls {
		if u == nil || !u.owns(url) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "images must be uploaded via /uploads"})
			return false
		}
	}
	return true
}

// RequireImage: data phải là jpeg, png hoặc webp (đoán theo nội dung như ảnh tải lên) và không quá maxPixels điểm ảnh.
// Sai thì đã ghi 415 / 413, caller chỉ cần return. Dùng cho ảnh không lưu ngay mà gửi thẳng sang AI (khung phiên quét,
// SV-SCAN-073).
func RequireImage(c *gin.Context, data []byte) bool {
	if _, _, err := checkSize(data); err != nil {
		fail(c, err)
		return false
	}
	return true
}

// IsMultipart: request gửi file thay vì JSON chứa URL.
func IsMultipart(c *gin.Context) bool {
	return strings.HasPrefix(c.ContentType(), "multipart/form-data")
}

// Images tải 1..max file ở field "image" lên R2, trả link theo đúng thứ tự gửi.
// Lỗi thì đã ghi response, caller chỉ cần return.
func (u *Uploader) Images(c *gin.Context, max int) ([]string, bool) {
	if u == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "image upload is not configured"})
		return nil, false
	}
	// +64KB mỗi file cho boundary và header multipart: chặn cả body ở đúng max×5MB thì ảnh đúng 5MB bị 400 (SV-ACC-018).
	// Giới hạn 5MB của từng file vẫn do putFile kiểm (fh.Size > maxSize).
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, int64(max)*(maxSize+64<<10))
	form, err := c.MultipartForm()
	var files []*multipart.FileHeader
	if err == nil {
		files = form.File["image"]
	}
	if len(files) == 0 || len(files) > max {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("field 'image' is required (1-%d files, max 5MB each)", max)})
		return nil, false
	}
	urls := make([]string, 0, len(files))
	for _, fh := range files {
		url, err := u.putFile(c.Request.Context(), fh)
		if err != nil {
			u.Discard(c, urls)
			fail(c, err)
			return nil, false
		}
		urls = append(urls, url)
	}
	return urls, true
}

// PutBytes tải 1 ảnh đã đọc sẵn (vd body JPEG thô ESP32 gửi) lên R2.
// Lỗi thì đã ghi response, caller chỉ cần return.
func (u *Uploader) PutBytes(c *gin.Context, data []byte) (string, bool) {
	if u == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "image upload is not configured"})
		return "", false
	}
	url, err := u.putBytes(c.Request.Context(), data)
	if err != nil {
		fail(c, err)
		return "", false
	}
	return url, true
}

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errType):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": errType.Error()})
	case errors.Is(err, errPixels):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": errPixels.Error()})
	case errors.Is(err, errPut):
		c.JSON(http.StatusBadGateway, gin.H{"error": errPut.Error()})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": errRead.Error()})
	}
}

func (u *Uploader) putFile(ctx context.Context, fh *multipart.FileHeader) (string, error) {
	if fh.Size > maxSize {
		return "", errRead
	}
	f, err := fh.Open()
	if err != nil {
		return "", errRead
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return "", errRead
	}
	return u.putBytes(ctx, data)
}

// putBytes đoán định dạng theo nội dung ảnh (không tin header client gửi), làm sạch (clean.go) rồi đẩy lên R2.
func (u *Uploader) putBytes(ctx context.Context, data []byte) (string, error) {
	data, contentType, err := clean(data)
	if err != nil {
		return "", err
	}
	url, err := u.put(ctx, uuid.NewString()+exts[contentType], bytes.NewReader(data), int64(len(data)), contentType)
	if err != nil {
		log.Printf("upload: %v", err)
		return "", errPut
	}
	return url, nil
}

// Discard xoá ảnh vừa tải khi không lưu được vào DB, tránh file mồ côi trên R2.
func (u *Uploader) Discard(c *gin.Context, urls []string) {
	ctx := context.WithoutCancel(c.Request.Context())
	for _, url := range urls {
		if err := u.remove(ctx, url); err != nil {
			log.Printf("upload: discard %s: %v", url, err)
		}
	}
}

// Upload: POST /uploads, chỉ trả link để client tự gửi vào image_urls / avatar_url.
func (u *Uploader) Upload(c *gin.Context) {
	if urls, ok := u.Images(c, 1); ok {
		c.JSON(http.StatusCreated, gin.H{"url": urls[0]})
	}
}
