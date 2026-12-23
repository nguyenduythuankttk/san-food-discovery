package post

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/gorm"
)

// Trả lời 1 lớp (kiểu Facebook) + react, dùng chung cho bình luận bài đăng và đánh giá quán/món:
// cả hai đều là document cha có mảng replies và map reactions, mỗi thao tác là 1 lệnh update.

var (
	ErrReplyNotFound  = errors.New("reply not found")
	ErrTooManyReplies = errors.New("too many replies")
)

// maxReplies: trả lời nằm trong document cha (MongoDB tối đa 16 MB) và lần nào đọc cha cũng đọc hết
const maxReplies = 500

// Parent: document cha, tìm bằng Filter trong Coll
type Parent struct {
	Coll   *mongo.Collection
	Filter bson.M
}

func (p Parent) with(extra bson.M) bson.M {
	f := maps.Clone(p.Filter)
	maps.Copy(f, extra)
	return f
}

// react: đặt/đổi react ở field (vd "reactions.<user_id>", user_id là uuid nên dùng làm tên trường được), kind rỗng là bỏ
func react(field, kind string) bson.M {
	if kind == "" {
		return bson.M{"$unset": bson.M{field: ""}}
	}
	return bson.M{"$set": bson.M{field: kind}}
}

// after: FindOneAndUpdate trả document sau khi cập nhật (tạo mới mỗi lần, builder không dùng chung giữa các goroutine)
func after() *options.FindOneAndUpdateOptionsBuilder {
	return options.FindOneAndUpdate().SetReturnDocument(options.After)
}

// React đặt/đổi/bỏ react của userID trên chính document cha, trả các react sau khi cập nhật
func (p Parent) React(ctx context.Context, userID, kind string) (map[string]string, error) {
	var doc struct {
		Reactions map[string]string `bson:"reactions"`
	}
	err := p.Coll.FindOneAndUpdate(ctx, p.Filter, react("reactions."+userID, kind), after()).Decode(&doc)
	return doc.Reactions, err
}

func (p Parent) AddReply(ctx context.Context, r *Reply) error {
	room := bson.M{fmt.Sprintf("replies.%d", maxReplies-1): bson.M{"$exists": false}}
	res, err := p.Coll.UpdateOne(ctx, p.with(room), bson.M{"$push": bson.M{"replies": r}})
	if err != nil || res.MatchedCount > 0 {
		return err
	}
	if err := p.Coll.FindOne(ctx, p.Filter, options.FindOne().SetProjection(bson.M{"_id": 1})).Err(); err != nil {
		return err // không còn document cha
	}
	return ErrTooManyReplies
}

// find: trả lời có id trong document cha vừa đọc
func find(replies []Reply, id bson.ObjectID) *Reply {
	for i := range replies {
		if replies[i].ID == id {
			return &replies[i]
		}
	}
	return nil
}

// UpdateReply thay nội dung + ảnh trả lời r.ID của chính r.UserID, rồi đọc lại bản đã lưu vào r
func (p Parent) UpdateReply(ctx context.Context, r *Reply) error {
	var doc struct {
		Replies []Reply `bson:"replies"`
	}
	err := p.Coll.FindOneAndUpdate(ctx, p.with(bson.M{"replies": bson.M{"$elemMatch": bson.M{"_id": r.ID, "user_id": r.UserID}}}),
		bson.M{"$set": bson.M{"replies.$.content": r.Content, "replies.$.images": r.Images, "replies.$.updated_at": r.UpdatedAt}},
		after()).Decode(&doc)
	if err == nil {
		*r = *find(doc.Replies, r.ID)
	}
	return err
}

// DeleteReply xoá trả lời của userID; admin (kiểm duyệt) xoá được của bất kỳ ai
func (p Parent) DeleteReply(ctx context.Context, id bson.ObjectID, userID string, admin bool) error {
	res, err := p.Coll.UpdateOne(ctx, p.with(bson.M{"replies": bson.M{"$elemMatch": owned(bson.M{"_id": id}, userID, admin)}}),
		bson.M{"$pull": bson.M{"replies": bson.M{"_id": id}}})
	if err == nil && res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return err
}

// ReactReply như React nhưng trên 1 trả lời; trả các react của trả lời đó sau khi cập nhật
func (p Parent) ReactReply(ctx context.Context, id bson.ObjectID, userID, kind string) (map[string]string, error) {
	var doc struct {
		Replies []Reply `bson:"replies"`
	}
	err := p.Coll.FindOneAndUpdate(ctx, p.with(bson.M{"replies._id": id}), react("replies.$.reactions."+userID, kind), after()).Decode(&doc)
	if err != nil {
		return nil, err
	}
	return find(doc.Replies, id).Reactions, nil
}

// ================= trả về JSON =================

// Authors: tên + ảnh đại diện theo user_id (bảng users, MySQL); tài khoản đã xoá (xoá mềm) không có trong map
func Authors(db *gorm.DB, ids []string) (map[string]Author, error) {
	if len(ids) == 0 {
		return map[string]Author{}, nil
	}
	var rows []struct {
		UserID   string
		UserName string
		Avatar   *string
	}
	err := db.Model(&user.User{}).Select("user_id", "user_name", "avatar").Where("user_id IN ?", ids).Scan(&rows).Error
	authors := make(map[string]Author, len(rows))
	for _, u := range rows {
		authors[u.UserID] = Author{Username: u.UserName, AvatarURL: u.Avatar}
	}
	return authors, err
}

// Summarize đếm react theo loại và lấy react của người xem (viewer "" là khách)
func Summarize(reactions map[string]string, viewer string) ReactionSummary {
	s := ReactionSummary{Reactions: map[string]int{}, ReactionCount: len(reactions)}
	for uid, kind := range reactions {
		s.Reactions[kind]++
		if uid == viewer {
			s.MyReaction = &kind
		}
	}
	return s
}

// ReplyUsers: người viết các trả lời, để tra tên cùng lúc với document cha
func ReplyUsers(replies []Reply) []string {
	ids := make([]string, len(replies))
	for i, r := range replies {
		ids[i] = r.UserID
	}
	return ids
}

func replyResponse(r Reply, authors map[string]Author, viewer string) *CommentResponse {
	res := &CommentResponse{CommentID: r.ID, UserID: r.UserID, Content: r.Content, Images: r.Images,
		ReactionSummary: Summarize(r.Reactions, viewer), Replies: []*CommentResponse{}, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if a, ok := authors[r.UserID]; ok {
		res.Author = &a
	}
	return res
}

// ReplyResponses: các trả lời -> JSON giống bình luận (cũ trước), authors phải có cả người viết trả lời
func ReplyResponses(replies []Reply, authors map[string]Author, viewer string) []*CommentResponse {
	items := make([]*CommentResponse, len(replies))
	for i, r := range replies {
		items[i] = replyResponse(r, authors, viewer)
	}
	return items
}

// ================= route =================

// Replies: route react + trả lời gắn dưới document cha, vd /posts/:post_id/comments/:comment_id
// hoặc /stores/:id/reviews/:review_id. Parent đọc tham số URL (sai thì đã ghi 400);
// NotFound là lỗi trả về khi không còn document cha, vd ErrCommentNotFound.
type Replies struct {
	DB       *gorm.DB
	Images   *upload.Uploader
	Parent   func(c *gin.Context) (Parent, bool)
	NotFound error
}

func (h *Replies) Register(g *gin.RouterGroup) {
	g.PUT("/reaction", h.React)
	g.DELETE("/reaction", h.Unreact)
	g.POST("/replies", h.Add)
	g.PUT("/replies/:reply_id", h.Update)
	g.DELETE("/replies/:reply_id", h.Delete)
	g.PUT("/replies/:reply_id/reaction", h.ReactReply)
	g.DELETE("/replies/:reply_id/reaction", h.UnreactReply)
}

func (h *Replies) fail(c *gin.Context, err, notFound error) {
	switch {
	case errors.Is(err, mongo.ErrNoDocuments):
		c.JSON(http.StatusNotFound, gin.H{"error": notFound.Error()})
	case errors.Is(err, ErrEmptyComment):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrTooManyReplies):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		log.Printf("replies: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

// reacted: PUT trả số react mới (200), DELETE trả 204 (chưa thả cũng 204)
func (h *Replies) reacted(c *gin.Context, reactions map[string]string, userID, kind string) {
	if kind == "" {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, Summarize(reactions, userID))
}

// React: PUT .../reaction {"type":"love"}, chọn lại loại khác là đổi
func (h *Replies) React(c *gin.Context) {
	userID, ok := me(c)
	var req ReactRequest
	if ok && bindJSON(c, &req) {
		h.react(c, userID, req.Type)
	}
}

func (h *Replies) Unreact(c *gin.Context) {
	if userID, ok := me(c); ok {
		h.react(c, userID, "")
	}
}

func (h *Replies) react(c *gin.Context, userID, kind string) {
	if p, ok := h.Parent(c); ok {
		reactions, err := p.React(c.Request.Context(), userID, kind)
		if err != nil {
			h.fail(c, err, h.NotFound)
			return
		}
		h.reacted(c, reactions, userID, kind)
	}
}

// newReply kiểm tra nội dung gửi lên: cần chữ hoặc ít nhất 1 ảnh
func newReply(userID string, req *CommentRequest) (*Reply, error) {
	r := &Reply{UserID: userID, Content: clean(req.Content), Images: req.ImageURLs, UpdatedAt: now()}
	if r.Content == nil && len(r.Images) == 0 {
		return nil, ErrEmptyComment
	}
	return r, nil
}

// one trả 1 trả lời kèm tên người viết
func (h *Replies) one(c *gin.Context, status int, r *Reply) {
	authors, err := Authors(h.DB, []string{r.UserID})
	if err != nil {
		h.fail(c, err, ErrReplyNotFound)
		return
	}
	c.JSON(status, replyResponse(*r, authors, r.UserID))
}

func (h *Replies) Add(c *gin.Context) {
	userID, ok := me(c)
	var req CommentRequest
	if !ok || !bindJSON(c, &req) || !h.Images.RequireOwned(c, req.ImageURLs) {
		return
	}
	p, ok := h.Parent(c)
	if !ok {
		return
	}
	r, err := newReply(userID, &req)
	if err == nil {
		r.ID, r.CreatedAt = bson.NewObjectID(), r.UpdatedAt
		err = p.AddReply(c.Request.Context(), r)
	}
	if err != nil {
		h.fail(c, err, h.NotFound)
		return
	}
	h.one(c, http.StatusCreated, r)
}

// target: document cha + :reply_id
func (h *Replies) target(c *gin.Context) (Parent, bson.ObjectID, bool) {
	p, ok := h.Parent(c)
	if !ok {
		return p, bson.ObjectID{}, false
	}
	id, ok := httpx.ParseObjectID(c, "reply_id")
	return p, id, ok
}

// Update thay toàn bộ nội dung + ảnh; trả lời của người khác trả 404
func (h *Replies) Update(c *gin.Context) {
	userID, ok := me(c)
	var req CommentRequest
	if !ok || !bindJSON(c, &req) || !h.Images.RequireOwned(c, req.ImageURLs) {
		return
	}
	p, id, ok := h.target(c)
	if !ok {
		return
	}
	r, err := newReply(userID, &req)
	if err == nil {
		r.ID = id
		err = p.UpdateReply(c.Request.Context(), r)
	}
	if err != nil {
		h.fail(c, err, ErrReplyNotFound)
		return
	}
	h.one(c, http.StatusOK, r)
}

func (h *Replies) Delete(c *gin.Context) {
	userID, ok := me(c)
	if !ok {
		return
	}
	if p, id, ok := h.target(c); ok {
		if err := p.DeleteReply(c.Request.Context(), id, userID, admin(c)); err != nil {
			h.fail(c, err, ErrReplyNotFound)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func (h *Replies) ReactReply(c *gin.Context) {
	userID, ok := me(c)
	var req ReactRequest
	if ok && bindJSON(c, &req) {
		h.reactReply(c, userID, req.Type)
	}
}

func (h *Replies) UnreactReply(c *gin.Context) {
	if userID, ok := me(c); ok {
		h.reactReply(c, userID, "")
	}
}

func (h *Replies) reactReply(c *gin.Context, userID, kind string) {
	if p, id, ok := h.target(c); ok {
		reactions, err := p.ReactReply(c.Request.Context(), id, userID, kind)
		if err != nil {
			h.fail(c, err, ErrReplyNotFound)
			return
		}
		h.reacted(c, reactions, userID, kind)
	}
}
