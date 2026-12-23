package routes

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/nguyenduythuankttk/PBL4/server/internal/food"
	"github.com/nguyenduythuankttk/PBL4/server/internal/store"
	"github.com/nguyenduythuankttk/PBL4/server/internal/user"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/ratelimit"
)

// ASVS 1.2.4, 1.3: câu lệnh SQL, toán tử MongoDB, thẻ HTML do người dùng gõ chỉ là chữ: lưu và trả về nguyên văn (web, app tự
// hiện dạng chữ), tìm kiếm không khớp gì, không bảng nào bị đụng tới.
func TestInjectedTextStaysText(t *testing.T) {
	a := newFullAPI(t, true)
	st := store.Store{Name: "Quán", Address: "Đà Nẵng", Latitude: 16.05, Longitude: 108.2}
	fd := food.Food{Name: "Phở", Label: "pho"}
	a.db.Create(&st)
	a.db.Create(&fd)
	_, tok := a.user("khach", "user", 48*time.Hour)

	for _, evil := range []string{
		`'; DROP TABLE users; --`,
		`x' OR '1'='1`,
		`" OR ""="`,
		`{"$ne": null}`,
		`$where: function() { return true }`,
		`<script>alert(1)</script><img src=x onerror=alert(1)>`,
		`%_!\ {{7*7}} ${7*7}`,
	} {
		writes = ratelimit.New() // 5 bài mỗi phút
		post := a.call(201, tok, "POST", "/posts", map[string]any{"caption": evil, "image_urls": []string{"http://img/a.jpg"}})
		path := fmt.Sprint("/posts/", post["post_id"])
		if got := a.call(200, "", "GET", path, nil)["caption"]; got != evil {
			t.Errorf("bài đăng %q thành %q", evil, got)
		}
		a.call(201, tok, "POST", path+"/comments", map[string]any{"content": evil})
		if got := first(a.call(200, "", "GET", path+"/comments", nil))["content"]; got != evil {
			t.Errorf("bình luận %q thành %q", evil, got)
		}
		a.call(200, tok, "PATCH", "/users/me", map[string]any{"username": evil})
		if got := a.call(200, tok, "GET", "/users/me", nil)["username"]; got != evil {
			t.Errorf("tên %q thành %q", evil, got)
		}
		a.call(201, tok, "POST", "/users/me/search-history", map[string]any{"keyword": evil})
		if got := first(a.call(200, tok, "GET", "/users/me/search-history?q="+url.QueryEscape(evil), nil))["keyword"]; got != evil {
			t.Errorf("lịch sử tìm %q thành %q", evil, got)
		}
		for _, list := range []string{"/stores?q=", "/foods?q="} {
			if n := a.call(200, "", "GET", list+url.QueryEscape(evil), nil)["total"]; n != float64(0) {
				t.Errorf("%s%s khớp %v dòng", list, evil, n)
			}
		}
	}

	// toán tử MongoDB / kiểu lạ ở chỗ chờ chữ: từ chối, không chuyển thành điều kiện lọc
	op := map[string]any{"$ne": ""}
	a.call(400, "", "POST", "/auth/login", map[string]any{"email": op, "password": op})
	a.call(400, tok, "POST", "/posts", map[string]any{"caption": op, "image_urls": []string{"http://img/a.jpg"}})
	a.call(400, "", "GET", "/posts?user_id="+url.QueryEscape(`{"$ne":""}`), nil)
	a.call(400, "", "GET", "/stores?q="+strings.Repeat("a", 256), nil)

	var users, stores int64
	a.db.Model(&user.User{}).Count(&users)
	a.db.Model(&store.Store{}).Count(&stores)
	if users != 1 || stores != 1 {
		t.Fatalf("còn %d tài khoản, %d quán, muốn 1 và 1", users, stores)
	}
}

func first(page map[string]any) map[string]any {
	if items, _ := page["items"].([]any); len(items) > 0 {
		return items[0].(map[string]any)
	}
	return nil
}
