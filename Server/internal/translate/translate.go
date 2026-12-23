// Package translate: POST /translate (C6-3) — dịch máy nội dung người dùng tạo (bài, bình luận, trả lời, đánh giá)
// đã lưu trên server, theo id. Server tự lấy chữ trong MongoDB nên route này không dịch được chữ tuỳ ý, và không bao
// giờ chạm tên / mô tả / dị ứng món (những thứ đó đi theo i18n/ và GET /foods?lang=).
//
// Chỉ Google Cloud Translation v2 (TRANSLATION_GOOGLE_API_KEY, gửi bằng header). Không log khoá, không log nội dung.
package translate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	machine "github.com/nguyenduythuankttk/PBL4/server/internal/translation"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
)

// GoogleURL: test đổi sang server giả
var GoogleURL = "https://translation.googleapis.com/language/translate/v2"

var ErrUnavailable = errors.New("translation unavailable") // 503: chưa có khoá, Google lỗi / hết hạn mức

const (
	maxPerMinute = 20
	cacheTTL     = 24 * time.Hour
	maxCache     = 5000
)

// nơi lấy chữ của từng loại: collection, trường chữ; reply = chữ nằm trong replies[] của document cha (parent_id)
var sources = map[string]struct {
	coll, field string
	reply       bool
}{
	"post":               {"posts", "caption", false},
	"comment":            {"post_comments", "content", false},
	"reply":              {"post_comments", "content", true},
	"store_review":       {"review_stores", "comment", false},
	"food_review":        {"review_foods", "comment", false},
	"store_review_reply": {"review_stores", "content", true},
	"food_review_reply":  {"review_foods", "content", true},
}

type Item struct {
	Type     string `json:"type" binding:"required,oneof=post comment reply store_review food_review store_review_reply food_review_reply"`
	ID       string `json:"id" binding:"required"`
	ParentID string `json:"parent_id"`
}

type Request struct {
	Lang  string `json:"lang" binding:"required"`
	Items []Item `json:"items" binding:"required,min=1,max=20,dive"`
}

type Result struct {
	Type              string `json:"type"`
	ID                string `json:"id"`
	Text              string `json:"text"`
	SourceLang        string `json:"source_lang"`
	MachineTranslated bool   `json:"machine_translated"`
}

type cached struct {
	text, source string
	exp          time.Time
}

type Handler struct {
	mdb  *mongo.Database
	key  string
	http *http.Client
	now  func() time.Time

	mu    sync.Mutex
	calls map[string][]time.Time // user -> các lần gọi trong 1 phút
	cache map[string]cached      // sha256(chữ) + lang -> bản dịch
}

func NewHandler(mdb *mongo.Database, key string) *Handler {
	return &Handler{mdb: mdb, key: key, http: &http.Client{Timeout: 10 * time.Second}, now: time.Now,
		calls: map[string][]time.Time{}, cache: map[string]cached{}}
}

// allow: tối đa maxPerMinute request / người / phút.
// ponytail: đếm + cache trong RAM của 1 server; chạy nhiều instance thì chuyển sang Redis.
func (h *Handler) allow(user string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	recent := h.calls[user][:0]
	for _, t := range h.calls[user] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= maxPerMinute {
		h.calls[user] = recent
		return false
	}
	h.calls[user] = append(recent, now)
	return true
}

// POST /translate (JWT)
func (h *Handler) Translate(c *gin.Context) {
	user, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var req Request
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if req.Lang != "vi" && req.Lang != "en" && req.Lang != "ja" {
		c.JSON(http.StatusBadRequest, gin.H{"error": food.ErrUnsupportedLang.Error()})
		return
	}
	if !h.allow(user.String()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
		return
	}
	if h.key == "" {
		log.Printf("translate: chua dat TRANSLATION_GOOGLE_API_KEY")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": ErrUnavailable.Error()})
		return
	}
	items, err := h.translate(c.Request.Context(), user.String(), req)
	if errors.Is(err, ErrUnavailable) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": ErrUnavailable.Error()})
		return
	}
	if err != nil {
		log.Printf("translate: doc MongoDB loi: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"lang": req.Lang, "items": items})
}

func (h *Handler) translate(ctx context.Context, user string, req Request) ([]Result, error) {
	out := []Result{}
	var miss []int // vị trí trong out chưa có trong cache
	for _, it := range req.Items {
		text, err := h.text(ctx, it)
		if err != nil {
			return nil, err
		}
		if text == "" {
			continue // không thấy / đã xoá / không có chữ: client giữ bản gốc
		}
		out = append(out, Result{Type: it.Type, ID: it.ID, Text: text})
		h.mu.Lock()
		hit, ok := h.cache[cacheKey(text, req.Lang)]
		h.mu.Unlock()
		if ok && h.now().Before(hit.exp) {
			r := &out[len(out)-1]
			r.SourceLang, r.MachineTranslated = hit.source, hit.source != req.Lang
			if r.MachineTranslated {
				r.Text = hit.text
			}
			continue
		}
		miss = append(miss, len(out)-1)
	}
	if len(miss) == 0 {
		return out, nil
	}
	q := make([]string, len(miss))
	for i, j := range miss {
		q[i] = out[j].Text
	}
	if !machine.Spend(user, chars(q)) {
		log.Printf("translate: het ngan sach ky tu trong ngay")
		return nil, ErrUnavailable
	}
	got, err := h.google(ctx, q, req.Lang)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.cache)+len(miss) > maxCache {
		h.cache = map[string]cached{} // ponytail: đầy thì xoá hết, đủ cho demo; cần thì đổi sang LRU
	}
	for i, j := range miss {
		r := &out[j]
		h.cache[cacheKey(r.Text, req.Lang)] = cached{text: got[i].Text, source: got[i].Source, exp: h.now().Add(cacheTTL)}
		r.SourceLang, r.MachineTranslated = got[i].Source, got[i].Source != req.Lang
		if r.MachineTranslated {
			r.Text = got[i].Text
		}
	}
	return out, nil
}

// text: chữ của 1 phần tử, "" khi không thấy / id hỏng / không có chữ
func (h *Handler) text(ctx context.Context, it Item) (string, error) {
	src := sources[it.Type]
	id, err := bson.ObjectIDFromHex(it.ID)
	if err != nil {
		return "", nil
	}
	if !src.reply {
		var doc bson.M
		err = h.mdb.Collection(src.coll).FindOne(ctx, bson.M{"_id": id}).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return "", nil
		}
		s, _ := doc[src.field].(string)
		return s, err
	}
	parent, err := bson.ObjectIDFromHex(it.ParentID)
	if err != nil {
		return "", nil
	}
	var doc struct {
		Replies []struct {
			ID      bson.ObjectID `bson:"_id"`
			Content *string       `bson:"content"`
		} `bson:"replies"`
	}
	err = h.mdb.Collection(src.coll).FindOne(ctx, bson.M{"_id": parent}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	for _, r := range doc.Replies {
		if r.ID == id && r.Content != nil {
			return *r.Content, err
		}
	}
	return "", err
}

type translation struct{ Text, Source string }

// google: Cloud Translation v2, 1 request cho cả lô; tự nhận tiếng gốc
func (h *Handler) google(ctx context.Context, q []string, target string) ([]translation, error) {
	body, _ := json.Marshal(map[string]any{"q": q, "target": target, "format": "text"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, GoogleURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", h.key)
	resp, err := h.http.Do(req)
	if err != nil {
		log.Printf("translate: goi Google loi mang (%d doan)", len(q))
		return nil, ErrUnavailable
	}
	defer resp.Body.Close()
	var out struct {
		Data struct {
			Translations []struct {
				TranslatedText         string `json:"translatedText"`
				DetectedSourceLanguage string `json:"detectedSourceLanguage"`
			} `json:"translations"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&out) != nil || len(out.Data.Translations) != len(q) {
		log.Printf("translate: Google tra status %d (%d doan, %d ky tu)", resp.StatusCode, len(q), chars(q))
		return nil, ErrUnavailable
	}
	res := make([]translation, len(q))
	for i, t := range out.Data.Translations {
		res[i] = translation{t.TranslatedText, t.DetectedSourceLanguage}
	}
	return res, nil
}

func chars(q []string) (n int) {
	for _, s := range q {
		n += len([]rune(s))
	}
	return
}

func cacheKey(text, lang string) string {
	return fmt.Sprintf("%x|%s", sha256.Sum256([]byte(text)), lang)
}
