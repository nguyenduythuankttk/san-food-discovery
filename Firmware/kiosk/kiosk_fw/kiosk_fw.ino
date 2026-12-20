// Kiosk SAN - firmware man 2,8" (LVGL 9.2.2) + mang (WiFi, server Go). Ban sao tu giao-dien-lvgl/kiosk_ui (da duyet 18/11).
// Phan cung: ESP32-S3 N16R8, man ST7789 320x240 (esp_lcd + DMA) + cam ung XPT2046 duong rieng (BUS_RIENG).
// Bien dich + nap: ../README.md (CDC=cdc bash cong-cu/nap.sh COM7). Sticker: cong-cu/tao_littlefs.py COM7.
//
// 2 task: loop() (loi 1) = giao dien LVGL, la task DUY NHAT goi LVGL. Task "mang" (loi 0, ket_noi.cpp) = WiFi + HTTP,
// gui su kien sang day qua hang doi (kn_nhan); giao dien gui lenh nguoc lai (kn_gui_lenh).
//
// Che do: THAT (co secrets.h, mac dinh) = man chay theo server. GIA LAP (chua co secrets.h, mac dinh) = thu giao dien
// bang lenh Serial, task mang van chay nhung giao dien bo qua su kien cua no. Doi bang lenh 'o'.
//
// Lenh Serial 115200 (go 1 ky tu):
//   0-6  nhay toi man: 0 Khoi dong, 1 Cho (trong), 2 Cho (co mon), 3 Dang quet, 4 Ket qua, 5 Chua ro, 6 Mat ket noi
//   l    doi ngon ngu vong VI -> EN -> JA     v / e / j   chon thang VI / EN / JA
//   m    gia mat ket noi / co lai ket noi      k   gia co ket qua (lan luot 30 mon)   K  ket qua bun bo Hue 93%
//   q    bam Quet (giong cham nut tren man)   o   doi che do GIA LAP <-> THAT
//   p    chup man dang hien gui qua Serial (cong-cu/chup_man.py luu PNG)
//   r    in bo nho con trong                  n   in trang thai mang (WiFi, server; KHONG in key)
//   b    in moc thoi gian khoi dong (do M7)   s   thu tieng bao (chi kieu khi loa da bat)
// Lenh CA DONG (bat dau '!', ket thuc Enter) - cau hinh mang luu NVS, uu tien hon secrets.h (cau_hinh_mang.h):
//   !ssid <ten WiFi>   !pass <mat khau>   !url <http://IP:8080>   !key <device key>   !xoa   !cauhinh
//   Luu xong task mang tu noi lai. KHONG BAO GIO in mat khau / key.
#include <lvgl.h>
#include "cau_hinh.h"
#include "giao_dien.h"
#include "phan_cung.h"
#include "chuoi.h"
#include "ket_noi.h"
#include "sticker.h"
#include "am_thanh.h"
#include "cau_hinh_mang.h"
#include "den_trang_thai.h"

static const char *const MA_NN[NN_SO] = {"vi", "en", "ja"};

static uint32_t mocKhoiDong[5];  // ms: man xong, LittleFS xong, giao dien xong, task mang tao xong, het setup

static void quet_that() { kn_gui_lenh(LM_QUET); }
static void huy_that() { kn_gui_lenh(LM_HUY); }

static void doi_che_do() {
  const bool gia = !gd_gia_lap();
  gd_dat_gia_lap(gia);
  if (!gia) {  // sang THAT: ve man Khoi dong, task mang bao lai trang thai ket noi hien tai
    gd_nhay(M_KHOI_DONG);
    kn_gui_lenh(LM_BAO_LAI);
  } else {
    gd_nhay(M_CHO);
  }
}

static void xu_ly_lenh(char c) {
  static int monK = 0;
  if (c >= '0' && c < '0' + M_SO) gd_nhay((ManId)(c - '0'));  // 0-7: 7 = man Ma QR
  else if (c == 'l') gd_dat_ngon_ngu((gd_ngon_ngu() + 1) % NN_SO);
  else if (c == 'v') gd_dat_ngon_ngu(NN_VI);
  else if (c == 'e') gd_dat_ngon_ngu(NN_EN);
  else if (c == 'j') gd_dat_ngon_ngu(NN_JA);
  else if (c == 'm') gd_bao_ket_noi(!gd_co_ket_noi());
  else if (c == 'k') gd_co_ket_qua(monK++);
  else if (c == 'K') gd_co_ket_qua(0);  // luon bun bo Hue 93% (chup man)
  else if (c == 'q') gd_bam_quet();
  else if (c == 'o') doi_che_do();
  else if (c == 's') {  // thu 3 tieng bao lan luot
    static uint8_t i = 0;
    static const AmSuKien DS[] = {AM_CHOT_MON, AM_CHUA_RO, AM_MAT_KET_NOI};
    Serial.printf("LOA: thu tieng %u (%s)\n", (unsigned)i, am_bat() ? "dang phat" : "loa TAT - khong kieu");
    am_su_kien(DS[i]);
    i = (i + 1) % 3;
  }
  else if (c == 'w') am_doc_mon("bun_bo_hue");  // thu doc ten mon qua Serial
  else if (c == 'r') pc_in_bo_nho();
  else if (c == 'n') kn_gui_lenh(LM_IN_TRANG_THAI);
  else if (c == 'b')
    Serial.printf("MOC KHOI DONG (ms): man %lu | LittleFS %lu (%d sticker) | giao dien %lu | task mang %lu | het setup %lu | toi man Cho %lu\n",
                  (unsigned long)mocKhoiDong[0], (unsigned long)mocKhoiDong[1], st_so_file(), (unsigned long)mocKhoiDong[2],
                  (unsigned long)mocKhoiDong[3], (unsigned long)mocKhoiDong[4], (unsigned long)gd_ms_toi_cho());
  else if (c == 'p') {
    char ten[40];
    snprintf(ten, sizeof(ten), "%s-%s", TEN_MAN[gd_man_hien_tai()], MA_NN[gd_ngon_ngu()]);
    pc_chup_man(ten);
  }
}

static void xu_ly_su_kien(const SuKien &sk) {
  static const char *const TEN[] = {"BUOC_KHOI_DONG", "KET_NOI", "QUET_BAT_DAU", "KET_QUA", "CHUA_RO", "TIEN_DO"};
  static uint32_t tKhoiDong = 0;
  if (!pc_dang_chup())
    Serial.printf("SU KIEN %s a=%d b=%d%s%s%s%s%s\n", sk.loai < 6 ? TEN[sk.loai] : "?", sk.a, sk.b, sk.ma[0] ? " ma=" : "", sk.ma,
                  sk.ten[0] ? " ten=\"" : "", sk.ten, sk.ten[0] ? "\"" : "");
  if (gd_gia_lap()) return;  // gia lap: chi in, khong doi man
  switch (sk.loai) {
    case SK_BUOC_KHOI_DONG: {
      static const int PT[] = {0, 15, 45, 75, 100};  // WiFi -> server -> bang mon -> xong
      gd_khoi_dong_buoc(sk.a >= 1 && sk.a <= 4 ? PT[sk.a] : 0);
      break;
    }
    case SK_KET_NOI:
      if (sk.a && !tKhoiDong) {
        tKhoiDong = millis();
        Serial.printf("KHOI DONG -> CO KET NOI: %lu ms tu luc chay chuong trinh\n", (unsigned long)tKhoiDong);
      }
      if (!sk.a && gd_co_ket_noi()) am_su_kien(AM_MAT_KET_NOI);  // vua mat (khong kieu lai khi da mat)
      gd_bao_ket_noi(sk.a);
      break;
    case SK_QUET_BAT_DAU: gd_bat_dau_quet(sk.a); break;
    case SK_KET_QUA:
      gd_ket_qua(sk.ma[0] ? sk.ma : nullptr, sk.ten, sk.b, sk.qr);
      am_su_kien(AM_CHOT_MON);
      am_doc_mon(sk.ma);
      break;
    case SK_TIEN_DO: gd_tien_do(sk.a); break;
    case SK_CHUA_RO:
      gd_chua_ro();
      am_su_kien(AM_CHUA_RO);
      break;
  }
}

// GIAI DOAN 2 - nut QUET vat ly (DANG TAT: NUT_QUET_PIN -1). Chong doi: muc moi phai giu yen NUT_CHONG_DOI_MS
// moi tinh. Bam (HIGH -> LOW) goi CUNG ham voi cham nut / sticker tren man (K2).
static void doc_nut() {
#if NUT_QUET_PIN >= 0
  static int onDinh = HIGH, docCuoi = HIGH;
  static uint32_t tDoi = 0;
  const int v = digitalRead(NUT_QUET_PIN);
  if (v != docCuoi) {
    docCuoi = v;
    tDoi = millis();
  } else if (v != onDinh && millis() - tDoi >= NUT_CHONG_DOI_MS) {
    onDinh = v;
    if (v == LOW) {
      Serial.println("NUT QUET: bam");
      gd_bam_quet();
    }
  }
#endif
}

// Ky tu '!' mo dau 1 DONG lenh cau hinh (doc toi Enter); con lai la lenh 1 ky tu nhu cu.
static void doc_serial() {
  static char dong[128];
  static int n = -1;  // -1 = khong dang doc dong
  while (Serial.available()) {
    char c = (char)Serial.read();
    if (n < 0) {
      if (c == '!') n = 0;
      else if (c != '\r' && c != '\n') xu_ly_lenh(c);
      continue;
    }
    if (c == '\r' || c == '\n') {
      dong[n] = 0;
      n = -1;
      if (ch_lenh(dong)) {
        kn_gui_lenh(LM_NAP_CAU_HINH);
        if (gd_gia_lap())
          Serial.println("CAU HINH: dang o che do GIA LAP - go 'o' de sang THAT ngay (khoi dong lai cung tu sang THAT)");
      }
    } else if (n < (int)sizeof(dong) - 1) {
      dong[n++] = c;
    }
  }
}

void setup() {
#if ARDUINO_USB_CDC_ON_BOOT
  // Cong USB goc (COM7): khi may tinh chua mo cong doc, moi lan print cho bo dem trong toi het gio -> khoi dong cham
  // them ~4 s (do 18/11). Bo dem 4 KB + khong cho: log luc khong ai doc thi bo, khong lam cham man.
  Serial.setTxBufferSize(4096);
#endif
  Serial.begin(115200);
#if ARDUINO_USB_CDC_ON_BOOT
  Serial.setTxTimeoutMs(0);
#endif
  delay(300);
  Serial.println("\n=== Kiosk SAN - firmware (giao dien LVGL + mang) ===");
  Serial.printf("LVGL %d.%d.%d, SPI man %d MHz\n", LVGL_VERSION_MAJOR, LVGL_VERSION_MINOR, LVGL_VERSION_PATCH,
                TFT_SPI_HZ / 1000000);
#if NUT_QUET_PIN >= 0
  pinMode(NUT_QUET_PIN, INPUT_PULLUP);
#endif
  pc_khoi_tao();
  mocKhoiDong[0] = millis();
  st_khoi_tao();  // LittleFS: sticker + bang mon (truoc gd_khoi_tao va task mang)
  mocKhoiDong[1] = millis();
  ch_doc();  // NVS > secrets.h > gia tri gia
  gd_dat_gia_lap(!kn_co_secrets());
  gd_dat_ham(quet_that, huy_that);
  gd_khoi_tao();
  mocKhoiDong[2] = millis();
  pc_in_bo_nho();
  kn_khoi_tao();
  mocKhoiDong[3] = millis();
  am_khoi_tao();  // GD2: loa dang tat (chan -1) -> chi in "LOA: tat"
  mocKhoiDong[4] = millis();
}

void loop() {
  lv_timer_handler();
  doc_serial();
  SuKien sk;
  while (kn_nhan(sk)) xu_ly_su_kien(sk);
  doc_nut();
  den_cap_nhat(gd_man_hien_tai());  // K-8 (DEN_TRANG_THAI_BAT 0 = khong lam gi)
  delay(2);
}
