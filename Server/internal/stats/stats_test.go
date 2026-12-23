package stats

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Dữ liệu mẫu 6 lượt (ngưỡng 0,6), từ 15/11 tới 17/11:
//
//	#  ngày   nguồn  hạng 1 (độ tin cậy)  xác nhận   started_at
//	1  15/11  ESP32  pho 0,93             -          bấm trước 4 s
//	2  15/11  ESP32  pho 0,81             bun_bo     bấm trước 2 s     <- báo sai pho -> bun_bo
//	3  16/11  Phone  bun_bo 0,55          -          -                 <- chưa rõ (< 0,6), độ tin cậy thấp
//	4  17/11  Phone  pho 0,72             pho        bấm trước 6 s
//	5  17/11  Upload mi_quang 0,95        pho        -                 <- báo sai mi_quang -> pho
//	6  17/11  ESP32  (không khớp món nào) -          -                 <- chưa rõ, độ tin cậy 0
//
// Tính tay: tổng 6; theo ngày 15:2 16:1 17:3; ESP32 3, Phone 2, Upload 1; nhận diện được 4 (1, 2, 4, 5), chưa rõ 2 -> 0,667;
// món của lượt: pho (1, 4, 5 xác nhận pho) = 3, bun_bo (2) = 1; lượt 3, 6 không có món;
// độ tin cậy: [0,0–0,1) 1 · [0,5–0,6) 1 · [0,7–0,8) 1 · [0,8–0,9) 1 · [0,9–1,0] 2;
// đã xác nhận 3, báo sai 2 (pho->bun_bo, mi_quang->pho) -> 0,667; thời gian bấm -> chốt: 2, 4, 6 s -> trung bình 4, trung vị 4.
// Theo món (AI đoán = hạng 1, không tính hạng 2): pho quét 3, AI đoán 3 (1, 2, 4) độ tin cậy TB 0,82, xác nhận 2 (2, 4) sai 1 -> 0,5,
// AI đoán nhầm 1 (lượt 5); bun_bo quét 1, đoán 1 (lượt 3, chưa rõ) 0,55, chưa xác nhận -> null, đoán nhầm 1 (lượt 2);
// mi_quang quét 0, đoán 1 (lượt 5) 0,95, xác nhận 1 sai 1 -> 1.
// Xuất với max_confidence 0,6: lượt 2, 5 (báo sai) + 3, 6 (dưới 0,6) = 4 dòng.
func TestScanStatsAndExport(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&food.Food{}, &scan.Scan{}, &scan.ScanResult{}); err != nil {
		t.Fatal(err)
	}
	ids := map[string]uint{}
	for _, f := range []food.Food{{Name: "Phở", Label: "pho"}, {Name: "Bún bò Huế", Label: "bun_bo"}, {Name: "Mì Quảng", Label: "mi_quang"}} {
		db.Create(&f)
		ids[f.Label] = f.FoodID
	}
	dir := t.TempDir()
	local, err := storage.NewLocal(dir, "http://img")
	if err != nil {
		t.Fatal(err)
	}
	at := func(d, hh int) time.Time { return time.Date(2026, 11, d, hh, 0, 0, 0, time.Local) }
	put := func(sc scan.Scan, label string, conf float64, confirmed string, before time.Duration) {
		u := uuid.New()
		sc.UserID = &u
		url, err := local.Put(t.Context(), uuid.NewString()+".jpg", strings.NewReader("jpeg-bytes"), 10, "image/jpeg")
		if err != nil {
			t.Fatal(err)
		}
		sc.ImageURL = url
		if label != "" {
			sc.ScanResults = []scan.ScanResult{{Rank: 1, FoodID: ids[label], Confidence: conf}, {Rank: 2, FoodID: ids["mi_quang"], Confidence: 0.01}}
		}
		if confirmed != "" {
			id := ids[confirmed]
			sc.ConfirmedFoodID = &id
		}
		if before > 0 {
			s := sc.CreatedAt.Add(-before)
			sc.StartedAt = &s
		}
		if err := db.Create(&sc).Error; err != nil {
			t.Fatal(err)
		}
	}
	put(scan.Scan{Source: scan.ESP32, CreatedAt: at(15, 9)}, "pho", 0.93, "", 4*time.Second)
	put(scan.Scan{Source: scan.ESP32, CreatedAt: at(15, 10)}, "pho", 0.81, "bun_bo", 2*time.Second)
	put(scan.Scan{Source: scan.PHONE, CreatedAt: at(16, 9)}, "bun_bo", 0.55, "", 0)
	put(scan.Scan{Source: scan.PHONE, CreatedAt: at(17, 9)}, "pho", 0.72, "pho", 6*time.Second)
	put(scan.Scan{Source: scan.UPLOAD, CreatedAt: at(17, 10)}, "mi_quang", 0.95, "pho", 0)
	put(scan.Scan{Source: scan.ESP32, CreatedAt: at(17, 11)}, "", 0, "", 0)
	put(scan.Scan{Source: scan.ESP32, CreatedAt: at(18, 9)}, "pho", 0.9, "", 0) // ngoài khoảng ngày

	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewHandler(db, upload.New(local), 0.6)
	r.GET("/stats", h.Scans)
	r.GET("/export", h.Export)
	call := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}

	// Cùng confidence, chỉ lượt có ngưỡng NULL được xếp vào món Phở.
	threshold := 0.7
	put(scan.Scan{Source: scan.UPLOAD, CreatedAt: at(19, 9), Threshold: &threshold}, "pho", 0.65, "", 0)
	put(scan.Scan{Source: scan.UPLOAD, CreatedAt: at(19, 10)}, "pho", 0.65, "", 0)
	mixed := call("/stats?from=2026-11-19&to=2026-11-19")
	var versionStats Stats
	if err := json.Unmarshal(mixed.Body.Bytes(), &versionStats); err != nil {
		t.Fatal(err)
	}
	if mixed.Code != 200 || versionStats.Recognized != 1 || versionStats.NotRecognized != 1 || versionStats.RecognizedRate != 0.5 || versionStats.Threshold != 0.6 || len(versionStats.TopFoods) != 1 || versionStats.TopFoods[0].Count != 1 {
		t.Fatalf("thống kê hai ngưỡng: %+v", versionStats)
	}
	// "threshold" báo ngưỡng lượt mới nhất đã dùng (live test: model v2 dùng 0,4 mà trang ghi 0,6); 0,45 của lượt NULL vẫn "Chưa rõ"
	low := 0.4
	put(scan.Scan{Source: scan.PHONE, CreatedAt: at(20, 9)}, "pho", 0.45, "", 0)
	put(scan.Scan{Source: scan.PHONE, CreatedAt: at(20, 10), Threshold: &low}, "pho", 0.45, "", 0)
	var v2 Stats
	if w := call("/stats?from=2026-11-20&to=2026-11-20"); json.Unmarshal(w.Body.Bytes(), &v2) != nil || v2.Threshold != 0.4 || v2.Recognized != 1 || v2.NotRecognized != 1 {
		t.Fatalf("ngưỡng model mới: %+v", v2)
	}
	// "Chưa rõ" theo món cũng theo ngưỡng của từng lượt: chỉ lượt NULL (0,45 < 0,6) là Chưa rõ (SV-TRAIN-051)
	if len(v2.ByFood) != 1 || v2.ByFood[0].Predicted != 2 || v2.ByFood[0].Unsure != 1 {
		t.Fatalf("by_food ngưỡng từng lượt: %+v", v2.ByFood)
	}

	// thống kê đọc mọi lượt quét trong khoảng ngày vào RAM: khoảng quá rộng thì từ chối
	for _, path := range []string{"/stats", "/export"} {
		if w := call(path + "?from=2000-01-01&to=2026-11-17"); w.Code != 400 || !strings.Contains(w.Body.String(), "date range too long") {
			t.Errorf("%s 26 nam: %d", path, w.Code)
		}
	}
	w := call("/stats?from=2026-11-15&to=2026-11-17")
	var st Stats
	json.Unmarshal(w.Body.Bytes(), &st)
	if w.Code != 200 || st.Total != 6 || len(st.ByDay) != 3 || st.ByDay[0].Count != 2 || st.ByDay[1].Count != 1 || st.ByDay[2].Count != 3 {
		t.Fatalf("tong / theo ngay: %d %+v", w.Code, st)
	}
	// so với truy vấn tay
	var bySrc []struct {
		Source string
		N      int
	}
	db.Model(&scan.Scan{}).Select("source, COUNT(*) AS n").Where("created_at < ?", at(18, 0)).Group("source").Scan(&bySrc)
	for _, s := range bySrc {
		if st.BySource[s.Source] != s.N {
			t.Fatalf("by_source %s: api %d, SQL %d", s.Source, st.BySource[s.Source], s.N)
		}
	}
	if st.Recognized != 4 || st.NotRecognized != 2 || st.RecognizedRate != 0.667 || st.Threshold != 0.6 {
		t.Fatalf("nhan dien: %+v", st)
	}
	if len(st.TopFoods) != 2 || st.TopFoods[0].Label != "pho" || st.TopFoods[0].Count != 3 || st.TopFoods[1].Label != "bun_bo" || st.TopFoods[1].Count != 1 {
		t.Fatalf("top mon: %+v", st.TopFoods)
	}
	rate := func(p *float64) string {
		if p == nil {
			return "null"
		}
		return strconv.FormatFloat(*p, 'f', -1, 64)
	}
	var got []string
	for _, f := range st.ByFood {
		got = append(got, fmt.Sprintf("%s %d %d %d %v %d %d %s %d", f.Label, f.Scans, f.Predicted, f.Unsure, f.MeanConf, f.Confirmed, f.Wrong, rate(f.WrongRate), f.Missed))
	}
	if strings.Join(got, "; ") != "pho 3 3 0 0.82 2 1 0.5 1; bun_bo 1 1 1 0.55 0 0 null 1; mi_quang 0 1 0 0.95 1 1 1 0" {
		t.Fatalf("theo mon: %v", got)
	}
	want := []int{1, 0, 0, 0, 0, 1, 0, 1, 1, 2}
	for i, b := range st.Confidence {
		if b.Count != want[i] {
			t.Fatalf("histogram %d: %d, muon %d (%+v)", i, b.Count, want[i], st.Confidence)
		}
	}
	if st.Confirmed != 3 || len(st.Corrections) != 2 || *st.CorrectionRate != 0.667 ||
		st.Corrections[0].Predicted.Label != "mi_quang" || st.Corrections[0].Actual.Label != "pho" || st.Corrections[1].Predicted.Label != "pho" {
		t.Fatalf("bao sai: %+v", st.Corrections)
	}
	if st.Duration == nil || st.Duration.Count != 3 || st.Duration.Mean != 4 || st.Duration.Median != 4 {
		t.Fatalf("thoi gian: %+v", st.Duration)
	}
	if w := call("/stats?from=2026-11-18&to=2026-11-17"); w.Code != 400 {
		t.Fatalf("from > to: %d", w.Code)
	}

	w = call("/export?from=2026-11-15&to=2026-11-17&max_confidence=0.6")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("export: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var images int
	var rows [][]string
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		switch {
		case strings.HasPrefix(f.Name, "images/"):
			images++
			if string(data) != "jpeg-bytes" {
				t.Fatalf("anh %s sai noi dung", f.Name)
			}
		case f.Name == "labels.csv":
			rows, _ = csv.NewReader(bytes.NewReader(data)).ReadAll()
		}
	}
	if images != 4 || len(rows) != 5 || strings.Join(rows[0], ",") != "scan_id,source,time,predicted_label,confidence,user_label,top5" {
		t.Fatalf("zip: %d anh, csv %v", images, rows)
	}
	if rows[1][3] != "pho" || rows[1][5] != "bun_bo" || rows[1][6] != "pho:0.8100|mi_quang:0.0100" || rows[4][3] != "" || rows[4][4] != "0.0000" {
		t.Fatalf("dong csv: %v", rows)
	}
}
