package upload

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
)

// SV-ACC-018: ảnh đúng 5MB được nhận (body multipart dài hơn 5MB vì có boundary, header); quá 5MB thì 400.
func TestImagesSizeLimit(t *testing.T) {
	local, err := storage.NewLocal(t.TempDir(), "http://localhost/uploads")
	if err != nil {
		t.Fatal(err)
	}
	u := New(local)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/uploads", u.Upload)

	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0} // http.DetectContentType nhận là image/jpeg
	for _, tc := range []struct {
		size int
		want int
	}{{maxSize, 201}, {maxSize + 1, 400}} {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("image", "a.jpg")
		fw.Write(append(jpeg, make([]byte, tc.size-len(jpeg))...))
		mw.Close()
		req := httptest.NewRequest("POST", "/uploads", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("file %d byte: muon %d, nhan %d %s", tc.size, tc.want, w.Code, w.Body)
		}
	}
}
