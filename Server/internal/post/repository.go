package post

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/gorm"
)

// Bài đăng và bình luận nằm trong MongoDB; db (MySQL) chỉ dùng để lấy tên, ảnh đại diện người viết.
type Repository struct {
	db       *gorm.DB
	posts    *mongo.Collection
	comments *mongo.Collection
}

func NewRepository(db *gorm.DB, mdb *mongo.Database) *Repository {
	return &Repository{db: db, posts: mdb.Collection("posts"), comments: mdb.Collection("post_comments")}
}

// Migrate tạo index lấy bình luận theo bài; bài đăng sắp theo _id nên dùng index có sẵn.
func Migrate(ctx context.Context, mdb *mongo.Database) error {
	_, err := mdb.Collection("posts").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "_id", Value: -1}},
	})
	if err != nil {
		return err
	}
	_, err = mdb.Collection("post_comments").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "post_id", Value: 1}, {Key: "_id", Value: -1}},
	})
	return err
}

// _id của MongoDB tăng theo thời điểm tạo nên sắp theo _id giảm dần là mới nhất trước
func page(q ListQuery) *options.FindOptionsBuilder {
	return options.Find().SetSort(bson.D{{Key: "_id", Value: -1}}).
		SetSkip(int64((q.Page - 1) * q.Size)).SetLimit(int64(q.Size))
}

func (r *Repository) List(ctx context.Context, q ListQuery) ([]Post, int64, error) {
	filter := bson.M{}
	if q.UserID != "" {
		filter["user_id"] = q.UserID
	}
	total, err := r.posts.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := r.posts.Find(ctx, filter, page(q))
	if err != nil {
		return nil, 0, err
	}
	var items []Post
	err = cur.All(ctx, &items)
	return items, total, err
}

func (r *Repository) Find(ctx context.Context, id bson.ObjectID) (*Post, error) {
	var p Post
	err := r.posts.FindOne(ctx, bson.M{"_id": id}).Decode(&p)
	return &p, err
}

func (r *Repository) Create(ctx context.Context, p *Post) error {
	_, err := r.posts.InsertOne(ctx, p)
	return err
}

// owned: chỉ dữ liệu do userID viết; admin (kiểm duyệt) thì của bất kỳ ai
func owned(filter bson.M, userID string, admin bool) bson.M {
	if !admin {
		filter["user_id"] = userID
	}
	return filter
}

// Delete xoá bài kèm mọi bình luận (và trả lời nằm trong bình luận) của bài
func (r *Repository) Delete(ctx context.Context, id bson.ObjectID, userID string, admin bool) error {
	res, err := r.posts.DeleteOne(ctx, owned(bson.M{"_id": id}, userID, admin))
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}
	_, err = r.comments.DeleteMany(ctx, bson.M{"post_id": id})
	return err
}

// Update thay caption + ảnh bài của chính p.UserID, rồi đọc lại bản đã lưu vào p
func (r *Repository) Update(ctx context.Context, p *Post) error {
	return r.posts.FindOneAndUpdate(ctx, bson.M{"_id": p.ID, "user_id": p.UserID},
		bson.M{"$set": bson.M{"caption": p.Caption, "images": p.Images}}, after()).Decode(p)
}

func (r *Repository) React(ctx context.Context, id bson.ObjectID, userID, kind string) (*Post, error) {
	var p Post
	err := r.posts.FindOneAndUpdate(ctx, bson.M{"_id": id}, react("reactions."+userID, kind), after()).Decode(&p)
	return &p, err
}

// Comments: 1 trang bình luận của bài (mới nhất trước), mỗi bình luận đã chứa sẵn các trả lời
func (r *Repository) Comments(ctx context.Context, postID bson.ObjectID, q ListQuery) ([]Comment, int64, error) {
	filter := bson.M{"post_id": postID}
	total, err := r.comments.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := r.comments.Find(ctx, filter, page(q))
	if err != nil {
		return nil, 0, err
	}
	items := []Comment{}
	err = cur.All(ctx, &items)
	return items, total, err
}

// CommentCounts đếm bình luận + trả lời của cả trang bài đăng bằng 1 truy vấn
func (r *Repository) CommentCounts(ctx context.Context, ids []bson.ObjectID) (map[bson.ObjectID]int64, error) {
	cur, err := r.comments.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"post_id": bson.M{"$in": ids}}}},
		{{Key: "$group", Value: bson.M{"_id": "$post_id", "n": bson.M{"$sum": bson.M{
			"$add": bson.A{1, bson.M{"$size": bson.M{"$ifNull": bson.A{"$replies", bson.A{}}}}},
		}}}}},
	})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID bson.ObjectID `bson:"_id"`
		N  int64         `bson:"n"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	counts := make(map[bson.ObjectID]int64, len(rows))
	for _, row := range rows {
		counts[row.ID] = row.N
	}
	return counts, nil
}

func (r *Repository) AddComment(ctx context.Context, c *Comment) error {
	_, err := r.comments.InsertOne(ctx, c)
	return err
}

// UpdateComment thay nội dung + ảnh bình luận của chính c.UserID, rồi đọc lại bản đã lưu vào c
func (r *Repository) UpdateComment(ctx context.Context, c *Comment) error {
	return r.comments.FindOneAndUpdate(ctx,
		bson.M{"_id": c.ID, "post_id": c.PostID, "user_id": c.UserID},
		bson.M{"$set": bson.M{"content": c.Content, "images": c.Images, "updated_at": c.UpdatedAt}}, after()).Decode(c)
}

// DeleteComment xoá bình luận, các trả lời nằm trong nó đi theo
func (r *Repository) DeleteComment(ctx context.Context, postID, commentID bson.ObjectID, userID string, admin bool) error {
	res, err := r.comments.DeleteOne(ctx, owned(bson.M{"_id": commentID, "post_id": postID}, userID, admin))
	if err == nil && res.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return err
}

// CommentParent: bình luận commentID của bài postID, nơi chứa trả lời + react của bình luận
func (r *Repository) CommentParent(postID, commentID bson.ObjectID) Parent {
	return Parent{Coll: r.comments, Filter: bson.M{"_id": commentID, "post_id": postID}}
}
