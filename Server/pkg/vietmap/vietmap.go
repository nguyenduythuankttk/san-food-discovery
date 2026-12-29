// Package vietmap: hỏi đường đi xe máy (Vietmap Route v4). Lỗi trả về không bao giờ chứa khoá, điểm đi, điểm đến: nơi gọi ghi
// thẳng vào nhật ký được.
package vietmap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"time"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/geo"
)

type Client struct {
	key  string
	url  string
	http *http.Client
}

// New: key phải là khoá loại "default" của tài khoản Vietmap. Khoá "public tile" (app dùng để vẽ bản đồ) không gọi được Route.
func New(key string) *Client {
	return &Client{key: key, url: "https://maps.vietmap.vn/api/route/v4", http: &http.Client{Timeout: 4 * time.Second}}
}

type Route struct {
	DistanceM int
	DurationS int
	Polyline  string // Points dạng mã hoá, để client vẽ
	Points    []geo.Point
}

func (c *Client) Route(ctx context.Context, from, to geo.Point) (*Route, error) {
	place := func(p geo.Point) string { return fmt.Sprintf("%v,%v", p.Lat, p.Lng) }
	q := url.Values{"apikey": {c.key}, "point": {place(from), place(to)}, "vehicle": {"motorcycle"}, "points_encoded": {"true"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"?"+q.Encode(), nil)
	if err != nil {
		return nil, errors.New("vietmap: khong tao duoc yeu cau")
	}
	res, err := c.http.Do(req)
	if err != nil {
		var full *url.Error
		if errors.As(err, &full) { // url.Error chép cả địa chỉ (có khoá, điểm đi, điểm đến), chỉ lấy lý do bên trong
			err = full.Err
		}
		return nil, fmt.Errorf("vietmap: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusLocked {
		return nil, errors.New(`vietmap: HTTP 423, het han muc hoac VIETMAP_API_KEY khong phai loai "default"`)
	}
	var body struct {
		Code  string `json:"code"`
		Paths []struct {
			Distance float64 `json:"distance"` // mét
			Time     float64 `json:"time"`     // mili giây
			Points   string  `json:"points"`
		} `json:"paths"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&body)
	if err != nil || res.StatusCode != http.StatusOK || body.Code != "OK" || len(body.Paths) == 0 {
		return nil, fmt.Errorf("vietmap: HTTP %d, code %q, %d duong", res.StatusCode, body.Code, len(body.Paths))
	}
	path := body.Paths[0]
	points, err := geo.DecodePolyline(path.Points)
	if err != nil || len(points) == 0 {
		return nil, errors.New("vietmap: duong di trong hoac hong")
	}
	return &Route{int(math.Round(path.Distance)), int(math.Round(path.Time / 1000)), path.Points, points}, nil
}
