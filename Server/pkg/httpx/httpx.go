package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"go.mongodb.org/mongo-driver/v2/bson"
)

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

// BindError trả 400 khi đọc dữ liệu gửi lên lỗi (ShouldBindJSON / ShouldBindQuery / ShouldBind), không đưa chữ của
// thư viện ra ngoài (N5-H9):
//   - sai luật kiểm (binding:"required,max=…"): mỗi trường 1 dòng
//     "Key: '<Trường>' Error:Field validation for '<Trường>' failed on the '<luật>' tag" — đúng dạng web đang dịch
//     (translateValidation trong Web/js/shared/api.js), chỉ bỏ tên struct Go;
//   - JSON hỏng, sai kiểu dữ liệu, thiếu body: "malformed request".
func BindError(c *gin.Context, err error) {
	c.JSON(http.StatusBadRequest, gin.H{"error": BindMessage(err)})
}

// BindJSONAfter đọc body JSON vào obj như ShouldBindJSON nhưng gọi prepare (vd bỏ khoảng trắng 2 đầu) trước khi
// kiểm luật binding, để luật required / max áp lên giá trị đã chuẩn hoá. Lỗi thì đã ghi 400, caller chỉ cần return.
func BindJSONAfter(c *gin.Context, obj any, prepare func()) bool {
	err := json.NewDecoder(c.Request.Body).Decode(obj)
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
