// Thu quy tac dia chi server cua firmware tren PC (khong can bo mach):
//   g++ -std=c++17 -Wall -I../kiosk_fw thu_url.cpp -o thu_url && ./thu_url          (kiosk)
//   g++ -std=c++17 -Wall -I../../esp32-cam thu_url.cpp -o thu_url && ./thu_url     (ESP32-CAM)
#include <stdio.h>
#include "kiem_url.h"

int main() {
  // https di dau cung duoc; http chi toi may trong mang noi bo, vi http de lo khoa thiet bi (header X-Device-Key)
  const char *duoc[] = {"https://api.example.org", "https://api.example.org:8443", "http://192.168.1.94:8080",
                        "http://10.0.0.5", "http://172.16.0.2:8080", "http://172.31.255.1:8080", "http://172.20.10.2:8080"};
  const char *khong[] = {"", "https://", "https:///x", "ftp://192.168.1.94", "192.168.1.94:8080", "HTTP://192.168.1.94",
                         "http://api.example.org", "http://8.8.8.8:8080", "http://172.32.0.1", "http://172.15.0.1",
                         "http://192.169.1.1", "http://192.168.1", "http://192.168.1.94.example.org",
                         "http://192.168.1.94:80@example.org", "http://192.168.1.94@example.org", "https://a@example.org",
                         "http://110.0.0.5", "http://192.168.1.944"};
  int loi = 0;
  for (const char *u : duoc)
    if (const char *l = url_loi(u)) printf("  SAI: %s bi chan (%s)\n", u, l), loi++;
  for (const char *u : khong)
    if (!url_loi(u)) printf("  SAI: %s khong bi chan\n", u), loi++;
  puts(loi ? "HONG" : "DAT");
  return loi != 0;
}
