package food

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// Test bắt buộc của HOP-DONG-DA-NGON-NGU mục 4.4 + số truy vấn DB của GET /foods (N2-S3).

func newI18nDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t)
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1) // PRAGMA chỉ có hiệu lực trên 1 kết nối: giữ đúng 1 kết nối để thử ON DELETE CASCADE
	if err := db.Exec("PRAGMA foreign_keys = ON").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Food{}, &FoodImage{}, &Size{}, &FoodVariant{}, &FoodTranslation{}, &FoodAllergen{}); err != nil {
		t.Fatal(err)
	}
	if err := SeedSizes(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func newI18nRouter(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewHandler(NewService(NewRepository(db)), nil)
	r := gin.New()
	r.GET("/foods", h.ListFoods)
	r.GET("/foods/:id", h.GetFood)
	r.POST("/admin/foods", h.CreateFood)
	r.PATCH("/admin/foods/:id", h.UpdateFood)
	r.DELETE("/admin/foods/:id", h.DeleteFood)
	r.POST("/admin/foods/import", h.Import)
	r.PUT("/admin/foods/:id/translations/:lang", h.SaveTranslation)
	r.PUT("/admin/foods/:id/allergens", h.SetAllergens)
	r.DELETE("/admin/foods/:id/images/:image_id", h.DeleteImage)
	return r
}

type call struct {
	method, path, body string
	header             map[string]string
}

func do(t *testing.T, r http.Handler, c call) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range c.header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

// mì quảng có vi + en (en không có mô tả), chưa có ja
func seedMiQuang(t *testing.T, db *gorm.DB) uint {
	t.Helper()
	desc := "Mì sợi to, nước dùng ít"
	f := Food{Name: "Mì Quảng", Label: "mi_quang", Description: &desc}
	if err := db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
	if err := BackfillVI(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&FoodTranslation{FoodID: f.FoodID, Lang: "en", Name: "Mi Quang noodles", Ingredients: []string{"rice noodles", "pork"}}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]FoodAllergen{{f.FoodID, "fish_sauce"}, {f.FoodID, "peanut"}}).Error; err != nil {
		t.Fatal(err)
	}
	return f.FoodID
}

func TestPickLangAndFallback(t *testing.T) {
	db := newI18nDB(t)
	id := seedMiQuang(t, db)
	r := newI18nRouter(db)
	path := fmt.Sprintf("/foods/%d", id)

	for _, tc := range []struct {
		name, query, accept, wantName, wantLang, wantHeader string
	}{
		{"mac dinh vi", "", "", "Mì Quảng", "vi", "vi"},
		{"header en", "", "en-US,en;q=0.9", "Mi Quang noodles", "en", "en"},
		{"header lay ma dau tien khop", "", "fr-FR, ja;q=0.5, en;q=0.9", "Mì Quảng", "vi", "vi"}, // ja chưa có -> lùi vi
		{"?lang thang header", "?lang=en", "ja", "Mi Quang noodles", "en", "en"},
		{"ma la -> vi, khong loi", "?lang=xx", "en", "Mì Quảng", "vi", "vi"},
		{"thieu ja -> lui vi", "?lang=ja", "", "Mì Quảng", "vi", "vi"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, out := do(t, r, call{method: "GET", path: path + tc.query, header: map[string]string{"Accept-Language": tc.accept}})
			if w.Code != 200 || out["name"] != tc.wantName || out["lang"] != tc.wantLang || w.Header().Get("Content-Language") != tc.wantHeader {
				t.Fatalf("%d name=%v lang=%v Content-Language=%q", w.Code, out["name"], out["lang"], w.Header().Get("Content-Language"))
			}
			if out["name_vi"] != "Mì Quảng" || out["label"] != "mi_quang" {
				t.Fatalf("truong cu / name_vi sai: %v", out)
			}
		})
	}

	// lùi theo từng trường: en có tên + thành phần, chưa có mô tả -> mô tả vi
	_, out := do(t, r, call{method: "GET", path: path + "?lang=en"})
	if out["description"] != "Mì sợi to, nước dùng ít" || fmt.Sprint(out["ingredients"]) != "[rice noodles pork]" {
		t.Fatalf("lui tung truong: %v / %v", out["description"], out["ingredients"])
	}
	if fmt.Sprint(out["allergens"]) != "[peanut fish_sauce]" || fmt.Sprint(out["available_langs"]) != "[vi en]" {
		t.Fatalf("di ung theo thu tu bang ma / available_langs: %v %v", out["allergens"], out["available_langs"])
	}

	// ?lang=all: name giữ bản vi, chỉ có tiếng đã có
	w, out := do(t, r, call{method: "GET", path: path + "?lang=all"})
	names, _ := out["names"].(map[string]any)
	reviewed, _ := out["reviewed"].(map[string]any)
	if out["name"] != "Mì Quảng" || names["en"] != "Mi Quang noodles" || names["ja"] != nil || reviewed["vi"] != true || reviewed["en"] != false {
		t.Fatalf("lang=all: %v", out)
	}
	if ing, _ := out["ingredients"].(map[string]any); fmt.Sprint(ing["en"]) != "[rice noodles pork]" || w.Header().Get("Content-Language") != "vi, en, ja" {
		t.Fatalf("lang=all ingredients / header: %v %q", out["ingredients"], w.Header().Get("Content-Language"))
	}
}

func TestListSearchMissingAndQueryCount(t *testing.T) {
	db := newI18nDB(t)
	seedMiQuang(t, db)
	for i := 0; i < 29; i++ {
		db.Create(&Food{Name: fmt.Sprintf("Món %02d", i), Label: fmt.Sprintf("mon_%02d", i),
			Images: []FoodImage{{URL: "http://img/a.jpg", IsCover: true}}, Variants: []FoodVariant{{SizeCode: "M"}}})
	}
	BackfillVI(db)
	r := newI18nRouter(db)

	// tìm theo tên tiếng Anh vẫn ra (q khớp mọi tiếng)
	if _, out := do(t, r, call{method: "GET", path: "/foods?q=noodles&lang=en"}); out["total"] != 1.0 {
		t.Fatalf("tim tieng Anh: %v", out)
	}
	// lọc thiếu bản dịch cho web admin
	if _, out := do(t, r, call{method: "GET", path: "/foods?missing=en"}); out["total"] != 29.0 {
		t.Fatalf("missing=en: %v", out["total"])
	}
	if _, out := do(t, r, call{method: "GET", path: "/foods?missing=ja"}); out["total"] != 30.0 {
		t.Fatalf("missing=ja: %v", out["total"])
	}
	if w, _ := do(t, r, call{method: "GET", path: "/foods?missing=fr"}); w.Code != 400 {
		t.Fatalf("missing=fr: %d", w.Code)
	}

	// đếm truy vấn: không N+1, trang 1 món và trang 30 món cùng số truy vấn
	var n int
	db.Callback().Query().Before("gorm:query").Register("dem", func(*gorm.DB) { n++ })
	db.Callback().Row().Before("gorm:row").Register("dem_row", func(*gorm.DB) { n++ })
	count := func(path string) int {
		n = 0
		if w, _ := do(t, r, call{method: "GET", path: path}); w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return n
	}
	one, all, allLang := count("/foods?size=1&lang=en"), count("/foods?size=30&lang=en"), count("/foods?size=30&lang=all")
	t.Logf("GET /foods: size=1 -> %d truy van, size=30 -> %d, size=30&lang=all -> %d", one, all, allLang)
	if one != all || all != allLang || all > 6 {
		t.Fatalf("so truy van: size=1 %d, size=30 %d, lang=all %d (muon bang nhau, <= 6)", one, all, allLang)
	}
}

func TestAdminWriteViSyncAndCascade(t *testing.T) {
	db := newI18nDB(t)
	id := seedMiQuang(t, db)
	r := newI18nRouter(db)
	base := fmt.Sprintf("/admin/foods/%d", id)

	// ghi bản vi -> foods.name đổi theo
	if w, out := do(t, r, call{method: "PUT", path: base + "/translations/vi", body: `{"name":"Mì Quảng Đà Nẵng","reviewed":true}`}); w.Code != 200 || out["name"] != "Mì Quảng Đà Nẵng" {
		t.Fatalf("PUT vi: %d %v", w.Code, out)
	}
	var f Food
	db.First(&f, id)
	if f.Name != "Mì Quảng Đà Nẵng" {
		t.Fatalf("foods.name khong doi theo ban vi: %q", f.Name)
	}
	// PATCH tên -> bản vi đổi theo; miền / chay sai giá trị -> 400 theo luật kiểm
	if w, out := do(t, r, call{method: "PATCH", path: base, body: `{"name":"Mì Quảng","region":"trung","vegetarian":"no"}`}); w.Code != 200 || out["region"] != "trung" {
		t.Fatalf("PATCH: %d %v", w.Code, out)
	}
	var vi FoodTranslation
	db.First(&vi, "food_id = ? AND lang = 'vi'", id)
	if vi.Name != "Mì Quảng" {
		t.Fatalf("ban vi khong doi theo PATCH: %q", vi.Name)
	}
	if w, _ := do(t, r, call{method: "PATCH", path: base, body: `{"region":"tay"}`}); w.Code != 400 {
		t.Fatalf("region sai: %d", w.Code)
	}
	// "" = về chưa rõ (web gửi khi chọn "Chưa rõ")
	if w, out := do(t, r, call{method: "PATCH", path: base, body: `{"region":"","vegetarian":""}`}); w.Code != 200 || out["region"] != nil || out["vegetarian"] != nil {
		t.Fatalf("PATCH rong: %d %v", w.Code, out)
	}
	if w, out := do(t, r, call{method: "PATCH", path: base, body: `{"region":"trung","vegetarian":"no"}`}); w.Code != 200 || out["region"] != "trung" {
		t.Fatalf("PATCH lai: %d %v", w.Code, out)
	}

	// 3 câu lỗi mới
	for _, tc := range []struct{ path, body, want string }{
		{base + "/translations/fr", `{"name":"x"}`, "unsupported language"},
		{base + "/translations/ja", `{"name":"  "}`, "translation name required"},
		{base + "/allergens", `{"codes":["peanut","durian"]}`, "invalid allergen code"},
		// N5-H9: không lộ tên struct Go / chữ lỗi JSON của thư viện
		{base + "/allergens", `{"code":["peanut"]}`, "Key: 'Codes' Error:Field validation for 'Codes' failed on the 'required' tag"},
		{base + "/translations/ja", `{`, "malformed request"},
	} {
		if w, out := do(t, r, call{method: "PUT", path: tc.path, body: tc.body}); w.Code != 400 || out["error"] != tc.want {
			t.Fatalf("%s: %d %v", tc.path, w.Code, out)
		}
	}
	if w, out := do(t, r, call{method: "PUT", path: base + "/allergens", body: `{"codes":["shellfish","peanut","peanut"]}`}); w.Code != 200 || fmt.Sprint(out["allergens"]) != "[peanut shellfish]" {
		t.Fatalf("PUT allergens: %d %v", w.Code, out["allergens"])
	}

	// xoá món -> xoá luôn bản dịch và dị ứng (ON DELETE CASCADE)
	if w, _ := do(t, r, call{method: "DELETE", path: base}); w.Code != 204 {
		t.Fatalf("DELETE: %d", w.Code)
	}
	var tr, al int64
	db.Model(&FoodTranslation{}).Where("food_id = ?", id).Count(&tr)
	db.Model(&FoodAllergen{}).Where("food_id = ?", id).Count(&al)
	if tr != 0 || al != 0 {
		t.Fatalf("cascade: con %d ban dich, %d di ung", tr, al)
	}
}

// dump: toàn bộ dữ liệu món dạng chữ, để so 2 lần import
func dump(t *testing.T, db *gorm.DB) string {
	var foods []Food
	if err := db.Preload("Translations").Preload("Allergens").Preload("Variants").Order("food_id").Find(&foods).Error; err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range foods {
		fmt.Fprintf(&b, "%d %s %s %v %v %v\n", f.FoodID, f.Label, f.Name, deref(f.Region), deref(f.Vegetarian), allergenCodes(f.Allergens))
		for _, tr := range f.Translations {
			fmt.Fprintf(&b, "  %s %s %v %v %v\n", tr.Lang, tr.Name, deref(tr.Description), tr.Ingredients, tr.Reviewed)
		}
	}
	return b.String()
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestImportTwiceSameResult(t *testing.T) {
	db := newI18nDB(t)
	id := seedMiQuang(t, db)
	r := newI18nRouter(db)
	file := `[
	 {"label":"mi_quang","region":"trung","vegetarian":"no","allergens":["peanut","shellfish","fish_sauce"],
	  "translations":{"vi":{"name":"Mì Quảng","description":"Mì sợi to, nước dùng ít","ingredients":["bánh mì quảng","tôm"],"reviewed":true},
	                  "ja":{"name":"ミークアン","ingredients":[],"reviewed":false}}},
	 {"label":"cao_lau","region":"trung","vegetarian":null,"allergens":[],
	  "translations":{"vi":{"name":"Cao lầu","reviewed":true}}}]`

	// file sai 1 món -> 400, không ghi gì
	before := dump(t, db)
	bad := strings.Replace(file, `"shellfish"`, `"durian"`, 1)
	if w, out := do(t, r, call{method: "POST", path: "/admin/foods/import", body: bad}); w.Code != 400 || out["error"] != "invalid allergen code" || out["index"] != 0.0 {
		t.Fatalf("import sai: %d %v", w.Code, out)
	}
	if w, out := do(t, r, call{method: "POST", path: "/admin/foods/import", body: strings.Replace(file, `"trung"`, `"tay"`, 1)}); w.Code != 400 ||
		out["error"] != "Key: 'Region' Error:Field validation for 'Region' failed on the 'oneof' tag" {
		t.Fatalf("import region sai: %d %v", w.Code, out)
	}
	if dump(t, db) != before {
		t.Fatal("import sai van ghi du lieu")
	}

	w, out := do(t, r, call{method: "POST", path: "/admin/foods/import", body: file})
	if w.Code != 200 || out["created"] != 1.0 || out["updated"] != 1.0 || out["skipped"] != 0.0 {
		t.Fatalf("import lan 1: %d %v", w.Code, out)
	}
	if errs, _ := out["errors"].([]any); len(errs) != 1 || !strings.Contains(fmt.Sprint(errs[0]), "food has no image") {
		t.Fatalf("mon moi phai bao chua co anh: %v", out["errors"])
	}
	first := dump(t, db)
	w, out = do(t, r, call{method: "POST", path: "/admin/foods/import", body: file})
	if w.Code != 200 || out["created"] != 0.0 || out["updated"] != 0.0 || out["skipped"] != 2.0 {
		t.Fatalf("import lan 2: %d %v", w.Code, out)
	}
	if second := dump(t, db); second != first {
		t.Fatalf("2 lan import khac nhau:\n%s\n---\n%s", first, second)
	}
	// món có sẵn giữ bản en (file không có en), có thêm ja; món mới có size M
	_, got := do(t, r, call{method: "GET", path: fmt.Sprintf("/foods/%d?lang=all", id)})
	if names := got["names"].(map[string]any); names["en"] != "Mi Quang noodles" || names["ja"] != "ミークアン" {
		t.Fatalf("ban dich sau import: %v", names)
	}
	var cao Food
	db.Preload("Variants").First(&cao, "label = ?", "cao_lau")
	if len(cao.Variants) != 1 || cao.Variants[0].SizeCode != "M" || cao.Name != "Cao lầu" {
		t.Fatalf("mon moi: %+v", cao)
	}
}

// File thật i18n/build/foods_import.json (30 món) nhập 2 lần cho cùng kết quả. Bỏ qua khi nhánh chưa có file (N3 chưa merge).
func TestImportRealFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "i18n", "build", "foods_import.json"))
	if err != nil {
		t.Skip("chua co i18n/build/foods_import.json")
	}
	db := newI18nDB(t)
	r := newI18nRouter(db)
	w, out := do(t, r, call{method: "POST", path: "/admin/foods/import", body: string(data)})
	if w.Code != 200 || out["created"] != 30.0 {
		t.Fatalf("lan 1: %d %v", w.Code, out)
	}
	first := dump(t, db)
	if w, out = do(t, r, call{method: "POST", path: "/admin/foods/import", body: string(data)}); out["skipped"] != 30.0 || dump(t, db) != first {
		t.Fatalf("lan 2: %d %v", w.Code, out)
	}
}

// Label lưu dạng mã chuẩn = AI labels_map.to_dish_code: AI dùng mã này làm tên lớp và trả về khi dự đoán.
// Trùng so theo mã chuẩn, kể cả với dòng cũ lưu nguyên văn trước khi Go chuẩn hoá (AI sẽ gộp 2 món vào 1 lớp).
func TestLabelIsCanonical(t *testing.T) {
	for in, want := range map[string]string{
		"Tàu hũ": "tau_hu", "Tau-Hu": "tau_hu", " Bún bò Huế ": "bun_bo_hue", "Đậu đỏ": "dau_do",
		"__Chè  3 màu!!": "che_3_mau", "ﬁsh ½": "fish_12", "日本": "", " - ": "",
	} {
		if got := CanonicalLabel(in); got != want {
			t.Errorf("CanonicalLabel(%q) = %q, muon %q", in, got, want)
		}
	}

	db := newI18nDB(t)
	r := newI18nRouter(db)
	create := func(label string) (*httptest.ResponseRecorder, map[string]any) {
		return do(t, r, call{method: "POST", path: "/admin/foods",
			body: fmt.Sprintf(`{"name":"Món","label":%q,"search_key":[],"image_urls":["http://img/1.jpg"],"sizes":["M"]}`, label)})
	}
	if w, out := create("Tàu hũ"); w.Code != 201 || out["label"] != "tau_hu" {
		t.Fatalf("tao: %d %v", w.Code, out)
	}
	if w, out := create("Tau-Hu"); w.Code != 409 || out["error"] != "label already exists" {
		t.Fatalf("trung ma chuan: %d %v", w.Code, out)
	}
	if w, out := create("日本!"); w.Code != 400 || out["error"] != "label must contain latin letters or digits" {
		t.Fatalf("label rong sau chuan hoa: %d %v", w.Code, out)
	}

	legacy := Food{Name: "Bánh căn", Label: "Banh-Can"} // dòng cũ, lưu nguyên văn
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if w, _ := create("banh can"); w.Code != 409 {
		t.Fatalf("trung dong cu: %d", w.Code)
	}
	path := fmt.Sprintf("/admin/foods/%d", legacy.FoodID)
	for _, tc := range []struct {
		label, want string
		code        int
	}{
		{"Banh-Can", "banh_can", 200}, // sửa món, gửi lại label cũ: lưu mã chuẩn
		{" Bún bò Huế ", "bun_bo_hue", 200},
		{"Tau Hu", "", 409}, // mã của món tàu hũ
		{"?", "", 400},
	} {
		w, out := do(t, r, call{method: "PATCH", path: path, body: fmt.Sprintf(`{"label":%q}`, tc.label)})
		if w.Code != tc.code || (tc.want != "" && out["label"] != tc.want) {
			t.Fatalf("PATCH %q: %d %v", tc.label, w.Code, out)
		}
	}

	// 2 dòng cũ đã trùng mã: sửa dòng nào về mã đó cũng 409, kể cả dòng food_id nhỏ (dòng scan / train đang chọn)
	twinA, twinB := Food{Name: "Bánh xèo", Label: "Banh-Xeo"}, Food{Name: "Bánh xèo miền Tây", Label: "BANH XEO"}
	for _, f := range []*Food{&twinA, &twinB} {
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []uint{twinA.FoodID, twinB.FoodID} {
		if w, out := do(t, r, call{method: "PATCH", path: fmt.Sprintf("/admin/foods/%d", id), body: `{"label":"banh xeo"}`}); w.Code != 409 {
			t.Fatalf("PATCH dong cu trung ma %d: %d %v", id, w.Code, out)
		}
	}
}

// Import lưu mã chuẩn như POST /admin/foods và tìm món có sẵn theo mã chuẩn: file ghi "Tau-Hu" khi đã có "tau_hu" không
// thêm món thứ 2 cùng mã (AI gộp 2 món vào 1 lớp, món sau không bao giờ được nhận ra); dòng cũ "Mi-Quang" được cập nhật.
func TestImportCanonicalLabel(t *testing.T) {
	db := newI18nDB(t)
	r := newI18nRouter(db)
	if err := db.Create(&Food{Name: "Mì Quảng", Label: "Mi-Quang"}).Error; err != nil {
		t.Fatal(err)
	}
	item := func(label, name string) string {
		return fmt.Sprintf(`{"label":%q,"region":"trung","allergens":[],"translations":{"vi":{"name":%q}}}`, label, name)
	}
	imp := func(items ...string) (*httptest.ResponseRecorder, map[string]any) {
		return do(t, r, call{method: "POST", path: "/admin/foods/import", body: "[" + strings.Join(items, ",") + "]"})
	}
	if w, out := imp(item("Tàu hũ", "Tàu hũ"), item("tau-hu", "Tàu hũ")); w.Code != 400 ||
		out["error"] != "label already exists" || out["index"] != 1.0 || out["label"] != "tau-hu" {
		t.Fatalf("2 mon cung ma trong file: %d %v", w.Code, out)
	}
	if w, out := imp(item("日本", "Món Nhật")); w.Code != 400 || out["error"] != "label must contain latin letters or digits" || out["label"] != "日本" {
		t.Fatalf("label rong sau chuan hoa: %d %v", w.Code, out)
	}
	for _, tc := range []struct {
		file             []string
		created, skipped float64
	}{
		{[]string{item("mi quang", "Mì Quảng"), item("Tàu hũ", "Tàu hũ")}, 1, 0}, // dòng cũ Mi-Quang: updated
		{[]string{item("Mi_Quang", "Mì Quảng"), item("Tau-Hu", "Tàu hũ")}, 0, 2}, // lần 2 ghi khác: vẫn 2 món đó
	} {
		w, out := imp(tc.file...)
		var labels []string
		if err := db.Model(&Food{}).Order("food_id").Pluck("label", &labels).Error; err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || out["created"] != tc.created || out["skipped"] != tc.skipped || strings.Join(labels, ",") != "Mi-Quang,tau_hu" {
			t.Fatalf("import %v: %d %v, labels %v", tc.file, w.Code, out, labels)
		}
	}
}

// SV-FOOD-009: q tìm cả search_key. SV-FOOD-012: % và _ trong q là chữ thường, không phải ký tự đại diện của LIKE.
func TestListSearchKeyAndLiteralWildcards(t *testing.T) {
	db := newI18nDB(t)
	for _, f := range []Food{
		{Name: "Hủ tiếu", Label: "hu_tieu", SearchKey: []string{"hủ tiếu nam vang"}},
		{Name: "Chay 100%", Label: "chay_100"},
		{Name: "Phở", Label: "pho"},
	} {
		if err := db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := NewRepository(db)
	for q, want := range map[string][]string{"nam vang": {"hu_tieu"}, "%": {"chay_100"}, "_": {"hu_tieu", "chay_100"}, "!": nil} {
		foods, total, err := repo.List(q, "", false, 0, 30)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range foods {
			got = append(got, f.Label)
		}
		if int(total) != len(want) || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("q=%q: %v (total %d), muon %v", q, got, total, want)
		}
	}
}

// SV-FOOD-054: lỗi kiểm file trả label như trong file. SV-FOOD-070: xoá ảnh của món không tồn tại -> "food not found".
func TestImportErrorLabelAndDeleteImageMissingFood(t *testing.T) {
	r := newI18nRouter(newI18nDB(t))
	w, out := do(t, r, call{method: "POST", path: "/admin/foods/import", body: `[{"label":"Bánh hỏi","translations":{"en":{"name":"Woven rice vermicelli"}}}]`})
	if w.Code != 400 || out["label"] != "Bánh hỏi" || out["error"] != "translation name required" {
		t.Errorf("import: %d %v", w.Code, out)
	}
	w, out = do(t, r, call{method: "DELETE", path: "/admin/foods/999999/images/1"})
	if w.Code != 404 || out["error"] != "food not found" {
		t.Errorf("delete image: %d %v", w.Code, out)
	}
}
