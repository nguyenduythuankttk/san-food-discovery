// 8 man kiosk SAN. Toa do 7 man dau lay tu mockup design-bump/bump-may-quet-1.png, -2.png
// (cat khung, keo ve 320x240: giao-dien-lvgl/mockup-320/*-luoi.png, luoi 20 px). Man Ma QR (19/11) chua co mockup.
// Quy tac spec 1.16: hinh da co anh thi dung anh; code chi ve mang mau, vien, chu, thanh %, cham tron, nen.
#include "giao_dien.h"
#include <Arduino.h>
#include "camera_kiosk.h"
#include "cau_hinh.h"
#include "fonts.h"
#include "images.h"
#include "phan_cung.h"
#include "chuoi.h"
#include "mon.h"
#include "sticker.h"

const char *const TEN_MAN[M_SO] = {"khoi-dong", "cho-trong", "cho-co-mon", "dang-quet", "ket-qua", "chua-ro", "mat-ket-noi", "ma-qr"};

// 7 mau SAN (spec 1.2)
#define C_DO_GACH lv_color_hex(0xA03B31)
#define C_VANG_NGHE lv_color_hex(0xDC9C2B)
#define C_VANG_NANG lv_color_hex(0xECBA3D)
#define C_XANH_REU lv_color_hex(0x3F6150)
#define C_CHAM lv_color_hex(0x1A2526)
#define C_GIAY lv_color_hex(0xF3EEE0)
#define C_MUC lv_color_hex(0x141A1B)

static int nn = NN_VI;
static bool daCoMon = false;  // da quet duoc mon nao chua -> man Cho hien dang "co mon"
static bool coKetNoi = true;
// Gia lap (lenh Serial, khong can server): khoi dong co thanh tai gia, quet tu dem 8 s -> Chua ro.
// That: khoi dong theo buoc cua task mang, quet chờ ket qua server (gd_ket_qua / gd_chua_ro).
static bool giaLap = true;
static void (*hamQuet)() = nullptr, (*hamHuy)() = nullptr;

// Mon dang hien (Cho co mon + Ket qua). ten[] tro vao bang MON (mon.h) hoac vao tenServer khi label la.
static struct {
  char ma[32];
  const char *ten[NN_SO];
  char tenServer[64];
  int phanTram;
} hien = {"bun_bo_hue", {"", "", ""}, "", 93};
static ManId hienTai = M_KHOI_DONG, truocMatKetNoi = M_CHO;
// QR ma nhan cua luot quet dang hien (server: qr_content). Rong = luot quet khong co ma -> an nut Ma QR.
// Nguoi dung quet bang app SAN -> luot quet vao lich su tai khoan ho (POST /scans/claim).
static char maQr[48] = "";
static const char QR_GIA[] = "san://scan/GIA-LAP-KIOSK";  // gia lap / lenh Serial 7: server tra "ma sai"
static lv_obj_t *man[M_SO];

// ---- do khung/giay khi chuyen man ----
static uint32_t doKhung0, doMs0, doSpi0;
static bool dangDo = false;

// =============== tien ich ve ===============
static lv_obj_t *hop(lv_obj_t *cha, int32_t x, int32_t y, int32_t w, int32_t h, lv_color_t nen, int32_t vien, int32_t bo) {
  lv_obj_t *o = lv_obj_create(cha);
  lv_obj_remove_flag(o, LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_set_pos(o, x, y);
  lv_obj_set_size(o, w, h);
  lv_obj_set_style_pad_all(o, 0, 0);
  lv_obj_set_style_bg_color(o, nen, 0);
  lv_obj_set_style_bg_opa(o, LV_OPA_COVER, 0);
  lv_obj_set_style_border_width(o, vien, 0);
  lv_obj_set_style_border_color(o, C_MUC, 0);
  lv_obj_set_style_radius(o, bo, 0);
  return o;
}

static lv_obj_t *chu(lv_obj_t *cha, const lv_font_t *f, lv_text_align_t canh) {
  lv_obj_t *l = lv_label_create(cha);
  lv_obj_set_style_text_font(l, f, 0);
  lv_obj_set_style_text_color(l, C_MUC, 0);
  lv_obj_set_style_text_align(l, canh, 0);
  lv_obj_set_style_text_line_space(l, -2, 0);
  return l;
}

static lv_obj_t *anh(lv_obj_t *cha, const lv_image_dsc_t *src, int32_t x, int32_t y) {
  lv_obj_t *i = lv_image_create(cha);
  lv_image_set_src(i, src);
  lv_obj_set_pos(i, x, y);
  return i;
}

// Nut: hop + phan hoi khi an (sang mau vang nang), goi cb khi bam
static lv_obj_t *nut(lv_obj_t *cha, int32_t x, int32_t y, int32_t w, int32_t h, lv_color_t nen, int32_t bo, lv_event_cb_t cb,
                     void *ud = nullptr) {
  lv_obj_t *b = hop(cha, x, y, w, h, nen, 2, bo);
  lv_obj_add_flag(b, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_set_style_bg_color(b, C_VANG_NANG, LV_STATE_PRESSED);
  lv_obj_add_event_cb(b, cb, LV_EVENT_CLICKED, ud);
  return b;
}

// Thanh % : nen giay, vien muc 2 px, phan da dat to mau
static lv_obj_t *thanh(lv_obj_t *cha, int32_t x, int32_t y, int32_t w, int32_t h, lv_color_t mau) {
  lv_obj_t *b = lv_bar_create(cha);
  lv_obj_set_pos(b, x, y);
  lv_obj_set_size(b, w, h);
  lv_bar_set_range(b, 0, 100);
  lv_obj_set_style_bg_color(b, C_GIAY, 0);
  lv_obj_set_style_bg_opa(b, LV_OPA_COVER, 0);
  lv_obj_set_style_border_width(b, 2, 0);
  lv_obj_set_style_border_color(b, C_MUC, 0);
  lv_obj_set_style_radius(b, h / 2, 0);
  lv_obj_set_style_pad_all(b, 3, 0);
  lv_obj_set_style_bg_color(b, mau, LV_PART_INDICATOR);
  lv_obj_set_style_bg_opa(b, LV_OPA_COVER, LV_PART_INDICATOR);
  lv_obj_set_style_radius(b, (h - 6) / 2, LV_PART_INDICATOR);
  return b;
}

// Header 3 khoi 1:2:1 cao 8 px (spec 1.14)
static void header(lv_obj_t *s) {
  hop(s, 0, 0, 80, 8, C_DO_GACH, 0, 0);
  hop(s, 80, 0, 160, 8, C_VANG_NGHE, 0, 0);
  hop(s, 240, 0, 80, 8, C_XANH_REU, 0, 0);
}

static lv_obj_t *tao_man() {
  lv_obj_t *s = lv_obj_create(nullptr);
  lv_obj_remove_flag(s, LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_set_style_bg_color(s, C_GIAY, 0);
  lv_obj_set_style_bg_opa(s, LV_OPA_COVER, 0);
  header(s);
  return s;
}

// Chon co chu lon nhat ma van vua: (font, so dong toi da) theo thu tu uu tien. Khong de chu tran mep.
struct CoChu {
  const lv_font_t *f;
  int dongToiDa;
};
static void dat_chu_vua(lv_obj_t *l, const char *txt, int32_t rong, const CoChu *ds, int n) {
  for (int i = 0; i < n; i++) {
    lv_point_t sz;
    lv_text_get_size(&sz, txt, ds[i].f, 0, -2, rong, LV_TEXT_FLAG_NONE);
    int dong = (sz.y + 2) / (lv_font_get_line_height(ds[i].f) - 2);
    if (dong <= ds[i].dongToiDa || i == n - 1) {
      lv_obj_set_style_text_font(l, ds[i].f, 0);
      break;
    }
  }
  lv_label_set_text(l, txt);
}
static const CoChu CO_TEN[] = {{&font_r_34b, 1}, {&font_r_28b, 2}, {&font_r_24b, 2}, {&font_r_24b, 9}};

// Mep phai moi chu / khoi: x <= 312 (le phai >= 8 px, Claude chat 18/11)
#define MEP_PHAI 312
// Le trong toi thieu giua chu va vien nut (moi ben)
#define LE_NUT 6

static int32_t do_rong(const char *txt, const lv_font_t *f) {  // dong rong nhat (chi tinh "\n" co chu dich)
  lv_point_t sz;
  lv_text_get_size(&sz, txt, f, 0, -2, LV_COORD_MAX, LV_TEXT_FLAG_NONE);
  return sz.x;
}
static int32_t do_cao(const char *txt, const lv_font_t *f, int32_t rong) {  // cao khi tu xuong dong trong `rong`
  lv_point_t sz;
  lv_text_get_size(&sz, txt, f, 0, -2, rong, LV_TEXT_FLAG_NONE);
  return sz.y;
}

// Chu tren nut: KHONG tu xuong dong (chi "\n" co chu dich). Chon co lon nhat ma dong rong nhat <= rong.
// rong = long nut - 2 x vien - 2 x LE_NUT. Tra ve be rong chu da chon (de nut tu gian theo chu).
static int32_t chu_vua_dong(lv_obj_t *l, const char *txt, int32_t rong, int batDau = 0) {  // batDau 1: tu co 24
  static const lv_font_t *const CO[] = {&font_r_28b, &font_r_24b, &font_r_20b, &font_r_16m};
  lv_point_t sz = {0, 0};
  for (int i = batDau; i < 4; i++) {
    lv_text_get_size(&sz, txt, CO[i], 0, -2, LV_COORD_MAX, LV_TEXT_FLAG_NONE);
    if (sz.x <= rong || i == 3) {
      lv_obj_set_style_text_font(l, CO[i], 0);
      break;
    }
  }
  lv_label_set_text(l, txt);
  return sz.x;
}

// =============== chip ngon ngu ===============
struct BoChip {
  lv_obj_t *chip[NN_SO];
};
static BoChip chipCho, chipCoMon;

static void bam_chip(lv_event_t *e) { gd_dat_ngon_ngu((int)(intptr_t)lv_event_get_user_data(e)); }

static void tao_chip(lv_obj_t *s, BoChip &bo, const int32_t *x, const int32_t *w, int32_t y, int32_t h) {
  for (int i = 0; i < NN_SO; i++) {
    bo.chip[i] = nut(s, x[i], y, w[i], h, C_GIAY, 6, bam_chip, (void *)(intptr_t)i);
    lv_obj_t *l = chu(bo.chip[i], &font_r_14m, LV_TEXT_ALIGN_CENTER);
    lv_label_set_text(l, TEN_NGON_NGU[i]);
    lv_obj_center(l);
  }
}
static void ve_chip(BoChip &bo) {
  for (int i = 0; i < NN_SO; i++) lv_obj_set_style_bg_color(bo.chip[i], i == nn ? C_VANG_NANG : C_GIAY, 0);
}

// =============== 7 man ===============
// --- Khoi dong ---
static lv_obj_t *kdThanh;
static void kd_xong(lv_anim_t *) {
  if (hienTai == M_KHOI_DONG) gd_nhay(M_CHO);
}
static void kd_dat(void *o, int32_t v) { lv_bar_set_value((lv_obj_t *)o, v, LV_ANIM_OFF); }
// Thanh tai chay tu gia tri hien tai toi 'den' trong 'ms'; xong goi cb (co the nullptr)
static void kd_chay(int32_t den, uint32_t ms, lv_anim_completed_cb_t cb) {
  lv_anim_delete(kdThanh, kd_dat);
  lv_anim_t a;
  lv_anim_init(&a);
  lv_anim_set_var(&a, kdThanh);
  lv_anim_set_exec_cb(&a, kd_dat);
  lv_anim_set_values(&a, lv_bar_get_value(kdThanh), den);
  lv_anim_set_duration(&a, ms);
  if (cb) lv_anim_set_completed_cb(&a, cb);
  lv_anim_start(&a);
}
static void tao_khoi_dong() {
  lv_obj_t *s = man[M_KHOI_DONG] = tao_man();
  anh(s, &img_logo_96, 112, 30);
  lv_obj_t *t = chu(s, &font_san56b, LV_TEXT_ALIGN_CENTER);
  lv_label_set_text(t, "SAN");
  lv_obj_align(t, LV_ALIGN_TOP_MID, 0, 126);
  kdThanh = thanh(s, 45, 194, 230, 16, C_VANG_NGHE);
}
static void vao_khoi_dong() {
  lv_bar_set_value(kdThanh, 0, LV_ANIM_OFF);
  // Gia lap: thanh tai gia MS_KHOI_DONG roi sang Cho. That: dung o 0, chay theo buoc that (gd_khoi_dong_buoc)
  if (giaLap) kd_chay(100, MS_KHOI_DONG, kd_xong);
}

// --- Cho (trong) ---
static lv_obj_t *choNutChu;
static void bam_quet(lv_event_t *) { gd_bam_quet(); }
static void tao_cho() {
  lv_obj_t *s = man[M_CHO] = tao_man();
  anh(s, &img_logo_76, 8, 86);
  lv_obj_t *t = chu(s, &font_san62b, LV_TEXT_ALIGN_LEFT);
  lv_label_set_text(t, "SAN");
  lv_obj_set_pos(t, 90, 102);  // dinh chu hoa ~y 98 nhu mockup (anh chup 17/11: y 80 cao hon 22 px)
  lv_obj_t *b = nut(s, 207, 61, 100, 130, C_VANG_NGHE, 10, bam_quet);
  choNutChu = chu(b, &font_r_28b, LV_TEXT_ALIGN_CENTER);  // rong theo chu, khong tu xuong dong
  lv_obj_align(choNutChu, LV_ALIGN_CENTER, 0, -16);
  lv_obj_t *cam = anh(b, &img_may_anh_32, 0, 0);
  lv_obj_align(cam, LV_ALIGN_BOTTOM_MID, 0, -18);
  static const int32_t X[3] = {9, 70, 130}, W[3] = {51, 51, 57};
  tao_chip(s, chipCho, X, W, 201, 27);
}

// --- Cho (co mon) + Ket qua: cung bo cuc ben trai sticker, ben phai cot chu ---
// Cot phai: x 146 -> MEP_PHAI. Vi tri tung dong tinh theo CHIEU CAO THAT cua ten mon (Claude chat 18/11):
// ten (toi da 2 dong co 28) -> dong phu (chi lay phan con lai) -> hang thanh %; hang thanh % khong bao gio
// thap hon yMaxHang (Ket qua: cach nut Quet tiep 8 px; Cho co mon: cach chip 12 px).
#define COT_X 146
#define COT_RONG (MEP_PHAI - COT_X)
#define COT_Y 40
struct KhoiMon {
  lv_obj_t *anh, *ten, *phu, *hang, *thanh, *pt;
  int32_t yMaxHang;
};
static KhoiMon kmCoMon, kmKetQua;
static lv_obj_t *kqNutChu, *kqNutQr, *kqNutQrChu;

static void tao_khoi_mon(lv_obj_t *s, KhoiMon &k, int32_t yMaxHang, int32_t rongThanh, bool coPhanTram) {
  k.yMaxHang = yMaxHang;
  k.anh = anh(s, &img_mon_bun_bo_hue, 0, 52);  // nguon that dat trong ve_khoi_mon (st_lay)
  k.ten = chu(s, &font_r_34b, LV_TEXT_ALIGN_LEFT);
  lv_obj_set_pos(k.ten, COT_X, COT_Y);
  lv_obj_set_width(k.ten, COT_RONG);
  lv_label_set_long_mode(k.ten, LV_LABEL_LONG_WRAP);
  k.phu = chu(s, &font_r_16m, LV_TEXT_ALIGN_LEFT);
  lv_obj_set_x(k.phu, COT_X);
  lv_obj_set_width(k.phu, COT_RONG);
  // hang thanh % (+ so %). Icon loa tren mockup: de trong (Claude chat K1, 18/11)
  lv_obj_t *hang = k.hang = lv_obj_create(s);
  lv_obj_remove_flag(hang, LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_set_pos(hang, COT_X, yMaxHang);
  lv_obj_set_size(hang, COT_RONG, 20);
  lv_obj_set_style_pad_all(hang, 0, 0);
  lv_obj_set_style_bg_opa(hang, LV_OPA_TRANSP, 0);
  lv_obj_set_style_border_width(hang, 0, 0);
  k.thanh = thanh(hang, 0, 2, rongThanh, 16, C_XANH_REU);
  k.pt = nullptr;
  if (coPhanTram) {
    k.pt = chu(hang, &font_r_16m, LV_TEXT_ALIGN_LEFT);
    lv_obj_set_pos(k.pt, rongThanh + 6, 0);
  }
}

// Sticker theo ma mon (LittleFS /mon/<ma>.bin). Khong co -> an o anh, giu nguyen bo cuc, KHONG ve thay.
static void dat_sticker(KhoiMon &k) {
  const lv_image_dsc_t *d = st_lay(hien.ma);
  if (d) {
    lv_image_set_src(k.anh, d);
    lv_obj_remove_flag(k.anh, LV_OBJ_FLAG_HIDDEN);
  } else {
    lv_obj_add_flag(k.anh, LV_OBJ_FLAG_HIDDEN);
  }
}

// Mon 'ma' vao 'hien'. Ten EN/JA trong (cho D1) -> dung ten VI. Ma khong co trong bang -> ten server cho ca 3.
static void chon_mon(const char *ma, const char *tenServer, int phanTram) {
  strlcpy(hien.ma, ma ? ma : "", sizeof(hien.ma));
  strlcpy(hien.tenServer, tenServer && tenServer[0] ? tenServer : (ma ? ma : "?"), sizeof(hien.tenServer));
  hien.phanTram = LV_CLAMP(0, phanTram, 100);
  const Mon *m = nullptr;
  for (int i = 0; i < SO_MON && ma; i++)
    if (!strcmp(MON[i].ma, ma)) m = &MON[i];
  for (int i = 0; i < NN_SO; i++) hien.ten[i] = m ? (m->ten[i][0] ? m->ten[i] : m->ten[NN_VI]) : hien.tenServer;
  if (!m) Serial.printf("GIAO DIEN: ma mon \"%s\" khong co trong bang 30 mon -> hien ten server \"%s\"\n", hien.ma, hien.tenServer);
}

static void ve_khoi_mon(KhoiMon &k) {
  dat_sticker(k);
  // 1. Ten mon. Co dau cach (VI/EN): toi da 2 dong co 28. Viet lien (JA): giu 1 dong, giam co -> khong ngat giua chu.
  static const CoChu TEN_CO_CACH[] = {{&font_r_34b, 1}, {&font_r_28b, 2}, {&font_r_24b, 2}};
  // Viet lien (JA): khong bao gio ngat giua tu (anh 19/11: "バインチャンヌオ/ン"). Co ngoac 「（」 -> xuong dong
  // truoc ngoac; khong co -> giam co toi 16 de giu 1 dong.
  static const CoChu TEN_LIEN[] = {{&font_r_34b, 1}, {&font_r_28b, 1}, {&font_r_24b, 1}, {&font_r_20b, 1}, {&font_r_16m, 1}, {&font_r_16m, 2}};
  static const CoChu TEN_NGOAC[] = {{&font_r_28b, 2}, {&font_r_24b, 2}, {&font_r_20b, 2}, {&font_r_16m, 2}};
  static char tenNgoac[96];
  const char *ten = hien.ten[nn];
  const char *ngoac = strstr(ten, "（");
  if (strchr(ten, ' ')) dat_chu_vua(k.ten, ten, COT_RONG, TEN_CO_CACH, 3);
  else if (ngoac && ngoac != ten) {
    snprintf(tenNgoac, sizeof(tenNgoac), "%.*s\n%s", (int)(ngoac - ten), ten, ngoac);
    ten = tenNgoac;
    dat_chu_vua(k.ten, ten, COT_RONG, TEN_NGOAC, 4);
  } else dat_chu_vua(k.ten, ten, COT_RONG, TEN_LIEN, 6);
  int32_t y = COT_Y + do_cao(ten, lv_obj_get_style_text_font(k.ten, 0), COT_RONG) + 4;

  // 2. Dong phu = ten bang 2 ngon ngu con lai, chi lay phan chieu cao con lai tren hang thanh %
  static char mot[160], hai[160];
  int a = (nn + 1) % NN_SO, b = (nn + 2) % NN_SO;
  if (a > b) { int t = a; a = b; b = t; }
  // Bo ten trung (EN/JA chua co -> bang ten VI): khong in 1 ten 2 lan, khong lap lai ten chinh
  const char *pa = strcmp(hien.ten[a], ten) ? hien.ten[a] : nullptr;
  const char *pb = strcmp(hien.ten[b], ten) && (!pa || strcmp(hien.ten[b], pa)) ? hien.ten[b] : nullptr;
  if (!pa) { pa = pb; pb = nullptr; }
  if (pa && pb) {
    snprintf(mot, sizeof(mot), "%s · %s", pa, pb);
    snprintf(hai, sizeof(hai), "%s\n%s", pa, pb);  // moi ten 1 dong: khong ngat giua chu Nhat
  } else {
    snprintf(mot, sizeof(mot), "%s", pa ? pa : "");
    snprintf(hai, sizeof(hai), "%s", pa ? pa : "");
  }
  const int32_t conLai = k.yMaxHang - 6 - y;
  struct { const char *txt; const lv_font_t *f; } thu[] = {
      {mot, &font_r_16m}, {hai, &font_r_16m}, {mot, &font_r_14m}, {hai, &font_r_14m}};
  int chon = -1;
  for (int i = 0; i < 4 && chon < 0; i++)
    if (do_rong(thu[i].txt, thu[i].f) <= COT_RONG && do_cao(thu[i].txt, thu[i].f, LV_COORD_MAX) <= conLai) chon = i;
  lv_obj_set_y(k.phu, y);
  if (!pa) {  // khong co ten nao khac ten chinh (EN/JA cho D1): bo dong phu, thanh % len sat ten
    lv_label_set_text(k.phu, "");
    lv_obj_add_flag(k.phu, LV_OBJ_FLAG_HIDDEN);
  } else if (chon >= 0) {
    lv_obj_remove_flag(k.phu, LV_OBJ_FLAG_HIDDEN);
    lv_label_set_long_mode(k.phu, LV_LABEL_LONG_WRAP);
    lv_obj_set_height(k.phu, LV_SIZE_CONTENT);
    lv_obj_set_style_text_font(k.phu, thu[chon].f, 0);
    lv_label_set_text(k.phu, thu[chon].txt);
    y += do_cao(thu[chon].txt, thu[chon].f, LV_COORD_MAX) + 6;
  } else {  // khong du cho: 1 dong co 14, cat "..." o cuoi
    lv_obj_remove_flag(k.phu, LV_OBJ_FLAG_HIDDEN);
    lv_label_set_long_mode(k.phu, LV_LABEL_LONG_DOT);
    lv_obj_set_style_text_font(k.phu, &font_r_14m, 0);
    lv_obj_set_height(k.phu, lv_font_get_line_height(&font_r_14m));
    lv_label_set_text(k.phu, mot);
    y += lv_font_get_line_height(&font_r_14m) + 6;
  }
  // 3. Hang thanh %: ngay duoi dong phu, khong thap hon yMaxHang
  lv_obj_set_y(k.hang, LV_MIN(y, k.yMaxHang));
  lv_bar_set_value(k.thanh, hien.phanTram, LV_ANIM_OFF);
  if (k.pt) lv_label_set_text_fmt(k.pt, "%d%%", hien.phanTram);
}

static void tao_cho_co_mon() {
  lv_obj_t *s = man[M_CHO_CO_MON] = tao_man();
  tao_khoi_mon(s, kmCoMon, 189 - 12 - 20, 123, false);  // hang thanh % cach chip (y 189) >= 12 px
  // Claude chat K2 (18/11): o man nay, nut QUET vat ly + cham sticker deu quet; 60 s khong cham -> Cho (trong).
  lv_obj_add_flag(kmCoMon.anh, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_add_event_cb(kmCoMon.anh, bam_quet, LV_EVENT_CLICKED, nullptr);
  static const int32_t X[3] = {142, 182, 227}, W[3] = {36, 36, 78};
  tao_chip(s, chipCoMon, X, W, 189, 35);
}

static void bam_quet_tiep(lv_event_t *) { gd_bam_quet(); }
static void bam_ma_qr(lv_event_t *) { gd_nhay(M_MA_QR); }
static void tao_ket_qua() {
  lv_obj_t *s = man[M_KET_QUA] = tao_man();
  tao_khoi_mon(s, kmKetQua, 170 - 8 - 20, 92, true);  // hang thanh % cach nut Quet tiep (y 170) >= 8 px
  lv_obj_t *b = nut(s, 146, 170, 160, 52, C_VANG_NGHE, 8, bam_quet_tiep);  // cao 52: phan vang ~48 nhu mockup (do 17/11)
  kqNutChu = chu(b, &font_r_28b, LV_TEXT_ALIGN_CENTER);
  lv_obj_center(kqNutChu);
  // Nut Ma QR (19/11): duoi sticker, cung hang nut Quet tiep. Chi hien khi luot quet co ma (sticker day len y 16).
  kqNutQr = nut(s, 8, 170, 128, 52, C_GIAY, 8, bam_ma_qr);
  kqNutQrChu = chu(kqNutQr, &font_r_28b, LV_TEXT_ALIGN_CENTER);
  lv_obj_center(kqNutQrChu);
  lv_obj_add_flag(kqNutQr, LV_OBJ_FLAG_HIDDEN);
}

// --- Ma QR (19/11, chua co mockup): QR ma nhan ben trai, chu + nut Xong ben phai ---
// QR ban 2 (25 o, server: "san://scan/" + 14 ky tu) x 6 px = 150. Le trai 18 px ~ 3 o lam vung trang quanh ma.
#define QR_CO 150
#define QR_COT_X 178
#define QR_NUT_Y 178
static lv_obj_t *qrMa, *qrTieuDe, *qrPhu, *qrNutChu;
static void bam_xong_qr(lv_event_t *) { gd_nhay(M_KET_QUA); }
static void tao_ma_qr() {
  lv_obj_t *s = man[M_MA_QR] = tao_man();
  qrMa = lv_qrcode_create(s);
  lv_qrcode_set_size(qrMa, QR_CO);
  lv_qrcode_set_dark_color(qrMa, C_MUC);
  lv_qrcode_set_light_color(qrMa, C_GIAY);
  lv_obj_set_pos(qrMa, 18, (MAN_CAO + 8 - QR_CO) / 2);  // giua phan duoi header
  qrTieuDe = chu(s, &font_r_28b, LV_TEXT_ALIGN_LEFT);
  lv_obj_set_pos(qrTieuDe, QR_COT_X, 36);
  lv_obj_set_width(qrTieuDe, MEP_PHAI - QR_COT_X);
  lv_label_set_long_mode(qrTieuDe, LV_LABEL_LONG_WRAP);
  qrPhu = chu(s, &font_r_16m, LV_TEXT_ALIGN_LEFT);
  lv_obj_set_x(qrPhu, QR_COT_X);
  lv_obj_set_width(qrPhu, MEP_PHAI - QR_COT_X);
  lv_label_set_long_mode(qrPhu, LV_LABEL_LONG_WRAP);
  lv_obj_t *b = nut(s, QR_COT_X, QR_NUT_Y, MEP_PHAI - QR_COT_X, 44, C_VANG_NGHE, 8, bam_xong_qr);
  qrNutChu = chu(b, &font_r_24b, LV_TEXT_ALIGN_CENTER);
  lv_obj_center(qrNutChu);
}

// --- Dang quet ---
static lv_obj_t *dqTieuDe, *dqCham[6], *dqSo, *dqHuyChu, *dqHuy, *dqDongHo, *dqNenCham, *dqAnhCamera;
static lv_image_dsc_t dqAnhDsc;
static bool dqCameraSanSang, dqDangXemCamera;
static lv_timer_t *dqHen;
static uint32_t dqBatDau, dqTong = GIAY_CHUA_RO * 1000;
static int dqStreak = -1;  // so khung AI da khop (camera that); -1 = chua co -> 6 cham chay theo thoi gian
#define MS_DU_PHONG_GIAO_DIEN 6000  // that: task mang bao Chua ro sau timeout_s + 3 s; giao dien tu bao neu qua +6 s
static void bam_huy(lv_event_t *) {
  if (!giaLap && hamHuy) hamHuy();
  gd_nhay(daCoMon ? M_CHO_CO_MON : M_CHO);
}
static void tao_dang_quet() {
  lv_obj_t *s = man[M_DANG_QUET] = tao_man();
  dqAnhCamera = anh(s, nullptr, 0, 0);
  lv_obj_add_flag(dqAnhCamera, LV_OBJ_FLAG_HIDDEN);
  dqNenCham = hop(s, 79, 206, 162, 28, C_CHAM, 0, 14);
  lv_obj_set_style_bg_opa(dqNenCham, LV_OPA_70, 0);
  lv_obj_add_flag(dqNenCham, LV_OBJ_FLAG_HIDDEN);
  dqTieuDe = chu(s, &font_r_28b, LV_TEXT_ALIGN_CENTER);
  lv_obj_set_width(dqTieuDe, 304);
  lv_obj_align(dqTieuDe, LV_ALIGN_TOP_MID, 0, 36);
  for (int i = 0; i < 6; i++) dqCham[i] = hop(s, 19 + i * 33, 128, 25, 25, C_GIAY, 2, LV_RADIUS_CIRCLE);
  dqDongHo = anh(s, &img_dong_ho, 231, 96);
  dqSo = chu(s, &font_r_34b, LV_TEXT_ALIGN_CENTER);
  lv_obj_set_width(dqSo, 72);
  lv_obj_set_pos(dqSo, 231, 120);
  dqHuy = nut(s, 122, 191, 74, 31, C_GIAY, 6, bam_huy);  // rong tu gian theo chu (toi thieu 74 nhu mockup)
  dqHuyChu = chu(dqHuy, &font_r_24b, LV_TEXT_ALIGN_CENTER);
  lv_obj_center(dqHuyChu);

  cam_xem_khoi_tao();
  dqAnhDsc.header.magic = LV_IMAGE_HEADER_MAGIC;
  dqAnhDsc.header.cf = LV_COLOR_FORMAT_RGB565;
  dqAnhDsc.header.w = CAM_XEM_RONG;
  dqAnhDsc.header.h = CAM_XEM_CAO;
  dqAnhDsc.header.stride = CAM_XEM_RONG * 2;
  dqAnhDsc.data_size = CAM_XEM_RONG * CAM_XEM_CAO * 2;
}

static void dq_bo_cuc_camera(bool xem) {
  dqDangXemCamera = xem;
  if (xem) {
    lv_obj_remove_flag(dqAnhCamera, LV_OBJ_FLAG_HIDDEN);
    lv_obj_remove_flag(dqNenCham, LV_OBJ_FLAG_HIDDEN);
    lv_obj_add_flag(dqTieuDe, LV_OBJ_FLAG_HIDDEN);
  } else {
    lv_obj_add_flag(dqAnhCamera, LV_OBJ_FLAG_HIDDEN);
    lv_obj_add_flag(dqNenCham, LV_OBJ_FLAG_HIDDEN);
    lv_obj_remove_flag(dqTieuDe, LV_OBJ_FLAG_HIDDEN);
  }
  lv_obj_set_pos(dqDongHo, xem ? 240 : 231, xem ? 6 : 96);
  lv_obj_set_pos(dqSo, xem ? 240 : 231, xem ? 30 : 120);
  lv_obj_align(dqHuy, xem ? LV_ALIGN_TOP_LEFT : LV_ALIGN_TOP_MID, xem ? 9 : 0, xem ? 10 : 191);
  for (int i = 0; i < 6; i++) {
    lv_obj_set_size(dqCham[i], xem ? 18 : 25, xem ? 18 : 25);
    lv_obj_set_pos(dqCham[i], xem ? 91 + i * 24 : 19 + i * 33, xem ? 211 : 128);
  }
}

static void dq_xem_camera() {
  if (giaLap || !dqCameraSanSang) return;
  const uint8_t *anhMoi = cam_xem_doc();
  if (!anhMoi) return;
  dqAnhDsc.data = anhMoi;
  if (!dqDangXemCamera) {
    lv_image_set_src(dqAnhCamera, &dqAnhDsc);
    dq_bo_cuc_camera(true);
    Serial.printf("CAMERA: xem truc tiep %ux%u\n", CAM_XEM_RONG, CAM_XEM_CAO);
  }
  lv_obj_invalidate(dqAnhCamera);
}
static void dq_nhip(lv_timer_t *) {
  uint32_t da = millis() - dqBatDau, tong = dqTong;
  if (giaLap && da >= tong) {
    gd_nhay(M_CHUA_RO);
    return;
  }
  if (!giaLap && da >= tong + MS_DU_PHONG_GIAO_DIEN) {  // task mang im lang qua lau: khong treo o man nay
    Serial.println("GIAO DIEN: qua gio ma task mang chua tra ket qua -> Chua ro");
    if (hamHuy) hamHuy();
    gd_nhay(M_CHUA_RO);
    return;
  }
  dq_xem_camera();
  // 6 cham dau dan theo thoi gian (server khong tra so khung da khop - nguoi dung dong y 18/11)
  const uint32_t d = LV_MIN(da, tong);
  // 19/11 (nguoi dung thay so giay cham hon cham vang): truoc day d*7/tong -> du 6 cham o giay 6,9 khi so con "2".
  // Nay: 6 cham chia deu tren dung thoi gian dem nguoc -> cham thu 6 sang dung luc so ve 0.
  int day = dqStreak >= 0 ? LV_MIN(dqStreak, 6) : (int)(d * 6 / tong);
  for (int i = 0; i < 6; i++) {
    lv_obj_set_style_bg_color(dqCham[i], i < day ? C_VANG_NGHE : C_GIAY, 0);
    lv_obj_set_style_border_width(dqCham[i], i < day ? 0 : 2, 0);
  }
  lv_label_set_text_fmt(dqSo, "%u", (unsigned)((tong - d + 999) / 1000));
}

// --- Chua ro ---
static lv_obj_t *crTieuDe, *crPhu, *crNutChu;
static void bam_thu_lai(lv_event_t *) { gd_bam_quet(); }
static void tao_chua_ro() {
  lv_obj_t *s = man[M_CHUA_RO] = tao_man();
  anh(s, &img_chua_ro, 18, 28);
  crTieuDe = chu(s, &font_r_28b, LV_TEXT_ALIGN_CENTER);
  lv_obj_set_width(crTieuDe, 172);
  lv_obj_set_pos(crTieuDe, 140, 50);
  crPhu = chu(s, &font_r_16m, LV_TEXT_ALIGN_CENTER);
  lv_obj_set_width(crPhu, 172);
  lv_obj_set_pos(crPhu, 140, 122);
  lv_obj_t *b = nut(s, 18, 180, 282, 47, C_VANG_NGHE, 8, bam_thu_lai);  // cao 47: phan vang ~43 nhu mockup (do 17/11)
  crNutChu = chu(b, &font_r_28b, LV_TEXT_ALIGN_CENTER);
  lv_obj_center(crNutChu);
}

// --- Mat ket noi ---
static lv_obj_t *mkTieuDe, *mkPhu, *mkXoay;
static void xoay_dat(void *o, int32_t v) { lv_image_set_rotation((lv_obj_t *)o, v); }
static void tao_mat_ket_noi() {
  lv_obj_t *s = man[M_MAT_KET_NOI] = tao_man();
  // Mockup ve wifi gach cheo; app dung illus_plug_unplugged cho cung trang thai -> dung anh co san (ghi lech vao bao cao)
  anh(s, &img_rut_phich, 14, 76);
  mkTieuDe = chu(s, &font_r_28b, LV_TEXT_ALIGN_CENTER);
  lv_obj_set_width(mkTieuDe, 168);
  lv_obj_set_pos(mkTieuDe, MEP_PHAI - 168, 54);  // mep phai 312 (le 8 px)
  mkPhu = chu(s, &font_r_16m, LV_TEXT_ALIGN_CENTER);
  lv_obj_set_width(mkPhu, 168);
  lv_obj_set_pos(mkPhu, MEP_PHAI - 168, 134);
  mkXoay = anh(s, &img_xoay, 212, 166);
  lv_image_set_pivot(mkXoay, 20, 20);
  lv_anim_t a;
  lv_anim_init(&a);
  lv_anim_set_var(&a, mkXoay);
  lv_anim_set_exec_cb(&a, xoay_dat);
  lv_anim_set_values(&a, 0, 3600);
  lv_anim_set_duration(&a, 1600);
  lv_anim_set_repeat_count(&a, LV_ANIM_REPEAT_INFINITE);
  lv_anim_start(&a);  // chi ve lai khi man nay dang hien
}

// =============== chu theo ngon ngu ===============
static void ve_lai_chu() {
  chu_vua_dong(choNutChu, CHUOI[S_QUET_MON][nn], 100 - 4 - 2 * LE_NUT);  // nut 100, vien 2, le trong 6
  chu_vua_dong(dqTieuDe, CHUOI[S_DAT_MON][nn], 304);
  int32_t w = chu_vua_dong(dqHuyChu, CHUOI[S_HUY][nn], 200, 1);  // mockup: chu Huy ~ co 24; nut gian theo chu
  lv_obj_set_width(dqHuy, LV_MAX(74, w + 20));
  lv_obj_align(dqHuy, dqDangXemCamera ? LV_ALIGN_TOP_LEFT : LV_ALIGN_TOP_MID,
               dqDangXemCamera ? 9 : 0, dqDangXemCamera ? 10 : 191);
  chu_vua_dong(kqNutChu, CHUOI[S_QUET_TIEP][nn], 160 - 4 - 2 * LE_NUT);
  chu_vua_dong(kqNutQrChu, CHUOI[S_MA_QR][nn], 128 - 4 - 2 * LE_NUT);
  {  // man Ma QR: tieu de (toi da 2 dong) -> dong phu ngay duoi, khong de len nut Xong (co 16, chat thi 14)
    const int32_t rong = MEP_PHAI - QR_COT_X;
    dat_chu_vua(qrTieuDe, CHUOI[S_LUU_DIEN_THOAI][nn], rong, CO_TEN + 1, 3);
    const int32_t y = 36 + do_cao(CHUOI[S_LUU_DIEN_THOAI][nn], lv_obj_get_style_text_font(qrTieuDe, 0), rong) + 8;
    const char *phu = CHUOI[S_HUONG_DAN_QR][nn];
    lv_obj_set_style_text_font(qrPhu, y + do_cao(phu, &font_r_16m, rong) <= QR_NUT_Y - 8 ? &font_r_16m : &font_r_14m, 0);
    lv_obj_set_y(qrPhu, y);
    lv_label_set_text(qrPhu, phu);
    chu_vua_dong(qrNutChu, CHUOI[S_XONG][nn], rong - 4 - 2 * LE_NUT, 1);
  }
  dat_chu_vua(crTieuDe, CHUOI[S_CHUA_NHAN_RA][nn], 172, CO_TEN + 1, 3);
  lv_label_set_text(crPhu, CHUOI[S_GOI_Y_CHUA_RO][nn]);
  chu_vua_dong(crNutChu, CHUOI[S_THU_LAI][nn], 282 - 4 - 2 * LE_NUT);
  dat_chu_vua(mkTieuDe, CHUOI[S_MAT_KET_NOI][nn], 168, CO_TEN + 1, 3);
  lv_label_set_text(mkPhu, CHUOI[S_DANG_THU_LAI][nn]);
  ve_khoi_mon(kmCoMon);
  ve_khoi_mon(kmKetQua);
  ve_chip(chipCho);
  ve_chip(chipCoMon);
}

// =============== luong man ===============
static lv_timer_t *kqHen;
static void kq_nhip(lv_timer_t *) {
  uint32_t im = lv_display_get_inactive_time(nullptr);  // tinh tu lan cham cuoi / luc vao man (trigger_activity)
  // Ket qua: 20 s khong cham -> Cho (co mon)
  if (hienTai == M_KET_QUA && im >= GIAY_KET_QUA_VE_CHO * 1000UL) gd_nhay(M_CHO_CO_MON);
  // Ma QR: 60 s khong cham -> Cho (co mon); ma van dung duoc tren server toi 10 phut
  else if (hienTai == M_MA_QR && im >= GIAY_MA_QR_VE_CHO * 1000UL) gd_nhay(M_CHO_CO_MON);
  // Cho (co mon): 60 s khong cham -> Cho (trong), het phien mon vua quet (Claude chat K2, 18/11)
  else if (hienTai == M_CHO_CO_MON && im >= GIAY_CHO_CO_MON_VE_TRONG * 1000UL) {
    daCoMon = false;
    gd_nhay(M_CHO);
  }
}

// Sau khi quet (Ket qua, Cho co mon, Chua ro): luot (vuot) huong nao cung -> ve Cho (trang chu), het phien mon vua
// quet; KHONG quet mon moi (nguoi dung 19/11: luot qua nut "Quet tiep" / sticker tung bi tinh la cham -> quet).
// wait_release: lan nhac tay cua cu luot khong con thanh CLICKED tren nut ben duoi.
static void luot_ve_cho(lv_event_t *) {
  if (hienTai != M_KET_QUA && hienTai != M_CHO_CO_MON && hienTai != M_CHUA_RO && hienTai != M_MA_QR) return;
  lv_indev_wait_release(lv_indev_active());
  Serial.println("LUOT -> ve Cho");
  daCoMon = false;
  gd_nhay(M_CHO);
}

static uint32_t msToiCho = 0;  // lan dau hien man Cho (ms tu luc chay) - lenh 'b'
uint32_t gd_ms_toi_cho() { return msToiCho; }

static void da_hien(lv_event_t *e) {
  ManId m = (ManId)(intptr_t)lv_event_get_user_data(e);
  if (dangDo) {
    uint32_t k = pc_so_khung() - doKhung0, ms = millis() - doMs0, spi = (pc_us_day_ra_man() - doSpi0) / 1000;
    Serial.printf("CHUYEN MAN -> %s: %u khung / %u ms = %.1f khung/giay (SPI %u ms, ve %u ms)\n", TEN_MAN[m], (unsigned)k,
                  (unsigned)ms, ms ? k * 1000.0f / ms : 0.0f, (unsigned)spi, (unsigned)(ms > spi ? ms - spi : 0));
    dangDo = false;
  }
  Serial.printf("MAN %s %s\n", TEN_MAN[m], TEN_NGON_NGU[nn]);  // chup_man.py doi dong nay
  if (!msToiCho && m == M_CHO) {
    msToiCho = millis();
    Serial.printf("KHOI DONG -> CHO: %lu ms tu luc chay chuong trinh\n", (unsigned long)msToiCho);
  }
}

static void vao_man(ManId m) {
  if (m == M_DANG_QUET) {
    dqCameraSanSang = false;
    if (dqDangXemCamera) dq_bo_cuc_camera(false);
    dqBatDau = millis();
    dq_nhip(nullptr);
    lv_timer_resume(dqHen);
  } else {
    lv_timer_pause(dqHen);
  }
  if (m == M_KHOI_DONG) vao_khoi_dong();
  if (m == M_MA_QR) {
    const char *nd = maQr[0] ? maQr : QR_GIA;
    if (lv_qrcode_update(qrMa, nd, strlen(nd)) != LV_RESULT_OK) Serial.println("GIAO DIEN: ve QR loi (ma qua dai?)");
  }
  if (m == M_KET_QUA || m == M_CHO_CO_MON || m == M_MA_QR) lv_display_trigger_activity(nullptr);  // dem gio tu luc vao man
}

void gd_nhay(ManId m) {
  if (m >= M_SO) return;
  ManId cu = hienTai;
  hienTai = m;
  vao_man(m);
  if (lv_screen_active() == man[m]) {  // dang o man nay (vd. Quet tiep tu Dang quet): khong truot
    Serial.printf("MAN %s %s\n", TEN_MAN[m], TEN_NGON_NGU[nn]);
    return;
  }
  doKhung0 = pc_so_khung();
  doMs0 = millis();
  doSpi0 = pc_us_day_ra_man();
  dangDo = true;
  // ve Cho / Ma QR -> Ket qua (nut Xong): truot sang phai nhu quay lai
  const bool lui = (m == M_CHO && cu != M_KHOI_DONG) || (cu == M_MA_QR && m == M_KET_QUA);
  lv_screen_load_anim(man[m], lui ? LV_SCR_LOAD_ANIM_MOVE_RIGHT : LV_SCR_LOAD_ANIM_MOVE_LEFT, MS_CHUYEN_MAN, 0, false);
}

void gd_khoi_tao() {
  tao_khoi_dong();
  tao_cho();
  tao_cho_co_mon();
  tao_dang_quet();
  tao_ket_qua();
  tao_chua_ro();
  tao_mat_ket_noi();
  tao_ma_qr();
  for (int i = 0; i < M_SO; i++) lv_obj_add_event_cb(man[i], da_hien, LV_EVENT_SCREEN_LOADED, (void *)(intptr_t)i);
  for (ManId m : {M_KET_QUA, M_CHO_CO_MON, M_CHUA_RO, M_MA_QR}) lv_obj_add_event_cb(man[m], luot_ve_cho, LV_EVENT_GESTURE, nullptr);
  dqHen = lv_timer_create(dq_nhip, 100, nullptr);
  lv_timer_pause(dqHen);
  kqHen = lv_timer_create(kq_nhip, 500, nullptr);
  chon_mon("bun_bo_hue", nullptr, 93);  // mon mac dinh truoc lan quet dau (man Cho co mon chi hien sau khi co ket qua)
  ve_lai_chu();
  hienTai = M_KHOI_DONG;
  lv_screen_load(man[M_KHOI_DONG]);
  vao_man(M_KHOI_DONG);
}

void gd_dat_ngon_ngu(int n) {
  if (n < 0 || n >= NN_SO) return;
  nn = n;
  ve_lai_chu();
  Serial.printf("NGON NGU %s\n", TEN_NGON_NGU[nn]);
}
int gd_ngon_ngu() { return nn; }

void gd_bam_quet() {
  if (!coKetNoi) return;
  // Nut vat ly / lenh q bam duoc o moi man: dang quet thi khong quet lai tu dau; khoi dong / mat ket noi thi bo qua
  if (hienTai == M_DANG_QUET || hienTai == M_KHOI_DONG || hienTai == M_MAT_KET_NOI) return;
  dqStreak = -1;
  dqTong = GIAY_CHUA_RO * 1000;  // tam: server tra timeout_s thi gd_bat_dau_quet dat lai
  gd_nhay(M_DANG_QUET);
  if (!giaLap && hamQuet) hamQuet();
}

static void hien_ket_qua(const char *ma, const char *tenServer, int phanTram, const char *qr) {
  chon_mon(ma, tenServer, phanTram);
  strlcpy(maQr, qr ? qr : "", sizeof(maQr));
  Serial.printf("MON %s %d%%%s\n", hien.ma, hien.phanTram, maQr[0] ? " (co ma QR)" : "");  // chup_30_mon.py doi dong nay
  daCoMon = true;
  ve_khoi_mon(kmCoMon);
  ve_khoi_mon(kmKetQua);
  // co ma: sticker day len de cho nut Ma QR ben duoi; khong co: giu bo cuc mockup
  lv_obj_set_y(kmKetQua.anh, maQr[0] ? 16 : 52);
  if (maQr[0]) lv_obj_remove_flag(kqNutQr, LV_OBJ_FLAG_HIDDEN);
  else lv_obj_add_flag(kqNutQr, LV_OBJ_FLAG_HIDDEN);
  gd_nhay(M_KET_QUA);
}

// Gia lap (lenh k / K): lan luot 30 mon cua bang, do tin cay gia (mon dau = bun bo Hue 93% de chup man)
void gd_co_ket_qua(int mon) {
  static const int PT[] = {93, 88, 81, 76, 67};
  int i = ((mon % SO_MON) + SO_MON) % SO_MON;
  int bbh = 0;
  for (int j = 0; j < SO_MON; j++)
    if (!strcmp(MON[j].ma, "bun_bo_hue")) bbh = j;
  i = (i + bbh) % SO_MON;  // k lan 1 = bun bo Hue nhu ban cu
  hien_ket_qua(MON[i].ma, nullptr, PT[mon % 5 < 0 ? 0 : mon % 5], QR_GIA);
}

void gd_ket_qua(const char *ma, const char *tenServer, int phanTram, const char *qr) {
  if (!giaLap && hienTai != M_DANG_QUET) {  // da Huy / da het gio: bo ket qua den muon
    Serial.printf("GIAO DIEN: ket qua \"%s\" den khi khong o man Dang quet -> bo qua\n", ma ? ma : "");
    return;
  }
  hien_ket_qua(ma, tenServer, phanTram, qr);
}

void gd_chua_ro() {
  if (!giaLap && hienTai != M_DANG_QUET) return;
  gd_nhay(M_CHUA_RO);
}

void gd_tien_do(int streak) {
  if (hienTai == M_DANG_QUET) dqStreak = streak;
}

void gd_bat_dau_quet(int timeoutS) {
  if (hienTai != M_DANG_QUET || timeoutS <= 0) return;
  dqCameraSanSang = true;
  dqTong = (uint32_t)timeoutS * 1000;
  // Khong dat lai dqBatDau (truoc day dat lai -> so giay nhay lui khi server tra loi). Giao dien bat dau dem tu luc
  // bam (som hon server vai tram ms) -> ve 0 truoc server mot chut; task mang co du phong 3 s.
}

static void kd_xong_that(lv_anim_t *) {
  if (hienTai == M_KHOI_DONG && coKetNoi) gd_nhay(M_CHO);
}

void gd_khoi_dong_buoc(int phanTram) {
  if (giaLap || hienTai != M_KHOI_DONG) return;
  kd_chay(LV_CLAMP(0, phanTram, 100), 250, nullptr);
}

void gd_bao_ket_noi(bool co) {
  const bool doi = co != coKetNoi;
  coKetNoi = co;
  if (!co) {
    if (hienTai == M_MAT_KET_NOI) return;
    if (!doi && hienTai != M_KHOI_DONG && hienTai != M_DANG_QUET) return;
    truocMatKetNoi = (hienTai == M_DANG_QUET || hienTai == M_KHOI_DONG) ? M_CHO : hienTai;
    gd_nhay(M_MAT_KET_NOI);
  } else if (hienTai == M_KHOI_DONG) {
    kd_chay(100, 250, kd_xong_that);  // thanh tai day roi sang Cho
  } else if (hienTai == M_MAT_KET_NOI) {
    gd_nhay(truocMatKetNoi);
  }
}

void gd_dat_gia_lap(bool on) {
  giaLap = on;
  coKetNoi = on;  // that: chua biet -> coi nhu chua co ket noi toi khi task mang bao
  Serial.printf("GIAO DIEN: che do %s\n", on ? "GIA LAP (lenh Serial, bo qua su kien mang)" : "THAT (theo task mang)");
}
bool gd_gia_lap() { return giaLap; }
void gd_dat_ham(void (*quet)(), void (*huy)()) {
  hamQuet = quet;
  hamHuy = huy;
}
bool gd_co_ket_noi() { return coKetNoi; }
ManId gd_man_hien_tai() { return hienTai; }
