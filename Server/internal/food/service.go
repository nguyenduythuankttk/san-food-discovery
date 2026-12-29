package food

import (
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"
)

var (
	ErrFoodNotFound  = errors.New("food not found")
	ErrImageNotFound = errors.New("image not found")
	ErrUnknownSize   = errors.New("unknown size")
	ErrLastImage     = errors.New("cannot delete the last image of a food")
	// label không còn chữ / số Latin sau khi chuẩn hoá (vd chỉ có dấu câu hoặc chữ Nhật)
	ErrInvalidLabel = errors.New("label must contain latin letters or digits")
)

var dStroke = strings.NewReplacer("đ", "d", "Đ", "D")

// CanonicalLabel = AI/ai-service/labels_map.to_dish_code: mã món AI dùng làm tên lớp và trả về khi dự đoán.
// đ/Đ -> d, bỏ dấu (NFKD), bỏ ký tự ngoài ASCII, viết thường, mỗi đoạn ký tự ngoài [a-z0-9] thành 1 "_", bỏ "_" hai đầu.
// "Tàu hũ", "Tau-Hu", "Tau_Hu" -> "tau_hu". Khác SuggestionKey: SuggestionKey giữ chữ ngoài ASCII. ĐỔI THÌ SỬA CẢ 2 BÊN.
func CanonicalLabel(label string) string {
	var b strings.Builder
	gap := false
	for _, r := range norm.NFKD.String(dStroke.Replace(label)) {
		switch {
		case r > unicode.MaxASCII: // dấu, chữ ngoài ASCII: bỏ hẳn, không tách từ (như encode("ascii", "ignore"))
			continue
		case 'A' <= r && r <= 'Z':
			r += 'a' - 'A'
		case 'a' <= r && r <= 'z', '0' <= r && r <= '9':
		default:
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('_')
		}
		gap = false
		b.WriteRune(r)
	}
	return b.String()
}

// label: label admin gõ -> mã chuẩn. Kiểm trùng theo mã chuẩn với MỌI món khác (self = món đang sửa, 0 khi tạo mới), kể
// cả dòng cũ lưu nguyên văn trước khi Go chuẩn hoá ("Tau-Hu"): unique index không bắt được, mà AI gộp 2 món vào 1 lớp.
// Không dùng FoodsByCode (mỗi mã 1 dòng): 2 dòng cũ đã trùng mã thì sửa dòng nào về mã đó cũng phải 409.
// Trùng trả gorm.ErrDuplicatedKey như unique index -> 409 "label already exists".
func (svc *Service) label(raw string, self uint) (string, error) {
	label := CanonicalLabel(raw)
	if label == "" {
		return "", ErrInvalidLabel
	}
	var foods []Food
	if err := svc.repo.db.Select("food_id", "label").Find(&foods).Error; err != nil {
		return "", err
	}
	for _, f := range foods {
		if f.FoodID != self && CanonicalLabel(f.Label) == label {
			return "", gorm.ErrDuplicatedKey
		}
	}
	return label, nil
}

type Service struct {
	repo *Reponsitory
}

func NewService(repo *Reponsitory) *Service {
	return &Service{repo: repo}
}

// toResponse: lang = vi | en | ja | all (đã qua PickLang)
func toResponse(f *Food, lang string) *Response {
	urls := make([]string, 0, len(f.Images))
	for _, img := range f.Images {
		urls = append(urls, img.URL)
	}
	sizes := make([]string, 0, len(f.Variants))
	for _, v := range f.Variants {
		sizes = append(sizes, v.SizeCode)
	}
	vi := f.vi()
	res := &Response{
		FoodID:     f.FoodID,
		Label:      f.Label,
		SearchKey:  f.SearchKey,
		ImageURLs:  urls,
		Sizes:      sizes,
		NameVI:     vi.Name,
		Region:     f.Region,
		Vegetarian: f.Vegetarian,
		Topic:      f.Topic,
		Allergens:  allergenCodes(f.Allergens),
		NotDish:    f.NotDish,
	}
	for _, l := range Langs {
		if f.translation(l) != nil || l == LangVI {
			res.AvailableLangs = append(res.AvailableLangs, l)
		}
	}
	if lang != LangAll {
		var ingredients []string
		res.Name, res.Description, ingredients, res.Lang = f.localized(lang)
		res.Ingredients = ingredients
		return res
	}
	// ?lang=all: chỉ trả tiếng đã có (web admin cần biết thiếu tiếng nào), name / description giữ bản vi
	res.Name, res.Description, res.Lang = vi.Name, vi.Description, LangVI
	res.Names, res.Descriptions, res.Reviewed = map[string]string{}, map[string]*string{}, map[string]bool{}
	ingredients := map[string][]string{}
	for _, l := range res.AvailableLangs {
		t := vi
		if l != LangVI {
			t = *f.translation(l)
		}
		res.Names[l], res.Descriptions[l], res.Reviewed[l] = t.Name, t.Description, t.Reviewed
		ingredients[l] = t.Ingredients
		if ingredients[l] == nil {
			ingredients[l] = []string{}
		}
	}
	res.Ingredients = ingredients
	return res
}

// ContentLanguage: tiếng thật đã dùng cho header Content-Language (danh sách: mọi tiếng có trong trang)
func ContentLanguage(lang string, items ...Response) string {
	if lang == LangAll {
		return strings.Join(Langs, ", ")
	}
	var used []string
	for _, it := range items {
		if !slices.Contains(used, it.Lang) {
			used = append(used, it.Lang)
		}
	}
	if len(used) == 0 {
		return lang
	}
	return strings.Join(used, ", ")
}

func toImageResponse(img *FoodImage) *ImageResponse {
	return &ImageResponse{
		ImageID:   img.ImageID,
		URL:       img.URL,
		IsCover:   img.IsCover,
		SortOrder: img.SortOrder,
	}
}

func (svc *Service) find(id uint) (*Food, error) {
	f, err := svc.repo.FindByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrFoodNotFound
	}
	return f, err
}

func (svc *Service) CreateFood(req *CreateRequest) (*Response, error) {
	label, err := svc.label(req.Label, 0)
	if err != nil {
		return nil, err
	}
	images := make([]FoodImage, 0, len(req.ImageURLs))
	for i, url := range req.ImageURLs {
		images = append(images, FoodImage{URL: url, IsCover: i == 0, SortOrder: i})
	}
	variants := make([]FoodVariant, 0, len(req.Sizes))
	for _, code := range req.Sizes {
		variants = append(variants, FoodVariant{SizeCode: code})
	}
	f := &Food{
		Name:        req.Name,
		Label:       label,
		SearchKey:   req.SearchKey,
		Description: req.Description,
		Region:      req.Region,
		Vegetarian:  req.Vegetarian,
		Topic:       req.Topic,
		NotDish:     req.NotDish,
		Images:      images,
		Variants:    variants,
		// bản vi tạo cùng giao dịch với món (GORM ghi association trong transaction của Create)
		Translations: []FoodTranslation{{Lang: LangVI, Name: req.Name, Description: req.Description, Reviewed: true}},
	}
	if err := svc.repo.Create(f); err != nil {
		if errors.Is(err, gorm.ErrForeignKeyViolated) {
			return nil, ErrUnknownSize
		}
		return nil, err
	}
	return toResponse(f, LangAll), nil
}

func (svc *Service) ListSizes() ([]Size, error) {
	return svc.repo.ListSizes()
}

func (svc *Service) GetFood(id uint, lang string) (*Response, error) {
	f, err := svc.find(id)
	if err != nil {
		return nil, err
	}
	return toResponse(f, lang), nil
}

func (svc *Service) ListFoods(q ListQuery, lang string) (*ListResponse, error) {
	foods, total, err := svc.repo.List(strings.TrimSpace(q.Q), q.Missing, q.IncludeNotDish, (q.Page-1)*q.Size, q.Size)
	if err != nil {
		return nil, err
	}
	items := make([]Response, len(foods))
	for i := range foods {
		items[i] = *toResponse(&foods[i], lang)
	}
	return &ListResponse{Items: items, Total: total, Page: q.Page, Size: q.Size}, nil
}

func (svc *Service) UpdateFood(id uint, req *UpdateRequest) (*Response, error) {
	f, err := svc.find(id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		f.Name = *req.Name
	}
	if req.Label != nil {
		if f.Label, err = svc.label(*req.Label, id); err != nil {
			return nil, err
		}
	}
	if req.SearchKey != nil {
		f.SearchKey = req.SearchKey
	}
	if req.Description != nil {
		f.Description = req.Description
	}
	if req.Region != nil {
		f.Region = emptyToNil(*req.Region)
	}
	if req.Vegetarian != nil {
		f.Vegetarian = emptyToNil(*req.Vegetarian)
	}
	if req.Topic != nil {
		f.Topic = emptyToNil(*req.Topic)
	}
	if req.NotDish != nil {
		f.NotDish = *req.NotDish
	}

	if err := svc.repo.Update(f); err != nil {
		return nil, err
	}
	return svc.GetFood(id, LangAll) // đọc lại: bản vi vừa đồng bộ
}

func emptyToNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func checkTranslation(lang string, req *TranslationRequest) error {
	if !isLang(lang) {
		return ErrUnsupportedLang
	}
	if strings.TrimSpace(req.Name) == "" {
		return ErrNameRequired
	}
	return nil
}

func newTranslation(foodID uint, lang string, req *TranslationRequest) *FoodTranslation {
	return &FoodTranslation{FoodID: foodID, Lang: lang, Name: strings.TrimSpace(req.Name), Description: req.Description,
		Ingredients: req.Ingredients, Reviewed: req.Reviewed}
}

// SaveTranslation: PUT /admin/foods/:id/translations/:lang
func (svc *Service) SaveTranslation(foodID uint, lang string, req *TranslationRequest) (*TranslationResponse, error) {
	if err := checkTranslation(lang, req); err != nil {
		return nil, err
	}
	if err := svc.ensureFood(foodID); err != nil {
		return nil, err
	}
	t := newTranslation(foodID, lang, req)
	if err := svc.repo.SaveTranslation(t); err != nil {
		return nil, err
	}
	ingredients := t.Ingredients
	if ingredients == nil {
		ingredients = []string{}
	}
	return &TranslationResponse{FoodID: foodID, Lang: lang, Name: t.Name, Description: t.Description,
		Ingredients: ingredients, Reviewed: t.Reviewed, UpdatedAt: t.UpdatedAt}, nil
}

// SetAllergens: PUT /admin/foods/:id/allergens, trả món (lang=all) sau khi lưu
func (svc *Service) SetAllergens(foodID uint, req *AllergensRequest) (*Response, error) {
	codes, err := ValidAllergens(req.Codes)
	if err != nil {
		return nil, err
	}
	if err := svc.ensureFood(foodID); err != nil {
		return nil, err
	}
	if err := svc.repo.ReplaceAllergens(foodID, codes); err != nil {
		return nil, err
	}
	return svc.GetFood(foodID, LangAll)
}

func (svc *Service) DeleteFood(id uint) error {
	err := svc.repo.Delete(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrFoodNotFound
	}
	return err
}

func (svc *Service) ensureFood(foodID uint) error {
	ok, err := svc.repo.FoodExist(foodID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrFoodNotFound
	}
	return nil
}

func (svc *Service) ListImages(foodID uint) ([]ImageResponse, error) {
	if err := svc.ensureFood(foodID); err != nil {
		return nil, err
	}
	images, err := svc.repo.ListImages(foodID)
	if err != nil {
		return nil, err
	}
	res := make([]ImageResponse, len(images))
	for i := range images {
		res[i] = *toImageResponse(&images[i])
	}
	return res, nil
}

func (svc *Service) AddPicture(foodID uint, uploaderID uuid.UUID, req *AddPictureRequest) (*ImageResponse, error) {
	if err := svc.ensureFood(foodID); err != nil {
		return nil, err
	}
	count, maxSort, err := svc.repo.ImageStats(foodID)
	if err != nil {
		return nil, err
	}
	img := &FoodImage{
		FoodID:     foodID,
		UploaderID: &uploaderID,
		URL:        req.URL,
		IsCover:    count == 0,
		SortOrder:  int(maxSort) + 1,
	}
	if err := svc.repo.CreateImage(img); err != nil {
		return nil, err
	}
	return toImageResponse(img), nil
}

func (svc *Service) DeleteImage(foodID, imageID uint) error {
	err := svc.repo.DeleteImage(foodID, imageID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrImageNotFound
	}
	return err
}
