package translation

import (
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

type bucket struct {
	tokens  float64
	updated time.Time
}

type Handler struct {
	service  *Service
	mu       sync.Mutex
	clients  map[string]bucket
	requests chan struct{}
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service, clients: make(map[string]bucket), requests: make(chan struct{}, 16)}
}

func (h *Handler) Translate(c *gin.Context) {
	// ClientIP reads X-Forwarded-For only from TRUSTED_PROXIES, so it cannot be spoofed. ClientKey groups IPv6 by /64
	// (one machine owns the whole range) and is empty for private addresses.
	client := cmp.Or(httpx.ClientKey(c), c.ClientIP())
	if !h.allow(client) {
		c.Header("Retry-After", "1")
		c.JSON(429, gin.H{"error": "translation rate limit"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxBodyBytes)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var req Request
	if err := decoder.Decode(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid translation request"})
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		c.JSON(400, gin.H{"error": "invalid translation request"})
		return
	}
	if err := req.Validate(); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	// giữ chỗ sau khi đọc xong thân request: ai gửi nhỏ giọt không chiếm được chỗ của người khác
	select {
	case h.requests <- struct{}{}:
		defer func() { <-h.requests }()
	default:
		c.Header("Retry-After", "1")
		c.JSON(429, gin.H{"error": "translation busy"})
		return
	}
	c.Header("Cache-Control", "no-store") // Text may include user-authored public content.
	c.JSON(200, gin.H{"translations": h.service.Translate(c.Request.Context(), client, req)})
}

// One request/second, burst 60: enough to open every app screen, bounded for
// pre-login abuse. Provider concurrency is independently capped at four.
func (h *Handler) allow(ip string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	b, ok := h.clients[ip]
	if !ok {
		if len(h.clients) >= 4096 {
			for key, old := range h.clients {
				if now.Sub(old.updated) > time.Minute {
					delete(h.clients, key)
				}
			}
			if len(h.clients) >= 4096 {
				return false
			}
		}
		b = bucket{60, now}
	}
	b.tokens = min(60, b.tokens+now.Sub(b.updated).Seconds())
	b.updated = now
	allowed := b.tokens >= 1
	if allowed {
		b.tokens--
	}
	h.clients[ip] = b
	return allowed
}
