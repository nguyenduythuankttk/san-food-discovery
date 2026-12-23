package middleware

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Vị trí, mã đăng nhập Google, từ khoá tìm kiếm đi qua query: không được nằm lại trong nhật ký truy cập, kể cả bản không phải production.
func TestAccessLogHidesQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var out bytes.Buffer
	old := gin.DefaultWriter
	gin.DefaultWriter = &out
	t.Cleanup(func() { gin.DefaultWriter = old })
	for _, production := range []bool{false, true} {
		out.Reset()
		r := gin.New()
		r.Use(AccessLog(production))
		r.GET("/stores/:id", func(c *gin.Context) { c.Status(204) })
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/stores/7?latitude=16.06&code=bi-mat", nil))
		s := out.String()
		if !strings.Contains(s, "GET") || !strings.Contains(s, "/stores/") || !strings.Contains(s, "204") {
			t.Errorf("production=%v: thieu thong tin: %q", production, s)
		}
		if strings.Contains(s, "16.06") || strings.Contains(s, "bi-mat") || production && strings.Contains(s, "/stores/7") {
			t.Errorf("production=%v: lo du lieu: %q", production, s)
		}
	}
}
