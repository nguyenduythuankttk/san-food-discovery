// Cau hinh phan cung kiosk SAN - so lieu da chot tu T0-T3b (kiosk/bao-cao/KET-QUA-T0-T2-17-11.md).
#pragma once

// --- Man ST7789 (T2) ---
#define TFT_SCK 21
#define TFT_MOSI 47
#define TFT_CS 41
#define TFT_DC 40  // RESET cua man noi vao EN cua bo

// --- Cam ung XPT2046: CHON 1 TRONG 2 CAU HINH (chi sua dong CAM_UNG_BUS) ---
//  BUS_CHUNG: cau hinh CHINH THUC (T3b). T_CLK/T_DIN chung day voi man (21/47), T_DO 42, T_CS 39,
//             man + cam ung dung CHUNG 1 SPIClass (SPI).
//  BUS_RIENG: 17/11 toi (khong co breadboard). T_CLK 1, T_DIN 38, T_DO 42, T_CS 39, SPIClass(HSPI) rieng.
//             1 va 38 la chan loa (BCLK, LRC) -> khi noi loa phai doi lai BUS_CHUNG hoac doi chan loa.
#define BUS_CHUNG 1
#define BUS_RIENG 2
#define CAM_UNG_BUS BUS_RIENG

#if CAM_UNG_BUS == BUS_CHUNG
#define T_SCK TFT_SCK
#define T_MOSI TFT_MOSI
#define T_MISO 42
#define T_CS 39
#elif CAM_UNG_BUS == BUS_RIENG
#define T_SCK 1
#define T_MOSI 38
#define T_MISO 42
#define T_CS 39
#else
#error "CAM_UNG_BUS phai la BUS_CHUNG hoac BUS_RIENG"
#endif

// Toc do SPI cua man. T2 dung 27 MHz (an toan voi day Dupont 10-20 cm).
// 40 MHz: ve ca man ~31 ms thay vi ~46 ms -> chuyen man muot hon. Neu thay vet / sai mau: tra ve 27000000.
#define TFT_SPI_HZ 40000000

// Duong day du lieu ra man:
//  1 = esp_lcd + DMA: LVGL ve phan tiep theo TRONG LUC DMA day phan truoc ra man (nhanh hon).
//      Chi dung voi BUS_RIENG: o BUS_CHUNG, cam ung dung driver SPI cua Arduino tren cung bus -> 2 driver tranh nhau.
//  0 = Arduino_GFX (cho ve xong moi ve tiep), dung duoc ca 2 cau hinh.
#if CAM_UNG_BUS == BUS_RIENG
#define VE_DMA 1
#else
#define VE_DMA 0
#endif

#define MAN_RONG 320
#define MAN_CAO 240
#define DONG_DEM 60  // bo dem ve LVGL: 2 x 320 x 60 dong (RAM trong, DMA duoc). 19/11: 80 -> 60 vi khoi RAM lon nhat sau HTTP con 58 KB (< 60). 24 dong: cham

// --- Can chinh cam ung (T3b 17/11, setRotation(1)) ---
// raw x 180 -> pixel 0, raw x 3699 -> pixel 319; raw y 290 -> pixel 0, raw y 3855 -> pixel 239
#define CAM_X0 180
#define CAM_X1 3699
#define CAM_Y0 290
#define CAM_Y1 3855
#define CAM_Z_MIN 300  // nguong luc an cua thu vien (goc tren-phai yeu nhat ~540-760, xem T3)

// --- K-4 camera (DANG TAT: camera chua thay tren bo 18-19/11; bat = 1 sau khi T1 dat) ---
// Chi bat khi Dang quet, gui POST /devices/frames ~CAMERA_KHUNG_GIAY khung/giay toi khi co ket qua / het timeout_s.
#define CAMERA_BAT 1
#define CAMERA_KHUNG_GIAY 4
#define CAMERA_JPEG_Q 12  // 0-63, nho = net + nang hon. VGA q12 thuong 15-30 KB [suy doan, do o T1]

// --- K-8 LED RGB tren bo (GPIO 48, WS2812) bao trang thai. 0 = tat (chua thu tren bo) ---
#define DEN_TRANG_THAI_BAT 1
#define DEN_TRANG_THAI_PIN 48
#define DEN_DO_SANG 24  // 0-255; den tren bo rat choi, de thap

// --- GIAI DOAN 2: nut Quet vat ly va loa I2S ---
// Nut QUET vat ly: GPIO 14, chan kia -> GND (INPUT_PULLUP). -1 = tat.
#define NUT_QUET_PIN 14
#define NUT_CHONG_DOI_MS 30
// Loa MAX98357 theo phuong an B: BCLK 3, LRC 43 (TX), DIN 2. -1 = tat.
#define LOA_BCLK 3
#define LOA_LRC 43
#define LOA_DIN 2
#if CAM_UNG_BUS == BUS_RIENG && (LOA_BCLK == T_SCK || LOA_BCLK == T_MOSI || LOA_LRC == T_SCK || LOA_LRC == T_MOSI || \
                                 LOA_DIN == T_SCK || LOA_DIN == T_MOSI)
#error "Chan loa trung chan cam ung BUS_RIENG (1, 38): chot lai bang chan truoc khi bat loa"
#endif

// --- Thoi gian (spec) ---
#define GIAY_CHUA_RO 10     // spec 1.18: 8 giay, nguoi dung doi 10 giay (20/11); server tra timeout_s thi lay so cua server
#define GIAY_KET_QUA_VE_CHO 20  // Ket qua: 20 giay khong cham -> ve Cho (co mon)
#define GIAY_CHO_CO_MON_VE_TRONG 60  // Cho (co mon): 60 giay khong cham -> Cho (trong) (Claude chat K2, 18/11)
#define GIAY_MA_QR_VE_CHO 60  // Ma QR: 60 giay khong cham -> Cho (co mon); ma tren server con han 10 phut
#define MS_KHOI_DONG 1500   // thanh tai man Khoi dong (demo: gia lap)
#define MS_CHUYEN_MAN 300   // hieu ung truot giua 2 man
