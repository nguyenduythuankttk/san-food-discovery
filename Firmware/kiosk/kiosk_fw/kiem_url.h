// Quy tac dia chi server. Khong phu thuoc Arduino: thu tren PC bang Firmware/kiosk/cong-cu/thu_url.cpp.
// Hai ban giong het nhau o kiosk/kiosk_fw va esp32-cam (Arduino chi bien dich file trong thu muc sketch): sua thi sua ca hai.
// Moi lan goi deu gui khoa thiet bi trong header X-Device-Key. http khong ma hoa nen chi cho toi may trong mang noi bo;
// dia chi ngoai Internet bat buoc https (firmware kiem chung chi).
#pragma once
#include <stdio.h>
#include <string.h>

// nullptr = dung duoc, nguoc lai la ly do.
static inline const char *url_loi(const char *u) {
  if (strchr(u, '@')) return "dia chi khong duoc co @";  // http://192.168.1.9@may-la.com di toi may-la.com
  if (!strncmp(u, "https://", 8)) return u[8] && u[8] != '/' && u[8] != ':' ? nullptr : "thieu ten may chu sau https://";
  if (strncmp(u, "http://", 7)) return "phai bat dau bang https:// (hoac http:// voi IP trong mang noi bo)";
  unsigned a, b, c, d;
  int n = 0;
  const char *h = u + 7;
  const bool ip = sscanf(h, "%3u.%3u.%3u.%3u%n", &a, &b, &c, &d, &n) == 4 && (!h[n] || h[n] == ':' || h[n] == '/') && b < 256 &&
                  c < 256 && d < 256;
  if (ip && (a == 10 || (a == 172 && b >= 16 && b <= 31) || (a == 192 && b == 168))) return nullptr;
  return "http chi dung cho IP noi bo (10.x, 172.16-31.x, 192.168.x); dia chi khac phai la https://";
}
