// Su kien giua TASK MANG (loi 0, ket_noi.cpp) va TASK GIAO DIEN (loop(), loi 1).
// Quy tac: LVGL CHI duoc goi tu task giao dien. Task mang chi gui SuKien vao hang doi; giao dien gui LenhMang nguoc lai.
// Giong web: task mang ~ fetch() chay nen, hang doi ~ postMessage, giao dien ~ tab trinh duyet chi ve.
#pragma once
#include <stdint.h>

enum BuocKhoiDong : uint8_t { BUOC_WIFI = 1, BUOC_MAY_CHU = 2, BUOC_MON = 3, BUOC_XONG = 4 };

enum LyDoMat : uint8_t {
  LD_KHONG = 0,
  LD_MAT_WIFI,       // khong vao duoc / rot WiFi
  LD_MAY_CHU_IM,     // server khong tra loi (het gio / tu choi ket noi)
  LD_KEY_SAI,        // 401: device key sai / bi tao lai
  LD_MAY_CHU_LOI,    // 5xx hoac phan hoi khong doc duoc
};

enum LyDoChuaRo : uint8_t { CR_SERVER = 1 /* not_recognized */, CR_HET_GIO = 2 /* qua timeout_s + du phong */, CR_DUOI_NGUONG = 3 /* recognized=false */ };

enum SuKienLoai : uint8_t {
  SK_BUOC_KHOI_DONG,  // a = BuocKhoiDong
  SK_KET_NOI,         // a = 1 co / 0 mat, b = LyDoMat
  SK_QUET_BAT_DAU,    // a = timeout_s server tra ve
  SK_KET_QUA,         // a = food_id, b = phan tram (0-100), ma = label (rong neu chua biet), ten = food_name server tra,
                      // qr = qr_content (QR ma nhan, rong = khong co)
  SK_CHUA_RO,         // a = LyDoChuaRo
  SK_TIEN_DO,         // a = so khung lien tiep AI da khop (streak tu /devices/frames) - to 6 cham man Dang quet
};

struct SuKien {
  uint8_t loai;
  int16_t a, b;
  char ma[32];
  char ten[64];
  char qr[48];
};

// LM_BAO_LAI: giao dien vua doi sang che do THAT -> task mang gui lai trang thai ket noi hien tai
enum LenhMang : uint8_t { LM_QUET = 1, LM_HUY = 2, LM_IN_TRANG_THAI = 3, LM_BAO_LAI = 4, LM_NAP_CAU_HINH = 5 };
