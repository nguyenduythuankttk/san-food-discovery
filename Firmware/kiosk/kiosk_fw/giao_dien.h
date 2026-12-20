// Giao dien man kiosk SAN (LVGL 9): 8 man, chuyen man, 3 ngon ngu. CHI goi tu task giao dien (loop()).
// Nguon su kien: lenh Serial (gia lap) hoac task mang (ket_noi.cpp) qua kiosk_fw.ino.
#pragma once
#include <lvgl.h>

enum ManId { M_KHOI_DONG, M_CHO, M_CHO_CO_MON, M_DANG_QUET, M_KET_QUA, M_CHUA_RO, M_MAT_KET_NOI, M_MA_QR, M_SO };
extern const char *const TEN_MAN[M_SO];  // ten ngan (dung dat ten anh chup)

// Goi TRUOC gd_khoi_tao: true = gia lap (thanh tai gia, quet tu dem 8 s), false = theo task mang
void gd_dat_gia_lap(bool on);
bool gd_gia_lap();
void gd_dat_ham(void (*quet)(), void (*huy)());  // giao dien goi khi nguoi dung bam Quet / Huy (che do that)

void gd_khoi_tao();              // tao 8 man, hien Khoi dong
void gd_nhay(ManId m);           // nhay thang toi man (lenh Serial 0-7)
void gd_dat_ngon_ngu(int nn);    // NN_VI / NN_EN / NN_JA
int gd_ngon_ngu();
void gd_bam_quet();              // nut QUET MON / cham sticker / Thu lai / Quet tiep / nut vat ly: cung 1 ham
void gd_co_ket_qua(int mon);     // gia lap: mon thu 'mon' trong bang 30 mon (lenh k, K)
void gd_bao_ket_noi(bool co);    // trang thai ket noi (task mang; lenh m gia lap)
bool gd_co_ket_noi();
ManId gd_man_hien_tai();
uint32_t gd_ms_toi_cho();        // ms tu luc chay toi lan dau hien man Cho (0 = chua)

// Su kien that tu task mang
void gd_khoi_dong_buoc(int phanTram);                                 // thanh tai man Khoi dong
void gd_bat_dau_quet(int timeoutS);                                   // server nhan scan-start: dat lai dem nguoc
// chot mon (ma = label; rong neu chua biet). qr = QR ma nhan luot quet (rong / nullptr = khong co nut Ma QR)
void gd_ket_qua(const char *ma, const char *tenServer, int phanTram, const char *qr);
void gd_chua_ro();                                                    // not_recognized / qua gio / duoi nguong
void gd_tien_do(int streak);                                          // so khung AI da khop -> 6 cham
