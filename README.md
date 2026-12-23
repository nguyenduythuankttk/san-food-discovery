<p align="center">
  <img src="Web/public/san/bump_logo.webp" width="112" alt="Logo SAN">
</p>

<h1 align="center">SAN — khám phá ẩm thực địa phương bằng AI nhận diện món</h1>

<p align="center">
  Đồ án PBL4 · Kiosk ESP32 chụp món → AI nhận diện 30 món Việt → app Android tìm quán bán món đó gần bạn
</p>

<p align="center">
  <img src="docs/anh-readme/app-1.jpg" alt="App SAN: chọn ngôn ngữ, bản đồ quán, nhận diện món, chi tiết món">
  <br>
  <sub>Chọn ngôn ngữ · bản đồ quán · nhận diện món · chi tiết món</sub>
</p>

Khách đặt món lên khay kiosk (hoặc giơ điện thoại lên món ăn), camera gửi ảnh về server, AI đoán món nào. Khi cùng một món vượt ngưỡng tin cậy 0,6 trong 5 lần đoán liên tiếp thì hệ thống chốt món, hiện tên món bằng tiếng Việt, Anh, Nhật và gợi ý các quán đang bán món đó quanh khách. Chủ quán tự quản lý quán và menu trong app, quản trị viên duyệt quán, quản lý món, xem thống kê và train thêm món mới cho AI trên web.

## Ảnh chụp màn hình

### App Android (Kotlin, Jetpack Compose)

<img src="docs/anh-readme/app-2.jpg" alt="App SAN: thẻ quán, cộng đồng, hồ sơ, ba miền">

<sub>Thẻ quán có mã QR check-in · cộng đồng · hồ sơ (sách khám phá món) · ba miền (món đã khám phá theo vùng). Ảnh chụp trên máy ảo, dữ liệu mẫu.</sub>

### Web quản trị

<table>
  <tr>
    <td><img src="docs/anh-readme/web-tong-quan.jpg" alt="Web quản trị: trang Tổng quan"></td>
    <td><img src="docs/anh-readme/web-mon.jpg" alt="Web quản trị: danh sách món"></td>
  </tr>
  <tr>
    <td align="center"><sub>Tổng quan: tình trạng hệ thống, việc cần xử lý</sub></td>
    <td align="center"><sub>30 món, từ khoá tìm kiếm, ảnh</sub></td>
  </tr>
  <tr>
    <td><img src="docs/anh-readme/web-quan-chi-tiet.jpg" alt="Web quản trị: chi tiết quán"></td>
    <td><img src="docs/anh-readme/web-thong-ke.jpg" alt="Web quản trị: thống kê lượt quét"></td>
  </tr>
  <tr>
    <td align="center"><sub>Chi tiết quán, giờ mở cửa, đánh giá, menu</sub></td>
    <td align="center"><sub>Thống kê lượt quét, tỉ lệ nhận diện, báo sai món</sub></td>
  </tr>
</table>

### Kiosk (ESP32-S3, màn cảm ứng 2,8")

<img src="docs/anh-readme/kiosk.jpg" alt="Các màn hình kiosk: nối WiFi, chờ, đang quét, kết quả, chưa rõ, mất kết nối">

<sub>Nối WiFi · chờ (chọn VI / EN / 日本語) · đang quét · kết quả · chưa rõ món · mất kết nối server. Bản xem trước giao diện LVGL.</sub>

## Tính năng

| Phần | Làm được gì |
|---|---|
| **App Android** | Bản đồ quán (Vietmap), tìm món / quán gõ không dấu vẫn khớp, chi tiết món (nguyên liệu, dị ứng, quán gần bạn đang bán), quét món bằng camera điện thoại, quét QR của kiosk để nhận kết quả, check-in quán bằng QR, đánh giá quán và món có ảnh, cộng đồng (bài đăng, react, bình luận), yêu thích, sách khám phá 30 món, đăng nhập email / OTP / Google, giao diện Việt, Anh, Nhật |
| **Chủ quán** | Đăng ký làm chủ quán từ app, tạo quán mới hoặc xin nhận quán có sẵn (admin duyệt), sửa thông tin, ảnh, menu theo size và giá, lưu mã QR check-in |
| **Kiosk** | Bấm "Quét món", camera gửi khung ảnh liên tục tới khi AI chốt món, hiện tên 3 thứ tiếng và độ tin cậy, mã QR để khách nhận lượt quét vào app; cấu hình WiFi qua điểm phát riêng của kiosk |
| **Web quản trị** | Món, quán và menu, duyệt quán / món người dùng đề xuất, thiết bị ESP (tạo lại key, vị trí), in mã QR quán, thống kê, trạng thái hệ thống, xoá đánh giá vi phạm, superadmin thêm admin |
| **AI** | ResNet-50 chạy ONNX trên CPU, chốt món qua nhiều khung, train thêm món mới bằng cách chỉ train lại lớp cuối, lưu và đổi qua lại giữa các phiên bản model |

## Kiến trúc

```mermaid
flowchart LR
    K["Kiosk ESP32-S3<br/>màn cảm ứng + camera"] -- "khung ảnh JPEG" --> API
    C["ESP32-CAM"] -- "khung ảnh JPEG" --> API
    A["App Android"] -- "REST /api/v1" --> API
    W["Web quản trị"] -- "REST /api/v1" --> API
    API["Server Go (Gin)<br/>:8080"] -- "ảnh" --> AI["AI service<br/>Python + ONNX :8001"]
    AI -- "món + độ tin cậy" --> API
    API --- MY[("MySQL<br/>người dùng, món, quán, scan")]
    API --- MG[("MongoDB<br/>đánh giá, bài đăng")]
    API --- R2[("Cloudflare R2<br/>hoặc thư mục uploads")]
```

- **Kiosk / ESP32-CAM:** máy gửi khung ảnh tới `POST /api/v1/devices/frames` (header `X-Device-Key`). Go chuyển sang AI, AI giữ chuỗi đoán riêng cho từng máy và chỉ báo "đã chốt" khi một món đạt ngưỡng `AI_MIN_CONFIDENCE` đủ `CONFIRM_FRAMES` lần liên tiếp. Lúc đó Go lưu lượt quét, kiosk hiện kết quả và mã QR.
- **Điện thoại:** app gửi ảnh camera lên server theo cùng cách chốt nhiều khung. Dưới ngưỡng thì lượt quét trả `"recognized": false` (chưa rõ món / không phải món ăn).
- **Người dùng xác nhận món đúng** (hoặc chọn món khác khi AI đoán sai). Các xác nhận này là dữ liệu cho trang Thống kê và cho lần train sau.

## Thư mục

| Thư mục | Nội dung | Công nghệ |
|---|---|---|
| `Server/` | API chính `/api/v1`: tài khoản (JWT, OTP email, Google), món, quán, menu, chủ quán, thiết bị, lượt quét, đánh giá, bài đăng, thống kê, train AI | Go, Gin, GORM, MySQL, MongoDB |
| `AI/ai-service/` | Nhận diện món, chốt nhiều khung, train thêm món, quản lý phiên bản model | Python, onnxruntime, OpenCV |
| `AI/tools/` | Tách model, tính đặc trưng 30 món gốc (chạy trên Kaggle) | Python |
| `Mobile/app-v2/` | App SAN cho du khách và chủ quán | Kotlin, Jetpack Compose, Vietmap SDK |
| `Web/` | Trang quản trị | HTML/JS, Vite, Tailwind |
| `Firmware/kiosk/` | Firmware kiosk: giao diện 3 thứ tiếng, WiFi, gửi khung ảnh, mã QR | Arduino (ESP32-S3), LVGL 9 |
| `Firmware/esp32-cam/` | Firmware ESP32-CAM: gửi khung ảnh, cấu hình WiFi qua điểm phát riêng | Arduino (ESP32) |
| `i18n/` | Bảng chữ VI / EN / JA dùng chung cho app và kiosk (`python3 scripts/i18n_build.py` sinh file) | TSV |
| `docs/` | `openapi.yaml` (hợp đồng API), sổ tay kiến trúc, hướng dẫn | |
| `scripts/` | Khởi động demo trên Windows, sao lưu / khôi phục DB, nhập món, dịch | PowerShell, Python |

## Model AI

ResNet-50 (`resnet50.a1_in1k`) fine-tune trên bộ 30VNFoods (17 581 ảnh train, 2 515 val, 5 040 test).

| Top-1 (test) | Top-5 (test) | Kích thước ONNX | Thời gian / ảnh trên CPU |
|---|---|---|---|
| 88,19 % | 98,02 % | 94 MB | ~39 ms |

<img src="AI/ai-service/model/rn50_strong_curves.png" alt="Đồ thị loss và accuracy qua 10 epoch">

Các file model không có trên GitHub: xin người phụ trách AI rồi đặt vào đúng đường dẫn. `backbone.onnx` + `head.npz` tự tách được từ `food30.onnx` bằng `AI/tools/tach_model.py`; `base_features.npz` tính 1 lần trên Kaggle bằng `AI/tools/build_base_features.py`.

| File | Đường dẫn | Dùng cho |
|---|---|---|
| `food30.onnx` | `AI/ai-service/model/food30.onnx` | Nhận diện 30 món bằng model gốc |
| `backbone.onnx` | `AI/ai-service/model/backbone.onnx` | Trích đặc trưng ảnh để train thêm món |
| `head.npz` | `AI/ai-service/model/head.npz` | Lớp phân loại ban đầu |
| `base_features.npz` | `AI/ai-service/data/base/base_features.npz` | Đặc trưng của 30 món gốc để train và kiểm định |

Hướng dẫn chạy AI và quản lý phiên bản model: [AI/ai-service/README.txt](AI/ai-service/README.txt).

## Cài đặt

| Công cụ | Phiên bản | Dùng cho |
|---|---|---|
| Docker + Docker Compose | — | Chạy cả hệ thống bằng 1 lệnh |
| Go | theo `Server/go.mod` (1.26.12) | Server; test cần CGO (gcc) vì dùng SQLite |
| Python | 3.11 trở lên (Docker dùng 3.12) | AI service, script sao lưu |
| Node.js | 20.19+ hoặc 22.12+ | Web quản trị |
| MySQL 8 + MongoDB 7 | — | Database (nếu không dùng Docker) |
| Arduino IDE / arduino-cli + **esp32 by Espressif** 3.x | — | Nạp firmware (thư viện kiosk: xem `Firmware/kiosk/README.txt`) |
| Android Studio | — | App |

### Cấu hình (không commit file nào dưới đây)

| File | Tạo từ | Điền gì |
|---|---|---|
| `.env` (thư mục gốc) | `.env.example` | Chạy bằng Docker: mật khẩu database, địa chỉ public, key của server |
| `Server/.env` | `Server/.env.example` | MySQL, MongoDB, `JWT_SECERT`, tài khoản admin, R2 hoặc `UPLOAD_DIR`, `AI_URL`, SMTP, Google OAuth |
| `Web/.env` | `Web/.env.example` | `VITE_API_URL`, `VITE_AI_URL` |
| `Firmware/kiosk/kiosk_fw/secrets.h` | `secrets.example.h` cùng thư mục | WiFi, địa chỉ server, device key (hoặc gõ lệnh Serial `!ssid` / `!pass` / `!url` / `!key`) |
| `Firmware/esp32-cam/secrets.h` | `secrets.example.h` cùng thư mục | Như trên; không có thì cấu hình qua điểm phát `PBL4-CAM-xxxx` (mật khẩu riêng từng máy, in ra Serial lúc bật) |
| `Mobile/local.properties` | — | `API_URL=https://<máy chủ API>`, key Vietmap. Xem [Đăng nhập Google trên Android](docs/google-android.txt) |

**Device key bị lộ:** web quản trị → Thiết bị ESP → **Tạo lại khoá**. Key cũ hết hiệu lực ngay; nạp key mới vào máy.

## Chạy bằng Docker

**Dữ liệu thật hoặc máy chủ công khai** — Đọc [quy trình production](docs/production.md), [mô hình đe dọa](THREAT-MODEL.md) và [diễn tập phục hồi](docs/phuc-hoi-du-lieu.md). Các lệnh Compose mặc định dưới đây dành cho phát triển và demo.

MySQL, MongoDB, server Go, AI và web quản trị chạy chung bằng `docker-compose.yml`, cấu hình nằm trong `.env` ở thư mục gốc.

1. `cp .env.example .env` rồi điền (khi deploy đổi các địa chỉ `localhost` thành IP / tên miền của máy chủ).
2. Đặt model vào `AI/ai-service/model/`. Muốn mang dữ liệu cũ sang: chép `db/mysql/pbl4.sql.gz` và `db/mongo/pbl4.archive.gz` (không có trên GitHub) vào máy chủ; volume còn trống thì container tự nạp.
3. `docker compose up -d --build` → API `http://<máy chủ>:8080/health`, web quản trị `http://<máy chủ>:8000`.

Database trống thì server tự tạo bảng và tài khoản admin (`ADMIN_EMAIL`). Nhập 30 món: `cd AI/ai-service && python seed_foods.py --email <ADMIN_EMAIL>`. Muốn có sẵn quán, menu, đánh giá mẫu để demo: `cd Server && go run ./cmd/seed`.

Sau mỗi lần `git pull`: chạy lại `docker compose up -d --build`, dữ liệu nằm trong volume nên không mất. `docker compose down -v` xoá hết dữ liệu trong Docker.

MySQL, MongoDB, AI chỉ mở cho chính máy đó (127.0.0.1): MySQL `3308`, MongoDB `27018`, AI `8001` (đổi bằng `MYSQL_PORT`, `MONGO_PORT`, `AI_PORT`). Chạy server ngoài Docker dùng database này thì sửa `Server/.env`: `DB_HOST=127.0.0.1`, `DB_PORT=3308`, `MONGO_URI=mongodb://<MONGO_USER>:<MONGO_PASSWORD>@127.0.0.1:27018/?authSource=admin`, và đặt `PORT` khác 8080 hoặc `docker compose stop api` trước.

## Chạy từng phần (khi code)

| Phần | Lệnh | Kiểm tra |
|---|---|---|
| Server | `cd Server && go run ./cmd/api` | `http://localhost:8080/health` |
| AI | `cd AI/ai-service && python server.py --host 127.0.0.1` | `http://localhost:8001/health` |
| Web quản trị | `cd Web && npm install && npm run dev` | `http://localhost:8000` |
| App | Mở `Mobile/` bằng Android Studio, Run (máy ảo gọi máy host qua `http://10.0.2.2:8080`) | |
| Firmware kiosk | Xem `Firmware/kiosk/README.txt` (`cong-cu/nap.sh` build + nạp) | Màn kiosk hiện "Quét món" |
| Thử model 1 ảnh | `cd AI/ai-service && python main.py --image <ảnh>` | In top-5 |

Trên Windows có `.\scripts\start-demo.ps1` bật Server, AI, web trong các cửa sổ riêng (`-CheckOnly` để chỉ kiểm tra).

## Test

| Phần | Lệnh |
|---|---|
| Server | `cd Server && go test ./...` |
| AI | `cd AI/ai-service && for f in test_*.py; do python "$f"; done` |
| Web | `cd Web && npm test && npm run lint && npm run build` |
| App | `cd Mobile && ./gradlew :app-v2:testDebugUnitTest` |

GitHub Actions (`.github/workflows/ci.yml`) chạy cho mỗi Pull Request: test Server (cả test tích hợp MySQL + MongoDB), kiểm `openapi.yaml` khớp route, kiểm file dịch i18n, test AI, lint + build web, unit test app.

## Quy ước làm việc

- Mỗi việc 1 branch từ `main` → commit → push → mở Pull Request → merge. Không `git push --force` lên `main`.
- Không commit: `.env`, `secrets.h`, `local.properties`, model `*.onnx` / `*.pth`, file dump database, file `*.zip`.
- Mã món (label) là chữ thường không dấu nối bằng `_`, ví dụ `bun_bo_hue`, phải khớp cột Label của món trên web quản trị. Danh sách 30 mã: `cd AI/ai-service && python labels_map.py`.
- Chữ trên app và kiosk sửa trong `i18n/*.tsv` rồi chạy `python3 scripts/i18n_build.py`, không sửa tay file sinh ra.
