# Triển khai PBL4 với dữ liệu thật

## Chuẩn bị

Dùng hai tệp Compose cùng nhau. Cấu hình mặc định dành cho demo. Cấu hình production giả định reverse proxy chạy trên cùng máy và hỗ trợ cú pháp Compose `!reset`, `!override` (đã thử với Docker Compose 2.40.3). Dùng thư mục triển khai và project Compose riêng để không dùng chung volume demo. Không đổi tên project đã có dữ liệu trước khi có kế hoạch di chuyển.

1. Tạo tệp môi trường giới hạn quyền đọc, nằm ngoài Git. Khởi đầu từ `.env.example`. Cấu hình production chỉ truyền các biến đã khai báo vào API. Tạo tài khoản MySQL cho DB ứng dụng. Tạo tài khoản MongoDB riêng có quyền cần thiết trên DB ứng dụng và đặt `MONGO_APP_URI` trỏ tới dịch vụ `mongo`. Không dùng tài khoản tạo bởi `MONGO_USER` cho API. Nếu tạo DB mới, khởi tạo riêng DB và cấp quyền trước khi bật API. Không nạp bản dump demo.
2. Đặt `PBL4_ENV=production`, `COOKIE_SECURE=true`, `VITE_API_URL=https://api.example.org`, `FRONTEND_URL=https://admin.example.org`, `ADMIN_WEB_URL=https://admin.example.org` với tên miền thực. Danh sách origin cách nhau bằng dấu phẩy, không dùng đường dẫn hoặc ký tự đại diện. Cập nhật callback HTTPS trong cả OAuth và cấu hình dịch vụ. Đặt `UPLOAD_PUBLIC_URL` cho kho cục bộ hoặc đủ thông tin R2 và URL HTTPS của bucket. Chỉ sử dụng URL công khai cho dữ liệu được phép công khai.
3. Tạo riêng khóa JWT ngẫu nhiên từ ít nhất 32 byte ngẫu nhiên, lưu theo tên biến hiện hữu `JWT_SECERT`. Chính sách mặc định cho access token là 15 phút và refresh token là 7 ngày (`JWT_REFESH=168h`). Có thể rút ngắn. SMTP phải hỗ trợ STARTTLS, có `SMTP_HOST` và `SMTP_FROM`. Xác nhận gửi thư trên hộp thư kiểm thử riêng. Để trống `ADMIN_EMAIL` và `ADMIN_PASSWORD` sau lần cấp superadmin đầu tiên. Khi cấp mới dùng mật khẩu riêng 16–72 byte, sau đó xác nhận quyền và gỡ hai biến.
4. Với tên miền thực và chứng chỉ còn hiệu lực, điều chỉnh [mẫu nginx](../deploy/nginx-pbl4.conf) gồm tên máy, đường dẫn chứng chỉ và cổng đích. Kiểm tra bằng `nginx -t` trước khi áp dụng. Chỉ cho phép cổng web đã duyệt qua tường lửa. Giữ quyền quản trị hạ tầng trên kênh riêng. Không công bố cổng DB, AI hay cổng trực tiếp của API và Web. Kiểm tra log cả proxy lẫn ứng dụng không ghi mã xác thực và thông tin cá nhân.
5. Khi phát hành Android dùng `-PapiUrl=https://api.example.org` với tên miền thật và `-PfakeApi=false`. Bản kiểm tra CI không ký và dùng URL mẫu. Kiểm tra ứng dụng đã ký trên thiết bị thử trước khi phân phối. Chỉ phát hành firmware đã xác nhận kết nối an toàn, có khóa riêng từng thiết bị và quy trình xóa cấu hình khi thu hồi. Không tái sử dụng khóa demo.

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

Không tự động xóa dữ liệu thật theo mốc demo. Chủ dữ liệu cần duyệt thời hạn, cách xử lý bản sao và lịch thực thi trên từng môi trường. Không lưu hồ sơ thật, dump, ảnh, log hoặc mã bí mật vào biên bản trong Git.

## Cập nhật định kỳ

Kiểm tra phiên bản mỗi tháng và khi có thông báo bảo mật. Tạo thay đổi riêng cho từng nhóm, kiểm tra nguồn phát hành và chạy CI trước khi thay SHA hoặc digest. Cập nhật đồng bộ các tham chiếu ở Dockerfile, Compose, workflow và hai script sao lưu. Với Python, sửa tệp `.in` và tạo lại `.txt` tương ứng bằng uv. Ví dụ cho bản headless dùng chung Docker và CI được tạo như sau.

```sh
uv pip compile AI/ai-service/requirements-headless.in --python-version 3.12 --universal --only-binary :all: --generate-hashes --emit-build-options --upgrade -o AI/ai-service/requirements-headless.txt
```

Giữ hai chỉ thị `--require-hashes` và `--only-binary :all:` ở đầu tệp kết quả. Dùng Python 3.12 cho `scripts/requirements-ci.in`, Python 3.10 làm mốc tối thiểu cho `AI/ai-service/requirements.in` và `AI/tools/requirements.in`. Đối chiếu riêng các bản vá theo quy trình được phép. Mã băm giúp giữ đúng phiên bản đã duyệt.
