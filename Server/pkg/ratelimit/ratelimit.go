// Package ratelimit đếm số lần theo khoá (người dùng, IP) trong cửa sổ thời gian cố định.
package ratelimit

import (
	"sync"
	"time"
)

// Rule: tối đa Max lần trong mỗi khoảng Per.
type Rule struct {
	Max int
	Per time.Duration
}

type key struct {
	name string
	per  time.Duration
}

type window struct {
	n     int
	until time.Time
}

const maxKeys = 100_000 // quá số này thì dọn cửa sổ đã hết hạn, tránh khoá ngẫu nhiên làm đầy RAM

// ponytail: đếm trong RAM của 1 server, khởi động lại là mất đếm; chạy nhiều instance thì chuyển sang Redis.
type Limiter struct {
	mu  sync.Mutex
	m   map[key]window
	Now func() time.Time // test thay đồng hồ
}

func New() *Limiter { return &Limiter{m: map[key]window{}, Now: time.Now} }

// Take tính 1 lượt cho name theo mọi rule và trả 0. Quá rule nào thì không tính lượt, trả thời gian phải chờ (> 0).
func (l *Limiter) Take(name string, rules ...Rule) time.Duration { return l.TakeN(name, 1, rules...) }

// TakeN như Take nhưng tính n lượt cùng lúc (vd số ký tự gửi đi dịch).
func (l *Limiter) TakeN(name string, n int, rules ...Rule) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	if len(l.m) >= maxKeys {
		for k, w := range l.m {
			if !now.Before(w.until) {
				delete(l.m, k)
			}
		}
	}
	var wait time.Duration
	for _, r := range rules {
		w := l.m[key{name, r.Per}]
		if !now.Before(w.until) {
			w = window{until: now.Add(r.Per)}
		}
		if w.n+n > r.Max {
			wait = max(wait, w.until.Sub(now))
		}
	}
	if wait > 0 {
		return wait
	}
	for _, r := range rules {
		k := key{name, r.Per}
		w := l.m[k]
		if !now.Before(w.until) {
			w = window{until: now.Add(r.Per)}
		}
		w.n += n
		l.m[k] = w
	}
	return 0
}
