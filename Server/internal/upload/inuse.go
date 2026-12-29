package upload

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/pkg/like"
)

// InUse: link nào trong urls còn được chỗ khác dùng (MySQL: avatar, ảnh món, ảnh quán, ảnh lượt quét, ảnh góp dạy AI,
// đề nghị / nhận quán, gợi ý món; MongoDB: bài, bình luận, đánh giá, trả lời). Gọi sau khi đã xoá nội dung cũ, trước khi xoá file:
// RequireOwned chỉ kiểm link nằm trong nơi lưu của server chứ không kiểm ai tải, nên đánh giá gắn được ảnh quán
// của người khác; xoá theo đánh giá là hỏng ảnh quán (SV-SOCIAL-080).
// ponytail: mỗi link 1 truy vấn LIKE cho cột danh sách JSON; đủ cho vài chục ảnh của 1 tài khoản.
func InUse(ctx context.Context, db *gorm.DB, mdb *mongo.Database, urls []string) (map[string]bool, error) {
	used := map[string]bool{}
	if len(urls) == 0 {
		return used, nil
	}
	var rows []string
	err := db.WithContext(ctx).Raw(`SELECT avatar FROM users WHERE deleted_at IS NULL AND avatar IN ?
		UNION SELECT url FROM food_images WHERE url IN ? UNION SELECT url FROM store_images WHERE url IN ?
		UNION SELECT image_url FROM scans WHERE image_url IN ? UNION SELECT image_url FROM training_photos WHERE image_url IN ?`,
		urls, urls, urls, urls, urls).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, u := range rows {
		used[u] = true
	}
	for _, u := range urls {
		p := like.Contains(u)
		var n int64
		if err := db.WithContext(ctx).Raw(`SELECT (SELECT COUNT(*) FROM store_suggestions WHERE images LIKE ? ESCAPE '!')
			+ (SELECT COUNT(*) FROM store_claims WHERE images LIKE ? ESCAPE '!')
			+ (SELECT COUNT(*) FROM food_suggestions WHERE images LIKE ? ESCAPE '!')`, p, p, p).Scan(&n).Error; err != nil {
			return nil, err
		}
		if n > 0 {
			used[u] = true
		}
	}
	for _, coll := range []string{"posts", "post_comments", "review_stores", "review_foods"} {
		for _, field := range []string{"images", "replies.images"} {
			var found []string
			if err := mdb.Collection(coll).Distinct(ctx, field, bson.M{field: bson.M{"$in": urls}}).Decode(&found); err != nil {
				return nil, err
			}
			for _, u := range found {
				used[u] = true
			}
		}
	}
	return used, nil
}
