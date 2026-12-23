package auth

import (
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/nguyenduythuankttk/PBL4/server/internal/audit"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
)

// Tài khoản quản trị, chỉ superadmin gọi (routes/auth.go): xem danh sách và thêm admin.
// Admin đăng nhập trang quản trị bằng email + mật khẩu superadmin đặt, rồi tự đổi mật khẩu ở Hồ sơ.

type CreateAdminRequest struct {
	Username string `json:"username" binding:"required,min=3,max=255"`
	Email    string `json:"email" binding:"required,email,max=255"`
	Password string `json:"password" binding:"required,min=12"`
}

type AdminResponse struct {
	UserID    uuid.UUID `json:"user_id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"` // superadmin | admin
	CreatedAt time.Time `json:"created_at"`
	TOTP      bool      `json:"totp_enabled"` // đã bật xác thực 2 lớp
}

func adminResponse(u *user.User) AdminResponse {
	return AdminResponse{UserID: u.UserID, Username: u.UserName, Email: u.Email, Role: u.Role, CreatedAt: u.CreatedAt}
}

func (s *Service) ListAdmins() ([]AdminResponse, error) {
	users, err := s.users.ListByRoles("superadmin", "admin")
	if err != nil {
		return nil, err
	}
	var on []uuid.UUID
	if err := s.repo.db.Model(&TOTP{}).Where("enabled_at IS NOT NULL").Pluck("user_id", &on).Error; err != nil {
		return nil, err
	}
	res := make([]AdminResponse, len(users))
	for i := range users {
		res[i] = adminResponse(&users[i])
		res[i].TOTP = slices.Contains(on, users[i].UserID)
	}
	return res, nil
}

// CreateAdmin: không qua OTP như đăng ký; email coi như đã xác thực vì superadmin khai, như ADMIN_EMAIL trong .env
func (s *Service) CreateAdmin(req *CreateAdminRequest) (*AdminResponse, error) {
	taken, err := s.users.EmailTaken(req.Email, uuid.Nil) // tính cả tài khoản đã xoá: email vẫn giữ chỗ trong bảng
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrEmailTaken
	}
	verifiedAt := time.Now()
	u := &user.User{UserName: req.Username, Email: req.Email, Role: "admin", EmailVerifiedAt: &verifiedAt}
	hash, err := hashPassword(req.Password, u)
	if err != nil {
		return nil, err
	}
	u.PasswordHash = &hash
	if err := s.users.Create(u); err != nil {
		return nil, err // 2 lần thêm cùng email cùng lúc: gorm.ErrDuplicatedKey, respondError trả 409
	}
	// ai lấy được phiên của superadmin cũng thêm được một admin cho mình để ở lại: báo mọi superadmin
	if supers, err := s.users.ListByRoles("superadmin"); err == nil {
		for _, su := range supers {
			s.notify(su.Email, "Vừa thêm một quản trị viên", "Tài khoản "+u.Email+" vừa được thêm làm quản trị viên.\r\n"+
				"Nếu không phải bạn làm, hãy gỡ tài khoản đó ở trang Quản trị viên rồi đổi mật khẩu của bạn.")
		}
	}
	res := adminResponse(u)
	return &res, nil
}

// RemoveAdmin: hạ tài khoản quản trị xuống người dùng thường (nghỉ việc, lộ tài khoản): mất quyền ngay, mọi phiên phải đăng
// nhập lại, 2 lớp bị gỡ. Không tự hạ mình để luôn còn người quản lý.
func (s *Service) RemoveAdmin(caller, id uuid.UUID) error {
	if caller == id {
		return ErrForbidden
	}
	if _, err := s.adminUser(id); err != nil {
		return err
	}
	// máy quét người đó tạo về tay người gỡ: chủ máy đổi được khoá, xoá được máy, và xoá tài khoản thì máy mất theo
	if err := s.repo.db.Table("devices").Where("owner_id = ?", id).Update("owner_id", caller).Error; err != nil {
		return err
	}
	if err := s.repo.revokeSessions(id, map[string]any{"role": "user"}, time.Now()); err != nil {
		return err
	}
	return s.repo.db.Delete(&TOTP{}, "user_id = ?", id).Error
}

// DELETE /admin/admins/:id
func (h *Handler) RemoveAdmin(c *gin.Context) { h.onAdmin(c, h.svc.RemoveAdmin) }

// GET /admin/admins
func (h *Handler) ListAdmins(c *gin.Context) {
	res, err := h.svc.ListAdmins()
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// POST /admin/admins
func (h *Handler) CreateAdmin(c *gin.Context) {
	req, ok := bind[CreateAdminRequest](c)
	if !ok {
		return
	}
	res, err := h.svc.CreateAdmin(req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Set(audit.ContextDetail, "admin "+res.UserID.String())
	c.JSON(http.StatusCreated, res)
}
