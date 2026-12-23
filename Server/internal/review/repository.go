package review

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Target int

const (
	StoreTarget Target = iota
	FoodTarget
)

// collection giữ tên bảng MySQL cũ cho dễ đối chiếu
func (t Target) collection() string {
	if t == StoreTarget {
		return "review_stores"
	}
	return "review_foods"
}

func (t Target) column() string {
	if t == StoreTarget {
		return "store_id"
	}
	return "food_id"
}

// Đánh giá nằm trong MongoDB; quán/món vẫn ở MySQL nên giữ db để kiểm tra quán/món và lưu điểm trung bình của quán.
type Repository struct {
	db     *gorm.DB
	coll   *mongo.Collection
	target Target
}

func NewRepository(db *gorm.DB, mdb *mongo.Database, target Target) *Repository {
	return &Repository{db: db, coll: mdb.Collection(target.collection()), target: target}
}

func (r *Repository) ensureTarget(id uint, lock bool) error {
	var model any = &food.Food{}
	if r.target == StoreTarget {
		model = &store.Store{}
	}
	tx := r.db
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return tx.Select(r.target.column()).First(model, id).Error
}

// owned: đánh giá thuộc quán/món này và do chính người này viết
func (r *Repository) owned(targetID uint, reviewID bson.ObjectID, userID uuid.UUID) bson.M {
	return bson.M{"_id": reviewID, r.target.column(): targetID, "user_id": userID.String()}
}

func (r *Repository) Find(ctx context.Context, targetID uint, reviewID bson.ObjectID) (*Response, error) {
	var result Response
	err := r.coll.FindOne(ctx, bson.M{"_id": reviewID, r.target.column(): targetID}).Decode(&result)
	return &result, err
}

// List: 1 trang đánh giá + thống kê theo số sao + đánh giá của viewer ("" = khách)
func (r *Repository) List(ctx context.Context, targetID uint, viewer string, q ListQuery) (*ListResponse, error) {
	filter := bson.M{r.target.column(): targetID}
	result := &ListResponse{Items: []Response{}, Page: q.Page, Size: q.Size}
	cur, err := r.coll.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$group", Value: bson.M{"_id": bson.M{"score": "$score", "uncounted": "$uncounted"}, "n": bson.M{"$sum": 1}}}},
	})
	if err != nil {
		return nil, err
	}
	var scores []struct {
		ID struct {
			Score     int  `bson:"score"`
			Uncounted bool `bson:"uncounted"`
		} `bson:"_id"`
		N int64 `bson:"n"`
	}
	if err := cur.All(ctx, &scores); err != nil {
		return nil, err
	}
	var sum int64
	for _, s := range scores {
		result.Total += s.N
		if s.ID.Uncounted {
			continue
		}
		if s.ID.Score >= 1 && s.ID.Score <= 5 {
			result.ScoreCounts[s.ID.Score-1] = s.N
		}
		result.RatingCount += s.N
		sum += int64(s.ID.Score) * s.N
	}
	if result.RatingCount > 0 {
		result.Rating = float64(sum) / float64(result.RatingCount)
	}
	if viewer != "" {
		var mine Response
		err := r.coll.FindOne(ctx, bson.M{r.target.column(): targetID, "user_id": viewer}).Decode(&mine)
		if err == nil {
			result.Mine = &mine
		} else if !errors.Is(err, mongo.ErrNoDocuments) {
			return nil, err
		}
	}
	cur, err = r.coll.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}).
		SetSkip(int64((q.Page-1)*q.Size)).SetLimit(int64(q.Size)))
	if err != nil {
		return nil, err
	}
	return result, cur.All(ctx, &result.Items)
}

// write khoá dòng quán/món trong MySQL suốt lúc ghi MongoDB: các lần ghi cùng quán chạy lần lượt,
// nên điểm trung bình tính lại ở lần ghi sau cùng luôn đủ mọi đánh giá.
func (r *Repository) write(ctx context.Context, targetID uint, action func(context.Context) error) error {
	ctx = context.WithoutCancel(ctx) // đã ghi MongoDB thì phải tính lại điểm quán, kể cả khi client ngắt kết nối
	return r.db.Transaction(func(tx *gorm.DB) error {
		locked := *r
		locked.db = tx
		if err := locked.ensureTarget(targetID, true); err != nil {
			return targetError(r.target, err)
		}
		if err := action(ctx); err != nil || r.target != StoreTarget {
			return err
		}
		cur, err := r.coll.Aggregate(ctx, mongo.Pipeline{
			{{Key: "$match", Value: bson.M{"store_id": targetID, "uncounted": bson.M{"$ne": true}}}},
			{{Key: "$group", Value: bson.M{"_id": nil, "rating": bson.M{"$avg": "$score"}, "count": bson.M{"$sum": 1}}}},
		})
		if err != nil {
			return err
		}
		var stats []struct {
			Rating float64 `bson:"rating"`
			Count  int     `bson:"count"`
		}
		if err := cur.All(ctx, &stats); err != nil {
			return err
		}
		changes := map[string]any{"rating": 0, "rating_count": 0} // xoá đánh giá cuối cùng thì về 0
		if len(stats) > 0 {
			changes = map[string]any{"rating": stats[0].Rating, "rating_count": stats[0].Count}
		}
		return tx.Model(&store.Store{}).Where("store_id = ?", targetID).Updates(changes).Error
	})
}

// visited: người này đã check-in quán và không phải chủ quán. Chống dùng loạt tài khoản ảo kéo điểm một quán chưa ai trong số
// đó từng tới. Toạ độ kèm lượt quét không tính: người gọi API tự khai, không qua luật đi quá nhanh như check-in.
func (r *Repository) visited(storeID uint, userID uuid.UUID) (bool, error) {
	var n int64
	err := r.db.Table("checkins").Joins("JOIN stores ON stores.store_id = checkins.store_id").
		Where("checkins.user_id = ? AND checkins.store_id = ? AND (stores.owner_id IS NULL OR stores.owner_id <> checkins.user_id)", userID, storeID).
		Count(&n).Error
	return n > 0, err
}

// Recount xét lại đánh giá userID đã viết cho quán có được tính điểm không. Gọi khi người này vừa check-in quán lần đầu
// (viết trước, tới sau thì từ đây được tính) và khi vừa thành chủ quán (từ đây không tính).
func (r *Repository) Recount(ctx context.Context, storeID uint, userID uuid.UUID) error {
	counted, err := r.visited(storeID, userID)
	if err != nil {
		return err
	}
	change := bson.M{"$set": bson.M{"uncounted": true}}
	if counted {
		change = bson.M{"$unset": bson.M{"uncounted": ""}}
	}
	return r.write(ctx, storeID, func(ctx context.Context) error {
		_, err := r.coll.UpdateOne(ctx, bson.M{"store_id": storeID, "user_id": userID.String()}, change)
		return err
	})
}

func (r *Repository) Create(ctx context.Context, targetID uint, userID uuid.UUID, req *CreateRequest) (*Response, error) {
	now := time.Now().Truncate(time.Millisecond) // MongoDB lưu thời gian tới mili giây
	doc := &Response{ReviewID: bson.NewObjectID(), UserID: userID.String(), Score: req.Score,
		Comment: req.Comment, Images: req.ImageURLs, CreatedAt: now, UpdatedAt: now}
	if r.target == StoreTarget {
		doc.StoreID = targetID
		visited, err := r.visited(targetID, userID)
		if err != nil {
			return nil, err
		}
		doc.Uncounted = !visited
	} else {
		doc.FoodID = targetID
	}
	err := r.write(ctx, targetID, func(ctx context.Context) error {
		_, err := r.coll.InsertOne(ctx, doc)
		return err
	})
	if err != nil {
		return nil, err
	}
	return doc, nil
}

func (r *Repository) Update(ctx context.Context, targetID uint, reviewID bson.ObjectID, userID uuid.UUID, changes bson.M) (*Response, error) {
	var result Response
	changes["updated_at"] = time.Now().Truncate(time.Millisecond)
	err := r.write(ctx, targetID, func(ctx context.Context) error {
		return r.coll.FindOneAndUpdate(ctx, r.owned(targetID, reviewID, userID), bson.M{"$set": changes},
			options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&result)
	})
	return &result, err
}

// Delete: chỉ người viết, trừ admin (kiểm duyệt) xoá được của bất kỳ ai; điểm quán vẫn tính lại trong write
func (r *Repository) Delete(ctx context.Context, targetID uint, reviewID bson.ObjectID, userID uuid.UUID, admin bool) error {
	filter := r.owned(targetID, reviewID, userID)
	if admin {
		delete(filter, "user_id")
	}
	return r.write(ctx, targetID, func(ctx context.Context) error {
		res, err := r.coll.DeleteOne(ctx, filter)
		if err == nil && res.DeletedCount == 0 {
			return mongo.ErrNoDocuments
		}
		return err
	})
}

// Parent: đánh giá reviewID của quán/món targetID, nơi chứa react + trả lời (post.Replies)
func (r *Repository) Parent(targetID uint, reviewID bson.ObjectID) post.Parent {
	return post.Parent{Coll: r.coll, Filter: bson.M{"_id": reviewID, r.target.column(): targetID}}
}

// DeleteTarget xoá mọi đánh giá của quán/món đã bị xoá (MongoDB không có khoá ngoại để tự xoá theo như MySQL)
func (r *Repository) DeleteTarget(ctx context.Context, targetID uint) error {
	_, err := r.coll.DeleteMany(ctx, bson.M{r.target.column(): targetID})
	return err
}
