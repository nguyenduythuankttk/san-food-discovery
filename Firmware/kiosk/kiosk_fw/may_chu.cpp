// Goi HTTP toi server Go. Chi chay trong task mang (chan toi da MC_HET_GIO_MS moi lan goi).
// KHONG BAO GIO in device key / mat khau ra Serial.
#include "may_chu.h"
#include <HTTPClient.h>
#include <NetworkClientSecure.h>
#include <WiFi.h>
#include <mbedtls/platform.h>
#include "cau_hinh_mang.h"
#include "json_nho.h"
#include "ket_noi.h"

static WiFiClient tcp;           // http://, chi toi IP noi bo (kiem_url.h)
static NetworkClientSecure tls;  // https://
// Dung chung cho moi lan goi (chi 1 task mang): huy HTTPClient la dong luon ket noi, ma bat tay TLS lai moi khung anh thi
// ton ~1 giay. http thi moi lan mot ket noi nhu cu.
static HTTPClient h;

static bool la_https() { return !strncmp(ch_url(), "https://", 8); }

// https: kiem chung chi may chu bang bo CA co san cua ESP-IDF. Chung chi sai -> khong noi, KHONG lui ve http.
// ponytail: thu vien Arduino bien dich san khong kiem ngay het han chung chi (MBEDTLS_HAVE_TIME_DATE tat); can thi tu bien
// dich lai thu vien va lay gio qua NTP.
static WiFiClient &khach() {
  if (!la_https()) return tcp;
  static bool xong = false;
  if (!xong) {
    // TLS can ~45 KB: lay o PSRAM, vi khoi RAM trong lon nhat chi con ~58 KB (cau_hinh.h, DONG_DEM)
    mbedtls_platform_set_calloc_free(
        [](size_t n, size_t c) { return heap_caps_calloc_prefer(n, c, 2, MALLOC_CAP_SPIRAM, MALLOC_CAP_INTERNAL); }, heap_caps_free);
    tls.useBuiltinCACertBundle();
    tls.setHandshakeTimeout(MC_HET_GIO_MS / 1000);  // mac dinh 120 s se treo task mang
    xong = true;
  }
  return tls;
}

static bool mo(const char *duong, bool guiKhoa = true) {
  h.setConnectTimeout(MC_KET_NOI_MS);
  h.setTimeout(MC_HET_GIO_MS);
  h.setReuse(la_https());
  if (!h.begin(khach(), String(ch_url()) + duong)) return false;
  if (guiKhoa) h.addHeader("X-Device-Key", ch_key());
  return true;
}

// Xong 1 lan goi. Loi giua chung thi dong han, de phan con lai cua phan hoi cu khong lan vao lan goi sau.
static int dong(int ma) {
  h.end();
  if (ma < 0) {
    char l[100];
    if (la_https() && tls.lastError(l, sizeof(l)) < 0) kn_log("TLS: %s", l);  // vd chung chi khong hop le
    khach().stop();
  }
  return ma;
}

// Doc than phan hoi (toi da 'toiDa' byte) vao String. Phan hoi may quet chi vai tram byte.
static int lay_than(int ma, String &than, int toiDa = 4096) {
  if (ma <= 0) return ma;
  int dai = h.getSize();
  if (dai > toiDa) return HTTPC_ERROR_TOO_LESS_RAM;
  than = h.getString();
  return ma;
}

int mc_heartbeat(const char *ip) {
  if (!mo("/api/v1/devices/heartbeat")) return HTTPC_ERROR_CONNECTION_REFUSED;
  h.addHeader("Content-Type", "application/json");
  char than[48];
  snprintf(than, sizeof(than), "{\"ip\":\"%s\"}", ip);
  String tra;
  return dong(lay_than(h.POST((uint8_t *)than, strlen(than)), tra));
}

int mc_scan_start(int &timeoutS) {
  if (!mo("/api/v1/devices/scan-start")) return HTTPC_ERROR_CONNECTION_REFUSED;
  String than;
  int ma = dong(lay_than(h.POST((uint8_t *)nullptr, 0), than));
  if (ma == 200) {
    const char *js = than.c_str(), *het = js + than.length();
    int t = (int)jsn::so(jsn::tim(jsn::bo_trang(js, het), het, "timeout_s"), 0);
    if (t > 0 && t < 120) timeoutS = t;  // ngoai khoang hop ly -> giu mac dinh cua ben goi
  }
  return ma;
}

int mc_get_luong(const char *duong, Stream *dich) {
  if (!mo(duong, false)) return HTTPC_ERROR_CONNECTION_REFUSED;  // API cong khai: khong gui khoa thiet bi
  int ma = h.GET();
  if (ma == 200) {
    int n = h.writeToStream(dich);
    if (n < 0) ma = n;
  }
  return dong(ma);
}

int mc_me_latest(KetQuaLatest &kq) {
  if (!mo("/api/v1/devices/me/latest")) return HTTPC_ERROR_CONNECTION_REFUSED;
  String than;
  int ma = dong(lay_than(h.GET(), than));
  if (ma == 200 && !mc_doc_latest(than.c_str(), than.c_str() + than.length(), kq)) {
    kn_log("MAY CHU: me/latest tra JSON khong doc duoc (%u byte)", (unsigned)than.length());
    return HTTPC_ERROR_NO_HTTP_SERVER;  // coi nhu server loi
  }
  return ma;
}

int mc_gui_khung(const uint8_t *jpg, size_t n, KetQuaKhung &kq) {
  kq.trangThai = 0;
  kq.streak = 0;
  if (!mo("/api/v1/devices/frames")) return HTTPC_ERROR_CONNECTION_REFUSED;
  h.addHeader("Content-Type", "image/jpeg");
  String than;
  int ma = dong(lay_than(h.POST((uint8_t *)jpg, n), than, 2048));  // gui thang tu bo dem PSRAM cua camera, khong chep them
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
