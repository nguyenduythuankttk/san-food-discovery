package food

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// Nhóm không phải món ăn (foods.not_dish, vd "Đồ điện tử") nằm trong bảng foods để dạy AI: khách không thấy trong danh sách
// và tìm kiếm, trang quản trị gửi include_not_dish=true thì thấy. Phản hồi của món thật không có thêm trường nào.
func TestNotDishIsHiddenFromCustomers(t *testing.T) {
	db := newI18nDB(t)
	seedMiQuang(t, db)
	r := newI18nRouter(db)

	// từ khoá trùng với món thật: điều kiện ẩn phải áp cho cả cụm OR của phần tìm kiếm
	w, group := do(t, r, call{method: "POST", path: "/admin/foods", body: `{"name":"Đồ điện tử","label":"dien_tu","search_key":["Mì Quảng"],
		"image_urls":["https://img.test/1.jpg"],"sizes":["M"],"not_dish":true}`})
	if w.Code != 201 || group["not_dish"] != true {
		t.Fatalf("tạo nhóm: %d %s", w.Code, w.Body)
	}
	id := int(group["food_id"].(float64))

	list := func(query string) string {
		t.Helper()
		w, out := do(t, r, call{method: "GET", path: "/foods?" + query})
		if w.Code != 200 {
			t.Fatalf("GET /foods?%s: %d %s", query, w.Code, w.Body)
		}
		var labels []string
		for _, it := range out["items"].([]any) {
			labels = append(labels, it.(map[string]any)["label"].(string))
		}
		if !strings.Contains(query, "include_not_dish") && strings.Contains(w.Body.String(), "not_dish") {
			t.Errorf("món thật có thêm trường not_dish: %s", w.Body)
		}
		return fmt.Sprintf("%v %s", out["total"], strings.Join(labels, " "))
	}
	for query, want := range map[string]string{
		"":                             "1 mi_quang",
		"q=" + url.QueryEscape("Mì"):   "1 mi_quang",
		"q=" + url.QueryEscape("điện"): "0 ",
		"missing=en":                   "0 ", // mì quảng đã có bản en, nhóm thì chưa
		"include_not_dish=true":        "2 mi_quang dien_tu",
		"include_not_dish=true&q=" + url.QueryEscape("điện"): "1 dien_tu",
	} {
		if got := list(query); got != want {
			t.Errorf("GET /foods?%s: %q, muốn %q", query, got, want)
		}
	}

	path := fmt.Sprintf("/foods/%d", id)
	if w, out := do(t, r, call{method: "GET", path: path}); w.Code != 200 || out["not_dish"] != true { // trang sửa món của admin đọc route này
		t.Errorf("GET %s: %d %s", path, w.Code, w.Body)
	}
	if w, out := do(t, r, call{method: "PATCH", path: "/admin" + path, body: `{"name":"Thiết bị điện tử"}`}); w.Code != 200 || out["not_dish"] != true {
		t.Errorf("sửa tên làm mất dấu tick: %d %s", w.Code, w.Body)
	}
	if w, out := do(t, r, call{method: "PATCH", path: "/admin" + path, body: `{"not_dish":false}`}); w.Code != 200 || out["not_dish"] != nil {
		t.Errorf("bỏ tick: %d %s", w.Code, w.Body)
	}
	if got := list(""); got != "2 mi_quang dien_tu" {
		t.Errorf("sau khi bỏ tick: %q", got)
	}
}
