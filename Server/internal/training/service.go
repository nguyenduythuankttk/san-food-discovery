package training

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"gorm.io/gorm"
)

const restartError = "AI khởi động lại giữa lượt, bấm Train lại"

var (
	errBusy  = &aiclient.TrainingHTTPError{Status: http.StatusConflict, Message: "training already running"}
	errNoJob = &aiclient.TrainingHTTPError{Status: http.StatusNotFound, Message: "training job not found"}
)

type Service struct {
	repo *Repository
	ai   *aiclient.Client
	// Chờ lệnh /train đăng ký với AI trước khi GET hỏi trạng thái của job Pending.
	jobsMu sync.Mutex
}

func NewService(repo *Repository, ai *aiclient.Client) *Service {
	return &Service{repo: repo, ai: ai}
}

func (s *Service) Models(ctx context.Context) (aiclient.TrainingModels, error) {
	models, err := s.ai.Models(ctx)
	if err != nil {
		return models, err
	}
	names, err := loadFoodNames(ctx, s.repo)
	if err != nil {
		return models, err
	}
	for i := range models.Versions {
		names.fillScores(models.Versions[i].Foods)
	}
	return models, nil
}

func (s *Service) StartJob(ctx context.Context, startedBy uuid.UUID, mode string) (*TrainingJob, error) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	active, err := s.repo.hasActiveJob(ctx)
	if err != nil {
		return nil, err
	}
	if active {
		return nil, errBusy
	}
	foods, err := s.repo.labeledFoods(ctx)
	if err != nil {
		return nil, err
	}
	job := &TrainingJob{
		StartedBy: startedBy,
		Mode:      mode,
		Status:    Pending,
		Skipped:   []aiclient.TrainingSkippedFood{},
	}
	if err := s.repo.createJob(ctx, job); err != nil {
		return nil, err
	}

	// Lượt đã được ghi vào DB, nên hoàn tất việc gửi và cập nhật kể cả khi web ngắt kết nối.
	ctx = context.WithoutCancel(ctx)
	state, err := s.ai.Train(ctx, job.JobID, foods, mode)
	if err == nil {
		err = applyStatus(job, state)
	}
	if err != nil {
		var upstream *aiclient.TrainingHTTPError
		if errors.As(err, &upstream) && upstream.Status >= 400 && upstream.Status < 500 {
			// AI từ chối rõ ràng: vẫn giữ lịch sử với trạng thái kết thúc.
			markFailed(job, upstream.Error())
			if saveErr := s.repo.updateJob(ctx, job); saveErr != nil {
				return nil, saveErr
			}
			if upstream.Status == http.StatusConflict {
				return nil, errBusy
			}
			return nil, aiclient.ErrTrainingUnavailable
		}
		// Timeout/5xx không chứng minh AI chưa nhận. Giữ job_id để GET đối soát.
		message := "Chưa xác định AI đã nhận lượt; đang đối soát trạng thái"
		job.Status, job.Error = Pending, &message
		log.Printf("training: cho doi soat job %d: %v", job.JobID, err)
	}
	if err := s.repo.updateJob(ctx, job); err != nil {
		return nil, err
	}
	return job, nil
}

func (s *Service) Jobs(ctx context.Context) ([]TrainingJob, error) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	jobs, err := s.repo.recentJobs(ctx)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		job := &jobs[i]
		if job.Status != Pending && job.Status != Running {
			continue
		}
		state, err := s.ai.TrainStatus(ctx, job.JobID)
		if err == nil && olderJob(job, state) {
			err = errNoJob
		}
		var upstream *aiclient.TrainingHTTPError
		switch {
		case err == nil:
			if err := applyStatus(job, state); err != nil {
				return nil, err
			}
		case errors.As(err, &upstream) && upstream.Status == http.StatusNotFound:
			if job.Status == Pending && job.Error != nil && time.Since(job.CreatedAt) < time.Minute {
				continue
			}
			markFailed(job, restartError)
		default:
			// Mất kết nối tạm thời không làm mất lịch sử hoặc chấm dứt job.
			continue
		}
		if err := s.repo.updateJob(ctx, job); err != nil {
			return nil, err
		}
	}
	return jobs, s.fillNames(ctx, jobs)
}

// CancelJob: nhờ AI dừng lượt đang chạy. Lượt đã kết thúc thì trả nguyên lượt đó.
func (s *Service) CancelJob(ctx context.Context, id uint) (*TrainingJob, error) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	job, err := s.repo.job(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errNoJob
	}
	if err != nil {
		return nil, err
	}
	if job.Status == Pending || job.Status == Running {
		ctx = context.WithoutCancel(ctx) // AI đã dừng thì phải ghi được vào DB kể cả khi web ngắt kết nối
		state, err := s.ai.CancelTrain(ctx, id)
		if err == nil && olderJob(job, state) {
			err = errNoJob
		}
		var upstream *aiclient.TrainingHTTPError
		switch {
		case err == nil:
			err = applyStatus(job, state)
		case errors.As(err, &upstream) && upstream.Status == http.StatusNotFound:
			markFailed(job, restartError)
			err = nil
		}
		if err == nil {
			err = s.repo.updateJob(ctx, job)
		}
		if err != nil {
			return nil, err
		}
	}
	jobs := []TrainingJob{*job}
	return &jobs[0], s.fillNames(ctx, jobs)
}

func (s *Service) fillNames(ctx context.Context, jobs []TrainingJob) error {
	names, err := loadFoodNames(ctx, s.repo)
	if err != nil {
		return err
	}
	for i := range jobs {
		job := &jobs[i]
		if job.Skipped == nil {
			job.Skipped = []aiclient.TrainingSkippedFood{}
		}
		for k := range job.Skipped {
			skipped := &job.Skipped[k]
			skipped.Name = names.get(&skipped.FoodID, skipped.Label)
		}
		if job.Metrics != nil {
			names.fillScores(job.Metrics.Foods)
		}
	}
	return nil
}

func applyStatus(job *TrainingJob, state aiclient.TrainingStatus) error {
	status := StatusEnum(state.Status)
	if state.JobID != job.JobID || (status != Pending && status != Running && status != Done && status != Failed) {
		return aiclient.ErrTrainingUnavailable
	}
	job.Status, job.FinishedAt, job.Version, job.Error = status, state.FinishedAt, state.Version, state.Error
	job.Skipped, job.Metrics = state.Skipped, state.Metrics
	job.Progress, job.KaggleURL = state.Progress, state.KaggleURL
	if job.Skipped == nil {
		job.Skipped = []aiclient.TrainingSkippedFood{}
	}
	return nil
}

// olderJob: job_id do cơ sở dữ liệu cấp nên làm lại cơ sở dữ liệu là trùng số với lượt cũ còn trong kho AI. Lượt đã xong từ trước
// khi có dòng này là lượt cũ đó: AI chưa nhận lượt này. Bớt 1 phút vì AI ghi giờ tròn giây và 2 máy có thể lệch giờ chút ít.
func olderJob(job *TrainingJob, state aiclient.TrainingStatus) bool {
	return state.FinishedAt != nil && state.FinishedAt.Before(job.CreatedAt.Add(-time.Minute))
}

func markFailed(job *TrainingJob, message string) {
	now := time.Now().UTC()
	job.Status, job.FinishedAt, job.Error, job.Progress = Failed, &now, &message, nil
}

type foodNames struct {
	byID   map[uint]string
	byCode map[string]string
}

// loadFoodNames: tên món theo food_id (mọi món, kể cả lượt cũ gửi dòng nay không còn được chọn) và theo mã chuẩn của
// label (AI trả mã chuẩn; dòng cũ lưu "Tau_Hu" vẫn khớp "tau_hu"). Theo mã dùng food.FoodsByCode: cùng món scan và
// lượt train chọn khi 2 dòng cùng mã.
func loadFoodNames(ctx context.Context, repo *Repository) (foodNames, error) {
	foods, err := repo.foodNames(ctx)
	if err != nil {
		return foodNames{}, err
	}
	byCode, err := food.NewRepository(repo.db.WithContext(ctx)).FoodsByCode()
	if err != nil {
		return foodNames{}, err
	}
	n := foodNames{byID: make(map[uint]string, len(foods)), byCode: make(map[string]string, len(byCode))}
	for _, dish := range foods {
		n.byID[dish.FoodID] = dish.Name
	}
	for code, dish := range byCode {
		n.byCode[code] = dish.Name
	}
	return n, nil
}

func (n foodNames) get(id *uint, label string) string {
	if id != nil {
		if name := n.byID[*id]; name != "" {
			return name
		}
	} else if name := n.byCode[food.CanonicalLabel(label)]; name != "" {
		return name
	}
	if label != "" {
		return label
	}
	if id != nil {
		return fmt.Sprintf("Món #%d", *id)
	}
	return ""
}

func (n foodNames) fillScores(scores []aiclient.TrainingFoodScore) {
	for i := range scores {
		scores[i].Name = n.get(scores[i].FoodID, scores[i].Label)
	}
}
