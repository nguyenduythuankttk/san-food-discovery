// Goi API server Go cho may quet (header X-Device-Key). CHI goi tu task mang (ket_noi.cpp): moi ham CHAN toi khi
// server tra loi hoac het gio (MC_HET_GIO_MS), khong duoc goi tu task giao dien.
// Hop dong: Server/internal/scan/session.go, device/handler.go (origin/main 18/11).
#pragma once
#include <stddef.h>
#include <stdint.h>

#define MC_KET_NOI_MS 2000 // ngan sach ket noi
#define MC_HET_GIO_MS 8000 // cho Go -> AI (toi da 5 s) va truyen ket qua

// Ma tra ve: >= 100 la ma HTTP; < 0 la loi mang (HTTPC_ERROR_*: -1 tu choi ket noi, -11 het gio doc...)
int mc_heartbeat(const char *ip);                  // POST /api/v1/devices/heartbeat {"ip":...}
int mc_scan_start(int &timeoutS);                  // POST /api/v1/devices/scan-start -> {status, timeout_s, started_at}

enum TrangThaiQuet : uint8_t { TQ_KHONG_RO = 0, TQ_IDLE, TQ_SCANNING, TQ_CONFIRMED, TQ_NOT_RECOGNIZED };
struct KetQuaLatest {
  uint8_t trangThai;  // TrangThaiQuet
  bool coScan;        // "scan" khac null
  bool recognized;    // scan.recognized (ket qua hang 1 dat nguong AI_MIN_CONFIDENCE)
  int foodId;         // scan.results[rank 1].food_id (0 = khong co)
  float conf;         // scan.results[rank 1].confidence (0..1)
  char ten[64];       // scan.results[rank 1].food_name (ten trong DB, tieng Viet)
  char qr[48];        // qr_content "san://scan/<ma>": luot quet chua ai nhan -> man Ma QR (rong = khong co)
};
int mc_me_latest(KetQuaLatest &kq);                // GET /api/v1/devices/me/latest

// POST /api/v1/devices/frames (than = 1 khung JPEG). Phan hoi {status: none|confirming|confirmed, streak, label,
// confidence, scan_id?} (scan/handler.go UploadFrame). trangThaiKhung: 0 none, 1 confirming, 2 confirmed.
struct KetQuaKhung {
  uint8_t trangThai;
  int streak;
};
int mc_gui_khung(const uint8_t *jpg, size_t n, KetQuaKhung &kq);

class Stream;
// GET 'duong' va do than phan hoi vao 'dich' tung doan (HTTPClient tu bo "chunked"). Tra 200 khi doc het.
int mc_get_luong(const char *duong, Stream *dich);

// Doc phan hoi me/latest (tach rieng de thu tren PC: cong-cu/thu_json.cpp)
bool mc_doc_latest(const char *js, const char *het, KetQuaLatest &kq);
