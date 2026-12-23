#include "cau_hinh_mang.h"
#include <Arduino.h>
#include <Preferences.h>
#include "bi_mat.h"
#include "kiem_url.h"

#define NVS_TEN "kiosk"  // namespace NVS rieng cua firmware kiosk (vung nvs 20 KB trong partitions.csv)

struct Muc {
  const char *khoaNvs;  // ten khoa NVS (<= 15 ky tu)
  const char *macDinh;  // tu secrets.h / secrets.example.h
  char gt[100];
  const char *nguon;  // "NVS" / "secrets.h" / "GIA"
  bool bimat;         // true = khong bao gio in gia tri
  int toiThieu, toiDa;
};

static Muc muc[4] = {
    {"ssid", WIFI_SSID, "", "", false, 1, 32},
    {"pass", WIFI_PASSWORD, "", "", true, 0, 63},
    {"url", SERVER_URL, "", "", false, 10, 95},
    {"key", DEVICE_KEY, "", "", true, 8, 95},
};
enum { M_SSID, M_PASS, M_URL, M_KEY };

void ch_doc() {
  Preferences p;
  const bool mo = p.begin(NVS_TEN, true);  // chi doc; namespace chua co -> false, dung mac dinh
  for (Muc &m : muc) {
    String v = mo ? p.getString(m.khoaNvs, "") : String();
    if (v.length()) {
      strlcpy(m.gt, v.c_str(), sizeof(m.gt));
      m.nguon = "NVS";
    } else {
      strlcpy(m.gt, m.macDinh, sizeof(m.gt));
      m.nguon = CO_SECRETS ? "secrets.h" : "GIA (secrets.example.h)";
    }
  }
  if (mo) p.end();
  if (const char *l = url_loi(muc[M_URL].gt)) {  // cau hinh cu / secrets.h sai: thoi goi, khong gui khoa thiet bi ra ngoai
    Serial.printf("CAU HINH LOI: url %s -> %s\n", muc[M_URL].gt, l);
    muc[M_URL].gt[0] = 0;
  }
}

bool ch_co_that() { return strcmp(muc[M_SSID].nguon, "NVS") == 0 || CO_SECRETS; }
const char *ch_ssid() { return muc[M_SSID].gt; }
const char *ch_pass() { return muc[M_PASS].gt; }
const char *ch_url() { return muc[M_URL].gt; }
const char *ch_key() { return muc[M_KEY].gt; }

void ch_in() {
  for (const Muc &m : muc)
    Serial.printf("CAU HINH %-4s = %s  [nguon: %s]\n", m.khoaNvs, m.bimat ? (m.gt[0] ? "(da dat, an)" : "(trong)") : m.gt,
                  m.nguon);
  if (!strncmp(ch_url(), "http://", 7))
    Serial.println("CANH BAO: http khong ma hoa, ai cung mang WiFi deu doc duoc khoa thiet bi. Nen dung https://");
}

bool ch_lenh(const char *dong) {
  while (*dong == '!' || *dong == ' ') dong++;
  if (!strncmp(dong, "cauhinh", 7)) {
    ch_in();
    return false;
  }
  if (!strncmp(dong, "xoa", 3)) {
    Preferences p;
    if (p.begin(NVS_TEN, false)) {
      p.clear();
      p.end();
    }
    Serial.println("CAU HINH: da xoa NVS -> dung secrets.h (neu co)");
    return true;
  }
  for (Muc &m : muc) {
    const size_t n = strlen(m.khoaNvs);
    if (strncmp(dong, m.khoaNvs, n) || (dong[n] != ' ' && dong[n] != 0)) continue;
    String v = String(dong + n);
    v.trim();  // SSID co dau cach o giua van giu
    if (m.khoaNvs[0] == 'u') {
      while (v.endsWith("/")) v.remove(v.length() - 1);
      if (const char *l = url_loi(v.c_str())) {
        Serial.printf("CAU HINH LOI: url %s (vd !url https://api.quan.vn hoac !url http://192.168.1.94:8080)\n", l);
        return false;
      }
    }
    if (m.khoaNvs[0] == 'p' && v.length() && v.length() < 8) {
      Serial.println("CAU HINH LOI: mat khau WiFi WPA phai 8-63 ky tu (de trong neu WiFi mo)");
      return false;
    }
    if ((int)v.length() < m.toiThieu || (int)v.length() > m.toiDa) {
      Serial.printf("CAU HINH LOI: %s dai %d-%d ky tu\n", m.khoaNvs, m.toiThieu, m.toiDa);
      return false;
    }
    Preferences p;
    if (!p.begin(NVS_TEN, false)) {
      Serial.println("CAU HINH LOI: khong mo duoc NVS");
      return false;
    }
    p.putString(m.khoaNvs, v);
    p.end();
    Serial.printf("CAU HINH: da luu %s vao NVS%s\n", m.khoaNvs, m.bimat ? " (gia tri an)" : "");
    return true;
  }
  Serial.println("CAU HINH: lenh la. Dung: !ssid <ten> | !pass <mk> | !url <https://ten-mien | http://IP:8080> | !key <key> | !xoa | !cauhinh");
  return false;
}
