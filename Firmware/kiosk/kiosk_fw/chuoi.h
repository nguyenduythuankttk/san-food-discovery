// FILE SINH TỰ ĐỘNG — sửa i18n/*.tsv rồi chạy: python3 scripts/i18n_build.py
// Bang chuoi man kiosk SAN - 3 ngon ngu. File UTF-8. "\n" = xuong dong co chu dich.
// Quy tac: dong to <= 18 ky tu, dong nho <= 32 (JA: 1 chu = 2) - max_len trong ui.tsv.
// (Ten file la chuoi.h, KHONG dat strings.h: trung header chuan <strings.h> cua thu vien C.)
#pragma once

enum NgonNgu { NN_VI = 0, NN_EN = 1, NN_JA = 2, NN_SO = 3 };

enum ChuoiId {
  S_QUET_MON,        // nut lon man Cho
  S_DAT_MON,         // tieu de man Dang quet
  S_HUY,             // nut Huy man Dang quet
  S_QUET_TIEP,       // nut man Ket qua
  S_CHUA_NHAN_RA,    // tieu de man Chua ro
  S_GOI_Y_CHUA_RO,   // dong phu man Chua ro
  S_THU_LAI,         // nut man Chua ro
  S_MAT_KET_NOI,     // tieu de man Mat ket noi
  S_DANG_THU_LAI,    // dong phu man Mat ket noi
  S_MA_QR,           // nut Ma QR man Ket qua
  S_LUU_DIEN_THOAI,  // tieu de man Ma QR
  S_HUONG_DAN_QR,    // dong phu man Ma QR
  S_XONG,            // nut Xong man Ma QR
  S_SO
};

static const char *const CHUOI[S_SO][NN_SO] = {
  /* S_QUET_MON       */ {"QUÉT\nMÓN", "SCAN", "スキャン"},  // kiosk_scan_button
  /* S_DAT_MON        */ {"Đặt món vào giữa khay", "Place the dish on the tray", "料理を中央に置いてください"},  // kiosk_place_dish
  /* S_HUY            */ {"Hủy", "Cancel", "キャンセル"},  // kiosk_cancel
  /* S_QUET_TIEP      */ {"Quét tiếp", "Scan next", "次の料理へ"},  // kiosk_scan_next
  /* S_CHUA_NHAN_RA   */ {"Chưa nhận\nra món", "Dish not\nrecognized", "料理が\nわかりません"},  // kiosk_unknown_title
  /* S_GOI_Y_CHUA_RO  */ {"Đặt món giữa khay,\nđủ sáng", "Center the dish,\nadd more light", "料理を中央に置き\n明るくしてください"},  // kiosk_unknown_body
  /* S_THU_LAI        */ {"Thử lại", "Try again", "もう一度"},  // kiosk_rescan
  /* S_MAT_KET_NOI    */ {"Mất kết nối\nmáy chủ", "Can't reach\nthe server", "サーバーに\n接続できません"},  // kiosk_offline
  /* S_DANG_THU_LAI   */ {"Đang thử lại…", "Retrying…", "再接続中…"},  // kiosk_retrying
  /* S_MA_QR          */ {"Mã QR", "QR code", "QRコード"},  // kiosk_qr_button
  /* S_LUU_DIEN_THOAI */ {"Lưu vào\nđiện thoại", "Save to\nphone", "スマホに\n保存"},  // kiosk_qr_title
  /* S_HUONG_DAN_QR   */ {"Quét mã bằng app SAN để lưu món vào lịch sử của bạn", "Scan with SAN to save this dish to your history", "SANで読み取り、料理を履歴に保存"},  // kiosk_qr_body
  /* S_XONG           */ {"Xong", "Done", "完了"},  // kiosk_qr_done
};

// Chip chon ngon ngu: viet bang ten goc cua tung tieng, khong dich.
static const char *const TEN_NGON_NGU[NN_SO] = {"VI", "EN", "日本語"};
