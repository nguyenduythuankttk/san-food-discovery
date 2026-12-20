package history

import (
	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/like"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) query(userID uuid.UUID) *gorm.DB {
	return r.db.Model(&SearchHistory{}).Where("user_id = ?", userID)
}

// Tìm lại từ khoá đã có: xoá bản cũ rồi thêm bản mới để lịch sử không trùng và từ khoá vừa tìm lên đầu.
// So khớp theo collation của DB (MySQL utf8mb4_0900_ai_ci: "Pho" = "phở").
// Khoá dòng users của người gọi trước: 2 request cùng lúc của 1 người chạy lần lượt, không ra 2 dòng trùng
// và không deadlock khoá khoảng của InnoDB giữa 2 lần xoá rồi thêm (500, SV-MENU-059). SQLite bỏ qua FOR UPDATE.
func (r *Repository) Create(row *SearchHistory) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("user_id").Take(&user.User{}, "user_id = ?", row.UserID).Error; err != nil {
			return err
		}
		if err := NewRepository(tx).query(row.UserID).Where("keyword = ?", row.Keyword).Delete(&SearchHistory{}).Error; err != nil {
			return err
		}
		return tx.Omit(clause.Associations).Create(row).Error
	})
}

func (r *Repository) Find(userID uuid.UUID, id uint) (*Response, error) {
	var result Response
	err := r.query(userID).Where("history_id = ?", id).Take(&result).Error
	return &result, err
}

func (r *Repository) List(userID uuid.UUID, q ListQuery) (*ListResponse, error) {
	query := func() *gorm.DB {
		tx := r.query(userID)
		if q.Q != "" {
			tx = tx.Where("keyword LIKE ? ESCAPE '!'", like.Contains(q.Q))
		}
		return tx
	}
	result := &ListResponse{Items: []Response{}, Page: q.Page, Size: q.Size}
	if err := query().Count(&result.Total).Error; err != nil {
		return nil, err
	}
	err := query().Order("created_at DESC, history_id DESC").
		Offset((q.Page - 1) * q.Size).Limit(q.Size).Find(&result.Items).Error
	return result, err
}

func (r *Repository) Update(userID uuid.UUID, id uint, keyword string) (*Response, error) {
	var result *Response
	err := r.db.Transaction(func(tx *gorm.DB) error {
		repo := NewRepository(tx)
		var row SearchHistory
		if err := repo.query(userID).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("history_id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		if err := repo.query(userID).Where("history_id = ?", id).Update("keyword", keyword).Error; err != nil {
			return err
		}
		var err error
		result, err = repo.Find(userID, id)
		return err
	})
	return result, err
}

func (r *Repository) Delete(userID uuid.UUID, id uint) error {
	res := r.query(userID).Where("history_id = ?", id).Delete(&SearchHistory{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *Repository) Clear(userID uuid.UUID) error {
	return r.query(userID).Delete(&SearchHistory{}).Error
}
