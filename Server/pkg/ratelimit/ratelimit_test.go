package ratelimit

import (
	"testing"
	"time"
)

// 2 lần / phút và 3 lần / ngày: quá luật nào thì phải chờ đúng tới lúc luật đó mở lại; khoá khác không liên quan.
func TestTake(t *testing.T) {
	l := New()
	now := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	l.Now = func() time.Time { return now }
	rules := []Rule{{2, time.Minute}, {3, 24 * time.Hour}}
	take := func(key string, wantWait time.Duration) {
		t.Helper()
		if wait := l.Take(key, rules...); wait != wantWait {
			t.Fatalf("%s: cho %v, muon %v", key, wait, wantWait)
		}
	}
	take("an", 0)
	now = now.Add(10 * time.Second)
	take("an", 0)
	take("an", 50*time.Second) // hết lượt trong phút, lượt bị từ chối không tính vào ngày
	take("binh", 0)
	now = now.Add(50 * time.Second)
	take("an", 0)
	take("an", 23*time.Hour+59*time.Minute) // hết lượt trong ngày
	now = now.Add(24 * time.Hour)
	take("an", 0)
}

// Mỗi lần tính n lượt (số ký tự): lần nào làm vượt trần thì bị từ chối cả lần, không tính; lần nhỏ hơn vẫn lọt.
func TestTakeN(t *testing.T) {
	l := New()
	r := Rule{10, time.Minute}
	for i, c := range []struct {
		n  int
		ok bool
	}{{11, false}, {6, true}, {5, false}, {4, true}, {1, false}} {
		if got := l.TakeN("an", c.n, r) == 0; got != c.ok {
			t.Fatalf("lan %d (%d luot): %v, muon %v", i, c.n, got, c.ok)
		}
	}
}
