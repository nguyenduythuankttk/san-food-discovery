// TUỲ CHỌN. Không có file này firmware vẫn chạy bình thường: mọi camera dùng chung 1 bản firmware,
// WiFi quán / địa chỉ server / device key nhập qua trang cài đặt của camera (xem đầu esp32-cam.ino).
//
// Chép thành secrets.h (cùng thư mục, đã có trong .gitignore) khi muốn nạp sẵn cấu hình lúc dev.
// Key bị lộ: web admin > Thiết bị > "Tạo lại key"; rồi rút điện camera cắm lại, nối WiFi PBL4-CAM-xxxx, dán key mới.
#pragma once

// Dev: nạp sẵn cấu hình để khỏi vào trang cài đặt. Chỉ được đọc đúng 1 lần, khi flash chưa có cấu hình nào
// (mạch mới, hoặc sau khi xoá NVS). Đã cài qua trang cài đặt rồi thì các dòng này không còn tác dụng.
#define WIFI_SSID     ""
#define WIFI_PASSWORD ""
#define SERVER_URL    ""   // "https://ten-mien", hoặc IP LAN máy chạy Server: "http://192.168.1.10:8080" (không dùng localhost)
#define DEVICE_KEY    ""   // web admin > Thiết bị > Thêm, key chỉ hiện 1 lần
