package routes

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nguyenduythuankttk/PBL4/server/internal/device"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/middleware"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/httpx"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

// Giới hạn số lần ghi của mỗi tài khoản (ASVS 2.4.1): chặn script đăng bài, tải ảnh hàng loạt, đốt CPU của AI.
// requireActiveUser gọi cho mọi route cần đăng nhập, nên route mới tự có luật chung anyWrite; việc tốn tài nguyên hay
// hiện ra cho người khác thì thêm dòng vào quotas. Quản trị viên không bị giới hạn; khoá máy quét thì có, vì ai cũng tự
// tạo được khoá và khoá nằm trong máy đặt ngoài quán.
type quota struct {
	kind              string // các route cùng kind đếm chung
	minute, day       int
	newMinute, newDay int // tài khoản dưới newAccount tuổi: tạo tài khoản ảo hàng loạt thì mỗi cái làm được rất ít
}

const newAccount = 24 * time.Hour

var (
	anyWrite   = quota{"write", 60, 3000, 60, 1000}
	postQ      = quota{"post", 5, 50, 2, 10}
	commentQ   = quota{"comment", 20, 300, 10, 60}
	reviewQ    = quota{"review", 5, 30, 3, 5}
	uploadQ    = quota{"upload", 30, 300, 15, 60} // 1 bài tối đa 10 ảnh
	scanQ      = quota{"scan", 20, 300, 10, 100}
	frameQ     = quota{"frame", 300, 30000, 300, 10000} // app gửi 2 khung/giây
	checkinQ   = quota{"checkin", 10, 50, 10, 20}
	suggestQ   = quota{"suggest", 10, 30, 5, 10}
	photoQ     = quota{"photo", 20, 100, 10, 30}      // ảnh góp để dạy AI, admin phải xem từng ảnh
	storeQ     = quota{"store", 10, 30, 5, 10}        // tạo rồi bỏ quán, gửi rồi huỷ yêu cầu nhận quán liên tục
	translateQ = quota{"translate", 60, 500, 60, 200} // mỗi phút đã có hạn chặt hơn trong internal/translate
	routeQ     = quota{"route", 10, 100, 10, 30}      // mỗi lần là 1 lượt gọi Vietmap; đổi bộ lọc là tìm lại nên không siết theo phút

	// máy quét. Tài khoản mới cũng cần máy chạy cả ngày nên không siết thêm
	cameraQ    = quota{"camera", 300, 350000, 300, 350000} // 1 khung/giây lúc chờ, 4 khung/giây lúc quét, kể cả quét suốt ngày
	kioskQ     = quota{"kiosk", 30, 3000, 30, 3000}
	heartbeatQ = quota{"heartbeat", 60, 20000, 60, 20000} // mỗi máy 1 lần/phút
)

// khoá: "<method> <đường dẫn route sau /api/v1>"
var quotas = map[string]quota{
	"POST /posts":                   postQ,
	"POST /posts/:post_id/comments": commentQ,
	"POST /posts/:post_id/comments/:comment_id/replies": commentQ,
	"POST /stores/:id/reviews/:review_id/replies":       commentQ,
	"POST /foods/:id/reviews/:review_id/replies":        commentQ,
	"POST /stores/:id/reviews":                          reviewQ,
	"POST /foods/:id/reviews":                           reviewQ,
	"POST /uploads":                                     uploadQ,
	"PUT /users/me/avatar":                              uploadQ,
	"POST /users/me/store/images":                       uploadQ,
	"POST /scans":                                       scanQ,
	"POST /scan-sessions":                               scanQ,
	"POST /scan-sessions/:id/frames":                    frameQ,
	"POST /checkins":                                    checkinQ,
	"POST /store-suggestions":                           suggestQ,
	"POST /food-suggestions":                            suggestQ,
	"POST /training-photos":                             photoQ,
	"POST /stores/:id/claim":                            storeQ,
	"POST /users/me/store":                              storeQ,
	"POST /translate":                                   translateQ,
	"POST /stores/along-route":                          routeQ,
	"POST /devices/frames":                              cameraQ,
	"POST /devices/scans":                               kioskQ,
	"POST /devices/recognitions":                        kioskQ,
	"POST /devices/scan-start":                          kioskQ,
	"POST /devices/heartbeat":                           heartbeatQ,
}

var writes = ratelimit.New() // khoá theo mã tài khoản, mã máy nên cả chương trình dùng chung 1 cái

// allowWrite: false = quá hạn, đã trả 429 kèm Retry-After. Lần gọi bị từ chối vì lý do khác (400, 404) vẫn tính.
func allowWrite(c *gin.Context, u *user.User) bool {
	who, scanner := u.UserID.String(), device.CurrentDeviceID(c)
	admin := middleware.IsAdminRole(c.GetString(middleware.ContextRole))
	if c.Request.Method == http.MethodGet || admin && scanner == 0 {
		return true
	}
	if admin { // máy do quản trị viên tạo: mỗi máy 1 hạn. Máy của người dùng gộp theo chủ, tạo thêm khoá không được thêm lượt
		who = fmt.Sprint("device ", scanner)
	}
	q, ok := quotas[c.Request.Method+" "+strings.TrimPrefix(c.FullPath(), "/api/v1")]
	if !ok {
		q = anyWrite
	}
	minute, day := q.minute, q.day
	if time.Since(u.CreatedAt) < newAccount {
		minute, day = q.newMinute, q.newDay
	}
	wait := writes.Take(q.kind+" "+who,
		ratelimit.Rule{Max: minute, Per: time.Minute}, ratelimit.Rule{Max: day, Per: 24 * time.Hour})
	if wait > 0 {
		httpx.TooMany(c, wait)
		return false
	}
	return true
}
