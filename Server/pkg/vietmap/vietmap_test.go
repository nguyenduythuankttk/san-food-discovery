package vietmap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/geo"
)

var from, to = geo.Point{Lat: 16.0738, Lng: 108.1499}, geo.Point{Lat: 16.0612, Lng: 108.227}

func fake(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New("khoa-bi-mat")
	c.url = srv.URL
	return c
}

func TestRoute(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("apikey") != "khoa-bi-mat" || q.Get("vehicle") != "motorcycle" || q.Get("points_encoded") != "true" ||
			strings.Join(q["point"], " ") != "16.0738,108.1499 16.0612,108.227" {
			t.Errorf("hoi sai: %s", r.URL.RawQuery)
		}
		w.Write([]byte(`{"code":"OK","messages":null,"paths":[{"distance":9100.4,"time":1260500,"points":"_p~iF~ps|U_ulLnnqC_mqNvxq` + "`" + `@"}]}`))
	})
	r, err := c.Route(context.Background(), from, to)
	if err != nil || r.DistanceM != 9100 || r.DurationS != 1261 || len(r.Points) != 3 || r.Points[0].Lat != 38.5 || !strings.HasPrefix(r.Polyline, "_p~iF") {
		t.Fatalf("%+v %v", r, err)
	}
}

// Lỗi nào cũng chỉ nói loại lỗi: khoá, điểm đi, điểm đến không được vào nhật ký.
func TestRouteErrorsHideKeyAndPlaces(t *testing.T) {
	reply := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code); w.Write([]byte(body)) }
	}
	closed := New("khoa-bi-mat")
	closed.url = "http://127.0.0.1:1"
	slow := fake(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	slow.http.Timeout = 50 * time.Millisecond
	for name, c := range map[string]*Client{
		"het han muc":       fake(t, reply(200, `{"code":"OVER_DAILY_LIMIT","messages":["khoa-bi-mat 16.0738,108.1499"],"paths":[]}`)),
		"khong co duong":    fake(t, reply(200, `{"code":"OK","paths":[]}`)),
		"khoa sai":          fake(t, reply(401, `{"message":"khoa-bi-mat"}`)),
		"khoa ban do":       fake(t, reply(423, `Your request is limited khoa-bi-mat`)),
		"khong phai JSON":   fake(t, reply(502, `<html>khoa-bi-mat</html>`)),
		"duong ma hoa hong": fake(t, reply(200, `{"code":"OK","paths":[{"distance":1,"time":1,"points":"_p~iF"}]}`)),
		"duong rong":        fake(t, reply(200, `{"code":"OK","paths":[{"distance":1,"time":1,"points":""}]}`)),
		"khong noi duoc":    closed,
		"qua gio":           slow,
	} {
		r, err := c.Route(context.Background(), from, to)
		if err == nil {
			t.Errorf("%s: %+v, muon loi", name, r)
			continue
		}
		for _, secret := range []string{"khoa-bi-mat", "16.07", "108.1", "16.06", "108.2"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: loi co lo %q: %v", name, secret, err)
			}
		}
		// dùng nhầm khoá bản đồ của app là lỗi cài đặt dễ gặp nhất: nhật ký phải gợi ra được
		if hint := strings.Contains(err.Error(), `khong phai loai "default"`); hint != (name == "khoa ban do") {
			t.Errorf("%s: goi y ve loai khoa = %v: %v", name, hint, err)
		}
	}
}
