package review

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/post"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/jsonlist"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"gorm.io/gorm"
)

var (
	ErrReviewNotFound = errors.New("review not found")
	ErrEmptyUpdate    = errors.New("provide score, comment or image_urls")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func targetError(target Target, err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if target == StoreTarget {
			return store.ErrStoreNotFound
		}
		return food.ErrFoodNotFound
	}
	return err
}

func reviewError(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrReviewNotFound
	}
	return err
}

func cleanComment(comment *string) *string {
	if comment == nil {
		return nil
	}
	value := strings.TrimSpace(*comment)
	if value == "" {
		return nil
	}
	return &value
}

func (s *Service) Create(ctx context.Context, targetID uint, userID uuid.UUID, req *CreateRequest) (*Response, error) {
	clean := *req
	clean.Comment = cleanComment(req.Comment)
	result, err := s.repo.Create(ctx, targetID, userID, &clean)
	if err != nil {
		return nil, err
	}
	return result, s.present(userID.String(), result)
}

// viewer: user_id của người xem để trả my_reaction, "" với khách
func (s *Service) Get(ctx context.Context, viewer string, targetID uint, reviewID bson.ObjectID) (*Response, error) {
	if err := s.repo.ensureTarget(targetID, false); err != nil {
		return nil, targetError(s.repo.target, err)
	}
	result, err := s.repo.Find(ctx, targetID, reviewID)
	if err != nil {
		return nil, reviewError(err)
	}
	return result, s.present(viewer, result)
}

func (s *Service) List(ctx context.Context, viewer string, targetID uint, q ListQuery) (*ListResponse, error) {
	if err := s.repo.ensureTarget(targetID, false); err != nil {
		return nil, targetError(s.repo.target, err)
	}
	result, err := s.repo.List(ctx, targetID, viewer, q)
	if err != nil {
		return nil, err
	}
	items := make([]*Response, len(result.Items))
	for i := range result.Items {
		items[i] = &result.Items[i]
	}
	if result.Mine != nil {
		items = append(items, result.Mine)
	}
	return result, s.present(viewer, items...)
}

// present gắn tên + ảnh người viết (đánh giá và trả lời, tra bảng users 1 lần) và đếm react theo người xem
func (s *Service) present(viewer string, items ...*Response) error {
	var ids []string
	for _, r := range items {
		ids = append(append(ids, r.UserID), post.ReplyUsers(r.Replies)...)
	}
	authors, err := post.Authors(s.repo.db, ids)
	if err != nil {
		return err
	}
	for _, r := range items {
		if a, ok := authors[r.UserID]; ok {
			r.Author = &a
		}
		r.ReactionSummary = post.Summarize(r.Reactions, viewer)
		r.ReplyItems = post.ReplyResponses(r.Replies, authors, viewer)
	}
	return nil
}

func (s *Service) Update(ctx context.Context, targetID uint, reviewID bson.ObjectID, userID uuid.UUID, req *UpdateRequest) (*Response, error) {
	changes := bson.M{}
	if req.Score != nil {
		changes["score"] = *req.Score
	}
	if req.Comment != nil {
		changes["comment"] = cleanComment(req.Comment)
	}
	if req.ImageURLs != nil {
		changes["images"] = jsonlist.Strings(*req.ImageURLs)
	}
	if len(changes) == 0 {
		return nil, ErrEmptyUpdate
	}
	result, err := s.repo.Update(ctx, targetID, reviewID, userID, changes)
	if err != nil {
		return nil, reviewError(err)
	}
	return result, s.present(userID.String(), result)
}

func (s *Service) Delete(ctx context.Context, targetID uint, reviewID bson.ObjectID, userID uuid.UUID, admin bool) error {
	return reviewError(s.repo.Delete(ctx, targetID, reviewID, userID, admin))
}
