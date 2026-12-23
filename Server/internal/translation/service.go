// Package translation translates display text through documented provider APIs.
// It never reads a TSV catalogue or stores provider failures as translations.
package translation

import (
	"container/list"
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/language"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

const (
	MaxTexts      = 12
	MaxTextBytes  = 6000
	MaxTotalBytes = 24000
	MaxBodyBytes  = 32768
	BatchTimeout  = 12 * time.Second
)

type Provider interface {
	Translate(context.Context, string, string, string) (string, error)
}

type Request struct {
	Source string   `json:"source"`
	Target string   `json:"target"`
	Texts  []string `json:"texts"`
}

func (r *Request) Validate() error {
	for _, code := range []*string{&r.Source, &r.Target} {
		if len(*code) < 2 || len(*code) > 35 || strings.ContainsAny(*code, "_| ") {
			return errors.New("invalid language tag")
		}
		tag, err := language.Parse(*code)
		if err != nil || tag == language.Und {
			return errors.New("invalid language tag")
		}
		*code = tag.String()
	}
	if len(r.Texts) == 0 || len(r.Texts) > MaxTexts {
		return errors.New("texts must contain 1 to 12 items")
	}
	total := 0
	for _, text := range r.Texts {
		if len(text) > MaxTextBytes {
			return errors.New("text exceeds 6000 UTF-8 bytes")
		}
		total += len(text)
	}
	if total > MaxTotalBytes {
		return errors.New("texts exceed 24000 UTF-8 bytes")
	}
	return nil
}

// Ngân sách ký tự gửi nhà cung cấp mỗi ngày: Google tính 20 USD / 1 triệu ký tự mà khách chưa đăng nhập cũng gọi được
// POST /translations. Dùng chung cho POST /translate (internal/translate) vì cùng một khoá. Trần cứng về tiền: đặt thêm hạn
// mức "characters per day" của Cloud Translation API trong Google Cloud Console.
const (
	callerDaily = 200_000 // dịch hết chữ của app sang vài ngôn ngữ
	serverDaily = 500_000 // tối đa 10 USD / ngày
)

// ponytail: đếm trong RAM của 1 server như pkg/ratelimit, khởi động lại là đếm lại từ đầu.
var budget = ratelimit.New()

// Spend: false = hết ngân sách hôm nay (của người gọi hoặc của cả server), đừng gọi nhà cung cấp.
func Spend(caller string, chars int) bool {
	return budget.TakeN("caller|"+caller, chars, ratelimit.Rule{Max: callerDaily, Per: 24 * time.Hour}) == 0 &&
		budget.TakeN("server", chars, ratelimit.Rule{Max: serverDaily, Per: 24 * time.Hour}) == 0
}

var errBudget = errors.New("daily translation budget used up")

type key struct{ source, target, text string }
type cached struct {
	key     key
	text    string
	expires time.Time
}
type flight struct {
	done chan struct{}
	text string
	err  error
}

type Service struct {
	provider Provider
	mu       sync.Mutex
	cache    map[key]*list.Element
	lru      *list.List
	flights  map[key]*flight
	slots    chan struct{}
	capacity int
}

func NewService(provider Provider) *Service {
	// MaxTexts provider calls at once: a full batch is one round trip to Google instead of three.
	return &Service{provider: provider, cache: make(map[key]*list.Element), lru: list.New(),
		flights: make(map[key]*flight), slots: make(chan struct{}, MaxTexts), capacity: 2048}
}

// Translate preserves input ordering and returns null for a failed item. The
// client keeps its source text visible and may retry; successes are reusable.
// caller pays from its daily budget (Spend).
func (s *Service) Translate(ctx context.Context, caller string, req Request) []*string {
	ctx, cancel := context.WithTimeout(ctx, BatchTimeout)
	defer cancel()
	out := make([]*string, len(req.Texts))
	var wg sync.WaitGroup
	for i, source := range req.Texts {
		wg.Add(1)
		go func(i int, source string) {
			defer wg.Done()
			text, err := s.translate(ctx, caller, key{req.Source, req.Target, source})
			if err == nil {
				out[i] = &text
			}
		}(i, source)
	}
	wg.Wait()
	return out
}

func (s *Service) translate(ctx context.Context, caller string, k key) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if k.source == k.target || strings.TrimSpace(k.text) == "" {
		return k.text, nil
	}
	s.mu.Lock()
	if item, ok := s.cache[k]; ok {
		value := item.Value.(cached)
		if time.Now().Before(value.expires) {
			s.lru.MoveToFront(item)
			s.mu.Unlock()
			return value.text, nil
		}
		delete(s.cache, k)
		s.lru.Remove(item)
	}
	if pending, ok := s.flights[k]; ok {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-pending.done:
			return pending.text, pending.err
		}
	}
	pending := &flight{done: make(chan struct{})}
	s.flights[k] = pending
	s.mu.Unlock()

	var text string
	var err error
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case s.slots <- struct{}{}:
		if err = ctx.Err(); err == nil && !Spend(caller, utf8.RuneCountInString(k.text)) {
			err = errBudget
		}
		if err == nil {
			text, err = s.provider.Translate(ctx, k.source, k.target, k.text)
		}
		<-s.slots
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err == nil && strings.TrimSpace(text) == "" {
		err = errors.New("empty translation")
	}
	if err == nil && !preservesMarkers(k.text, text) {
		err = errors.New("translation changed protected placeholders")
	}
	s.mu.Lock()
	// Providers may return the original when no translation is available. Do
	// not make that answer sticky: a later successful provider can replace it.
	if err == nil && text != k.text {
		s.cache[k] = s.lru.PushFront(cached{k, text, time.Now().Add(24 * time.Hour)})
		for s.lru.Len() > s.capacity {
			old := s.lru.Back()
			delete(s.cache, old.Value.(cached).key)
			s.lru.Remove(old)
		}
	}
	pending.text, pending.err = text, err
	delete(s.flights, k)
	close(pending.done)
	s.mu.Unlock()
	return text, err
}

var protectedMarker = regexp.MustCompile(`ZXQPH[0-9]+QXZ`)

// Grammar may reorder indexed placeholders, but must not remove, rename or
// duplicate one. Reject before caching so a transient provider mistake can retry.
func preservesMarkers(source, translated string) bool {
	counts := make(map[string]int)
	for _, marker := range protectedMarker.FindAllString(source, -1) {
		counts[marker]++
	}
	for _, marker := range protectedMarker.FindAllString(translated, -1) {
		counts[marker]--
	}
	for _, count := range counts {
		if count != 0 {
			return false
		}
	}
	return true
}
