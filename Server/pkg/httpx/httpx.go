package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// maxJSON: hạn cho mọi body JSON đọc bằng c.ShouldBindJSON / BindJSONAfter. Đặt ở chỗ đọc JSON chứ không xét
// Content-Type, vì client bỏ hay ghi sai Content-Type thì Gin vẫn đọc. Ảnh và file import có hạn riêng ở handler.
const maxJSON = 1 << 20

type limitedJSON struct{ binding.BindingBody }

func (b limitedJSON) Bind(req *http.Request, obj any) error {
	if req != nil && req.Body != nil {
		req.Body = http.MaxBytesReader(nil, req.Body, maxJSON)
	}
	return b.BindingBody.Bind(req, obj)
}

func init() { binding.JSON = limitedJSON{binding.JSON} }

func ParseID(c *gin.Context, name string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + name})
		return 0, false
	}
	return uint(id), true
}

// ParseObjectID: id của dữ liệu lưu trong MongoDB (24 ký tự hex), sai thì đã ghi 400
func ParseObjectID(c *gin.Context, name string) (bson.ObjectID, bool) {
	id, err := bson.ObjectIDFromHex(c.Param(name))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + name})
		return id, false
	}
	return id, true
}

// TooMany trả 429 kèm Retry-After (giây, làm tròn lên).
func TooMany(c *gin.Context, wait time.Duration) {
	c.Header("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
}

// ClientKey: khoá để giới hạn theo IP. IPv6 gộp theo /64 (1 máy có sẵn cả dải đó để đổi). "" = IP trong mạng riêng.
func ClientKey(c *gin.Context) string {
	ip, err := netip.ParseAddr(c.ClientIP())
	if err != nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return ""
	}
	if ip = ip.Unmap(); ip.Is6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.String()
}

// BindError trả 400 khi đọc dữ liệu gửi lên lỗi (ShouldBindJSON / ShouldBindQuery / ShouldBind), không đưa chữ của
// thư viện ra ngoài (N5-H9):
//   - sai luật kiểm (binding:"required,max=…"): mỗi trường 1 dòng
//     "Key: '<Trường>' Error:Field validation for '<Trường>' failed on the '<luật>' tag" — đúng dạng web đang dịch
//     (translateValidation trong Web/js/shared/api.js), chỉ bỏ tên struct Go;
//   - JSON hỏng, sai kiểu dữ liệu, thiếu body: "malformed request".
func BindError(c *gin.Context, err error) {
	c.JSON(http.StatusBadRequest, gin.H{"error": BindMessage(err)})
}

// BindInput: POST đọc JSON, GET đọc query. Dùng cho route nhận vị trí người dùng: app gửi POST để vị trí không nằm trên URL
// (ASVS 14.2.1), nơi proxy và công cụ xem request giữ lại. GET còn cho màn kiosk trên web và bản app trước 12/2026.
func BindInput(c *gin.Context, obj any) error {
	if c.Request.Method == http.MethodPost {
		return c.ShouldBindJSON(obj)
	}
	return c.ShouldBindQuery(obj)
}

// BindJSONAfter đọc body JSON vào obj như ShouldBindJSON nhưng gọi prepare (vd bỏ khoảng trắng 2 đầu) trước khi
// kiểm luật binding, để luật required / max áp lên giá trị đã chuẩn hoá. Lỗi thì đã ghi 400, caller chỉ cần return.
func BindJSONAfter(c *gin.Context, obj any, prepare func()) bool {
	err := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxJSON)).Decode(obj)
	if err == nil {
		prepare()
		err = binding.Validator.ValidateStruct(obj)
	}
	if err != nil {
		BindError(c, err)
		return false
	}
	return true
}

// BindMessage: chữ lỗi BindError trả ra (dùng riêng khi kiểm từng phần tử, vd từng món của file import)
func BindMessage(err error) string {
	var fields validator.ValidationErrors
	if !errors.As(err, &fields) {
		return "malformed request"
	}
	lines := make([]string, len(fields))
	for i, f := range fields {
		lines[i] = fmt.Sprintf("Key: '%s' Error:Field validation for '%s' failed on the '%s' tag", f.Field(), f.Field(), f.Tag())
	}
	return strings.Join(lines, "\n")
}
