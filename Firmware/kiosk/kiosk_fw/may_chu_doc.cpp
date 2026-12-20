// Doc phan hoi JSON cua server - C++ thuan (khong Arduino) de thu duoc tren PC: cong-cu/thu_json.cpp
#include <string.h>
#include "json_nho.h"
#include "may_chu.h"

// {"status":"confirmed","started_at":"...","scan":{"scan_id":..,"results":[{"rank":1,"food_id":12,"food_name":"..",
//  "confidence":0.93},...],"recognized":true,"threshold":0.6,...},"qr_content":"san://scan/<ma>"}
//  (session.go deviceLatest, scan/dto.go Response; qr_content chi co khi luot quet chua ai nhan)
bool mc_doc_latest(const char *js, const char *het, KetQuaLatest &kq) {
  memset(&kq, 0, sizeof(kq));
  const char *goc = jsn::bo_trang(js, het);
  char tt[24];
  if (!jsn::chuoi(jsn::tim(goc, het, "status"), het, tt, sizeof(tt))) return false;
  if (!strcmp(tt, "idle")) kq.trangThai = TQ_IDLE;
  else if (!strcmp(tt, "scanning")) kq.trangThai = TQ_SCANNING;
  else if (!strcmp(tt, "confirmed")) kq.trangThai = TQ_CONFIRMED;
  else if (!strcmp(tt, "not_recognized")) kq.trangThai = TQ_NOT_RECOGNIZED;
  else kq.trangThai = TQ_KHONG_RO;
  jsn::chuoi(jsn::tim(goc, het, "qr_content"), het, kq.qr, sizeof(kq.qr));  // khong co -> giu rong (memset)

  const char *scan = jsn::tim(goc, het, "scan");
  if (jsn::la_null(scan)) return true;
  kq.coScan = true;
  kq.recognized = jsn::dung(jsn::tim(scan, het, "recognized"));
  // Ket qua hang 1: tim dung dong rank = 1 (giong service.recognized(), khong dua vao thu tu mang)
  const char *mang = jsn::tim(scan, het, "results");
  for (const char *el = jsn::phan_tu(mang, nullptr, het); el; el = jsn::phan_tu(mang, el, het)) {
    if ((int)jsn::so(jsn::tim(el, het, "rank")) != 1) continue;
    kq.foodId = (int)jsn::so(jsn::tim(el, het, "food_id"));
    kq.conf = (float)jsn::so(jsn::tim(el, het, "confidence"));
    jsn::chuoi(jsn::tim(el, het, "food_name"), het, kq.ten, sizeof(kq.ten));
    break;
  }
  return true;
}
