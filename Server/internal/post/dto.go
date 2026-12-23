package post

import (
	"time"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ImageURLs: 1-10 link lấy từ POST /uploads, ảnh đầu là ảnh bìa của thẻ
type CreateRequest struct {
	Caption   *string  `json:"caption" binding:"omitempty,max=1000"`
	ImageURLs []string `json:"image_urls" binding:"required,min=1,max=10,dive,max=512,url"`
}

type ReactRequest struct {
	Type string `json:"type" binding:"required,oneof=like love haha wow sad angry"`
}

// Bình luận hoặc trả lời, dùng cho cả tạo và sửa (PUT thay toàn bộ); cần content hoặc ít nhất 1 ảnh
type CommentRequest struct {
	Content   *string  `json:"content" binding:"omitempty,max=1000"`
	ImageURLs []string `json:"image_urls" binding:"omitempty,max=5,dive,max=512,url"`
}

type ListQuery struct {
	UserID string `form:"user_id" binding:"omitempty,uuid"`
	Page   int    `form:"page,default=1" binding:"min=1,max=1000000"`
	Size   int    `form:"size,default=20" binding:"min=1,max=30"`
}

type Page[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Size  int   `json:"size"`
}

// Author lấy từ bảng users (MySQL); null khi tài khoản đã bị xoá
type Author struct {
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatar_url"`
}

// ReactionSummary: phần react trả về cho bài đăng, bình luận, trả lời và đánh giá
type ReactionSummary struct {
	Reactions     map[string]int `json:"reactions"` // số lượt theo loại, vd {"love": 3, "haha": 1}
	ReactionCount int            `json:"reaction_count"`
	MyReaction    *string        `json:"my_reaction"` // null khi chưa thả hoặc không gửi token
}

type Response struct {
	PostID  bson.ObjectID `json:"post_id"`
	UserID  string        `json:"user_id"`
	Author  *Author       `json:"author"`
	Caption *string       `json:"caption"`
	Images  []string      `json:"images"`
	ReactionSummary
	CommentCount int64     `json:"comment_count"`
	CreatedAt    time.Time `json:"created_at"`
}

// CommentResponse: bình luận kèm các trả lời (cũ trước), hoặc 1 trả lời (replies luôn rỗng)
type CommentResponse struct {
	CommentID bson.ObjectID    `json:"comment_id"`
	UserID    string           `json:"user_id"`
	Author    *Author          `json:"author"`
	Content   *string          `json:"content"`
	Images    jsonlist.Strings `json:"images"`
	ReactionSummary
	Replies   []*CommentResponse `json:"replies"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}
