package routes

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/nguyenduythuankttk/PBL4/server/config"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Route lạ, sai method, file không có ở /uploads: 404 JSON {"error"} như mọi lỗi khác (SV-SYS-043).
// Chữ giữ đúng "404 page not found" của Gin: web (training/index.js notWired) nhận chữ này là backend chưa có route.
func TestNotFoundIsJSON(t *testing.T) {
	db := testdb.Open(t)
	client, err := mongo.Connect(options.Client().ApplyURI("mongodb://127.0.0.1:1").SetServerSelectionTimeout(50 * time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secert: "test"}, Upload: config.UploadConfig{Dir: t.TempDir(), PublicURL: "http://img"}}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Register(r, db, client.Database("x"), cfg)
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/khong-ton-tai"},
		{"DELETE", "/health"},
		{"GET", "/uploads/khong-co.jpg"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		if w.Code != 404 || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Body.String() != `{"error":"404 page not found"}` {
			t.Errorf("%s %s -> %d %q %s", c.method, c.path, w.Code, w.Header().Get("Content-Type"), w.Body.String())
		}
	}
}
