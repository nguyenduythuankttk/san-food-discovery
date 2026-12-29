package training

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/scan"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Ảnh khách góp để dạy AI: báo từ kết quả quét ("Không có trong này"), gửi từ màn "Chưa rõ", hoặc theo lời kêu gọi góp ảnh.
// Để bảng riêng, không ghi vào scans: ảnh góp không phải lượt quét nên không được tính vào thống kê, lịch sử quét, sticker.
type TrainingPhoto struct {
	PhotoID   uint      `gorm:"primaryKey"`
	UserID    uuid.UUID `gorm:"type:char(36);not null;index"`
	ScanID    *uint     `gorm:"uniqueIndex"`                // báo từ lượt quét này (của chính người gửi), mỗi lượt 1 dòng
	FoodID    *uint     `gorm:"index"`                      // món khách chọn; admin nhận thì là món admin chốt
	Name      string    `gorm:"type:varchar(255);not null"` // tên món khách gõ, trống = không biết
	ImageURL  string    `gorm:"type:varchar(512);not null"` // trống = ảnh khách gửi riêng đã bị bỏ và xoá file
	CreatedAt time.Time
	// NULL = chờ duyệt, approved | rejected (như scans.training_status)
	TrainingStatus *string `gorm:"type:varchar(10);index"`
}

// PhotoCall: lời kêu gọi góp ảnh cho 1 món, app hiện trong màn chuông tới khi đủ Target ảnh. Đóng = xoá dòng.
type PhotoCall struct {
	FoodID    uint      `gorm:"primaryKey;autoIncrement:false"`
	Target    int       `gorm:"not null"`
	CreatedAt time.Time // chỉ đếm ảnh gửi từ lúc này; đóng rồi mở lại thì đếm lại từ 0
}

type photoRequest struct {
	Image  *multipart.FileHeader `form:"image" json:"-"`
	ScanID uint                  `form:"scan_id" json:"scan_id"`
	FoodID uint                  `form:"food_id" json:"food_id"`
	Name   string                `form:"name" json:"name" binding:"max=255"`
}

// SendPhoto: POST /training-photos. Multipart có `image`, hoặc JSON có `scan_id` (dùng lại ảnh lượt quét của chính mình);
// kèm `food_id` hoặc `name`, bỏ trống cả hai khi khách không biết món. Ảnh chỉ vào kho dạy AI sau khi admin nhận.
func (h *Handler) SendPhoto(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	// chừa 64KB cho các ô chữ và phần header multipart
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, scan.MaxImageSize+64<<10)
	var req photoRequest
	if err := c.ShouldBind(&req); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image too large (max 5MB)"})
			return
		}
		httpx.BindError(c, err)
		return
	}
	if (req.Image != nil) == (req.ScanID != 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "send image or scan_id"})
		return
	}
	db := h.svc.repo.db.WithContext(c.Request.Context())
	p := TrainingPhoto{UserID: userID, Name: strings.TrimSpace(req.Name)}
	if req.FoodID != 0 {
		if !h.requireDish(c, req.FoodID) {
			return
		}
		p.FoodID = &req.FoodID
	}
	if req.ScanID != 0 {
		sc, err := scan.NewRepository(db).FindVisible(req.ScanID, userID)
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && sc.ImageURL == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": scan.ErrScanNotFound.Error()})
			return
		}
		if err != nil {
			respondError(c, err)
			return
		}
		p.ScanID, p.ImageURL = &req.ScanID, sc.ImageURL
	} else {
		urls, ok := h.images.Images(c, 1)
		if !ok {
			return
		}
		p.ImageURL = urls[0]
	}
	res := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&p)
	id, err := p.PhotoID, res.Error
	if err == nil && res.RowsAffected == 0 { // lượt quét này đã báo: đổi câu trả lời khi còn chờ duyệt, không thêm dòng
		of := func() *gorm.DB { return db.Model(&TrainingPhoto{}).Where("scan_id = ?", req.ScanID) }
		err = of().Where("training_status IS NULL").Updates(map[string]any{"name": p.Name, "food_id": p.FoodID}).Error
		if err == nil {
			err = of().Select("photo_id").Scan(&id).Error
		}
	}
	if err != nil {
		if req.Image != nil {
			h.images.Discard(c, []string{p.ImageURL})
		}
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"photo_id": id})
}

// requireDish: món phải có thật và là món ăn (nhóm để dạy AI như đồ điện tử thì khách không thấy). false = đã trả lỗi.
func (h *Handler) requireDish(c *gin.Context, id uint) bool {
	ok, err := food.NewRepository(h.svc.repo.db.WithContext(c.Request.Context())).DishExist(id)
	if err != nil {
		respondError(c, err)
		return false
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": food.ErrFoodNotFound.Error()})
	}
	return ok
}

// PhotoItem: 1 ảnh chờ duyệt. Không kèm người gửi, như danh sách ảnh quét của admin.
type PhotoItem struct {
	PhotoID    uint      `json:"photo_id"`
	ScanID     *uint     `json:"scan_id"`
	FoodID     *uint     `json:"food_id"` // null: khách không chọn món, hoặc món đã bị xoá
	FoodName   string    `json:"food_name"`
	Name       string    `json:"name"`
	ImageURL   string    `json:"image_url"`
	Predicted  string    `json:"predicted"`  // món AI đoán đứng đầu, chỉ khi báo từ một lượt quét
	Confidence *float64  `json:"confidence"` // của món đó
	CreatedAt  time.Time `json:"created_at"`
}

// Photos: GET /admin/training-photos?page=&size=, ảnh khách góp chờ duyệt, mới nhất trước
func (h *Handler) Photos(c *gin.Context) {
	var q candidateQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	ctx := c.Request.Context()
	db := h.svc.repo.db.WithContext(ctx)
	pending := func() *gorm.DB { return db.Model(&TrainingPhoto{}).Where("training_status IS NULL") }
	out := struct {
		Items []PhotoItem `json:"items"`
		Total int64       `json:"total"`
	}{Items: []PhotoItem{}}
	var photos []TrainingPhoto
	err := pending().Count(&out.Total).Error
	if err == nil {
		err = pending().Order("photo_id DESC").Offset((q.Page - 1) * q.Size).Limit(q.Size).Find(&photos).Error
	}
	var foods []food.Food
	if err == nil {
		foods, err = h.svc.repo.foodNames(ctx)
	}
	top := map[uint]scan.ScanResult{} // lượt quét -> món AI đoán đứng đầu
	if err == nil {
		var scans []uint
		for _, p := range photos {
			if p.ScanID != nil {
				scans = append(scans, *p.ScanID)
			}
		}
		var results []scan.ScanResult
		err = db.Where("scan_id IN ?", scans).Where(clause.Eq{Column: clause.Column{Name: "rank"}, Value: 1}).Find(&results).Error
		for _, r := range results {
			top[r.ScanID] = r
		}
	}
	if err != nil {
		respondError(c, err)
		return
	}
	names := make(map[uint]string, len(foods))
	for _, f := range foods {
		names[f.FoodID] = f.Name
	}
	for _, p := range photos {
		it := PhotoItem{PhotoID: p.PhotoID, ScanID: p.ScanID, Name: p.Name, ImageURL: p.ImageURL, CreatedAt: p.CreatedAt}
		if p.FoodID != nil && names[*p.FoodID] != "" {
			it.FoodID, it.FoodName = p.FoodID, names[*p.FoodID]
		}
		if p.ScanID != nil {
			if r, ok := top[*p.ScanID]; ok {
				it.Predicted, it.Confidence = names[r.FoodID], &r.Confidence
			}
		}
		out.Items = append(out.Items, it)
	}
	c.JSON(http.StatusOK, out)
}

// JudgePhoto: POST /admin/training-photos/:id {"approve": bool, "food_id"?: món admin chốt}. Nhận: ảnh vào kho dạy AI của món đó,
// kể cả nhóm không phải món ăn. Bỏ: ảnh khách gửi riêng thì xoá luôn file; ảnh thuộc lượt quét thì lịch sử quét còn dùng, để lại.
func (h *Handler) JudgePhoto(c *gin.Context) {
	id, ok := httpx.ParseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Approve *bool `json:"approve" binding:"required"`
		FoodID  uint  `json:"food_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	ctx := c.Request.Context()
	db := h.svc.repo.db.WithContext(ctx)
	var p TrainingPhoto
	err := db.First(&p, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "photo not found"})
		return
	}
	if err != nil {
		respondError(c, err)
		return
	}
	if p.TrainingStatus != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "photo already reviewed"})
		return
	}
	var dish uint
	var group string
	set := map[string]any{"training_status": candidateRejected}
	if *req.Approve {
		if dish, ok = h.photoDish(c, req.FoodID, p.FoodID); !ok {
			return
		}
		if group, err = photoGroup(db, &p); err != nil {
			respondError(c, err)
			return
		}
		set = map[string]any{"training_status": candidateApproved, "food_id": dish}
	} else if p.ScanID == nil {
		set["image_url"] = ""
	}
	// Ghi trạng thái trước khi gửi ảnh, như JudgeCandidate: admin khác bấm cùng lúc nhận 409 ngay
	res := db.Model(&TrainingPhoto{}).Where("photo_id = ? AND training_status IS NULL", id).Updates(set)
	if res.Error != nil {
		respondError(c, res.Error)
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "photo already reviewed"})
		return
	}
	switch {
	case *req.Approve:
		if !h.addSample(c, dish, group, p.ImageURL) { // AI không nhận: trả ảnh về chờ duyệt với món khách chọn
			undo := h.svc.repo.db.WithContext(context.WithoutCancel(ctx)).Model(&TrainingPhoto{}).
				Where("photo_id = ? AND training_status = ?", id, candidateApproved).
				Updates(map[string]any{"training_status": nil, "food_id": p.FoodID})
			if undo.Error != nil {
				log.Printf("training: tra anh gop %d ve cho duyet: %v", id, undo.Error)
			}
			return
		}
	case p.ScanID == nil && h.images != nil:
		h.images.Discard(c, []string{p.ImageURL})
	}
	c.JSON(http.StatusOK, gin.H{"photo_id": id, "training_status": set["training_status"]})
}

// photoDish: món để nhận ảnh vào, admin chọn thì theo admin, không thì món khách chọn. false = đã trả lỗi.
func (h *Handler) photoDish(c *gin.Context, picked uint, guess *uint) (uint, bool) {
	foods := food.NewRepository(h.svc.repo.db.WithContext(c.Request.Context()))
	id := picked
	if id == 0 && guess != nil {
		id = *guess
	}
	exists, err := foods.FoodExist(id)
	if err != nil {
		respondError(c, err)
		return 0, false
	}
	if !exists && picked != 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": food.ErrFoodNotFound.Error()})
		return 0, false
	}
	if !exists { // khách không chọn món, hoặc món khách chọn đã bị xoá
		c.JSON(http.StatusBadRequest, gin.H{"error": "food_id required"})
		return 0, false
	}
	return id, true
}

// photoGroup: tên đợt chụp trong kho ảnh. Ảnh một người gửi trong cùng ngày tính là một đợt: AI không được chia ảnh cùng một đĩa
// vào cả tập train lẫn tập test. Mở đầu bằng "scan-" như ảnh quét: ảnh của khách, train_kaggle.py không gửi lên Kaggle.
func photoGroup(db *gorm.DB, p *TrainingPhoto) (string, error) {
	y, m, d := p.CreatedAt.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, p.CreatedAt.Location())
	var first uint
	err := db.Model(&TrainingPhoto{}).Select("MIN(photo_id)").
		Where("user_id = ? AND created_at >= ? AND created_at < ?", p.UserID, day, day.AddDate(0, 0, 1)).Scan(&first).Error
	return fmt.Sprintf("scan-gop-%d", first), err
}

type PhotoCallItem struct {
	FoodID    uint      `json:"food_id"`
	FoodName  string    `json:"food_name"`
	Label     string    `json:"label"`
	ImageURL  string    `json:"image_url"` // ảnh bìa của món, chỉ có ở GET /photo-calls
	Target    int       `json:"target"`
	Received  int       `json:"received"` // đã nhận + chờ duyệt, từ lúc mở lời kêu gọi
	Approved  int       `json:"approved"`
	Mine      int       `json:"mine"` // phần của người đang gọi trong Received
	CreatedAt time.Time `json:"created_at"`
}

// photoCalls: mọi lời kêu gọi đang mở, mới nhất trước. JOIN foods: món đã xoá, hoặc đã đổi
// thành nhóm không phải món ăn (khách gửi ảnh sẽ bị từ chối), thì lời kêu gọi của nó không hiện.
func (h *Handler) photoCalls(ctx context.Context, me uuid.UUID) ([]PhotoCallItem, error) {
	items := []PhotoCallItem{}
	err := h.svc.repo.db.WithContext(ctx).Raw(`SELECT c.food_id, c.target, c.created_at, f.name AS food_name, f.label,
			COUNT(p.photo_id) AS received,
			COALESCE(SUM(CASE WHEN p.training_status = ? THEN 1 ELSE 0 END), 0) AS approved,
			COALESCE(SUM(CASE WHEN p.user_id = ? THEN 1 ELSE 0 END), 0) AS mine
		FROM photo_calls c JOIN foods f ON f.food_id = c.food_id AND NOT f.not_dish
		LEFT JOIN training_photos p ON p.food_id = c.food_id AND p.created_at >= c.created_at
			AND (p.training_status IS NULL OR p.training_status <> ?)
		GROUP BY c.food_id, c.target, c.created_at, f.name, f.label
		ORDER BY c.created_at DESC, c.food_id`, candidateApproved, me, candidateRejected).Scan(&items).Error
	for i := range items {
		items[i].Label = food.CanonicalLabel(items[i].Label)
	}
	return items, err
}

// PhotoCalls: GET /photo-calls, các lời kêu gọi chưa đủ ảnh (thẻ trong màn chuông của app), tên món theo ngôn ngữ của app
func (h *Handler) PhotoCalls(c *gin.Context) {
	me, _ := middleware.UserID(c)
	ctx := c.Request.Context()
	calls, err := h.photoCalls(ctx, me)
	if err != nil {
		respondError(c, err)
		return
	}
	foods, lang := food.NewService(food.NewRepository(h.svc.repo.db.WithContext(ctx))), food.PickLang(c)
	if lang == food.LangAll {
		lang = food.LangVI
	}
	open := []PhotoCallItem{}
	for _, it := range calls {
		if it.Received >= it.Target {
			continue
		}
		f, err := foods.GetFood(it.FoodID, lang)
		if err != nil {
			respondError(c, err)
			return
		}
		it.FoodName = f.Name
		if len(f.ImageURLs) > 0 {
			it.ImageURL = f.ImageURLs[0]
		}
		open = append(open, it)
	}
	c.JSON(http.StatusOK, open)
}

// AdminPhotoCalls: GET /admin/photo-calls, cả lời kêu gọi đã đủ ảnh
func (h *Handler) AdminPhotoCalls(c *gin.Context) {
	me, _ := middleware.UserID(c)
	calls, err := h.photoCalls(c.Request.Context(), me)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, calls)
}

// OpenPhotoCall: PUT /admin/photo-calls/:food_id {"target": số ảnh cần}. Đang mở thì chỉ đổi số ảnh cần, không đếm lại.
func (h *Handler) OpenPhotoCall(c *gin.Context) {
	id, ok := httpx.ParseID(c, "food_id")
	if !ok {
		return
	}
	var req struct {
		Target int `json:"target" binding:"required,min=1,max=1000"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if !h.requireDish(c, id) {
		return
	}
	c.Set(audit.ContextDetail, fmt.Sprintf("cần %d ảnh", req.Target))
	err := h.svc.repo.db.WithContext(c.Request.Context()).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "food_id"}}, DoUpdates: clause.AssignmentColumns([]string{"target"}),
	}).Create(&PhotoCall{FoodID: id, Target: req.Target}).Error
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"food_id": id, "target": req.Target})
}

// ClosePhotoCall: DELETE /admin/photo-calls/:food_id. Ảnh đã gửi vẫn ở lại chờ duyệt.
func (h *Handler) ClosePhotoCall(c *gin.Context) {
	id, ok := httpx.ParseID(c, "food_id")
	if !ok {
		return
	}
	if err := h.svc.repo.db.WithContext(c.Request.Context()).Delete(&PhotoCall{}, id).Error; err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
