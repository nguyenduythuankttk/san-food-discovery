package routes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/internal/training"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

// photoAI: AI giả nhận ảnh huấn luyện, ghi lại "<food_id> <label> <group>" của từng ảnh đã vào kho.
type photoAI struct {
	mu   sync.Mutex
	got  []string
	fail bool   // AI thật: ảnh không đọc được vẫn trả 200, added = 0
	hook func() // chạy 1 lần lúc AI đang nhận ảnh (giả lập admin khác bấm cùng lúc)
}

func (p *photoAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	hook, fail := p.hook, p.fail
	p.hook = nil
	p.mu.Unlock()
	if hook != nil {
		hook()
	}
	id, ok := strings.CutPrefix(r.URL.Path, "/samples/")
	if r.Method != "POST" || !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f, _, err := r.FormFile("image")
	if err == nil {
		var data []byte
		if data, err = io.ReadAll(f); err == nil && !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
			err = fmt.Errorf("không phải JPEG")
		}
	}
	if err != nil || fail {
		fmt.Fprint(w, `{"added":0,"duplicate":0,"near_duplicate":0,"invalid":1,"count":0,"groups":0}`)
		return
	}
	p.mu.Lock()
	p.got = append(p.got, id+" "+r.URL.Query().Get("label")+" "+r.URL.Query().Get("group"))
	p.mu.Unlock()
	fmt.Fprint(w, `{"added":1,"duplicate":0,"near_duplicate":0,"count":1,"groups":1}`)
}

type photoFixture struct {
	*trainingFixture
	t        *testing.T
	ai       *photoAI
	ordinary uuid.UUID // tài khoản của jwt["user"]
	pho      food.Food
	doDien   food.Food // nhóm không phải món ăn
}

func newPhotoFixture(t *testing.T) *photoFixture {
	t.Helper()
	ai := &photoAI{}
	srv := httptest.NewServer(ai)
	t.Cleanup(srv.Close)
	f := &photoFixture{trainingFixture: newTrainingFixture(t, srv.URL), t: t, ai: ai,
		pho: food.Food{Name: "Phở", Label: "pho"}, doDien: food.Food{Name: "Đồ điện tử", Label: "do_dien_tu", NotDish: true}}
	f.must(f.db.AutoMigrate(&training.TrainingPhoto{}, &training.PhotoCall{}, &food.FoodImage{}, &food.FoodTranslation{}, &food.FoodAllergen{},
		&food.Size{}, &food.FoodVariant{}))
	f.must(f.db.Create(&f.pho).Error)
	f.must(f.db.Create(&f.doDien).Error)
	var u user.User
	f.must(f.db.Where("email = ?", "ordinary@example.test").First(&u).Error)
	f.ordinary = u.UserID
	writes = ratelimit.New()
	return f
}

func (f *photoFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// api gọi đường dẫn ngoài /admin bằng tài khoản có vai trò đó ("" = chưa đăng nhập)
func (f *photoFixture) api(role, method, path string, body io.Reader, contentType string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1"+path, body)
	if f.jwt[role] != "" {
		req.Header.Set("Authorization", "Bearer "+f.jwt[role])
	}
	req.Header.Set("Content-Type", contentType)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *photoFixture) form(role string, image []byte, fields ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	var body bytes.Buffer
	mp := multipart.NewWriter(&body)
	for i := 0; i < len(fields); i += 2 {
		f.must(mp.WriteField(fields[i], fields[i+1]))
	}
	if image != nil {
		p, err := mp.CreateFormFile("image", "a.jpg")
		f.must(err)
		_, err = p.Write(image)
		f.must(err)
	}
	f.must(mp.Close())
	return f.api(role, "POST", "/training-photos", &body, mp.FormDataContentType())
}

// send: gửi 1 ảnh, muốn 201, trả photo_id
func (f *photoFixture) send(role string, image []byte, fields ...string) uint {
	f.t.Helper()
	return uint(trainingJSON[map[string]float64](f.t, f.form(role, image, fields...), 201)["photo_id"])
}

func (f *photoFixture) report(role, body string) *httptest.ResponseRecorder {
	return f.api(role, "POST", "/training-photos", strings.NewReader(body), "application/json")
}

func (f *photoFixture) judge(id uint, body string) *httptest.ResponseRecorder {
	return f.call("admin", "POST", fmt.Sprintf("/training-photos/%d", id), strings.NewReader(body), "application/json")
}

func (f *photoFixture) pending(query string) []map[string]any {
	f.t.Helper()
	type page struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	return trainingJSON[page](f.t, f.call("admin", "GET", "/training-photos"+query, nil, ""), 200).Items
}

func (f *photoFixture) row(id uint) training.TrainingPhoto {
	f.t.Helper()
	var p training.TrainingPhoto
	f.must(f.db.First(&p, id).Error)
	return p
}

func (f *photoFixture) files() int {
	f.t.Helper()
	es, err := os.ReadDir(f.uploads)
	f.must(err)
	return len(es)
}

// scanOf: lượt quét của 1 người, AI đoán phở 0,41 rồi tàu hũ 0,2, có ảnh thật trong nơi lưu
func (f *photoFixture) scanOf(owner uuid.UUID) uint {
	f.t.Helper()
	name := uuid.NewString() + ".jpg"
	f.must(os.WriteFile(filepath.Join(f.uploads, name), testdb.JPEG(), 0o644))
	s := scan.Scan{UserID: &owner, ImageURL: "http://img.test/" + name, Source: scan.PHONE, ScanResults: []scan.ScanResult{
		{Rank: 2, FoodID: f.dish.FoodID, Confidence: 0.2}, {Rank: 1, FoodID: f.pho.FoodID, Confidence: 0.41}}}
	f.must(f.db.Create(&s).Error)
	return s.ScanID
}

func TestTrainingPhotoUpload(t *testing.T) {
	f := newPhotoFixture(t)
	id := f.send("user", testdb.JPEG(), "name", "  Bánh tráng cuốn  ")
	if p := f.row(id); p.UserID != f.ordinary || p.Name != "Bánh tráng cuốn" || p.FoodID != nil || p.ScanID != nil || f.files() != 1 {
		t.Fatalf("dòng vừa lưu: %+v, %d file", p, f.files())
	}
	items := f.pending("")
	if len(items) != 1 || items[0]["name"] != "Bánh tráng cuốn" || items[0]["food_id"] != nil || items[0]["predicted"] != "" ||
		items[0]["confidence"] != nil || !strings.HasPrefix(items[0]["image_url"].(string), "http://img.test/") {
		t.Fatalf("danh sách chờ duyệt: %v", items)
	}
	if raw, _ := json.Marshal(items); strings.Contains(string(raw), f.ordinary.String()) { // như danh sách ảnh quét: không kèm người gửi
		t.Fatalf("lộ người gửi: %s", raw)
	}

	// khách không chọn món thì admin phải chọn, không thì ảnh vẫn chờ duyệt
	trainingError(t, f.judge(id, `{"approve":true}`), 400, "food_id required")
	trainingError(t, f.judge(id, `{"approve":true,"food_id":999}`), 404, "food not found")
	if p := f.row(id); p.TrainingStatus != nil || p.FoodID != nil {
		t.Fatalf("chưa chọn món mà đã duyệt: %+v", p)
	}
	res := trainingJSON[map[string]any](t, f.judge(id, fmt.Sprintf(`{"approve":true,"food_id":%d}`, f.dish.FoodID)), 200)
	if res["training_status"] != "approved" || res["photo_id"] != float64(id) {
		t.Fatalf("nhận: %v", res)
	}
	if want := fmt.Sprintf("%d tau_hu scan-gop-%d", f.dish.FoodID, id); len(f.ai.got) != 1 || f.ai.got[0] != want {
		t.Fatalf("ảnh tới AI: %v, muốn %q", f.ai.got, want)
	}
	if p := f.row(id); p.FoodID == nil || *p.FoodID != f.dish.FoodID || len(f.pending("")) != 0 {
		t.Fatalf("sau khi nhận: %+v", p)
	}
	trainingError(t, f.judge(id, `{"approve":false}`), 409, "photo already reviewed")
	trainingError(t, f.judge(id+50, `{"approve":false}`), 404, "photo not found")
}

// Ảnh một người gửi trong cùng ngày là một đợt chụp: phải chung nhóm, không thì ảnh cùng một đĩa vừa nằm ở tập train vừa nằm ở
// tập test, điểm của món mới cao giả. Bỏ ảnh đầu tiên cũng không được làm đổi nhóm của ảnh sau.
func TestTrainingPhotoGroups(t *testing.T) {
	f := newPhotoFixture(t)
	food := fmt.Sprint(f.dish.FoodID)
	first, second := f.send("user", testdb.JPEG(), "food_id", food), f.send("user", testdb.JPEG(), "food_id", food)
	other, old := f.send("admin", testdb.JPEG(), "food_id", food), f.send("user", testdb.JPEG(), "food_id", food)
	f.must(f.db.Model(&training.TrainingPhoto{}).Where("photo_id = ?", old).Update("created_at", time.Now().AddDate(0, 0, -2)).Error)
	trainingJSON[map[string]any](t, f.judge(first, `{"approve":false}`), 200)
	for _, id := range []uint{second, other, old} {
		trainingJSON[map[string]any](t, f.judge(id, `{"approve":true}`), 200)
	}
	want := fmt.Sprintf("[%[1]s tau_hu scan-gop-%[2]d %[1]s tau_hu scan-gop-%[3]d %[1]s tau_hu scan-gop-%[4]d]", food, first, other, old)
	if fmt.Sprint(f.ai.got) != want {
		t.Fatalf("nhóm ảnh: %v\nmuốn %s", f.ai.got, want)
	}
}

func TestTrainingPhotoFromScan(t *testing.T) {
	f := newPhotoFixture(t)
	mine, others := f.scanOf(f.ordinary), f.scanOf(f.operator.UserID)
	for _, body := range []string{fmt.Sprintf(`{"scan_id":%d}`, others), `{"scan_id":999}`} { // không lộ là có lượt quét đó
		trainingError(t, f.report("user", body), 404, "scan not found")
	}
	body := fmt.Sprintf(`{"scan_id":%d,"name":"Bún mắm"}`, mine)
	id := uint(trainingJSON[map[string]float64](t, f.report("user", body), 201)["photo_id"])
	items := f.pending("")
	if len(items) != 1 || items[0]["scan_id"] != float64(mine) || items[0]["predicted"] != "Phở" || items[0]["confidence"] != 0.41 {
		t.Fatalf("danh sách chờ duyệt: %v", items)
	}
	// báo lại cùng lượt quét: đổi câu trả lời, không thêm dòng
	again := trainingJSON[map[string]float64](t, f.report("user", fmt.Sprintf(`{"scan_id":%d,"food_id":%d}`, mine, f.dish.FoodID)), 201)
	if p := f.row(id); uint(again["photo_id"]) != id || p.Name != "" || p.FoodID == nil || *p.FoodID != f.dish.FoodID || len(f.pending("")) != 1 {
		t.Fatalf("báo lại: %v, dòng %+v", again, p)
	}
	// bỏ: ảnh thuộc lượt quét nên file phải còn cho lịch sử quét; báo lại nữa không mở lại
	n := f.files()
	trainingJSON[map[string]any](t, f.judge(id, `{"approve":false}`), 200)
	trainingJSON[map[string]float64](t, f.report("user", body), 201)
	if p := f.row(id); f.files() != n || p.ImageURL == "" || p.Name != "" || len(f.pending("")) != 0 {
		t.Fatalf("sau khi bỏ: %+v, %d file, muốn %d", p, f.files(), n)
	}
	// không đụng lượt quét: vẫn chưa xác nhận món, không vào mục "Duyệt ảnh quét"
	var s scan.Scan
	f.must(f.db.First(&s, mine).Error)
	if s.ConfirmedFoodID != nil || s.TrainingStatus != nil {
		t.Fatalf("lượt quét bị sửa: %+v", s)
	}
}

func TestTrainingPhotoRejectDeletesFile(t *testing.T) {
	f := newPhotoFixture(t)
	id := f.send("user", testdb.JPEG())
	trainingJSON[map[string]any](t, f.judge(id, `{"approve":false}`), 200)
	if p := f.row(id); f.files() != 0 || p.ImageURL != "" || p.TrainingStatus == nil || *p.TrainingStatus != "rejected" || len(f.ai.got) != 0 {
		t.Fatalf("bỏ ảnh khách gửi riêng: %+v, còn %d file, AI nhận %v", p, f.files(), f.ai.got)
	}
}

// AI hoặc nơi lưu ảnh hỏng đúng lúc admin bấm Nhận: ảnh quay về chờ duyệt, giữ món khách chọn
func TestTrainingPhotoFailureGoesBackToPending(t *testing.T) {
	f := newPhotoFixture(t)
	id := f.send("user", testdb.JPEG(), "food_id", fmt.Sprint(f.pho.FoodID))
	approve := fmt.Sprintf(`{"approve":true,"food_id":%d}`, f.dish.FoodID)
	waiting := func(what string) {
		t.Helper()
		if p := f.row(id); p.TrainingStatus != nil || p.FoodID == nil || *p.FoodID != f.pho.FoodID || len(f.pending("")) != 1 {
			t.Fatalf("%s: %+v", what, p)
		}
	}
	f.ai.fail = true
	trainingError(t, f.judge(id, approve), 422, "no valid image")
	waiting("AI không đọc được ảnh")
	f.ai.fail = false
	files, err := filepath.Glob(filepath.Join(f.uploads, "*"))
	f.must(err)
	f.must(os.Remove(files[0]))
	trainingError(t, f.judge(id, approve), 502, "cannot read scan image")
	waiting("mất file ảnh")
}

func TestTrainingPhotoJudgeRace(t *testing.T) {
	f := newPhotoFixture(t)
	id := f.send("user", testdb.JPEG(), "food_id", fmt.Sprint(f.dish.FoodID))
	var rejected int
	f.ai.hook = func() { rejected = f.judge(id, `{"approve":false}`).Code }
	if code := f.judge(id, `{"approve":true}`).Code; code != 200 || rejected != 409 || f.files() != 1 || *f.row(id).TrainingStatus != "approved" {
		t.Fatalf("nhận %d, bỏ %d, %d file, %+v", code, rejected, f.files(), f.row(id))
	}
}

// Món khách chọn bị admin xoá khi ảnh còn chờ duyệt: ảnh vẫn hiện, chọn món khác được
func TestTrainingPhotoOfDeletedDish(t *testing.T) {
	f := newPhotoFixture(t)
	id := f.send("user", testdb.JPEG(), "food_id", fmt.Sprint(f.pho.FoodID))
	f.must(f.db.Delete(&food.Food{}, f.pho.FoodID).Error)
	if items := f.pending(""); len(items) != 1 || items[0]["food_id"] != nil || items[0]["food_name"] != "" {
		t.Fatalf("ảnh của món đã xoá: %v", items)
	}
	trainingError(t, f.judge(id, `{"approve":true}`), 400, "food_id required")
	trainingJSON[map[string]any](t, f.judge(id, fmt.Sprintf(`{"approve":true,"food_id":%d}`, f.dish.FoodID)), 200)
}

func TestTrainingPhotoBadInput(t *testing.T) {
	f := newPhotoFixture(t)
	jpeg, mine := testdb.JPEG(), fmt.Sprint(f.scanOf(f.ordinary))
	before := f.files()
	trainingError(t, f.form("user", nil, "name", "Phở"), 400, "send image or scan_id")
	trainingError(t, f.form("user", jpeg, "scan_id", mine), 400, "send image or scan_id")
	trainingError(t, f.form("user", jpeg, "food_id", "999"), 404, "food not found")
	trainingError(t, f.form("user", jpeg, "food_id", fmt.Sprint(f.doDien.FoodID)), 404, "food not found") // khách không thấy nhóm này
	trainingError(t, f.form("", jpeg), 401, "missing Authorization header")
	for what, rec := range map[string]*httptest.ResponseRecorder{
		"tên quá dài": f.form("user", jpeg, "name", strings.Repeat("ă", 256)), "không phải JSON": f.report("user", "{"),
	} {
		if rec.Code != 400 {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	if rec := f.form("user", []byte("không phải ảnh")); rec.Code != 415 {
		t.Errorf("file không phải ảnh: %d %s", rec.Code, rec.Body)
	}
	trainingError(t, f.form("user", append(jpeg, make([]byte, 6<<20)...)), 413, "image too large (max 5MB)")
	if n := f.files(); n != before || len(f.pending("")) != 0 {
		t.Fatalf("yêu cầu bị từ chối mà để lại %d file, %d ảnh chờ duyệt", n-before, len(f.pending("")))
	}
	trainingError(t, f.call("user", "GET", "/training-photos", nil, ""), 403, "forbidden")
}

func TestTrainingPhotoPaging(t *testing.T) {
	f := newPhotoFixture(t)
	a, b := f.send("user", testdb.JPEG()), f.send("user", testdb.JPEG())
	for query, want := range map[string]uint{"?page=1&size=1": b, "?page=2&size=1": a} { // mới nhất trước
		if items := f.pending(query); len(items) != 1 || items[0]["photo_id"] != float64(want) {
			t.Fatalf("%s: %v, muốn ảnh %d", query, items, want)
		}
	}
	if rec := f.call("admin", "GET", "/training-photos?size=51", nil, ""); rec.Code != 400 {
		t.Fatalf("size=51: %d", rec.Code)
	}
}

func TestTrainingPhotoIsRateLimited(t *testing.T) {
	f := newPhotoFixture(t)
	f.must(f.db.Model(&user.User{}).Where("user_id = ?", f.ordinary).Update("created_at", time.Now().AddDate(0, 0, -3)).Error)
	id := f.scanOf(f.ordinary)
	for i := range 21 {
		rec := f.report("user", fmt.Sprintf(`{"scan_id":%d}`, id))
		if want := map[bool]int{true: 201, false: 429}[i < 20]; rec.Code != want {
			t.Fatalf("lần %d: %d %s, muốn %d", i+1, rec.Code, rec.Body, want)
		}
	}
}

func TestPhotoCalls(t *testing.T) {
	f := newPhotoFixture(t)
	dish := fmt.Sprint(f.dish.FoodID)
	put := func(id, body string) *httptest.ResponseRecorder {
		return f.call("admin", "PUT", "/photo-calls/"+id, strings.NewReader(body), "application/json")
	}
	list := func(role string, header ...string) []map[string]any {
		t.Helper()
		return trainingJSON[[]map[string]any](t, f.api(role, "GET", "/photo-calls", nil, "", header...), 200)
	}
	admin := func() []map[string]any {
		t.Helper()
		return trainingJSON[[]map[string]any](t, f.call("admin", "GET", "/photo-calls", nil, ""), 200)
	}
	if got := list("user"); len(got) != 0 {
		t.Fatalf("chưa mở lời kêu gọi nào: %v", got)
	}
	f.send("user", testdb.JPEG(), "food_id", dish) // gửi trước khi mở: không tính
	time.Sleep(5 * time.Millisecond)               // MySQL lưu tới mili giây

	trainingError(t, put(fmt.Sprint(f.doDien.FoodID), `{"target":100}`), 404, "food not found") // nhóm không phải món ăn
	trainingError(t, put("999", `{"target":100}`), 404, "food not found")
	for _, body := range []string{`{}`, `{"target":0}`, `{"target":1001}`} {
		if rec := put(dish, body); rec.Code != 400 {
			t.Fatalf("PUT %s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if rec := f.call("user", "PUT", "/photo-calls/"+dish, strings.NewReader(`{"target":9}`), "application/json"); rec.Code != 403 {
		t.Fatalf("khách mở lời kêu gọi: %d", rec.Code)
	}
	trainingJSON[map[string]any](t, put(dish, `{"target":50}`), 200)
	trainingJSON[map[string]any](t, put(dish, `{"target":4}`), 200) // sửa số ảnh cần, không thêm dòng
	f.must(f.db.Create(&food.FoodTranslation{FoodID: f.dish.FoodID, Lang: "en", Name: "Tofu pudding"}).Error)
	f.must(f.db.Create(&[]food.FoodImage{{FoodID: f.dish.FoodID, URL: "http://img.test/phu.jpg", SortOrder: 0},
		{FoodID: f.dish.FoodID, URL: "http://img.test/bia.jpg", IsCover: true, SortOrder: 1}}).Error)
	got := list("user")
	if len(got) != 1 || got[0]["food_id"] != float64(f.dish.FoodID) || got[0]["food_name"] != "Tàu hũ" || got[0]["label"] != "tau_hu" ||
		got[0]["image_url"] != "http://img.test/bia.jpg" || got[0]["target"] != 4.0 || got[0]["received"] != 0.0 || got[0]["mine"] != 0.0 {
		t.Fatalf("vừa mở: %v", got)
	}
	if en := list("user", "Accept-Language", "en"); en[0]["food_name"] != "Tofu pudding" {
		t.Fatalf("tên tiếng Anh: %v", en)
	}

	// đã nhận + chờ duyệt đều tính, ảnh bị bỏ thì không
	mine, bad := f.send("user", testdb.JPEG(), "food_id", dish), f.send("user", testdb.JPEG(), "food_id", dish)
	f.send("admin", testdb.JPEG(), "food_id", dish)
	f.send("user", testdb.JPEG(), "food_id", fmt.Sprint(f.pho.FoodID))
	trainingJSON[map[string]any](t, f.judge(mine, `{"approve":true}`), 200)
	trainingJSON[map[string]any](t, f.judge(bad, `{"approve":false}`), 200)
	if got := list("user"); got[0]["received"] != 2.0 || got[0]["mine"] != 1.0 {
		t.Fatalf("đếm ảnh: %v", got)
	}
	if got := admin(); len(got) != 1 || got[0]["received"] != 2.0 || got[0]["approved"] != 1.0 || got[0]["target"] != 4.0 {
		t.Fatalf("admin xem: %v", got)
	}

	// đủ ảnh thì khách không thấy nữa, admin vẫn thấy
	trainingJSON[map[string]any](t, put(dish, `{"target":2}`), 200)
	if user, adm := list("user"), admin(); len(user) != 0 || len(adm) != 1 {
		t.Fatalf("đủ ảnh: khách %v, admin %v", user, adm)
	}
	// đóng rồi mở lại: đếm lại từ 0
	for range 2 { // đóng lần nữa không báo lỗi
		if rec := f.call("admin", "DELETE", "/photo-calls/"+dish, nil, ""); rec.Code != 204 {
			t.Fatalf("đóng: %d %s", rec.Code, rec.Body)
		}
	}
	time.Sleep(5 * time.Millisecond)
	trainingJSON[map[string]any](t, put(dish, `{"target":2}`), 200)
	if got := list("user"); len(got) != 1 || got[0]["received"] != 0.0 {
		t.Fatalf("mở lại: %v", got)
	}
	// món đổi thành nhóm không phải món ăn thì gửi ảnh cho nó bị từ chối, nên lời kêu gọi cũng phải ẩn; đổi lại thì hiện lại
	notDish := func(v bool) {
		t.Helper()
		f.must(f.db.Model(&food.Food{}).Where("food_id = ?", f.dish.FoodID).Update("not_dish", v).Error)
	}
	notDish(true)
	if user, adm := list("user"), admin(); len(user) != 0 || len(adm) != 0 {
		t.Fatalf("nhóm không phải món ăn: khách %v, admin %v", user, adm)
	}
	notDish(false)
	if user, adm := list("user"), admin(); len(user) != 1 || len(adm) != 1 {
		t.Fatalf("đổi lại thành món: khách %v, admin %v", user, adm)
	}
	// món bị xoá thì lời kêu gọi của nó không hiện nữa
	f.must(f.db.Delete(&food.Food{}, f.dish.FoodID).Error)
	if user, adm := list("user"), admin(); len(user) != 0 || len(adm) != 0 {
		t.Fatalf("món đã xoá: khách %v, admin %v", user, adm)
	}
	if rec := f.api("", "GET", "/photo-calls", nil, ""); rec.Code != 401 {
		t.Fatalf("chưa đăng nhập: %d", rec.Code)
	}
}
