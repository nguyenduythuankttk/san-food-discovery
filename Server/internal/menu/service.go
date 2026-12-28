package menu

import (
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
)

var (
	ErrMenuNotFound      = errors.New("menu item not found")
	ErrInvalidPrice      = errors.New("price must be greater than 0")
	ErrInvalidSize       = errors.New("food is not sold in this size")
	ErrInvalidFood       = errors.New("provide either food_name or food_id")
	ErrAmbiguousFoodName = errors.New("multiple foods have this name")
	ErrPriceTooHigh      = errors.New("price must be at most 99999999.99")
)

// maxPrice: lớn nhất của cột menus.price decimal(10,2); quá thì MySQL báo lỗi 1264 thành 500 (SV-MENU-011)
var maxPrice = decimal.RequireFromString("99999999.99")

func checkPrice(p decimal.Decimal) error {
	if !p.GreaterThan(decimal.Zero) {
		return ErrInvalidPrice
	}
	if p.GreaterThan(maxPrice) {
		return ErrPriceTooHigh
	}
	return nil
}

type Service struct {
	repo   *Repository
	stores *store.Reponsitory
	foods  *food.Reponsitory
}

func NewService(repo *Repository, stores *store.Reponsitory, foods *food.Reponsitory) *Service {
	return &Service{repo: repo, stores: stores, foods: foods}
}

func (s *Service) ensureStore(storeID uint) error {
	ok, err := s.stores.StoreExist(storeID)
	if err != nil {
		return err
	}
	if !ok {
		return store.ErrStoreNotFound
	}
	return nil
}

func (s *Service) Create(storeID uint, req *CreateRequest) (*Item, error) {
	if err := checkPrice(req.Price); err != nil {
		return nil, err
	}
	if err := s.ensureStore(storeID); err != nil {
		return nil, err
	}
	f, err := s.resolveFood(req)
	if err != nil {
		return nil, err
	}
	size := strings.TrimSpace(req.Size)
	validSize := false
	for _, variant := range f.Variants {
		if variant.SizeCode == size {
			validSize = true
			break
		}
	}
	if !validSize {
		return nil, ErrInvalidSize
	}

	m := &Menu{
		StoreID:     storeID,
		FoodID:      f.FoodID,
		Size:        size,
		Price:       req.Price,
		IsAvailable: req.IsAvailable == nil || *req.IsAvailable,
	}
	if err := s.repo.Create(m); err != nil {
		if errors.Is(err, gorm.ErrForeignKeyViolated) {
			return nil, ErrInvalidSize
		}
		return nil, err
	}
	return s.repo.FindByID(storeID, m.FoodID, m.Size)
}

func (s *Service) resolveFood(req *CreateRequest) (*food.Food, error) {
	name := strings.TrimSpace(req.FoodName)
	if (req.FoodID == 0 && name == "") || (req.FoodID != 0 && req.FoodName != "") {
		return nil, ErrInvalidFood
	}
	if req.FoodID != 0 {
		f, err := s.foods.FindByID(req.FoodID)
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && f.NotDish) {
			return nil, food.ErrFoodNotFound
		}
		return f, err
	}
	matches, err := s.foods.FindByName(name)
	if err != nil {
		return nil, err
	}
	switch len(matches) {
	case 0:
		return nil, food.ErrFoodNotFound
	case 1:
		return &matches[0], nil
	default:
		return nil, ErrAmbiguousFoodName
	}
}

func (s *Service) Get(storeID, foodID uint, size string) (*Item, error) {
	it, err := s.repo.FindByID(storeID, foodID, size)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrMenuNotFound
	}
	return it, err
}

func (s *Service) List(storeID uint) ([]Item, error) {
	if err := s.ensureStore(storeID); err != nil {
		return nil, err
	}
	items, err := s.repo.List(storeID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []Item{}
	}
	return items, nil
}

func (s *Service) Update(storeID, foodID uint, size string, req *UpdateRequest) (*Item, error) {
	m, err := s.repo.find(storeID, foodID, size)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrMenuNotFound
	}
	if err != nil {
		return nil, err
	}
	if req.Price != nil {
		if err := checkPrice(*req.Price); err != nil {
			return nil, err
		}
		m.Price = *req.Price
	}
	if req.IsAvailable != nil {
		m.IsAvailable = *req.IsAvailable
	}
	if err := s.repo.Update(m); err != nil {
		return nil, err
	}
	return s.repo.FindByID(storeID, foodID, size)
}

func (s *Service) Delete(storeID, foodID uint, size string) error {
	err := s.repo.Delete(storeID, foodID, size)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrMenuNotFound
	}
	return err
}
