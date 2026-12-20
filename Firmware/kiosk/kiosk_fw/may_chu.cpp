// Goi HTTP toi server Go. Chi chay trong task mang (chan toi da MC_HET_GIO_MS moi lan goi).
// KHONG BAO GIO in device key / mat khau ra Serial.
#include "may_chu.h"
#include <HTTPClient.h>
#include <WiFi.h>
#include "cau_hinh_mang.h"
#include "json_nho.h"
#include "ket_noi.h"

static WiFiClient tcp;  // giu ket noi giua cac lan goi (HTTP keep-alive) -> hoi 1 lan/giay khong phai bat tay TCP lai

static bool mo(HTTPClient &h, const char *duong) {
  h.setConnectTimeout(MC_KET_NOI_MS);
  h.setTimeout(MC_HET_GIO_MS);
  h.setReuse(true);
  if (!h.begin(tcp, String(ch_url()) + duong)) return false;
  h.addHeader("X-Device-Key", ch_key());
  return true;
}

// Doc than phan hoi (toi da 'toiDa' byte) vao String. Phan hoi may quet chi vai tram byte.
static int lay_than(HTTPClient &h, int ma, String &than, int toiDa = 4096) {
  if (ma <= 0) return ma;
  int dai = h.getSize();
  if (dai > toiDa) return HTTPC_ERROR_TOO_LESS_RAM;
  than = h.getString();
  return ma;
}

int mc_heartbeat(const char *ip) {
  HTTPClient h;
  if (!mo(h, "/api/v1/devices/heartbeat")) return HTTPC_ERROR_CONNECTION_REFUSED;
  h.addHeader("Content-Type", "application/json");
  char than[48];
  snprintf(than, sizeof(than), "{\"ip\":\"%s\"}", ip);
  int ma = h.POST((uint8_t *)than, strlen(than));
  h.end();
  return ma;
}

int mc_scan_start(int &timeoutS) {
  HTTPClient h;
  if (!mo(h, "/api/v1/devices/scan-start")) return HTTPC_ERROR_CONNECTION_REFUSED;
  int ma = h.POST((uint8_t *)nullptr, 0);
  String than;
  ma = lay_than(h, ma, than);
  h.end();
  if (ma == 200) {
    const char *js = than.c_str(), *het = js + than.length();
    int t = (int)jsn::so(jsn::tim(jsn::bo_trang(js, het), het, "timeout_s"), 0);
    if (t > 0 && t < 120) timeoutS = t;  // ngoai khoang hop ly -> giu mac dinh cua ben goi
  }
  return ma;
}

int mc_get_luong(const char *duong, Stream *dich) {
  HTTPClient h;
  h.setConnectTimeout(MC_KET_NOI_MS);
  h.setTimeout(MC_HET_GIO_MS);
  h.setReuse(false);  // danh sach mon co the dai: dong ket noi xong la thoi
  WiFiClient rieng;
  if (!h.begin(rieng, String(ch_url()) + duong)) return HTTPC_ERROR_CONNECTION_REFUSED;
  int ma = h.GET();
  if (ma == 200) {
    int n = h.writeToStream(dich);
    if (n < 0) ma = n;
  }
  h.end();
  return ma;
}

int mc_me_latest(KetQuaLatest &kq) {
  HTTPClient h;
  if (!mo(h, "/api/v1/devices/me/latest")) return HTTPC_ERROR_CONNECTION_REFUSED;
  int ma = h.GET();
  String than;
  ma = lay_than(h, ma, than);
  h.end();
  if (ma == 200 && !mc_doc_latest(than.c_str(), than.c_str() + than.length(), kq)) {
    kn_log("MAY CHU: me/latest tra JSON khong doc duoc (%u byte)", (unsigned)than.length());
    return HTTPC_ERROR_NO_HTTP_SERVER;  // coi nhu server loi
  }
  return ma;
}

int mc_gui_khung(const uint8_t *jpg, size_t n, KetQuaKhung &kq) {
  kq.trangThai = 0;
  kq.streak = 0;
  HTTPClient h;
  if (!mo(h, "/api/v1/devices/frames")) return HTTPC_ERROR_CONNECTION_REFUSED;
  h.addHeader("Content-Type", "image/jpeg");
  int ma = h.POST((uint8_t *)jpg, n);  // HTTPClient gui thang tu bo dem PSRAM cua camera, khong chep them
  String than;
  ma = lay_than(h, ma, than, 2048);
  h.end();
  if (ma < 0) tcp.stop();
  if (ma == 200) {
    const char *js = than.c_str(), *het = js + than.length();
    const char *goc = jsn::bo_trang(js, het);
    char tt[16];
    jsn::chuoi(jsn::tim(goc, het, "status"), het, tt, sizeof(tt));
    kq.trangThai = !strcmp(tt, "confirmed") ? 2 : !strcmp(tt, "confirming") ? 1 : 0;
    kq.streak = (int)jsn::so(jsn::tim(goc, het, "streak"), 0);
  }
  return ma;
}
