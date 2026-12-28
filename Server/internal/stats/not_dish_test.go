package stats

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Nhóm không phải món ăn (foods.not_dish) không có mặt trong thống kê món: lượt có nhóm này ở hạng 1 là "Chưa rõ", độ tin cậy 0
// như lượt không khớp món nào. File xuất để train lại vẫn ghi AI đã đoán gì ở cột top5.
func TestNotDishIsLeftOutOfStats(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&food.Food{}, &scan.Scan{}, &scan.ScanResult{}); err != nil {
		t.Fatal(err)
	}
	pho, group := food.Food{Name: "Phở", Label: "pho"}, food.Food{Name: "Đồ điện tử", Label: "dien_tu", NotDish: true}
	for _, f := range []*food.Food{&pho, &group} {
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local)
	put := func(first food.Food, conf float64, confirmed *uint) {
		sc := scan.Scan{Source: scan.PHONE, CreatedAt: at, ConfirmedFoodID: confirmed,
			ScanResults: []scan.ScanResult{{Rank: 1, FoodID: first.FoodID, Confidence: conf}, {Rank: 2, FoodID: pho.FoodID, Confidence: 0.02}}}
		if first.FoodID == pho.FoodID {
			sc.ScanResults = sc.ScanResults[:1]
		}
		if err := db.Create(&sc).Error; err != nil {
			t.Fatal(err)
		}
	}
	put(pho, 0.9, nil)
	put(group, 0.95, nil)
	put(group, 0.97, &pho.FoodID)   // khách chỉ lại món đúng
	put(group, 0.99, &group.FoodID) // lỡ chọn nhóm này trước khi admin tick

	local, err := storage.NewLocal(t.TempDir(), "http://img")
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewHandler(db, upload.New(local), 0.6)
	r.GET("/stats", h.Scans)
	r.GET("/export", h.Export)
	call := func(path string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path+"?from=2026-12-28&to=2026-12-28", nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}

	body := call("/stats")
	var st Stats
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "dien_tu") {
		t.Errorf("nhóm có mặt trong thống kê: %s", body)
	}
	if st.Total != 4 || st.Recognized != 1 || st.NotRecognized != 3 || st.Confidence[0].Count != 3 || st.Confidence[9].Count != 1 {
		t.Errorf("tổng %d, nhận diện %d, chưa rõ %d, độ tin cậy %+v", st.Total, st.Recognized, st.NotRecognized, st.Confidence)
	}
	if len(st.ByFood) != 1 || st.ByFood[0].Scans != 2 || st.ByFood[0].Predicted != 1 || st.ByFood[0].Missed != 1 || st.Confirmed != 1 || len(st.Corrections) != 0 {
		t.Errorf("theo món %+v, xác nhận %d, báo sai %+v", st.ByFood, st.Confirmed, st.Corrections)
	}

	zipped := call("/export")
	zr, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != "labels.csv" {
			continue
		}
		rc, _ := f.Open()
		csv, _ := io.ReadAll(rc)
		rc.Close()
		if n := strings.Count(string(csv), ",,0.0000,"); n != 3 || strings.Count(string(csv), "dien_tu:0.9") != 3 {
			t.Errorf("labels.csv (%d dòng không có món AI đoán, muốn 3):\n%s", n, csv)
		}
	}
}
