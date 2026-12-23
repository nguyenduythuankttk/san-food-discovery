package translation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

type providerFunc func(context.Context, string, string, string) (string, error)

func (f providerFunc) Translate(ctx context.Context, source, target, text string) (string, error) {
	return f(ctx, source, target, text)
}

// Exercise actual HTTP request/response encoding without opening a port.
type handlerTransport struct{ handler http.Handler }

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, req)
	return w.Result(), nil
}
func testClient(handler http.HandlerFunc) *http.Client {
	return &http.Client{Transport: handlerTransport{handler}}
}

func TestSplitUTF8AndPreserveText(t *testing.T) {
	for _, input := range []string{strings.Repeat("Phở bò rất ngon.\n", 100), strings.Repeat("こんにちは世界", 200), strings.Repeat("é", 600), "  " + strings.Repeat("Món ăn ", 100)} {
		chunks := splitText(input, 500)
		if strings.Join(chunks, "") != input {
			t.Fatal("split changed original")
		}
		for _, chunk := range chunks {
			if len(chunk) > 500 || !utf8.ValidString(chunk) {
				t.Fatalf("invalid chunk: %d bytes", len(chunk))
			}
		}
	}
}

func TestRequestLimitsAndLocale(t *testing.T) {
	r := Request{"vi", "zh-Hant-TW", []string{"Đăng nhập"}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, request := range []Request{
		{"auto", "en", []string{"a"}}, {"vi", "en|ja", []string{"a"}}, {"vi", "en", nil},
		{"vi", "en", make([]string, 13)}, {"vi", "en", []string{strings.Repeat("a", 6001)}},
		{"vi", "en", []string{strings.Repeat("a", 6000), strings.Repeat("a", 6000), strings.Repeat("a", 6000), strings.Repeat("a", 6000), "a"}},
	} {
		if request.Validate() == nil {
			t.Fatalf("accepted invalid request: %.100v", request)
		}
	}
}

func TestServiceOrderingCacheFailuresAndLanguageIsolation(t *testing.T) {
	var calls atomic.Int32
	s := NewService(providerFunc(func(_ context.Context, source, target, text string) (string, error) {
		calls.Add(1)
		if text == "failure" {
			return "", errors.New("quota")
		}
		return target + ":" + text, nil
	}))
	r := Request{"vi", "en", []string{"second", "first", "failure", "second"}}
	out := s.Translate(context.Background(), "", r)
	if *out[0] != "en:second" || *out[1] != "en:first" || out[2] != nil || *out[3] != "en:second" {
		t.Fatalf("bad output %v", out)
	}
	if calls.Load() != 3 {
		t.Fatalf("duplicate request was not deduplicated: %d", calls.Load())
	}
	s.Translate(context.Background(), "", r)
	if calls.Load() != 4 {
		t.Fatalf("success was not cached or failure was cached: %d", calls.Load())
	}
	s.Translate(context.Background(), "", Request{"vi", "ja", []string{"first"}})
	if calls.Load() != 5 {
		t.Fatal("cache leaked another target language")
	}
}

func TestServiceBoundsCacheAndDoesNotCacheOriginal(t *testing.T) {
	var calls atomic.Int32
	s := NewService(providerFunc(func(_ context.Context, _, _, text string) (string, error) {
		calls.Add(1)
		if text == "original" {
			return text, nil
		}
		return text + "!", nil
	}))
	s.capacity = 1
	for _, text := range []string{"a", "b", "a", "original", "original"} {
		s.Translate(context.Background(), "", Request{"vi", "en", []string{text}})
	}
	if calls.Load() != 5 || len(s.cache) != 1 {
		t.Fatalf("cache bounds/original: calls %d len %d", calls.Load(), len(s.cache))
	}
}

func TestServiceDeduplicatesConcurrentRequestsAndCancels(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	s := NewService(providerFunc(func(ctx context.Context, _, _, text string) (string, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return "translated", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}))
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out := s.Translate(context.Background(), "", Request{"vi", "en", []string{"same"}})
			if out[0] == nil {
				t.Error("translation missing")
			}
		}()
	}
	<-started
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("got %d requests", calls.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := s.Translate(ctx, "", Request{"vi", "ja", []string{"cancel"}})
	if out[0] != nil {
		t.Fatal("cancelled request returned translation")
	}
}

func TestMyMemorySplitsLongTextAndChecksStatus(t *testing.T) {
	var calls atomic.Int32
	upstream := testClient(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		q := r.URL.Query()
		if q.Get("langpair") != "vi|en" || q.Get("mt") != "1" || len(q.Get("q")) > 500 || !utf8.ValidString(q.Get("q")) {
			t.Errorf("invalid upstream request")
		}
		json.NewEncoder(w).Encode(map[string]any{"responseStatus": 200, "responseData": map[string]string{"translatedText": q.Get("q")}})
	})
	p := NewHTTPProvider("", "", "")
	p.Client = upstream
	text := "  " + strings.Repeat("Món ăn Việt Nam.\n", 100) + " "
	out, err := p.Translate(context.Background(), "vi", "en", text)
	if err != nil || out != text || calls.Load() < 2 {
		t.Fatalf("translation split failed: %v equal=%v calls=%d", err, out == text, calls.Load())
	}

	for _, response := range []string{
		`{"responseStatus":403,"responseData":{"translatedText":"MYMEMORY WARNING: quota"}}`,
		`{"responseStatus":200,"quotaFinished":true,"responseData":{"translatedText":"quota"}}`,
		`{"responseStatus":200,"responseData":{"translatedText":"MYMEMORY WARNING: quota"}}`,
		`{"responseStatus":200,"responseData":{"translatedText":""}}`,
		`invalid json`,
	} {
		t.Run(response, func(t *testing.T) {
			p.Client = testClient(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, response) })
			if _, err := p.Translate(context.Background(), "vi", "en", "hello"); err == nil {
				t.Fatal("provider failure treated as translation")
			}
		})
	}
}

func TestLibrePrimaryAndMyMemoryFallback(t *testing.T) {
	var libreFails atomic.Bool
	var memoryCalls atomic.Int32
	client := testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/translate" {
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			if body["api_key"] != "server-secret" || body["source"] != "vi" || body["format"] != "text" {
				t.Error("bad Libre request")
			}
			if libreFails.Load() {
				w.WriteHeader(429)
				return
			}
			io.WriteString(w, `{"translatedText":"Hello from Libre"}`)
			return
		}
		memoryCalls.Add(1)
		io.WriteString(w, `{"responseStatus":"200","responseData":{"translatedText":"Hello &amp; welcome"}}`)
	})
	p := NewHTTPProvider("https://libre.example.test", "server-secret", "")
	p.Client = client
	out, err := p.Translate(context.Background(), "vi", "en", "Xin chào")
	if err != nil || out != "Hello from Libre" || memoryCalls.Load() != 0 {
		t.Fatalf("Libre primary failed: %q %v", out, err)
	}
	libreFails.Store(true)
	out, err = p.Translate(context.Background(), "vi", "en", "Xin chào")
	if err != nil || out != "Hello & welcome" || memoryCalls.Load() != 1 {
		t.Fatalf("fallback failed: %q %v", out, err)
	}
}

func TestAzurePrimaryThenFallback(t *testing.T) {
	var azureStatus atomic.Int32
	var memoryCalls atomic.Int32
	azureStatus.Store(200)
	p := NewHTTPProvider("", "", "")
	p.AzureKey, p.AzureRegion, p.AzureEndpoint = "azure-secret", "southeastasia", "https://azure.example.test/"
	p.Client = testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "azure.example.test" {
			memoryCalls.Add(1)
			io.WriteString(w, `{"responseStatus":"200","responseData":{"translatedText":"from MyMemory"}}`)
			return
		}
		q := r.URL.Query()
		var body []map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if r.Method != "POST" || r.URL.Path != "/translate" || q.Get("api-version") != "3.0" || q.Get("from") != "vi" || q.Get("to") != "ja" ||
			r.Header.Get("Ocp-Apim-Subscription-Key") != "azure-secret" || r.Header.Get("Ocp-Apim-Subscription-Region") != "southeastasia" ||
			len(body) != 1 || body[0]["Text"] != "Cài đặt ZXQPH0QXZ" {
			t.Errorf("bad Azure request %s %s %v %v", r.Method, r.URL, r.Header, body)
		}
		if code := int(azureStatus.Load()); code != 200 {
			w.WriteHeader(code)
			return
		}
		io.WriteString(w, `[{"translations":[{"text":"設定 ZXQPH0QXZ","to":"ja"}]}]`)
	})
	out, err := p.Translate(context.Background(), "vi-VN", "ja-JP", "Cài đặt ZXQPH0QXZ")
	if err != nil || out != "設定 ZXQPH0QXZ" || memoryCalls.Load() != 0 {
		t.Fatalf("Azure primary failed: %q %v", out, err)
	}
	for _, code := range []int32{401, 403, 429} { // sai key, hết hạn mức F0, quá tải -> MyMemory
		azureStatus.Store(code)
		if out, err := p.Translate(context.Background(), "vi", "ja", "Cài đặt ZXQPH0QXZ"); err != nil || out != "from MyMemory" {
			t.Fatalf("fallback after %d failed: %q %v", code, out, err)
		}
	}
}

func TestGoogleFirstThenAzure(t *testing.T) {
	var googleStatus atomic.Int32
	var azureCalls atomic.Int32
	googleStatus.Store(200)
	p := NewHTTPProvider("", "", "")
	p.GoogleKey, p.AzureKey, p.AzureEndpoint = "google-secret", "azure-secret", "https://azure.example.test"
	p.googleURL = "https://google.example.test/language/translate/v2"
	p.Client = testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "azure.example.test" {
			azureCalls.Add(1)
			io.WriteString(w, `[{"translations":[{"text":"from Azure"}]}]`)
			return
		}
		var body struct {
			Q              []string
			Source, Target string
			Format         string
		}
		json.NewDecoder(r.Body).Decode(&body)
		if r.Method != "POST" || r.Header.Get("X-goog-api-key") != "google-secret" || r.URL.Query().Get("key") != "" ||
			len(body.Q) != 1 || body.Q[0] != "Cài đặt" || body.Source != "vi" || body.Target != "ja" || body.Format != "text" {
			t.Errorf("bad Google request %s %s %+v", r.Method, r.URL, body)
		}
		if code := int(googleStatus.Load()); code != 200 {
			w.WriteHeader(code)
			return
		}
		io.WriteString(w, `{"data":{"translations":[{"translatedText":"設定"}]}}`)
	})
	if out, err := p.Translate(context.Background(), "vi-VN", "ja-JP", "Cài đặt"); err != nil || out != "設定" || azureCalls.Load() != 0 {
		t.Fatalf("Google primary failed: %q %v", out, err)
	}
	for _, code := range []int32{400, 403, 429} { // sai key / chưa bật API, hết hạn mức, quá tải -> Azure
		googleStatus.Store(code)
		if out, err := p.Translate(context.Background(), "vi", "ja", "Cài đặt"); err != nil || out != "from Azure" {
			t.Fatalf("fallback after %d failed: %q %v", code, out, err)
		}
	}
	for in, want := range map[string]string{"vi-VN": "vi", "en-US": "en", "ja-JP": "ja", "zh-TW": "zh-TW", "zh-Hans": "zh-CN", "pt-BR": "pt", "pt-PT": "pt-PT"} {
		if got := googleLanguage(in); got != want {
			t.Errorf("googleLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAzureLanguageCodes(t *testing.T) {
	for in, want := range map[string]string{"vi-VN": "vi", "en-US": "en", "ja-JP": "ja", "zh-TW": "zh-Hant", "zh-CN": "zh-Hans", "pt-BR": "pt", "pt-PT": "pt-pt"} {
		if got := azureLanguage(in); got != want {
			t.Errorf("azureLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHandlerPublicContractValidationAndRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(NewService(providerFunc(func(_ context.Context, _, _, text string) (string, error) {
		if text == "fail" {
			return "", errors.New("failed")
		}
		return "translated " + text, nil
	})))
	r := gin.New()
	r.SetTrustedProxies([]string{"192.0.2.1"}) // địa chỉ người gọi trong httptest
	r.POST("/api/v1/translations", h.Translate)
	forwarded := ""
	call := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/translations", strings.NewReader(body))
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	w := call(`{"source":"vi","target":"en","texts":["a","fail"]}`)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"translations":["translated a",null]}` {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, body := range []string{`{"source":"vi","target":"en","texts":[]}`, `{"source":"vi","target":"en","texts":["a"],"url":"http://internal"}`, `{"source":"vi","target":"en","texts":["a"]} {}`, strings.Repeat(" ", MaxBodyBytes+1)} {
		if w := call(body); w.Code != 400 {
			t.Fatalf("invalid request accepted %d", w.Code)
		}
	}
	h.mu.Lock()
	h.clients["192.0.2.1"] = bucket{0, time.Now()}
	h.mu.Unlock()
	if w := call(`{"source":"vi","target":"en","texts":["a"]}`); w.Code != 429 {
		t.Fatalf("rate limit %d", w.Code)
	}
	// sau proxy tin cậy: mỗi máy khách có hạn mức riêng, không dùng chung hạn mức của proxy
	forwarded = "203.0.113.5"
	if w := call(`{"source":"vi","target":"en","texts":["a"]}`); w.Code != 200 {
		t.Fatalf("khách khác sau cùng proxy bị chặn lây: %d", w.Code)
	}
}

// API này không cần đăng nhập: gửi phần thân nhỏ giọt không được giữ hết 16 chỗ dịch, và cả dải IPv6 /64 của một nhà mạng
// cấp cho 1 máy tính là 1 khách.
func TestHandlerSlowBodiesAndIPv6(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(NewService(providerFunc(func(_ context.Context, _, _, text string) (string, error) { return text, nil })))
	r := gin.New()
	r.POST("/t", h.Translate)
	call := func(ip string, body io.Reader) int {
		req := httptest.NewRequest("POST", "/t", body)
		req.RemoteAddr = "[" + ip + "]:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	const ok = `{"source":"vi","target":"en","texts":["a"]}`
	reading := make(chan struct{}, 16)
	for i := range 16 {
		body, w := io.Pipe()
		t.Cleanup(func() { w.Close() })
		go call(fmt.Sprintf("2001:db8:%d::1", i), body)
		go func() { w.Write([]byte(`{`)); reading <- struct{}{} }() // Write trả về khi server đã đọc
	}
	for range 16 {
		<-reading
	}
	if code := call("2001:db8:99::1", strings.NewReader(ok)); code != 200 {
		t.Errorf("16 nguoi gui nho giot, nguoi thu 17: %d", code)
	}
	got := map[int]int{}
	for i := range 70 {
		got[call(fmt.Sprintf("2001:db8:7:7::%x", i+1), strings.NewReader(ok))]++
	}
	if got[429] < 5 {
		t.Errorf("70 lan goi tu 1 dai /64: %v, muon bi chan sau 60", got)
	}
}

func TestLibreNormalizesDeviceLocaleTags(t *testing.T) {
	for _, pair := range []struct{ source, target, wantSource, wantTarget string }{
		{"vi-VN", "en-US", "vi", "en"},
		{"en-US", "ja-JP", "en", "ja"},
		{"zh-TW", "zh-CN", "zh-Hant", "zh-Hans"},
		{"zh-Hant-HK", "pt-BR", "zh-Hant", "pt-BR"},
	} {
		t.Run(pair.source+"_"+pair.target, func(t *testing.T) {
			p := NewHTTPProvider("https://libre.example.test", "", "")
			p.Client = testClient(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if body["source"] != pair.wantSource || body["target"] != pair.wantTarget {
					t.Fatalf("got %s -> %s, want %s -> %s", body["source"], body["target"], pair.wantSource, pair.wantTarget)
				}
				io.WriteString(w, `{"translatedText":"ok"}`)
			})
			if _, err := p.libre(context.Background(), pair.source, pair.target, "test"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestServiceRejectsCorruptPlaceholdersWithoutCaching(t *testing.T) {
	for _, corrupt := range []string{
		"Code sent to ZXQPH 0 QXZ", // mangled marker
		"Code sent",                // missing marker
		"Code ZXQPH0QXZ ZXQPH0QXZ", // duplicate marker
		"Code ZXQPH1QXZ",           // renamed index
	} {
		t.Run(corrupt, func(t *testing.T) {
			var calls atomic.Int32
			s := NewService(providerFunc(func(_ context.Context, _, _, _ string) (string, error) {
				if calls.Add(1) == 1 {
					return corrupt, nil
				}
				return "Code sent to ZXQPH0QXZ", nil
			}))
			req := Request{"vi", "en", []string{"Đã gửi mã đến ZXQPH0QXZ"}}
			if out := s.Translate(context.Background(), "", req); out[0] != nil {
				t.Fatal("corrupt placeholder accepted")
			}
			for i := 0; i < 2; i++ {
				out := s.Translate(context.Background(), "", req)
				if out[0] == nil || *out[0] != "Code sent to ZXQPH0QXZ" {
					t.Fatal("retry failed or corrupt result was cached")
				}
			}
			if calls.Load() != 2 {
				t.Fatalf("successful retry was not cached: %d calls", calls.Load())
			}
		})
	}
	if !preservesMarkers("ZXQPH0QXZ đến ZXQPH1QXZ", "ZXQPH1QXZ from ZXQPH0QXZ") {
		t.Fatal("valid reordered indices rejected")
	}
	if preservesMarkers("No placeholders", "Unexpected ZXQPH0QXZ") {
		t.Fatal("invented placeholder accepted")
	}
}

// Khách chưa đăng nhập gọi được POST /translations, mỗi ký tự gửi Google là tiền: 1 người gửi dồn thì chỉ hết phần của họ,
// và nhiều người cùng dồn cũng không vượt trần cả server trong ngày. Quá thì app giữ chữ gốc (null).
func TestDailyCharacterBudget(t *testing.T) {
	budget = ratelimit.New()
	t.Cleanup(func() { budget = ratelimit.New() })
	now := time.Now()
	budget.Now = func() time.Time { return now }
	var paid atomic.Int64
	svc := NewService(providerFunc(func(_ context.Context, _, _, text string) (string, error) {
		paid.Add(int64(utf8.RuneCountInString(text)))
		return "ok", nil
	}))
	sent := 0
	send := func(caller string) (translated bool) {
		sent++
		text := fmt.Sprintf("%06d", sent) + strings.Repeat("ă", 2990) // chữ mới nên không lấy được từ bộ nhớ đệm
		return svc.Translate(context.Background(), caller, Request{"vi", "en", []string{text}})[0] != nil
	}
	flood := func(caller string) int64 {
		before := paid.Load()
		for range 300 {
			send(caller)
		}
		return paid.Load() - before
	}
	if n := flood("1.1.1.1"); n == 0 || n > callerDaily {
		t.Fatalf("1 nguoi dich duoc %d ky tu, muon toi da %d", n, callerDaily)
	}
	if !send("2.2.2.2") {
		t.Fatal("nguoi khac bi chan lay")
	}
	for i := range 10 {
		flood(fmt.Sprint("9.9.9.", i))
	}
	if n := paid.Load(); n > serverDaily {
		t.Fatalf("ca server dich %d ky tu, muon toi da %d", n, serverDaily)
	}
	now = now.Add(24 * time.Hour)
	if !send("1.1.1.1") {
		t.Fatal("hom sau van bi chan")
	}
}
