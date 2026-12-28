package training

import (
	"cmp"
	"context"
	"slices"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

func (r *Repository) hasActiveJob(ctx context.Context) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&TrainingJob{}).
		Where("status IN ?", []StatusEnum{Pending, Running}).Count(&count).Error
	return count > 0, err
}

func (r *Repository) createJob(ctx context.Context, job *TrainingJob) error {
	return r.db.WithContext(ctx).Create(job).Error
}

func (r *Repository) job(ctx context.Context, id uint) (*TrainingJob, error) {
	var job TrainingJob
	err := r.db.WithContext(ctx).First(&job, id).Error
	return &job, err
}

func (r *Repository) deleteJob(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&TrainingJob{}, id).Error
}

func (r *Repository) recentJobs(ctx context.Context) ([]TrainingJob, error) {
	jobs := make([]TrainingJob, 0)
	err := r.db.WithContext(ctx).Order("created_at DESC, job_id DESC").Limit(20).Find(&jobs).Error
	return jobs, err
}

func (r *Repository) updateJob(ctx context.Context, job *TrainingJob) error {
	return r.db.WithContext(ctx).Model(job).
		Where("status IN ?", []StatusEnum{Pending, Running}).
		Select("Status", "FinishedAt", "Version", "Skipped", "Metrics", "Error", "Progress", "KaggleURL").Updates(job).Error
}

// labeledFoods: mọi món có mã chuẩn, thứ tự food_id. AI xếp lớp theo mã chuẩn (to_dish_code) nên Go gửi đúng mã đó;
// hai dòng cũ cùng mã chỉ gửi 1 món, đúng món scan dùng khi đổi kết quả AI sang món (food.FoodsByCode).
func (r *Repository) labeledFoods(ctx context.Context) ([]aiclient.TrainingFood, error) {
	byCode, err := food.NewRepository(r.db.WithContext(ctx)).FoodsByCode()
	if err != nil {
		return nil, err
	}
	foods := make([]aiclient.TrainingFood, 0, len(byCode))
	for code, dish := range byCode {
		foods = append(foods, aiclient.TrainingFood{FoodID: dish.FoodID, Label: code, Name: dish.Name, NotDish: dish.NotDish})
	}
	slices.SortFunc(foods, func(a, b aiclient.TrainingFood) int { return cmp.Compare(a.FoodID, b.FoodID) })
	return foods, nil
}

// foodLabel: mã chuẩn của món, gửi kèm ảnh huấn luyện (AI ghi vào meta.json của kho ảnh)
func (r *Repository) foodLabel(ctx context.Context, id uint) (string, error) {
	var dish food.Food
	err := r.db.WithContext(ctx).Select("label").First(&dish, id).Error
	return food.CanonicalLabel(dish.Label), err
}

// foodNames: cả bảng foods (vài chục món, như food.FoodsByCode), cho tên món theo food_id.
func (r *Repository) foodNames(ctx context.Context) ([]food.Food, error) {
	var foods []food.Food
	err := r.db.WithContext(ctx).Select("food_id", "label", "name").Order("food_id").Find(&foods).Error
	return foods, err
}
