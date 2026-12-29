package geo

import (
	"errors"
	"math"
)

// Point: 1 toạ độ, tính bằng độ
type Point struct{ Lat, Lng float64 }

// Line: đường đi, là các đoạn thẳng nối nhau (tối thiểu 1 điểm)
type Line struct {
	points []Point
	passed []float64 // passed[i]: đã đi bao nhiêu mét khi tới points[i]
}

func NewLine(points []Point) *Line {
	passed := make([]float64, len(points))
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		passed[i] = passed[i-1] + DistanceM(a.Lat, a.Lng, b.Lat, b.Lng)
	}
	return &Line{points, passed}
}

// Nearest: chỗ trên đường gần p nhất. along = đi từ đầu đường bao nhiêu mét thì tới chỗ đó, off = p cách chỗ đó bao nhiêu mét.
// Quanh p coi mặt đất là phẳng: chỗ càng gần p càng đúng, mà chỉ quán sát đường mới được dùng.
func (l *Line) Nearest(p Point) (along, off float64) {
	north := 6371000 * math.Pi / 180 // mét trên 1 độ vĩ, cùng bán kính với DistanceM
	east := north * math.Cos(p.Lat*math.Pi/180)
	xy := func(q Point) (float64, float64) { return (q.Lng - p.Lng) * east, (q.Lat - p.Lat) * north }

	ax, ay := xy(l.points[0])
	off = math.Hypot(ax, ay)
	for i := 1; i < len(l.points); i++ {
		bx, by := xy(l.points[i])
		dx, dy := bx-ax, by-ay
		part := 0.0 // chỗ gần p nhất nằm ở phần nào của đoạn, 0 = đầu đoạn, 1 = cuối đoạn
		if n := dx*dx + dy*dy; n > 0 {
			part = min(max(-(ax*dx+ay*dy)/n, 0), 1)
		}
		if d := math.Hypot(ax+part*dx, ay+part*dy); d < off {
			off, along = d, l.passed[i-1]+part*(l.passed[i]-l.passed[i-1])
		}
		ax, ay = bx, by
	}
	return along, off
}

var errPolyline = errors.New("geo: chuoi duong di hong")

// DecodePolyline đọc đường đi mã hoá kiểu Google, 5 số lẻ (Vietmap trả dạng này).
func DecodePolyline(s string) ([]Point, error) {
	var points []Point
	var at [2]int // vĩ, kinh nhân 100000; mỗi điểm ghi phần chênh so với điểm trước
	for i := 0; i < len(s); {
		for k := range at {
			v := 0
			for shift := 0; ; shift += 5 {
				if i == len(s) || s[i] < 63 || shift > 30 {
					return nil, errPolyline
				}
				b := int(s[i]) - 63
				i++
				v |= b & 31 << shift
				if b < 32 {
					break
				}
			}
			if v&1 == 1 {
				v = ^v
			}
			at[k] += v >> 1
		}
		points = append(points, Point{float64(at[0]) / 1e5, float64(at[1]) / 1e5})
	}
	return points, nil
}
