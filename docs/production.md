# Triển khai PBL4 với dữ liệu thật

## Chuẩn bị

Dùng hai tệp Compose cùng nhau. Cấu hình mặc định dành cho demo. Cấu hình production giả định reverse proxy chạy trên cùng máy và hỗ trợ cú pháp Compose `!reset`, `!override` (đã thử với Docker Compose 2.40.3). Dùng thư mục triển khai và project Compose riêng để không dùng chung volume demo. Không đổi tên project đã có dữ liệu trước khi có kế hoạch di chuyển.

1. Tạo tệp môi trường giới hạn quyền đọc, nằm ngoài Git. Khởi đầu từ `.env.example`. Cấu hình production chỉ truyền các biến đã khai báo vào API. Tạo tài khoản MySQL cho DB ứng dụng. Tạo tài khoản MongoDB riêng có quyền cần thiết trên DB ứng dụng và đặt `MONGO_APP_URI` trỏ tới dịch vụ `mongo`. Không dùng tài khoản tạo bởi `MONGO_USER` cho API: đó là tài khoản quản trị, API sẽ từ chối khởi động. Nếu tạo DB mới, khởi tạo riêng DB và cấp quyền trước khi bật API. Không nạp bản dump demo.
2. Đặt `PBL4_ENV=production`, `COOKIE_SECURE=true`, `VITE_API_URL=https://api.example.org`, `ADMIN_WEB_URL=https://admin.example.org` với tên miền thực. Danh sách origin cách nhau bằng dấu phẩy, không dùng đường dẫn hoặc ký tự đại diện. Để web quản trị và API chung tên miền gốc như ví dụ này: khác tên miền gốc thì Safari trước bản 26.2 chặn cookie phiên, admin phải đăng nhập lại mỗi lần tải lại trang. Cập nhật callback HTTPS trong cả OAuth và cấu hình dịch vụ. Đặt `UPLOAD_PUBLIC_URL` cho kho cục bộ hoặc đủ thông tin R2 và URL HTTPS của bucket. Chỉ sử dụng URL công khai cho dữ liệu được phép công khai. Tạo `AI_INTERNAL_KEY` bằng `openssl rand -hex 32`: API và dịch vụ AI dùng chung khóa này, thiếu hoặc lệch thì AI từ chối mọi yêu cầu. `TRUSTED_PROXIES` là địa chỉ reverse proxy mà API được tin khi đọc IP khách. Giá trị mặc định đủ cho nginx chạy cùng máy như mẫu ở bước 4. Proxy ở máy khác thì đặt đúng IP của nó, không đặt dải của người dùng. Đặt sai thì giới hạn đăng nhập tính chung mọi người vào một IP, hoặc kẻ tấn công tự khai được IP.
3. Tạo riêng khóa JWT ngẫu nhiên từ ít nhất 32 byte ngẫu nhiên, lưu theo tên biến hiện hữu `JWT_SECERT`. Chính sách mặc định cho access token là 15 phút và refresh token là 7 ngày (`JWT_REFESH=168h`). Có thể rút ngắn. SMTP phải hỗ trợ STARTTLS, có `SMTP_HOST` và `SMTP_FROM`. Xác nhận gửi thư trên hộp thư kiểm thử riêng. Để trống `ADMIN_EMAIL` và `ADMIN_PASSWORD` sau lần cấp superadmin đầu tiên. Khi cấp mới dùng mật khẩu riêng 16–72 byte, sau đó xác nhận quyền và gỡ hai biến.
   Production bắt buộc admin bật xác thực 2 lớp. Lần đăng nhập đầu, admin chỉ mở được mục **Xác thực 2 lớp** trong trang Hồ sơ. Lưu các mã dự phòng ở nơi riêng. Mất cả điện thoại lẫn mã dự phòng: superadmin gỡ ở trang Quản trị viên, hoặc người vận hành chạy lệnh dưới. Khóa 2 lớp được mã hóa bằng `JWT_SECERT`, nên đổi `JWT_SECERT` thì từng admin phải gỡ rồi bật lại 2 lớp. Người dùng không bị đăng xuất: app và web tự lấy token mới.

   ```sh
   docker compose --env-file /duong-dan-bao-mat/pbl4.env -f docker-compose.yml -f docker-compose.production.yml run --rm api api --reset-totp admin@example.org
   ```
4. Với tên miền thực và chứng chỉ còn hiệu lực, điều chỉnh [mẫu nginx](../deploy/nginx-pbl4.conf) gồm tên máy, đường dẫn chứng chỉ và cổng đích. Kiểm tra bằng `nginx -t` trước khi áp dụng. Chỉ cho phép cổng web đã duyệt qua tường lửa. Giữ quyền quản trị hạ tầng trên kênh riêng. Không công bố cổng DB, AI hay cổng trực tiếp của API và Web. Kiểm tra log cả proxy lẫn ứng dụng không ghi mã xác thực và thông tin cá nhân.
5. Khi phát hành Android dùng `-PapiUrl=https://api.example.org` với tên miền thật và `-PfakeApi=false`. Bản kiểm tra CI không ký và dùng URL mẫu. Kiểm tra ứng dụng đã ký trên thiết bị thử trước khi phân phối. Đặt địa chỉ server của kiosk và camera bằng `https://`: firmware kiểm chứng chỉ máy chủ và chỉ nhận `http://` với IP trong mạng nội bộ. Mỗi thiết bị có khóa riêng, khi thu hồi thì tạo lại khóa trên web quản trị và gõ `!xoa` trên máy. Phần chưa chống được (đọc trộm bộ nhớ, cài firmware lạ) ghi trong `Firmware/kiosk/README.txt`. Không tái sử dụng khóa demo.

## Kiểm tra trước phát hành

Chạy từ thư mục gốc. Lệnh đầu dùng dữ liệu giả. Lệnh sau chỉ xác thực cấu hình, không in bí mật hoặc khởi động dịch vụ.

```sh
python3.12 scripts/test_release.py
docker compose --env-file /duong-dan-bao-mat/pbl4.env -f docker-compose.yml -f docker-compose.production.yml config --quiet
```

Khi đã có bản dựng API mới, có thể kiểm tra chính sách cấu hình trước khi chạy migration. Lệnh dưới chỉ tạo một container kiểm tra tạm thời. API thoát ngay sau khi kiểm tra biến môi trường, không mở kết nối DB hoặc cổng HTTP.

```sh
docker compose --env-file /duong-dan-bao-mat/pbl4.env -f docker-compose.yml -f docker-compose.production.yml run --rm --no-deps api api --check-production
```

Giữ nguyên cả hai tham số `-f` và cùng tệp môi trường trong mọi thao tác production. Cấu hình gộp chỉ xuất Web và API qua loopback. Trước khi chuyển lưu lượng, đối chiếu cấu hình proxy, quyền DB, nguồn được phép, chứng chỉ, các cổng lắng nghe và tường lửa thực tế. Lưu bằng chứng đã che dữ liệu nhạy cảm. Kiểm tra đăng nhập, hạ quyền, đăng xuất nhiều thẻ, đổi khóa thiết bị và xóa hồ sơ giả trong môi trường thử. Nếu không đạt, quay về image đã duyệt có schema tương thích. Thực hiện [sao lưu và diễn tập khôi phục](phuc-hoi-du-lieu.md) trước thay đổi schema.

**Biên bản phát hành** cần ghi commit, phiên bản ứng dụng và model, digest image đã dựng, kết quả CI, xác nhận TLS và quyền, người duyệt, thời điểm sao lưu, mức mất dữ liệu và thời gian phục hồi được chấp nhận. Việc kiểm tra mã chỉ chứng minh cấu hình trong kho.

## Quản lý dữ liệu và quyền

| Nhóm | Yêu cầu vận hành | Bằng chứng |
| --- | --- | --- |
| Tài khoản, bài đăng và vị trí | Chỉ thu thập cho tính năng đã giải thích. Chốt thời hạn giữ trước khi bật tính năng. Khi xóa, đối chiếu MySQL, MongoDB, kho ảnh và dữ liệu dẫn xuất. | Mã hồ sơ giả, kết quả từng kho, ngày hoàn tất |
| Ảnh và dữ liệu huấn luyện | Tách theo mục đích, xác nhận quyền sử dụng và ngày hết hạn. Không chuyển ảnh người dùng vào tập huấn luyện theo mặc định. Truy vết phiên bản model và loại mẫu hết quyền khỏi lần huấn luyện tiếp theo. | Người duyệt, phiên bản dữ liệu và model, lịch kiểm tra lại |
| Bản sao và nhật ký | Mã hóa, giới hạn quyền, lập lịch hết hạn. Lưu riêng lịch sử xóa để áp dụng lại khi phục hồi. Nếu dùng R2, kiểm tra phiên bản object và phục hồi riêng. | Hạn giữ được duyệt theo từng kho, biên bản diễn tập |
| Quyền quản trị và thiết bị | Đối chiếu chủ sở hữu, thu hồi ngay khi bàn giao, mất thiết bị hay thay đổi nhiệm vụ. Thay khóa khi có sự cố. | Người phụ trách, mốc rà soát tiếp theo, kết quả vô hiệu hóa |

Trang `/privacy` của API là chính sách dữ liệu cho người dùng (app mở từ màn Đăng nhập, Đăng ký và Cài đặt). Trước khi phát hành, điền nơi nhận yêu cầu trong `Server/routes/privacy.html` và nhờ người có chuyên môn pháp lý duyệt.

Tài khoản xóa trước khi có bước ẩn danh vẫn còn email, tên, số điện thoại trong MySQL. Chạy lệnh dưới một lần sau khi nâng cấp, rồi mỗi tháng: ảnh của bài đã xóa và ảnh giấy tờ của yêu cầu nhận quán đã xong chỉ mất hẳn khi chạy lệnh này. Không có `--apply` thì lệnh chỉ liệt kê.

```sh
docker compose --env-file /duong-dan-bao-mat/pbl4.env -f docker-compose.yml -f docker-compose.production.yml run --rm api cleanup
docker compose --env-file /duong-dan-bao-mat/pbl4.env -f docker-compose.yml -f docker-compose.production.yml run --rm api cleanup --apply
```

Không tự động xóa dữ liệu thật theo mốc demo. Chủ dữ liệu cần duyệt thời hạn, cách xử lý bản sao và lịch thực thi trên từng môi trường. Không lưu hồ sơ thật, dump, ảnh, log hoặc mã bí mật vào biên bản trong Git.

## Xử lý sự cố

Các lệnh dưới viết gọn là `docker compose`. Chạy production thì giữ đủ `--env-file` và hai tham số `-f` như trên. Hàm `sql` dùng lại nhiều lần, khai một lần trong cửa sổ lệnh:

```sh
sql() { docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot "$MYSQL_DATABASE"'; }
```

### Việc đầu tiên, cho mọi sự cố

1. Ghi lại giờ phát hiện. Nếu dữ liệu người dùng bị lộ thì có 72 giờ để thông báo, tính từ giờ này.
2. Giữ nhật ký trước khi sửa, vì tạo lại container là mất log cũ. Hai tệp dưới có dữ liệu cá nhân: không gửi đi, không đưa vào Git.

   ```sh
   umask 077; mkdir -p ~/su-co
   docker compose logs --no-color --timestamps > ~/su-co/log-$(date +%Y%m%d-%H%M).txt
   echo "SELECT * FROM audit_logs;" | sql > ~/su-co/nhat-ky-$(date +%Y%m%d-%H%M).tsv
   ```

3. Kẻ tấn công còn vào được thì ngắt đường Internet trước: `docker compose stop ngrok`, hoặc tắt reverse proxy. Dữ liệu không mất.
4. Làm theo mục đúng loại sự cố, rồi mở lại và theo dõi log trong một ngày.
5. Viết biên bản: lộ gì, từ lúc nào, đã đổi khóa nào, sửa gì để không lặp lại.

Khóa đã đẩy lên GitHub là đã lộ, xóa commit không cứu được. Đổi khóa trên hệ thống thật trước, dọn code sau.

### Lộ khóa thiết bị

Khóa này chỉ gọi được API của máy quét: gửi ảnh quét giả, xem kết quả quét mới nhất của máy đó. Nó không mở được tài khoản nào.

1. Web quản trị → **Thiết bị** → **Tạo lại khoá**. Khóa cũ hết hiệu lực ngay, lịch sử quét còn nguyên.
2. Nạp khóa mới vào máy. Kiosk: cắm USB, gõ `!key <khóa mới>`. ESP32-CAM: rút điện cắm lại, nối WiFi `PBL4-CAM-xxxx`, dán khóa ở trang cài đặt.
3. Xem các lượt quét từ lúc lộ, thay số máy và ngày: `echo "SELECT scan_id, created_at, image_url FROM scans WHERE device_id = 1 AND created_at >= '2026-12-01';" | sql`

### Lộ `JWT_SECERT`

Ai có khóa này tự ký được token của mọi tài khoản, kể cả superadmin.

1. Thay `JWT_SECERT` trong tệp môi trường bằng kết quả của `openssl rand -hex 32`, rồi `docker compose up -d api`. Token giả hỏng ngay. Người dùng không phải đăng nhập lại.
2. Admin nào đã bật 2 lớp sẽ đăng nhập báo lỗi máy chủ. Gỡ cho từng người, rồi họ đăng nhập và bật lại: `docker compose exec api api --reset-totp admin@example.org`
3. Kẻ có token superadmin giả có thể đã thêm admin. Làm tiếp bước 3 của mục dưới.

### Tài khoản quản trị bị chiếm

1. Superadmin mở **Quản trị viên** → **Gỡ quyền**. Tài khoản đó mất quyền và bị đăng xuất mọi nơi ngay.
2. Chính superadmin bị chiếm thì làm trên máy chủ.
   - Còn giữ được email: đặt lại mật khẩu bằng **Quên mật khẩu** trong app trước (đăng xuất mọi nơi), rồi chạy lệnh `--reset-totp` ở trên, đăng nhập và bật lại 2 lớp. Làm ngược thứ tự thì có lúc tài khoản chỉ còn mật khẩu mà kẻ kia đang biết.
   - Mất cả email: hạ quyền tài khoản cũ bằng lệnh dưới, khai `ADMIN_EMAIL` và `ADMIN_PASSWORD` mới trong tệp môi trường, rồi `docker compose up -d api`. API chỉ tạo superadmin mới khi trong DB không còn superadmin nào, nên phải hạ quyền trước.

     ```sh
     echo "UPDATE users SET role = 'user', token_version = token_version + 1 WHERE email = 'admin@example.org';" | sql
     ```

3. Mở **Nhật ký**, lọc theo người, xem tài khoản đó đã làm gì. Gỡ admin lạ, tạo lại khóa các thiết bị vừa bị đổi, chọn lại đúng phiên bản AI. Nội dung bị xóa thì lấy từ [bản sao lưu](phuc-hoi-du-lieu.md).

### Lộ dữ liệu người dùng

Áp dụng khi lộ bản dump, bản sao lưu, hoặc có người vào được máy chủ hay DB. Trong DB có email, tên, số điện thoại, mật khẩu đã băm, vị trí check-in, lịch sử tìm kiếm và bài viết. Refresh token và khóa thiết bị chỉ lưu bản băm.

1. Xác định bản nào bị lộ, chứa dữ liệu tới ngày nào, có kèm tệp môi trường không.
2. Đổi mật khẩu DB. Sửa tệp môi trường không đủ, vì MySQL và MongoDB chỉ đọc nó ở lần tạo đầu tiên. Đổi trong DB trước, ghi giá trị mới vào tệp môi trường, rồi `docker compose up -d`.

   ```sh
   read -rs MOI && export MOI   # gõ mật khẩu mới, chỉ dùng chữ và số
   docker compose exec -T -e MOI mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "ALTER USER \"$MYSQL_USER\"@\"%\" IDENTIFIED BY \"$MOI\""'
   docker compose exec -T -e MOI mongo sh -c 'mongosh --quiet -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" admin --eval "db.changeUserPassword(process.env.MONGO_INITDB_ROOT_USERNAME, process.env.MOI)"'
   ```

   Bản production: API dùng tài khoản MongoDB riêng trong `MONGO_APP_URI`, lệnh trên không đổi tài khoản đó. Chạy lệnh dưới **trước** lệnh `mongosh` ở trên, thay `TEN_DB` (chỗ `authSource`) và `TEN_TK` cho đúng, rồi sửa mật khẩu trong `MONGO_APP_URI`.

   ```sh
   docker compose exec -T -e MOI mongo sh -c 'mongosh --quiet -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" admin --eval "db.getSiblingDB(\"TEN_DB\").changeUserPassword(\"TEN_TK\", process.env.MOI)"'
   ```

3. Lộ cả tệp môi trường thì đổi tiếp `JWT_SECERT` (mục trên), `AI_INTERNAL_KEY`, mật khẩu root MySQL và các khóa lấy từ nơi khác: R2, SMTP, Google, Azure, ngrok.
4. Lộ bảng mật khẩu thì bắt mọi người đặt lại. Kiểm tra SMTP đang gửi được trước khi chạy, vì sau lệnh này ai cũng phải nhận mã qua email. Người dùng bấm **Quên mật khẩu** trong app, người đăng nhập bằng Google vào như cũ.

   ```sh
   echo "UPDATE users SET password_hash = NULL, token_version = token_version + 1;" | sql
   ```

5. Thông báo trong vòng 72 giờ từ lúc phát hiện:
   - **Cơ quan chuyên trách bảo vệ dữ liệu cá nhân (Bộ Công an)**, theo Mẫu số 08 của Nghị định 356/2025/NĐ-CP, gửi trực tiếp hoặc qua Cổng thông tin quốc gia về bảo vệ dữ liệu cá nhân.
   - **Người dùng bị ảnh hưởng**, vì SAN lưu vị trí. Nêu thời điểm phát hiện, loại dữ liệu, rủi ro, việc đã làm, việc họ nên làm và nơi liên hệ. Không báo kịp cho tất cả thì đăng công khai trên web hoặc trong app.
   - Lưu hồ sơ sự cố ít nhất 5 năm.

   Căn cứ: Điều 23 [Luật 91/2025/QH15](https://congbaocdn.chinhphu.vn/CongBaoCP/VanBan/2025/6/45578/57730-1-2025971-97291-2025-qh15.pdf), Điều 28 và 29 [Nghị định 356/2025/NĐ-CP](https://congbaocdn.chinhphu.vn/180507251028987904/2026/1/17/356signed-1768638052103952849513.pdf). Phần miễn trừ cho doanh nghiệp nhỏ và hộ kinh doanh không gồm nghĩa vụ này. Nhờ người am hiểu luật xem trước khi gửi.

## Cập nhật định kỳ

Workflow **Bảo mật** (`.github/workflows/security.yml`) quét khóa lộ và thư viện có lỗ hổng ở mỗi PR và mỗi sáng thứ Hai. Dependabot mở PR cập nhật mỗi tháng. Kiểm tra phiên bản mỗi tháng và khi có thông báo bảo mật. Tạo thay đổi riêng cho từng nhóm, kiểm tra nguồn phát hành và chạy CI trước khi thay SHA hoặc digest. Cập nhật đồng bộ các tham chiếu ở Dockerfile, Compose, workflow và hai script sao lưu. Với Python, sửa tệp `.in` và tạo lại `.txt` tương ứng bằng uv. Ví dụ cho bản headless dùng chung Docker và CI được tạo như sau.

```sh
uv pip compile AI/ai-service/requirements-headless.in --python-version 3.12 --universal --only-binary :all: --generate-hashes --emit-build-options --upgrade -o AI/ai-service/requirements-headless.txt
```

Giữ hai chỉ thị `--require-hashes` và `--only-binary :all:` ở đầu tệp kết quả. Dùng Python 3.12 cho `scripts/requirements-ci.in` và `AI/ai-service/requirements-kaggle.in` (công cụ Kaggle, chỉ cài trên máy bấm nút huấn luyện toàn bộ ảnh), Python 3.11 làm mốc tối thiểu cho `AI/ai-service/requirements.in` và `AI/tools/requirements.in`. Đối chiếu riêng các bản vá theo quy trình được phép. Mã băm giúp giữ đúng phiên bản đã duyệt.
