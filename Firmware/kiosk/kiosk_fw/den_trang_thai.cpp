#include "den_trang_thai.h"
#include <Arduino.h>
#include "cau_hinh.h"

#if DEN_TRANG_THAI_BAT
// Bang mau (de xuat 19/11, lay tu 7 mau SAN + xanh la / cam de du khach phan biet). nhay: chu ky ms (0 = sang deu)
struct MauDen {
  uint32_t rgb;
  uint16_t nhay;
};
static const MauDen BANG[M_SO] = {
    /* Khoi dong   */ {0xECBA3D, 1000},  // vang nang, nhay 1 Hz
    /* Cho         */ {0x3F6150, 0},     // xanh reu, sang deu = san sang
    /* Cho co mon  */ {0x3F6150, 0},
    /* Dang quet   */ {0xDC9C2B, 250},   // vang nghe, nhay nhanh 4 Hz
    /* Ket qua     */ {0x00C040, 0},     // xanh la, sang deu
    /* Chua ro     */ {0xE07020, 0},     // cam
    /* Mat ket noi */ {0xA03B31, 2000},  // do gach, nhay cham 0,5 Hz
    /* Ma QR       */ {0x00C040, 0},     // nhu Ket qua
};

void den_cap_nhat(ManId man) {
  static uint32_t daGhi = 0xFFFFFFFF;
  if (man >= M_SO) return;
  const MauDen &m = BANG[man];
  const bool sang = !m.nhay || (millis() % m.nhay) < m.nhay / 2;
  const uint32_t c = sang ? m.rgb : 0;
  if (c == daGhi) return;  // chi gui lenh khi doi mau (moi lan gui ~1 ms qua RMT)
  daGhi = c;
  rgbLedWrite(DEN_TRANG_THAI_PIN, ((c >> 16) & 0xFF) * DEN_DO_SANG / 255, ((c >> 8) & 0xFF) * DEN_DO_SANG / 255,
              (c & 0xFF) * DEN_DO_SANG / 255);
}
#else
void den_cap_nhat(ManId) {}
#endif
