// Task mang chay o loi 0 (cung loi voi WiFi cua ESP-IDF); LVGL chay o loi 1 trong loop().
// Moi lan goi HTTP chan task NAY toi da MC_HET_GIO_MS, man hinh van ve binh thuong.
#include "ket_noi.h"
#include <Arduino.h>
#include <HTTPClient.h>
#include <WiFi.h>
#include <stdarg.h>
#include "bang_mon.h"
#include "cau_hinh.h"
#include "cau_hinh_mang.h"
#include "may_chu.h"
#include "camera_kiosk.h"
#include "phan_cung.h"

#define CHU_KY_MS 50              // vong lap task mang
#define HEARTBEAT_MS 60000        // bao IP LAN cho server (giong firmware camera cu)
#define KIEM_SERVER_MS 5000       // luc ranh: hoi me/latest de biet server con song (server chi tra RAM, rat nhe)
#define KIEM_KHI_MAT_MS 3000      // dang mat ket noi: thu lai nhanh hon
#define HOI_QUET_MS 1000          // dang quet: hoi me/latest khoang 1 lan/giay (hop dong API)
#define DU_PHONG_HET_GIO_S 3      // cho them sau timeout_s truoc khi tu bao Chua ro (do tre mang)
#define WIFI_THU_LAI_MS 15000     // chua vao duoc WiFi sau ngan nay -> begin() lai
#define WIFI_BAO_MAT_MS 12000     // luc khoi dong: chua vao duoc WiFi sau ngan nay -> bao Mat ket noi (van thu tiep)
#define LOI_LIEN_TIEP_MAT 2       // so lan goi loi lien tiep -> coi la mat server

static QueueHandle_t qGd, qLenh;
static SemaphoreHandle_t mLog;

bool kn_co_secrets() { return ch_co_that(); }

void kn_log(const char *fmt, ...) {
  if (pc_dang_chup()) return;  // dang gui anh qua Serial: khong chen chu vao giua du lieu anh
  char b[200];
  va_list ap;
  va_start(ap, fmt);
  vsnprintf(b, sizeof(b), fmt, ap);
  va_end(ap);
  if (mLog) xSemaphoreTake(mLog, portMAX_DELAY);
  Serial.println(b);
  if (mLog) xSemaphoreGive(mLog);
}

static void gui(uint8_t loai, int a = 0, int b = 0, const char *ma = nullptr, const char *ten = nullptr, const char *qr = nullptr) {
  SuKien sk = {};
  sk.loai = loai;
  sk.a = (int16_t)a;
  sk.b = (int16_t)b;
  if (ma) strlcpy(sk.ma, ma, sizeof(sk.ma));
  if (ten) strlcpy(sk.ten, ten, sizeof(sk.ten));
  if (qr) strlcpy(sk.qr, qr, sizeof(sk.qr));
  if (xQueueSend(qGd, &sk, 0) != pdTRUE) kn_log("MANG: hang doi giao dien day, bo su kien %u", loai);
}

bool kn_gui_lenh(LenhMang l) {
  uint8_t x = l;
  return qLenh && xQueueSend(qLenh, &x, 0) == pdTRUE;
}
bool kn_nhan(SuKien &sk) { return qGd && xQueueReceive(qGd, &sk, 0) == pdTRUE; }

// ================= trang thai =================
static bool wifiOk = false, serverOk = false, daKhoiDong = false, daBaoMatLanDau = false;
static int8_t daBao = -1;  // trang thai ket noi da bao cho giao dien (-1 chua bao)
static uint8_t lyDo = LD_MAT_WIFI;
static uint8_t loiLienTiep = 0;
static uint32_t tBatDau, tWifiBegin, tHeartbeat, tKiem, tHoi;
static bool canHeartbeat = false;
static bool dangQuet = false;
static uint32_t tKhung = 0, soKhungGui = 0, tongByteKhung = 0;
static int streakCuoi = -1;
static size_t khoiLonNhatKhiQuet = SIZE_MAX;  // RAM trong: khoi lon nhat nho nhat do duoc trong luc quet (lenh n)
// Ket thuc luot quet (moi duong: co ket qua / chua ro / huy / mat ket noi): tat camera ngay
static void ket_thuc_quet() {
  if (dangQuet && soKhungGui)
    kn_log("CAMERA: da gui %lu khung, TB %lu byte/khung", (unsigned long)soKhungGui,
           (unsigned long)(tongByteKhung / soKhungGui));
  dangQuet = false;
  cam_tat();
}
static uint32_t tQuet;
static int timeoutS = GIAY_CHUA_RO;
static int maCuoi = 0;  // ma HTTP / loi cuoi cung (in khi lenh 'n')

static const char *ten_ly_do(uint8_t l) {
  switch (l) {
    case LD_MAT_WIFI: return "mat WiFi";
    case LD_MAY_CHU_IM: return "server khong tra loi";
    case LD_KEY_SAI: return "device key sai (401)";
    case LD_MAY_CHU_LOI: return "server loi";
    default: return "-";
  }
}

// Danh gia 1 lan goi: true = server tra loi dung. Sai thi cap nhat lyDo / loiLienTiep.
static bool danh_gia(int ma, const char *api) {
  maCuoi = ma;
  {  // RAM trong: khoi lon nhat nho nhat do ngay sau moi lan goi HTTP (lenh n)
    const size_t k = heap_caps_get_largest_free_block(MALLOC_CAP_INTERNAL);
    if (k < khoiLonNhatKhiQuet) khoiLonNhatKhiQuet = k;
  }
  if (ma >= 200 && ma < 300) {
    loiLienTiep = 0;
    serverOk = true;
    return true;
  }
  if (ma == 401 || ma == 403) {
    lyDo = LD_KEY_SAI;
    serverOk = false;
    kn_log("MANG: %s -> %d: device key sai / da bi tao lai / tai khoan chu bi khoa", api, ma);
    return false;
  }
  lyDo = ma < 0 ? LD_MAY_CHU_IM : LD_MAY_CHU_LOI;
  kn_log("MANG: %s -> %d (%s)", api, ma, ma < 0 ? HTTPClient::errorToString(ma).c_str() : "HTTP");
  if (++loiLienTiep >= LOI_LIEN_TIEP_MAT) serverOk = false;
  return false;
}

// Bao giao dien khi trang thai ket noi doi. Lan dau co ket noi: chay not cac buoc khoi dong.
static void bao_ket_noi() {
  const bool co = wifiOk && serverOk;
  if (co == (daBao == 1)) return;
  if (co && !daKhoiDong) {
    gui(SK_BUOC_KHOI_DONG, BUOC_MON);
    bm_tai_tu_server();  // bang food_id -> label (GET /foods); loi thi dung bang da luu trong LittleFS
    gui(SK_BUOC_KHOI_DONG, BUOC_XONG);
    daKhoiDong = true;
  }
  daBao = co;
  if (!co && dangQuet) {
    ket_thuc_quet();
    kn_log("MANG: mat ket noi giua luc quet -> huy luot quet");
  }
  kn_log("MANG: %s%s%s", co ? "CO KET NOI" : "MAT KET NOI (", co ? "" : ten_ly_do(lyDo), co ? "" : ")");
  gui(SK_KET_NOI, co, co ? LD_KHONG : lyDo);
}

static void in_trang_thai() {
  kn_log("MANG: cau hinh that %s | WiFi %s ssid=\"%s\" ip=%s rssi=%d | server %s %s | ly do: %s | loi lien tiep %u | ma cuoi %d | "
         "dang quet %d | RAM trong con %u KB",
         ch_co_that() ? "CO" : "CHUA CO (dung gia tri gia)", wifiOk ? "OK" : "chua", ch_ssid(),
         WiFi.localIP().toString().c_str(), wifiOk ? WiFi.RSSI() : 0, ch_url(), serverOk ? "OK" : "chua", ten_ly_do(lyDo),
         loiLienTiep, maCuoi, dangQuet, (unsigned)(heap_caps_get_free_size(MALLOC_CAP_INTERNAL) / 1024));
  kn_log("MANG: khoi RAM trong lon nhat: hien %u KB | nho nhat sau cac lan goi HTTP %s | camera %s (CAMERA_BAT %d)",
         (unsigned)(heap_caps_get_largest_free_block(MALLOC_CAP_INTERNAL) / 1024),
         khoiLonNhatKhiQuet == SIZE_MAX ? "chua do" : String((unsigned)(khoiLonNhatKhiQuet / 1024)).c_str(),
         cam_ten_cam_bien(), CAMERA_BAT);
  kn_log("MANG: ngan xep task mang con du it nhat %u byte", (unsigned)uxTaskGetStackHighWaterMark(nullptr));
}

// ================= quet =================
static void bat_dau_quet() {
  if (!(wifiOk && serverOk)) {
    kn_log("MANG: bam Quet khi dang mat ket noi -> bo qua");
    daBao = 1;  // ep bao lai "mat" de giao dien ve man Mat ket noi
    bao_ket_noi();
    return;
  }
  // Bat camera TRUOC scan-start: cua so timeout_s cua server chi bat dau dem khi camera da san sang (~0,3-0,6 s init)
  if (CAMERA_BAT && !cam_bat()) kn_log("MANG: camera khong bat duoc -> van quet (cho ket qua tu nguon khac, vd gia_ket_qua.py)");
  timeoutS = GIAY_CHUA_RO;  // mac dinh khi server khong tra timeout_s
  int ma = mc_scan_start(timeoutS);
  if (ma < 0) ma = mc_scan_start(timeoutS);  // ket noi giu lai co the da bi server dong: thu lai 1 lan
  if (!danh_gia(ma, "scan-start")) {
    cam_tat();
    serverOk = false;  // dang quet ma loi: bao Mat ket noi ngay, khong treo o man Dang quet
    bao_ket_noi();
    return;
  }
  dangQuet = true;
  tQuet = tHoi = millis();
  tKhung = 0;
  soKhungGui = tongByteKhung = 0;
  streakCuoi = -1;
  kn_log("MANG: scan-start OK, timeout_s=%d, camera %s", timeoutS, cam_dang_bat() ? cam_ten_cam_bien() : "tat");
  gui(SK_QUET_BAT_DAU, timeoutS);
}

// Gui 1 khung camera len /devices/frames. AI chot (confirmed) -> hoi me/latest ngay de lay ket qua (food_id, ten).
static int gui_1(const uint8_t *jpg, size_t n) {
  static KetQuaKhung kq;
  int ma = mc_gui_khung(jpg, n, kq);
  if (ma == 200) {
    soKhungGui++;
    tongByteKhung += n;
    if (kq.streak != streakCuoi) {
      streakCuoi = kq.streak;
      gui(SK_TIEN_DO, kq.streak);  // giao dien to 6 cham theo so khung AI da khop
    }
    if (kq.trangThai == 2) tHoi = 0;
  }
  return ma;
}

static void gui_khung() {
  int ma = cam_chup_va(gui_1);
  if (ma <= -100) {
    kn_log("CAMERA: khong lay duoc khung (%d)", ma);
    return;
  }
  const size_t khoi = heap_caps_get_largest_free_block(MALLOC_CAP_INTERNAL);
  if (khoi < khoiLonNhatKhiQuet) khoiLonNhatKhiQuet = khoi;
  if (!danh_gia(ma, "frames")) bao_ket_noi();  // 2 lan loi lien tiep (vd 502 AI tat) -> Mat ket noi
}

static void hoi_ket_qua() {
  const uint32_t da = millis() - tQuet;
  KetQuaLatest kq;
  int ma = mc_me_latest(kq);
  if (!dangQuet) return;  // bi huy trong luc cho
  if (!danh_gia(ma, "me/latest")) {
    bao_ket_noi();  // 2 lan loi lien tiep -> Mat ket noi (bao_ket_noi tu huy luot quet)
  } else if (kq.trangThai == TQ_CONFIRMED && kq.coScan) {
    ket_thuc_quet();
    if (kq.recognized && kq.foodId > 0) {
      const char *label = bm_label(kq.foodId);
      int pt = (int)(kq.conf * 100 + 0.5f);
      kn_log("MANG: CHOT MON food_id=%d label=%s ten=\"%s\" %d%% sau %lu ms, ma QR %s", kq.foodId,
             label ? label : "(chua co trong bang)", kq.ten, pt, (unsigned long)da, kq.qr[0] ? "co" : "khong");
      gui(SK_KET_QUA, kq.foodId, pt, label, kq.ten, kq.qr);
    } else {
      kn_log("MANG: scan duoi nguong (recognized=false, food_id=%d %.0f%%) -> Chua ro", kq.foodId, kq.conf * 100);
      gui(SK_CHUA_RO, CR_DUOI_NGUONG);
    }
    return;
  } else if (kq.trangThai == TQ_NOT_RECOGNIZED || kq.trangThai == TQ_IDLE) {
    // idle giua luc quet = server vua khoi dong lai (mat danh sach bam Quet trong RAM) -> Chua ro, khong treo
    ket_thuc_quet();
    kn_log("MANG: server tra %s sau %lu ms -> Chua ro", kq.trangThai == TQ_IDLE ? "idle" : "not_recognized", (unsigned long)da);
    gui(SK_CHUA_RO, CR_SERVER);
    return;
  }
  if (dangQuet && millis() - tQuet > (uint32_t)(timeoutS + DU_PHONG_HET_GIO_S) * 1000) {
    ket_thuc_quet();
    kn_log("MANG: qua %d+%d s chua co ket qua -> Chua ro", timeoutS, DU_PHONG_HET_GIO_S);
    gui(SK_CHUA_RO, CR_HET_GIO);
  }
}

// ================= vong lap =================
static void wifi_bat_dau() {
  WiFi.disconnect();
  WiFi.begin(ch_ssid(), ch_pass());
  tWifiBegin = millis();
}

static void mang_task(void *) {
  WiFi.persistent(false);  // khong ghi WiFi vao flash moi lan begin
  WiFi.mode(WIFI_STA);
  WiFi.setAutoReconnect(true);
  tBatDau = millis();
  kn_log("MANG: bat dau (cau hinh %s), noi WiFi \"%s\", server %s", ch_co_that() ? "that" : "GIA - chua co secrets.h / NVS",
         ch_ssid(), ch_url());
  bm_doc_luu();  // bang food_id -> label da luu lan truoc (LittleFS)
  gui(SK_BUOC_KHOI_DONG, BUOC_WIFI);
  wifi_bat_dau();
  for (;;) {
    uint8_t l;
    while (xQueueReceive(qLenh, &l, 0) == pdTRUE) {
      if (l == LM_QUET) bat_dau_quet();
      else if (l == LM_HUY) {
        if (dangQuet) kn_log("MANG: huy luot quet");
        ket_thuc_quet();
      } else if (l == LM_IN_TRANG_THAI) {
        in_trang_thai();
      } else if (l == LM_NAP_CAU_HINH) {  // giao dien vua luu NVS: doc lai, noi lai WiFi + server tu dau
        ch_doc();
        ket_thuc_quet();
        wifiOk = serverOk = false;
        lyDo = LD_MAT_WIFI;
        kn_log("MANG: nap lai cau hinh, noi WiFi \"%s\", server %s", ch_ssid(), ch_url());
        bao_ket_noi();
        wifi_bat_dau();
      } else if (l == LM_BAO_LAI) {
        const bool co = wifiOk && serverOk;
        if (co && daKhoiDong) gui(SK_BUOC_KHOI_DONG, BUOC_XONG);
        daBao = co;
        gui(SK_KET_NOI, co, co ? LD_KHONG : lyDo);
      }
    }
    const uint32_t bay = millis();
    const bool w = WiFi.status() == WL_CONNECTED;
    if (w && !wifiOk) {
      wifiOk = true;
      kn_log("MANG: vao WiFi sau %lu ms, ip=%s rssi=%d", (unsigned long)(bay - tWifiBegin), WiFi.localIP().toString().c_str(),
             WiFi.RSSI());
      if (!daKhoiDong) gui(SK_BUOC_KHOI_DONG, BUOC_MAY_CHU);
      canHeartbeat = true;
      tKiem = 0;
    } else if (!w && wifiOk) {
      wifiOk = serverOk = false;
      lyDo = LD_MAT_WIFI;
      tWifiBegin = bay;
      bao_ket_noi();
    }
    if (!w) {
      if (bay - tWifiBegin > WIFI_THU_LAI_MS) {
        kn_log("MANG: chua vao duoc WiFi \"%s\" (status %d), thu lai", ch_ssid(), (int)WiFi.status());
        wifi_bat_dau();
      }
      if (!daKhoiDong && !daBaoMatLanDau && bay - tBatDau > WIFI_BAO_MAT_MS) {
        daBaoMatLanDau = true;
        lyDo = LD_MAT_WIFI;
        daBao = 1;  // ep bao_ket_noi gui "mat"
        bao_ket_noi();
      }
    } else {
      if (canHeartbeat || bay - tHeartbeat > HEARTBEAT_MS) {
        canHeartbeat = false;
        tHeartbeat = bay;
        danh_gia(mc_heartbeat(WiFi.localIP().toString().c_str()), "heartbeat");
        bao_ket_noi();
      }
      if (dangQuet) {
        if (cam_dang_bat() && bay - tKhung >= 1000 / CAMERA_KHUNG_GIAY) {
          tKhung = bay;
          gui_khung();
        }
        if (dangQuet && bay - tHoi >= HOI_QUET_MS) {
          tHoi = millis();
          hoi_ket_qua();
        }
      } else if (tKiem == 0 || bay - tKiem > (serverOk ? KIEM_SERVER_MS : KIEM_KHI_MAT_MS)) {
        tKiem = bay ? bay : 1;
        KetQuaLatest kq;
        danh_gia(mc_me_latest(kq), "kiem server");
        if (!serverOk && !daKhoiDong && !daBaoMatLanDau) {  // khoi dong: vao WiFi nhung server khong tra loi
          daBaoMatLanDau = true;
          daBao = 1;
        }
        bao_ket_noi();
      }
    }
    vTaskDelay(pdMS_TO_TICKS(CHU_KY_MS));
  }
}

void kn_khoi_tao() {
  mLog = xSemaphoreCreateMutex();
  qGd = xQueueCreate(12, sizeof(SuKien));
  qLenh = xQueueCreate(6, sizeof(uint8_t));
  // Loi 0, uu tien 1 (WiFi cua IDF uu tien 23 cung loi 0). Ngan xep 12 KB: HTTPClient + String + doc JSON + bat tay TLS.
  xTaskCreatePinnedToCore(mang_task, "mang", 12288, nullptr, 1, nullptr, 0);
}
