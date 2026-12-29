package geo

import (
	"math"
	"testing"
)

// Đường chữ L: từ gốc đi về đông 0,01 độ kinh rồi lên bắc 0,01 độ vĩ. Ở vĩ độ 16: 0,01 độ kinh ≈ 1069 m, 0,01 độ vĩ ≈ 1112 m.
var bend = []Point{{16, 108.20}, {16, 108.21}, {16.01, 108.21}}

func TestLineNearest(t *testing.T) {
	for _, tc := range []struct {
		name       string
		line       []Point
		p          Point
		along, off float64
	}{
		{"giua doan dau, lech ve bac", bend, Point{16.001, 108.205}, 534, 111},
		{"giua doan sau, lech ve dong", bend, Point{16.005, 108.212}, 1625, 214},
		{"sau lung diem di", bend, Point{16, 108.199}, 0, 107},
		{"qua diem den", bend, Point{16.011, 108.21}, 2181, 111},
		{"diem di trung diem den", []Point{{16, 108.20}, {16, 108.20}}, Point{16.001, 108.20}, 0, 111},
		{"duong chi co 1 diem", []Point{{16, 108.20}}, Point{16.001, 108.20}, 0, 111},
	} {
		along, off := NewLine(tc.line).Nearest(tc.p)
		if math.Abs(along-tc.along) > 1 || math.Abs(off-tc.off) > 1 {
			t.Errorf("%s: sau %.1f m, cach %.1f m; muon %.0f, %.0f", tc.name, along, off, tc.along, tc.off)
		}
	}
}

// Ví dụ trong tài liệu của Google về cách mã hoá này
func TestDecodePolyline(t *testing.T) {
	got, err := DecodePolyline("_p~iF~ps|U_ulLnnqC_mqNvxq`@")
	want := []Point{{38.5, -120.2}, {40.7, -120.95}, {43.252, -126.453}}
	if err != nil || len(got) != len(want) {
		t.Fatalf("%v %v", got, err)
	}
	for i := range want {
		if math.Abs(got[i].Lat-want[i].Lat) > 1e-9 || math.Abs(got[i].Lng-want[i].Lng) > 1e-9 {
			t.Errorf("diem %d: %v, muon %v", i, got[i], want[i])
		}
	}
	for _, bad := range []string{"_p~iF", "_p~iF~ps|", "_p~iF ps|U", "~~~~~~~~~~~~~~~~"} {
		if got, err := DecodePolyline(bad); err == nil {
			t.Errorf("%q: %v, muon loi", bad, got)
		}
	}
}
