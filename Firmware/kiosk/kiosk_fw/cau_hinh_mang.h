// Cau hinh mang cua kiosk: WiFi, dia chi server, device key.
// Thu tu uu tien moi muc: NVS (dat bang lenh Serial, luu trong flash, nap lai firmware KHONG mat)
//                        > secrets.h (luc bien dich) > gia tri GIA trong secrets.example.h.
// Lenh Serial (go ca dong, Enter):  !ssid <ten>  !pass <mat khau>  !url <https://ten-mien | http://IP:8080>  !key <device key>
//                                   !xoa (xoa het NVS, quay ve secrets.h)   !cauhinh (in nguon tung muc)
// KHONG BAO GIO in mat khau / key: chi in "(da dat)" / "(trong)".
#pragma once
#include <stdint.h>

void ch_doc();                         // doc NVS + secrets (goi trong setup truoc kn_khoi_tao; task mang goi lai khi doi)
bool ch_co_that();                     // SSID lay tu NVS hoac secrets.h (khong phai gia tri gia)
const char *ch_ssid();
const char *ch_pass();
const char *ch_url();
const char *ch_key();
void ch_in();                          // in nguon tung muc (khong in mat khau / key)
// Xu ly 1 dong lenh bat dau bang '!'. Tra true neu da luu NVS va can ket noi lai (giao dien gui LM_NAP_CAU_HINH).
bool ch_lenh(const char *dong);
