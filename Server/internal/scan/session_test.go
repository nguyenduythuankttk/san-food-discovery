package scan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/storage"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/testdb"
)

func top(pairs ...any) []aiclient.Prediction {
	var out []aiclient.Prediction
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, aiclient.Prediction{Label: pairs[i].(string), Confidence: pairs[i+1].(float64)})
	}
	return out
}

// Cùng các ca với AI/ai-service/test_decision.py (bỏ ca reset_frames, xem decider). Đổi quy tắc thì sửa cả 2 bên.
func TestDeciderMatchesDecisionPy(t *testing.T) {
	pho, bun, low := top("Pho", 0.9, "Bun", 0.1), top("Bun", 0.8, "Pho", 0.2), top("Pho", 0.4, "Bun", 0.35)
	feed := func(d *decider, tp []aiclient.Prediction, n int) (streak int, res []aiclient.Prediction) {
		for i := 0; i < n; i++ {
			if streak, res = d.update(tp); res != nil && i < n-1 {
				t.Fatalf("chot som o khung %d", i+1)
			}
		}
		return
	}

	d := &decider{threshold: 0.6, confirmFrames: 6}
	if s, res := feed(d, pho, 5); s != 5 || res != nil {
		t.Fatalf("5 khung: streak %d res %v", s, res)
	}
	s, res := d.update(top("Pho", 0.6, "Banh mi", 0.3, "Bun", 0.1)) // khung 6 -> chốt
	if s != 6 || res == nil || res[0].Label != "Pho" || math.Abs(res[0].Confidence-(0.9*5+0.6)/6) > 1e-9 || len(res) != 3 {
		t.Fatalf("chot: %d %v", s, res)
	}
	if res[2].Label != "Banh mi" || math.Abs(res[2].Confidence-0.3/6) > 1e-9 { // món chỉ có ở 1 khung tính 0 ở 5 khung kia
		t.Fatalf("trung binh banh mi: %v", res)
	}

	// 1 khung dưới ngưỡng giữa chừng: đếm lại từ đầu
	d = &decider{threshold: 0.6, confirmFrames: 6}
	feed(d, pho, 5)
	if s, _ := d.update(low); s != 0 {
		t.Fatalf("duoi nguong: streak %d", s)
	}
	if _, res := feed(d, pho, 6); res == nil {
		t.Fatal("6 khung moi phai chot")
	}

	// đổi món: món mới đủ 6 khung mới chốt, kết quả chỉ tính khung của món mới
	d = &decider{threshold: 0.6, confirmFrames: 6}
	feed(d, pho, 3)
	_, res = feed(d, bun, 6)
	if res == nil || res[0].Label != "Bun" || math.Abs(res[0].Confidence-0.8) > 1e-9 || math.Abs(res[1].Confidence-0.2) > 1e-9 {
		t.Fatalf("doi mon: %v", res)
	}
	// AI không trả gì: coi như dưới ngưỡng
	if s, res := d.update(nil); s != 0 || res != nil {
		t.Fatalf("rong: %d %v", s, res)
	}
}

type sessionEnv struct {
	t            *testing.T
	r            *gin.Engine
	s            *Sessions
	clock        time.Time
	reply        atomic.Value // JSON predictions AI giả trả cho khung kế tiếp
	modelVersion atomic.Int32
	aiCalls      atomic.Int32
	camSeen      atomic.Int32 // số khung camera AI giả nhận từ lần reset cuối
}

func newSessionEnv(t *testing.T) (*sessionEnv, *device.Service) {
	t.Helper()
	env := &sessionEnv{t: t, clock: time.Date(2026, 11, 15, 10, 0, 0, 0, time.Local)}
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.aiCalls.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Path, "/reset"):
			env.camSeen.Store(0)
			fmt.Fprint(w, `{"status":"reset"}`)
		case strings.HasPrefix(r.URL.Path, "/frames/"):
			// như decision.py khi món nằm yên dưới camera: chốt đúng 1 lần ở khung thứ 5, sau đó chỉ "confirmed"
			n := env.camSeen.Add(1)
			fmt.Fprintf(w, `{"model_version":3,"threshold":0.75,"status":"confirmed","streak":%d,"just_confirmed":%t,"top":%s,"result":%s}`, n, n == 5, phoHigh, phoHigh)
		default:
			if v := env.modelVersion.Load(); v > 0 {
				fmt.Fprintf(w, `{"predictions":%s,"threshold":0.7,"model_version":%d}`, env.reply.Load(), v)
			} else {
				fmt.Fprintf(w, `{"predictions":%s}`, env.reply.Load())
			}
		}
	}))
	t.Cleanup(ai.Close)
	db := newTestDB(t)
	if err := db.AutoMigrate(&device.Device{}); err != nil {
		t.Fatal(err)
	}
	local, err := storage.NewLocal(t.TempDir(), "http://img")
	if err != nil {
		t.Fatal(err)
	}
	devices := device.NewService(device.NewRepository(db))
	svc := NewService(NewRepository(db), food.NewRepository(db), aiclient.New(ai.URL), 0.6)
	env.s = NewSessions(NewHandler(svc, upload.New(local)), devices, 5)
	env.s.now = func() time.Time { return env.clock }

	gin.SetMode(gin.TestMode)
	env.r = gin.New()
	// user lấy từ header X-User (thay JWT), thiết bị từ X-Device (thay X-Device-Key)
	env.r.Use(func(c *gin.Context) {
		if u, err := uuid.Parse(c.GetHeader("X-User")); err == nil {
			c.Set(middleware.ContextUserID, u)
		}
		if role := c.GetHeader("X-Role"); role != "" {
			c.Set(middleware.ContextRole, role)
		}
		var id uint
		fmt.Sscan(c.GetHeader("X-Device"), &id)
		c.Set(device.ContextDeviceID, id)
	})
	env.r.POST("/scan-sessions", env.s.Open)
	env.r.POST("/scan-sessions/:id/frames", env.s.Frame)
	env.r.POST("/devices/scan-start", env.s.DeviceStart)
	env.r.GET("/devices/me/latest", env.s.DeviceLatestMe)
	env.r.GET("/devices/:id/latest", env.s.DeviceLatest)
	return env, devices
}

func (e *sessionEnv) do(method, path string, user uuid.UUID, deviceID uint, body *bytes.Buffer, ctype string) (int, map[string]any) {
	e.t.Helper()
	if body == nil {
		body = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("X-User", user.String())
	req.Header.Set("X-Device", fmt.Sprint(deviceID))
	rec := httptest.NewRecorder()
	e.r.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *sessionEnv) frame(id string, user uuid.UUID, reply string) (int, map[string]any) {
	e.t.Helper()
	e.reply.Store(reply)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("file", "frame.jpg")
	part.Write(testdb.JPEG())
	w.Close()
	return e.do("POST", "/scan-sessions/"+id+"/frames", user, 0, &body, w.FormDataContentType())
}

func (e *sessionEnv) open(user uuid.UUID) string {
	e.t.Helper()
	code, got := e.do("POST", "/scan-sessions", user, 0, nil, "")
	if code != 201 || got["status"] != "scanning" || got["fps"] != 2.0 || got["confirm_frames"] != 5.0 ||
		got["threshold"] != 0.6 || got["timeout_s"] != 10.0 || got["expires_at"] == nil {
		e.t.Fatalf("mo phien: %d %v", code, got)
	}
	return got["session_id"].(string)
}

const (
	phoHigh = `[{"label":"pho","confidence":0.9},{"label":"bun_bo_hue","confidence":0.05}]`
	phoLow  = `[{"label":"pho","confidence":0.4},{"label":"bun_bo_hue","confidence":0.3}]`
)

// HOP-DONG-API.md mục 2: streak tăng 1 -> 5 rồi confirmed + scan (source Phone); khung sau đó 409.
func TestPhoneSessionConfirms(t *testing.T) {
	env, _ := newSessionEnv(t)
	me, other := uuid.New(), uuid.New()
	id := env.open(me)

	if code, got := env.frame(id, me, phoLow); code != 200 || got["status"] != "scanning" || got["streak"] != 0.0 ||
		got["top"].(map[string]any)["food_name"] != "Phở" || got["scan"] != nil {
		t.Fatalf("khung duoi nguong: %d %v", code, got)
	}
	for i := 1; i < 5; i++ {
		env.clock = env.clock.Add(500 * time.Millisecond)
		if code, got := env.frame(id, me, phoHigh); code != 200 || got["status"] != "scanning" || got["streak"] != float64(i) || got["scan"] != nil {
			t.Fatalf("khung %d: %d %v", i, code, got)
		}
	}
	code, got := env.frame(id, me, phoHigh)
	sc, _ := got["scan"].(map[string]any)
	if code != 200 || got["status"] != "confirmed" || got["streak"] != 5.0 || sc == nil || sc["source"] != "Phone" ||
		sc["frames_confirmed"] != 5.0 || sc["recognized"] != true || sc["user_id"] != me.String() {
		t.Fatalf("chot: %d %v", code, got)
	}
	if res := sc["results"].([]any); res[0].(map[string]any)["food_name"] != "Phở" || math.Abs(res[0].(map[string]any)["confidence"].(float64)-0.9) > 1e-9 {
		t.Fatalf("ket qua trung binh: %v", res)
	}
	calls := env.aiCalls.Load()
	if code, got := env.frame(id, me, phoHigh); code != 409 || got["error"] != "scan session finished" || env.aiCalls.Load() != calls {
		t.Fatalf("sau khi chot: %d %v", code, got)
	}
	// phiên của người khác, mã lạ: 404
	if code, got := env.frame(id, other, phoHigh); code != 404 || got["error"] != "scan session not found" {
		t.Fatalf("nguoi khac: %d %v", code, got)
	}
	if code, _ := env.frame("khong-co", me, phoHigh); code != 404 {
		t.Fatalf("ma la: %d", code)
	}
	var n int64
	env.s.h.svc.repo.db.Model(&Scan{}).Count(&n)
	if n != 1 {
		t.Fatalf("luu %d scan, want 1", n)
	}
}

func TestPhoneFrameWindowUsesOneModel(t *testing.T) {
	env, _ := newSessionEnv(t)
	me := uuid.New()
	id := env.open(me) // AI chưa gửi ngưỡng lần nào: AI_MIN_CONFIDENCE 0,6
	if _, got := env.frame(id, me, phoLow); got["threshold"] != 0.6 {
		t.Fatalf("AI cũ không gửi ngưỡng: %v", got)
	}
	env.modelVersion.Store(1)
	// 0,65 đạt 0,6 nhưng dưới ngưỡng 0,7 của model: khung trả đúng ngưỡng AI vừa gửi (live test: v2 dùng 0,4, app ghi 0,6)
	if code, got := env.frame(id, me, `[{"label":"pho","confidence":0.65}]`); code != 200 || got["streak"] != 0.0 || got["threshold"] != 0.7 {
		t.Fatalf("khung dưới ngưỡng: %v", got)
	}
	if _, got := env.frame(id, me, phoHigh); got["streak"] != 1.0 {
		t.Fatalf("khung v1: %v", got)
	}
	env.modelVersion.Store(2)
	for i := 1; i <= 5; i++ {
		code, got := env.frame(id, me, phoHigh)
		if code != 200 || got["streak"] != float64(i) {
			t.Fatalf("khung %d v2: %v", i, got)
		}
		if i == 5 {
			sc, ok := got["scan"].(map[string]any)
			if !ok || sc["model_version"] != 2.0 || sc["threshold"] != 0.7 {
				t.Fatalf("scan v2: %v", got)
			}
		}
	}
	// phiên mới báo ngưỡng AI gửi gần nhất, không phải AI_MIN_CONFIDENCE
	if code, got := env.do("POST", "/scan-sessions", me, 0, nil, ""); code != 201 || got["threshold"] != 0.7 {
		t.Fatalf("mở phiên sau khi AI gửi ngưỡng: %d %v", code, got)
	}
}

// Mỗi người 1 phiên: mở phiên mới thì phiên cũ của người đó bị huỷ (404); phiên của người khác vẫn chạy.
func TestPhoneSessionNewCancelsOld(t *testing.T) {
	env, _ := newSessionEnv(t)
	me, other := uuid.New(), uuid.New()
	old, others := env.open(me), env.open(other)
	cur := env.open(me)
	if code, got := env.frame(old, me, phoHigh); code != 404 || got["error"] != "scan session not found" {
		t.Fatalf("phien cu: %d %v", code, got)
	}
	if code, got := env.frame(cur, me, phoHigh); code != 200 || got["streak"] != 1.0 {
		t.Fatalf("phien moi: %d %v", code, got)
	}
	if code, got := env.frame(others, other, phoHigh); code != 200 || got["streak"] != 1.0 {
		t.Fatalf("phien nguoi khac: %d %v", code, got)
	}
}

// C6-1: kiosk tắt camera giữa 2 lượt nên AI không thấy món bị nhấc ra. scan-start phải xoá trạng thái chốt của máy ở AI,
// không thì lượt 2 cùng món không bao giờ "vừa chốt" -> không có scan -> hết 8 giây kiosk hiện "Chưa rõ".
func TestDeviceRescanSameFood(t *testing.T) {
	env, devices := newSessionEnv(t)
	env.s.now = time.Now // scan lưu created_at theo giờ thật
	owner := uuid.New()
	created, err := devices.Create(owner, &device.CreateRequest{Name: "Kiosk"})
	if err != nil {
		t.Fatal(err)
	}
	dev := created.DeviceID
	env.r.POST("/devices/frames", env.s.h.UploadFrame)
	jpeg := testdb.JPEG()
	var ids []any
	for luot := 1; luot <= 2; luot++ {
		time.Sleep(5 * time.Millisecond) // scan lượt trước nằm hẳn trước lúc bấm "Quét" lượt này
		if code, got := env.do("POST", "/devices/scan-start", uuid.Nil, dev, nil, ""); code != 200 || got["timeout_s"] != 10.0 {
			t.Fatalf("luot %d scan-start: %d %v", luot, code, got)
		}
		var got map[string]any
		for i := 0; i < 5; i++ {
			_, got = env.do("POST", "/devices/frames", owner, dev, bytes.NewBuffer(jpeg), "image/jpeg")
		}
		_, latest := env.do("GET", "/devices/me/latest", uuid.Nil, dev, nil, "")
		sc, _ := latest["scan"].(map[string]any)
		if got["scan_id"] == nil || latest["status"] != "confirmed" || sc == nil || sc["scan_id"] != got["scan_id"] || sc["threshold"] != 0.75 || sc["model_version"] != 3.0 {
			t.Fatalf("luot %d: khung thu 5 %v, me/latest %v", luot, got, latest)
		}
		ids = append(ids, got["scan_id"])
	}
	if ids[0] == ids[1] {
		t.Fatalf("luot 2 khong tao scan moi: %v", ids)
	}
}

// Người dùng 19/11: lượt quét kiosk không vào lịch sử ai (kể cả chủ máy). Kiosk hiện QR "san://scan/<mã>" (me/latest
// trả qr_content, chỉ cho máy); ai quét bằng app thì scan vào lịch sử người đó, 1 mã 1 người, mã hết hạn sau 10 phút.
func TestKioskScanClaimedByQR(t *testing.T) {
	env, devices := newSessionEnv(t)
	env.s.now = time.Now // scan lưu created_at theo giờ thật
	owner, alice, bob := uuid.New(), uuid.New(), uuid.New()
	created, err := devices.Create(owner, &device.CreateRequest{Name: "Kiosk"})
	if err != nil {
		t.Fatal(err)
	}
	dev := created.DeviceID
	env.r.POST("/devices/frames", env.s.h.UploadFrame)
	env.r.GET("/scans", env.s.h.List)
	env.r.POST("/scans/claim", env.s.h.Claim)
	jpeg := testdb.JPEG()
	env.do("POST", "/devices/scan-start", uuid.Nil, dev, nil, "")
	var frame map[string]any
	for i := 0; i < 5; i++ {
		_, frame = env.do("POST", "/devices/frames", owner, dev, bytes.NewBuffer(jpeg), "image/jpeg")
	}
	_, latest := env.do("GET", "/devices/me/latest", uuid.Nil, dev, nil, "")
	qr, _ := latest["qr_content"].(string)
	if sc, _ := latest["scan"].(map[string]any); latest["status"] != "confirmed" || sc == nil || sc["scan_id"] != frame["scan_id"] ||
		sc["user_id"] != nil || !strings.HasPrefix(qr, ClaimQRPrefix) || len(qr) != len(ClaimQRPrefix)+14 {
		t.Fatalf("me/latest sau khi chot: %v", latest)
	}
	// chủ máy / admin xem trên web thấy kết quả nhưng không nhận được mã
	if _, got := env.do("GET", fmt.Sprintf("/devices/%d/latest", dev), owner, 0, nil, ""); got["status"] != "confirmed" || got["qr_content"] != nil {
		t.Fatalf("chu may xem: %v", got)
	}
	history := func(u uuid.UUID) any { _, got := env.do("GET", "/scans", u, 0, nil, ""); return got["total"] }
	if history(owner) != 0.0 || history(alice) != 0.0 {
		t.Fatalf("chua ai nhan ma da vao lich su: chu %v, alice %v", history(owner), history(alice))
	}
	claim := func(u uuid.UUID, code string) (int, map[string]any) {
		return env.do("POST", "/scans/claim", u, 0, bytes.NewBufferString(`{"code":"`+code+`"}`), "application/json")
	}
	if code, got := claim(alice, qr); code != 200 || got["scan_id"] != frame["scan_id"] || got["user_id"] != alice.String() ||
		got["recognized"] != true || history(alice) != 1.0 {
		t.Fatalf("alice nhan: %d %v", code, got)
	}
	if code, _ := claim(alice, strings.TrimPrefix(qr, ClaimQRPrefix)); code != 200 { // quét lại / chỉ gửi mã: vẫn của mình
		t.Fatalf("alice quet lai: %d", code)
	}
	if code, got := claim(bob, qr); code != 409 || got["error"] != "scan already claimed" || history(bob) != 0.0 || history(owner) != 0.0 {
		t.Fatalf("bob quet ma da co nguoi nhan: %d %v", code, got)
	}
	if _, got := env.do("GET", "/devices/me/latest", uuid.Nil, dev, nil, ""); got["status"] != "confirmed" || got["qr_content"] != nil {
		t.Fatalf("me/latest sau khi da co nguoi nhan van tra ma: %v", got)
	}
	// máy và chủ máy không được biết ai vừa nhận: GET /users/:id đổi mã này ra tên và ảnh
	_, atKiosk := env.do("GET", "/devices/me/latest", uuid.Nil, dev, nil, "")
	_, atWeb := env.do("GET", fmt.Sprintf("/devices/%d/latest", dev), owner, 0, nil, "")
	for _, got := range []map[string]any{atKiosk, atWeb} {
		if sc := got["scan"].(map[string]any); sc["user_id"] != nil {
			t.Errorf("may quet biet nguoi nhan: %v", sc["user_id"])
		}
	}
	// mã sai, mã quá 10 phút: 404; thiếu mã: 400
	old := "MaCu_123456789"
	if err := env.s.h.svc.repo.db.Create(&Scan{DeviceID: &dev, ImageURL: "http://img/2.jpg", Source: ESP32, ClaimCode: &old,
		CreatedAt: time.Now().Add(-11 * time.Minute)}).Error; err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"khong-co-ma", old} {
		if got, res := claim(bob, code); got != 404 || res["error"] != "invalid or expired claim code" {
			t.Fatalf("ma %q: %d %v", code, got, res)
		}
	}
	if code, _ := env.do("POST", "/scans/claim", bob, 0, bytes.NewBufferString(`{}`), "application/json"); code != 400 {
		t.Fatalf("thieu ma: %d", code)
	}
}

// Quá timeout_s chưa chốt -> not_recognized, không lưu scan; sau expires_at -> 404.
func TestPhoneSessionTimesOut(t *testing.T) {
	env, _ := newSessionEnv(t)
	me := uuid.New()
	id := env.open(me)
	start := env.clock
	for i := 0; i < 3; i++ {
		env.clock = env.clock.Add(2 * time.Second)
		if code, got := env.frame(id, me, phoLow); code != 200 || got["status"] != "scanning" {
			t.Fatalf("khung %d: %d %v", i, code, got)
		}
	}
	env.clock = start.Add(sessionTimeout + time.Second)
	calls := env.aiCalls.Load()
	if code, got := env.frame(id, me, phoHigh); code != 200 || got["status"] != "not_recognized" || got["scan"] != nil || got["threshold"] != 0.6 || env.aiCalls.Load() != calls {
		t.Fatalf("het gio: %d %v", code, got)
	}
	if code, _ := env.frame(id, me, phoHigh); code != 409 {
		t.Fatalf("sau not_recognized: %d", code)
	}
	env.clock = start.Add(31 * time.Second)
	if code, _ := env.frame(id, me, phoHigh); code != 404 {
		t.Fatalf("het han: %d", code)
	}
	var n int64
	env.s.h.svc.repo.db.Model(&Scan{}).Count(&n)
	if n != 0 {
		t.Fatalf("luu %d scan, want 0", n)
	}
}

// suggestions khi hết giờ: "Phở 0.40, Bún bò Huế 0.30"
func suggested(got map[string]any) string {
	list, ok := got["suggestions"].([]any)
	if !ok {
		return fmt.Sprintf("không phải danh sách: %v", got["suggestions"])
	}
	var names []string
	for _, v := range list {
		x := v.(map[string]any)
		if x["food_id"].(float64) <= 0 {
			names = append(names, "thiếu food_id")
		}
		names = append(names, fmt.Sprintf("%s %.2f", x["food_name"], x["confidence"]))
	}
	return strings.Join(names, ", ")
}

// Hết giờ mà chưa chốt được: trả các món AI nghi nhất (trung bình mọi khung của lượt quét) để app hỏi khách.
func TestPhoneSessionTimeoutSuggestsDishes(t *testing.T) {
	const huTieu = `[{"label":"hu_tieu","confidence":0.5},{"label":"pho","confidence":0.2}]`
	for _, tc := range []struct {
		name   string
		frames []string // AI trả gì ở từng khung
		want   string
	}{
		{"trung bình mọi khung, không phải khung cuối", []string{phoLow, phoLow, huTieu}, "Phở 0.33, Bún bò Huế 0.20, Hủ tiếu 0.17"},
		{"tối đa 3 món", []string{`[{"label":"pho","confidence":0.3},{"label":"hu_tieu","confidence":0.25},{"label":"cao_lau","confidence":0.2},{"label":"bun_bo_hue","confidence":0.15}]`},
			"Phở 0.30, Hủ tiếu 0.25, Cao lầu 0.20"},
		{"bỏ nhóm không phải món ăn", []string{`[{"label":"pho","confidence":0.4},{"label":"dien_tu","confidence":0.3},{"label":"hu_tieu","confidence":0.2}]`}, "Phở 0.40, Hủ tiếu 0.20"},
		{"AI nghĩ là đồ vật: không gợi ý món", []string{electronicsHigh, electronicsHigh, phoLow}, ""},
		{"bỏ nhãn chưa có trong danh mục", []string{`[{"label":"mon_la","confidence":0.5},{"label":"pho","confidence":0.3}]`}, "Phở 0.30"},
		{"bỏ món chỉ loé lên", []string{`[{"label":"pho","confidence":0.7},{"label":"hu_tieu","confidence":0.01}]`}, "Phở 0.70"},
		{"hai nhãn của cùng 1 món chỉ hiện 1 lần", []string{`[{"label":"pho","confidence":0.4},{"label":"Pho","confidence":0.3}]`}, "Phở 0.40"},
		{"chưa có khung nào", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _ := newSessionEnv(t)
			db := env.s.h.svc.repo.db
			addFood(t, db, food.Food{Name: "Hủ tiếu", Label: "hu_tieu"})
			addFood(t, db, food.Food{Name: "Cao lầu", Label: "cao_lau"})
			addFood(t, db, food.Food{Name: "Đồ điện tử", Label: "dien_tu", NotDish: true})
			me := uuid.New()
			id := env.open(me)
			start := env.clock
			for i, reply := range tc.frames {
				env.clock = env.clock.Add(time.Second)
				code, got := env.frame(id, me, reply)
				if _, has := got["suggestions"]; code != 200 || got["status"] != SessionScanning || has {
					t.Fatalf("khung %d: %d %v", i+1, code, got)
				}
			}
			env.clock = start.Add(sessionTimeout + time.Second)
			code, got := env.frame(id, me, phoHigh) // khung sau giờ hết hạn không gửi AI, không được tính
			if code != 200 || got["status"] != SessionNotRecognized || suggested(got) != tc.want {
				t.Fatalf("hết giờ: %d %v\ngợi ý %q, muốn %q", code, got["status"], suggested(got), tc.want)
			}
		})
	}
}

// Món gợi ý kèm tên 3 thứ tiếng như món đã chốt: khách Nhật thấy tên soạn sẵn, app khỏi dịch máy. Thiếu bản dịch thì lùi về tiếng Việt.
func TestPhoneSessionSuggestionsCarryNames(t *testing.T) {
	env, _ := newSessionEnv(t)
	addFood(t, env.s.h.svc.repo.db, food.Food{Name: "Hủ tiếu", Label: "hu_tieu", Translations: []food.FoodTranslation{{Lang: "ja", Name: "フーティウ", Reviewed: true}}})
	me := uuid.New()
	id := env.open(me)
	start := env.clock
	env.frame(id, me, `[{"label":"hu_tieu","confidence":0.5}]`)
	env.clock = start.Add(sessionTimeout + time.Second)
	_, got := env.frame(id, me, phoHigh)
	list, _ := got["suggestions"].([]any)
	if len(list) != 1 {
		t.Fatalf("gợi ý: %v", got["suggestions"])
	}
	dish := list[0].(map[string]any)
	names, _ := dish["names"].(map[string]any)
	if dish["label"] != "hu_tieu" || dish["food_name"] != "Hủ tiếu" || names["ja"] != "フーティウ" || names["en"] != "Hủ tiếu" {
		t.Fatalf("tên món gợi ý: %v", dish)
	}
}

// Đổi model giữa lượt quét: chỉ gợi ý theo các khung của model đang chạy, như lúc chốt món.
func TestPhoneSessionSuggestsFromCurrentModel(t *testing.T) {
	env, _ := newSessionEnv(t)
	me := uuid.New()
	id := env.open(me)
	start := env.clock
	env.frame(id, me, phoLow)
	env.modelVersion.Store(2)
	env.frame(id, me, `[{"label":"bun_bo_hue","confidence":0.5}]`)
	env.clock = start.Add(sessionTimeout + time.Second)
	if _, got := env.frame(id, me, phoHigh); suggested(got) != "Bún bò Huế 0.50" {
		t.Fatalf("gợi ý %q", suggested(got))
	}
}

// HOP-DONG-API.md mục 3, 5: idle -> bấm Quét -> scanning -> có scan của thiết bị trong 8 giây -> confirmed;
// lần bấm sau không có scan -> not_recognized. App (JWT) chỉ xem được thiết bị của mình.
func TestDeviceScanStartAndLatest(t *testing.T) {
	env, devices := newSessionEnv(t)
	owner, stranger := uuid.New(), uuid.New()
	created, err := devices.Create(owner, &device.CreateRequest{Name: "May quet"})
	if err != nil {
		t.Fatal(err)
	}
	dev := created.DeviceID
	latest := func() (int, map[string]any) { return env.do("GET", "/devices/me/latest", uuid.Nil, dev, nil, "") }

	if code, got := latest(); code != 200 || got["status"] != "idle" || got["scan"] != nil || got["started_at"] != nil {
		t.Fatalf("chua bam: %d %v", code, got)
	}
	start := env.clock
	if code, got := env.do("POST", "/devices/scan-start", uuid.Nil, dev, nil, ""); code != 200 || got["status"] != "scanning" || got["timeout_s"] != 10.0 {
		t.Fatalf("scan-start: %d %v", code, got)
	}
	env.clock = start.Add(time.Second)
	if code, got := latest(); code != 200 || got["status"] != "scanning" {
		t.Fatalf("dang quet: %d %v", code, got)
	}
	// N7: streak của lần quét này (khung gửi trước lúc bấm "Quét" không tính), kèm timeout_s, confirm_frames
	env.s.h.streaks.Store(dev, frameStreak{n: 4, at: start.Add(-time.Second)})
	if _, got := latest(); got["streak"] != 0.0 || got["confirm_frames"] != 5.0 || got["timeout_s"] != 10.0 {
		t.Fatalf("streak cu: %v", got)
	}
	env.s.h.streaks.Store(dev, frameStreak{n: 3, at: start.Add(500 * time.Millisecond)})
	if _, got := latest(); got["streak"] != 3.0 {
		t.Fatalf("streak: %v", got)
	}
	db := env.s.h.svc.repo.db
	sc := Scan{UserID: &owner, DeviceID: &dev, ImageURL: "http://img/1.jpg", Source: ESP32, CreatedAt: start.Add(2 * time.Second),
		ScanResults: []ScanResult{{Rank: 1, FoodID: 1, Confidence: 0.93}}}
	if err := db.Create(&sc).Error; err != nil {
		t.Fatal(err)
	}
	env.clock = start.Add(20 * time.Second) // đã quá sessionTimeout nhưng scan tới trong hạn -> vẫn confirmed
	code, got := latest()
	if s, _ := got["scan"].(map[string]any); code != 200 || got["status"] != "confirmed" || s == nil || s["scan_id"] != float64(sc.ScanID) ||
		s["recognized"] != true || s["results"].([]any)[0].(map[string]any)["food_name"] != "Phở" {
		t.Fatalf("da chot: %d %v", code, got)
	}
	// app: chủ xem được, người ngoài 404
	if code, got := env.do("GET", fmt.Sprintf("/devices/%d/latest", dev), owner, 0, nil, ""); code != 200 || got["status"] != "confirmed" {
		t.Fatalf("app chu: %d %v", code, got)
	}
	if code, _ := env.do("GET", fmt.Sprintf("/devices/%d/latest", dev), stranger, 0, nil, ""); code != 404 {
		t.Fatalf("app nguoi ngoai: %d", code)
	}
	// N7: admin (màn kiosk lớn trên web) xem được máy của người khác; máy không tồn tại vẫn 404
	asAdmin := func(id uint) int {
		req := httptest.NewRequest("GET", fmt.Sprintf("/devices/%d/latest", id), nil)
		req.Header.Set("X-User", stranger.String())
		req.Header.Set("X-Role", "admin")
		rec := httptest.NewRecorder()
		env.r.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := asAdmin(dev); code != 200 {
		t.Fatalf("admin: %d", code)
	}
	if code := asAdmin(dev + 99); code != 404 {
		t.Fatalf("admin, may khong co: %d", code)
	}

	// bấm lại: scan cũ không tính; quá sessionTimeout không có scan mới -> not_recognized
	env.do("POST", "/devices/scan-start", uuid.Nil, dev, nil, "")
	if _, got := latest(); got["status"] != "scanning" {
		t.Fatalf("bam lai: %v", got)
	}
	env.clock = env.clock.Add(sessionTimeout + time.Second)
	if _, got := latest(); got["status"] != "not_recognized" || got["scan"] != nil {
		t.Fatalf("het gio: %v", got)
	}
}

// Khung không phải ảnh: 415 như POST /scans, không gửi AI, phiên còn nguyên (SV-SCAN-073).
// Body vượt 5MB + phần multipart: 413 như ảnh vừa quá 5MB, ở cả khung phiên quét lẫn POST /scans (SV-SCAN-006).
func TestFrameAndUploadRejectNonImageAndHugeBody(t *testing.T) {
	env, _ := newSessionEnv(t)
	env.r.POST("/scans", env.s.h.Upload)
	me := uuid.New()
	id := env.open(me)
	send := func(path, field string, data []byte) (int, map[string]any) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, _ := w.CreateFormFile(field, "anh.jpg")
		part.Write(data)
		w.Close()
		return env.do("POST", path, me, 0, &body, w.FormDataContentType())
	}
	calls := env.aiCalls.Load()
	if code, got := send("/scan-sessions/"+id+"/frames", "file", []byte("hello")); code != 415 || got["error"] != "only jpeg, png, webp are allowed" || env.aiCalls.Load() != calls {
		t.Fatalf("khung gia: %d %v", code, got)
	}
	huge := make([]byte, MaxImageSize+128<<10)
	for _, tc := range []struct{ path, field string }{{"/scan-sessions/" + id + "/frames", "file"}, {"/scans", "image"}} {
		if code, got := send(tc.path, tc.field, huge); code != 413 || got["error"] != "image too large (max 5MB)" {
			t.Fatalf("%s qua lon: %d %v", tc.path, code, got)
		}
	}
	if code, got := env.frame(id, me, phoHigh); code != 200 || got["status"] != "scanning" || got["streak"] != 1.0 {
		t.Fatalf("khung that sau do: %d %v", code, got)
	}
}
