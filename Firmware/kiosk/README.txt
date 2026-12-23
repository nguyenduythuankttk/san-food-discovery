FIRMWARE KIOSK SAN (ESP32-S3 N16R8 + man ST7789 2,8" + cam ung XPT2046 + camera OV3660 + loa MAX98357)
=====================================================================================================
Thu muc nay KHONG dung toi Firmware/esp32-cam/ (firmware camera cu).
Camera that la OV3660 (ma 0x3660, I2C 0x3C), chan ESP32-S3-EYE (SDA 4, SCL 5, XCLK 15).
Noi day: man CS 41 DC 40 SDI 47 SCK 21 RESET->EN LED->3V3 | cam ung (duong rieng) T_CLK 1 T_DIN 38 T_DO 42 T_CS 39
         loa (phuong an B, CHUA noi) BCLK 3 LRC 43 DIN 2 VIN 5V | nut QUET 14 + GND (CHUA noi) | LED RGB 48 | den khay 44.
Cong tac trong kiosk_fw/cau_hinh.h: CAMERA_BAT 1, DEN_TRANG_THAI_BAT 1, NUT_QUET_PIN -1, LOA_* -1, DONG_DEM 60.

Phu thuoc ngoai repo (can cai tren may nap):
  - Arduino IDE 2.3.x / arduino-cli, esp32 core 3.3.12, lvgl 9.2.2, GFX Library for Arduino 1.6.9,
    XPT2046_Touchscreen 1.4.0. lv_conf.h: chep kiosk_fw/lv_conf.h vao thu muc libraries (canh thu muc lvgl).
  - cong-cu/nap.sh ghi duong dan arduino-cli + arduino-cli.yaml cua may A: sua 2 dong dau neu may khac.
  - tao_font.py can font tinh (ngoai repo), Noto Sans JP, lv_font_conv 1.5.2. Font da sinh san trong kiosk_fw/src/fonts.
  - Sticker 30 mon KHONG commit: chay cong-cu/tao_littlefs.py COM7 (lay food_*.webp cua app trong repo).
Bi mat: chep kiosk_fw/secrets.example.h -> secrets.h (.gitignore chan) HOAC go lenh Serial !ssid / !pass / !url / !key
(luu NVS, uu tien hon secrets.h, khong bao gio in mat khau / key).
Ten 30 mon EN/JA trong kiosk_fw/mon.h lay tu ban D1 (Claude chat 19/11) - JA CHO NGUOI DUNG DUYET.
chuoi.h + mon.h SINH TU i18n/*.tsv: sua i18n/ui.tsv, foods.tsv roi chay python3 scripts/i18n_build.py o goc repo (khong sua tay).
Luu y cho server / AI: quet lai cung mon -> "Chua ro" vi AI giu "confirmed" giua 2 luot; de xuat reset bo chot khi
POST /devices/scan-start. scripts/i18n_build.py dang sinh chu kiosk vao Firmware/esp32-cam/ (thu muc cu).

(Ban duoi la README goc viet bang Markdown.)
-----------------------------------------------------------------------------------------------------
# Firmware kiosk SAN (LVGL 9.2.2 + WiFi + server Go) — giai đoạn 1

Ngoài repo (chưa đưa vào `Firmware/`). Bản sao từ `..\giao-dien-lvgl\kiosk_ui\` (bản giao diện đã duyệt 18/11, giữ nguyên để so).
Báo cáo: `..\bao-cao\BAO-CAO-FIRMWARE-KIOSK-GD1-18-11.md`. Hướng dẫn đo camera: `HUONG-DAN-DO-T1.md`.

## Thư mục

| Đường dẫn | Nội dung |
|---|---|
| `kiosk_fw\` | Sketch. `kiosk_fw.ino` (setup/loop, lệnh Serial, nối sự kiện mạng → giao diện), `giao_dien.*` (7 màn), `phan_cung.*` (màn, cảm ứng, chụp màn), `ket_noi.*` (task mạng lõi 0: WiFi, heartbeat, luồng quét), `may_chu*.cpp` (HTTP + đọc JSON), `bang_mon.*` (food_id → label, LittleFS), `sticker.*` (sticker 30 món từ LittleFS), `am_thanh.*` (loa — GD2, đang tắt), `mon.h` (tên 30 món, sinh tự động), `cau_hinh.h` (chân, thời gian), `chuoi.h` (chữ VI/EN/JA), `partitions.csv` |
| `kiosk_fw\secrets.example.h` | Mẫu WiFi / server / device key. **Bạn tự chép thành `secrets.h` và điền** (không commit, không gửi ai) |
| `littlefs\mon\` | 30 sticker `.bin` (sinh bởi `tao_littlefs.py`) |
| `cong-cu\` | Script (bảng dưới) |
| `test\kiem_dang_cam\` | Sketch kiểm phần cứng đang cắm (cảm ứng 2 kiểu nối, camera, nút 14) |
| `test\t1_camera\` | Sketch T1 camera OV5640 (ảnh qua USB) |
| `chup\` | Ảnh chụp màn qua Serial; `chup\mon\` = màn Kết quả của 30 món |

## Biên dịch + nạp (Git Bash, thư mục `cong-cu`)

Cáp cắm vào **cổng USB-C gốc của ESP32-S3 → COM7** ("USB Serial Device", 303A:1001). Log, lệnh Serial, chụp màn đều qua cổng này.

```
CDC=cdc bash nap.sh COM7                         # firmware kiosk: biên dịch -O2 + nạp (~4-7 phút)
CDC=cdc bash nap.sh                              # chỉ biên dịch
python -I tao_littlefs.py COM7                   # 30 sticker -> ảnh LittleFS -> nạp CHỈ vùng 0x410000 (~75 s)
SK=../test/kiem_dang_cam CDC=cdc bash nap.sh COM7   # sketch khác (cùng FQBN + bảng phân vùng). Sẽ ĐÈ firmware chính
```

FQBN: `esp32:esp32:esp32s3:FlashSize=16M,PSRAM=opi,PartitionScheme=custom,CDCOnBoot=cdc` + `-O2`. `DBG=debug` thêm log lõi.
Không có `CDC=cdc` thì Serial đi qua cổng UART (COM6, chỉ có khi cắm cổng USB-C còn lại).
Ở COM7 **không dùng `--reset`** của `lenh.py` (reset làm cổng USB biến mất tạm thời).
Lưu ý: với `custom`, arduino-cli không cảnh báo khi chương trình vượt vùng app 4 MB — hiện 2,04 MB.

## Mã QR nhận kết quả (19/11)

Kiosk chốt món xong, màn Kết quả có nút **Mã QR** (chỉ hiện khi server trả `qr_content` trong `me/latest`) → màn Mã QR
vẽ `san://scan/<mã>` bằng `lv_qrcode` của LVGL. Người dùng mở app SAN (Quét món → thẻ camera → "Máy quét", hoặc Tìm
kiếm → Quét mã), quét mã → lượt quét vào lịch sử tài khoản họ (`POST /scans/claim`, 1 mã 1 người, hạn 10 phút).
Lượt quét không ai nhận vẫn lưu trên server nhưng không thuộc tài khoản nào. Màn Mã QR: 60 s không chạm → Chờ có món;
nút Xong → Kết quả; lướt → Chờ.
**`lv_conf.h` đã bật `LV_USE_QRCODE 1`: chép lại `kiosk_fw/lv_conf.h` vào thư mục libraries** (cạnh `lvgl`) trước khi
biên dịch, không thì lỗi `lv_qrcode_create` chưa khai báo. Chữ EN/JA của màn này chưa có (đang hiện tiếng Việt).

## Chế độ

| Chế độ | Khi nào | Hành vi |
|---|---|---|
| **THẬT** | Có `kiosk_fw\secrets.h` | Thanh tải theo bước thật (WiFi → server → bảng món); quét = `scan-start` + hỏi `me/latest` mỗi 1 s; mất mạng → màn Mất kết nối |
| **GIẢ LẬP** | Chưa có `secrets.h` | Thanh tải giả, quét tự đếm 10 s (GIAY_CHUA_RO) → Chưa rõ; lệnh Serial điều khiển màn. Task mạng vẫn chạy (bỏ qua sự kiện) |

Lệnh `o` đổi qua lại 2 chế độ lúc đang chạy.

## Lệnh Serial (115200, gõ 1 ký tự)

`0`–`7` nhảy màn (0 Khởi động, 1 Chờ, 2 Chờ có món, 3 Đang quét, 4 Kết quả, 5 Chưa rõ, 6 Mất kết nối, 7 Mã QR) · `l` đổi ngôn ngữ vòng · `v`/`e`/`j` chọn VI/EN/JA · `m` giả mất / có lại kết nối · `k` giả kết quả (lần lượt 30 món) · `K` kết quả bún bò Huế 93% · `q` bấm Quét · `o` đổi GIẢ LẬP ↔ THẬT · `p` chụp màn · `r` in bộ nhớ · `n` trạng thái mạng (**không in mật khẩu / key**) · `b` mốc thời gian khởi động · `s` thử 3 tiếng báo (chỉ kêu khi loa đã bật).

## Đổi WiFi / server tại chỗ (không cần nạp lại) — lệnh cả dòng, lưu NVS

Mở Serial Monitor 115200 (Arduino IDE, cổng COM7, chọn kết thúc dòng "Newline"), gõ từng dòng rồi Enter:

```
!ssid Ten WiFi phong bao ve
!pass matkhauwifi
!url https://api.example.org        hoặc !url http://192.168.1.50:8080 (chỉ IP trong mạng nội bộ)
!key <device key>          (tuỳ chọn - khi không có secrets.h)
!cauhinh                   in nguồn từng mục: NVS / secrets.h / GIA (mật khẩu, key chỉ hiện "(da dat, an)")
!xoa                       xoá hết NVS, quay về secrets.h
```

- Ưu tiên: **NVS > `secrets.h` > giá trị giả**. NVS nằm trong flash, **nạp lại firmware không mất**.
- Lưu xong task mạng tự nối lại ngay. Đang ở chế độ GIẢ LẬP thì gõ `o` (hoặc khởi động lại) để sang THẬT.
- Kiểm tra: `!url` phải là `https://…`, hoặc `http://` với IP nội bộ 10.x / 172.16–31.x / 192.168.x (dấu `/` cuối tự bỏ); mật khẩu WiFi 8–63 ký tự.
- `https://`: kiosk kiểm chứng chỉ máy chủ bằng bộ CA có sẵn; chứng chỉ tự ký hoặc sai tên miền thì báo Mất kết nối, Serial in dòng `TLS: …`. Chứng chỉ Let's Encrypt (nginx, ngrok) dùng được ngay.
- `http://`: khoá thiết bị đi dạng đọc được, ai cùng mạng WiFi cũng bắt được. Chỉ dùng khi thử trong mạng riêng.
- Lưu ý bảo mật: những gì bạn gõ hiện trên khung Serial Monitor của máy bạn (firmware không in lại) — đóng Serial Monitor trước khi chụp màn hình.

## Bảo mật khi đặt máy nơi công cộng

- Khoá thiết bị chỉ gọi được API của máy quét (`/devices/…`). Mất máy hoặc nghi lộ: web quản trị › Thiết bị › **Tạo lại khoá**, khoá cũ hết hiệu lực ngay. Trước khi cho mượn / bán máy: gõ `!xoa`.
- **Chưa chống được người tháo máy cắm USB:** khoá và mật khẩu WiFi nằm trong NVS không mã hoá, đọc được bằng `esptool read_flash`; firmware lạ cũng nạp được. Máy không có cập nhật qua mạng nên không ai cài firmware từ xa. Nên bịt cổng USB trong vỏ máy.
- Muốn chống cả hai thì phải bật mã hoá NVS và Secure Boot V2. Thư viện Arduino biên dịch sẵn tắt cả hai (`CONFIG_NVS_ENCRYPTION`, `CONFIG_SECURE_BOOT`), nên phải build bằng ESP-IDF với Arduino làm component. Bước ghi eFuse **không hoàn tác được**, làm sai là hỏng mạch: thử trên mạch dự phòng trước, cất khoá ký firmware ngoài máy build và có bản sao.

## Script (`cong-cu`)

| Lệnh | Làm gì |
|---|---|
| `python -I lenh.py COM7 "1 . 3 . k"` | Gửi lệnh, `.` = chờ 1 giây |
| `python -I chup_man.py COM7` | 21 ảnh (7 màn × 3 tiếng) → `..\chup` |
| `python -I chup_30_mon.py COM7` | Màn Kết quả của 30 món → `..\chup\mon`, kiểm lề / thanh % / sticker |
| `python -I kiem_le.py` · `python -I do_lech.py` · `python -I so_sanh.py vi` | Kiểm lề, lệch so mockup (`..\giao-dien-lvgl\mockup-320`), ảnh so sánh |
| `python3 scripts/i18n_build.py` (gốc repo) | Sinh `kiosk_fw\chuoi.h` + `mon.h` từ `i18n/ui.tsv`, `foods.tsv` (thay `tao_bang_mon.py` cũ) |
| `python -I tao_littlefs.py [COM7]` | 30 sticker → LittleFS (+ nạp) |
| `python -I gia_ket_qua.py --cho-quet` | Giả kết quả AI khi chưa có camera (`$env:PBL4_DEVICE_KEY`, không in key) |
| `python -I may_chu_gia.py` | Server giả 5 API kiosk dùng (thử không cần MySQL / Go) |
| `python -I chup_cam.py COM7 h150` | T1: lưu ảnh camera (khi chạy sketch `t1_camera`) |
| `g++ -std=c++17 -I../kiosk_fw thu_json.cpp ../kiosk_fw/may_chu_doc.cpp` | Thử bộ đọc JSON trên PC |
| `g++ -std=c++17 -I../kiosk_fw thu_url.cpp` | Thử quy tắc địa chỉ server (`kiem_url.h`) trên PC |
| `tao_font.py`, `doi_anh.py` | Sinh font / ảnh nhúng vào `kiosk_fw` (`tao_font.py` đọc cả `mon.h`). **Không chạy `cai_lv_conf.py`**: nó ghi đè `lv_conf.h` dùng chung với bản đã duyệt |

## Cấu hình phần cứng (`cau_hinh.h`)

- Cảm ứng: `CAM_UNG_BUS BUS_RIENG` (T_CLK 1, T_DIN 38, T_DO 42, T_CS 39) → màn esp_lcd + DMA, 28–31 khung/giây.
- Giai đoạn 2 **đang tắt**: `NUT_QUET_PIN -1` (khi có: 14), `LOA_BCLK/LRC/DIN -1` (chân loa trùng cảm ứng thì báo lỗi biên dịch).
