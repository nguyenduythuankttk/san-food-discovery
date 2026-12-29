package food

import (
	"testing"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

func TestTopicOfBaseDishes(t *testing.T) {
	if len(baseTopics) != 30 {
		t.Fatalf("%d mon goc co chu de, muon 30", len(baseTopics))
	}
	for label, topic := range baseTopics {
		if CanonicalLabel(label) != label || topic != "an_vat" && topic != "bun_pho_mi" && topic != "com_xoi_chao" && topic != "banh" {
			t.Errorf("%s -> %q", label, topic)
		}
	}

	db := newI18nDB(t)
	r := newI18nRouter(db)
	id := seedMiQuang(t, db) // tạo thẳng trong DB như cmd/seed và file nhập: vẫn có chủ đề
	path := "/admin/foods/1"
	if w, out := do(t, r, call{method: "GET", path: "/foods/1"}); id != 1 || w.Code != 200 || out["topic"] != "bun_pho_mi" {
		t.Fatalf("mon goc moi tao: %d %v", w.Code, out)
	}
	for _, tc := range []struct {
		body string
		code int
		want any
	}{
		{`{"topic":"an_vat"}`, 200, "an_vat"},
		{`{"name":"Mì Quảng"}`, 200, "an_vat"}, // không gửi topic thì giữ nguyên
		{`{"topic":"do_uong"}`, 400, nil},
		{`{"topic":""}`, 200, nil}, // "" = bỏ chủ đề
	} {
		if w, out := do(t, r, call{method: "PATCH", path: path, body: tc.body}); w.Code != tc.code || out["topic"] != tc.want {
			t.Errorf("PATCH %s: %d %v", tc.body, w.Code, out)
		}
	}
	create := `{"name":"Tàu hũ","label":"tau_hu","search_key":["tau hu"],"image_urls":["https://img.test/a.jpg"],"sizes":["M"]`
	if w, out := do(t, r, call{method: "POST", path: "/admin/foods", body: create + `,"topic":"an_vat"}`}); w.Code != 201 || out["topic"] != "an_vat" {
		t.Errorf("tao mon kem chu de: %d %v", w.Code, out)
	}
	if w, out := do(t, r, call{method: "POST", path: "/admin/foods", body: `{"name":"Gà nướng","label":"ga_nuong","search_key":["ga"],"image_urls":["https://img.test/a.jpg"],"sizes":["M"]}`}); w.Code != 201 || out["topic"] != nil {
		t.Errorf("mon la khong chon chu de thi de trong: %d %v", w.Code, out)
	}
}

// DB đang chạy: đúng lần đầu thêm cột thì điền cho 30 món gốc. Admin bỏ trống sau đó thì lần khởi động sau không tự điền lại.
func TestMigrateFillsTopicOnce(t *testing.T) {
	db := testdb.Open(t)
	if err := db.Exec("CREATE TABLE foods (food_id integer PRIMARY KEY, name text NOT NULL, label text NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	db.Exec("INSERT INTO foods VALUES (1, 'Bánh xèo', 'banh_xeo'), (2, 'Phở', 'Pho'), (3, 'Tàu hũ', 'tau_hu')")
	topics := func() (out [3]string) {
		var rows []Food
		db.Order("food_id").Find(&rows)
		for i, f := range rows {
			if f.Topic != nil {
				out[i] = *f.Topic
			}
		}
		return
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if got := topics(); got != [3]string{"an_vat", "bun_pho_mi", ""} {
		t.Fatalf("lan dau: %q", got)
	}
	db.Exec("UPDATE foods SET topic = NULL WHERE food_id = 1")
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if got := topics(); got != [3]string{"", "bun_pho_mi", ""} {
		t.Fatalf("lan hai: %q", got)
	}

	// lần đầu bị tắt ngang: đã có cột mà chưa món nào có chủ đề thì lần khởi động sau điền nốt
	db.Exec("UPDATE foods SET topic = NULL")
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if got := topics(); got != [3]string{"an_vat", "bun_pho_mi", ""} {
		t.Fatalf("sau lan bi tat ngang: %q", got)
	}
}
