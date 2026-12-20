// Thu bo doc JSON cua firmware tren PC (khong can bo mach):
//   g++ -std=c++17 -Wall -I../kiosk_fw thu_json.cpp ../kiosk_fw/may_chu_doc.cpp -o thu_json && ./thu_json
#include <stdio.h>
#include <string.h>
#include "../kiosk_fw/json_nho.h"
#include "../kiosk_fw/may_chu.h"
#include "../kiosk_fw/doc_mon.h"

static int loi = 0;
#define KIEM(dk) do { if (!(dk)) { printf("  SAI dong %d: %s\n", __LINE__, #dk); loi++; } } while (0)

static void doc(const char *js, KetQuaLatest &kq, bool mong = true) {
  bool ok = mc_doc_latest(js, js + strlen(js), kq);
  KIEM(ok == mong);
}

int main() {
  KetQuaLatest kq;
  // 1. idle (dung nhu session.go tra khi chua bam Quet)
  doc(R"({"scan":null,"started_at":null,"status":"idle"})", kq);
  KIEM(kq.trangThai == TQ_IDLE && !kq.coScan);
  // 2. scanning
  doc(R"({"scan":null,"started_at":"2026-11-18T08:00:00.123Z","status":"scanning"})", kq);
  KIEM(kq.trangThai == TQ_SCANNING);
  // 3. not_recognized
  doc(R"({"scan":null,"started_at":"2026-11-18T08:00:00Z","status":"not_recognized"})", kq);
  KIEM(kq.trangThai == TQ_NOT_RECOGNIZED);
  // 4. confirmed: results khong theo thu tu, ten co dau + ky tu thoat, ten mon chua chu "status" de bay
  doc(R"({"scan":{"scan_id":7,"user_id":"a-b","device_id":3,"image_url":"x","source":"ESP32","latitude":null,
    "longitude":null,"confirmed_food_id":null,"confirmed_at":null,"created_at":"2026-11-18T08:00:01Z",
    "results":[{"rank":2,"food_id":5,"food_name":"Phở \"status\":\"idle\"","confidence":0.03},
               {"rank":1,"food_id":12,"food_name":"Bún bò Huế","confidence":0.931}],
    "recognized":true,"threshold":0.6,"frames_confirmed":5},"started_at":"2026-11-18T08:00:00Z","status":"confirmed"})", kq);
  KIEM(kq.trangThai == TQ_CONFIRMED && kq.coScan && kq.recognized);
  KIEM(kq.foodId == 12);
  KIEM(kq.conf > 0.930f && kq.conf < 0.932f);
  KIEM(!strcmp(kq.ten, "Bún bò Huế"));
  KIEM(kq.qr[0] == 0);  // khong co qr_content -> khong co nut Ma QR
  printf("  ten = %s, food_id = %d, conf = %.3f\n", kq.ten, kq.foodId, kq.conf);
  // 4b. luot quet chua ai nhan (19/11): qr_content o cap ngoai cung, ben canh scan
  doc(R"({"status":"confirmed","scan":{"user_id":null,"recognized":true,"results":[{"rank":1,"food_id":12,"food_name":"Phở","confidence":0.9}]},)"
      R"("qr_content":"san://scan/q3Vx9_LmTe2bQa","started_at":"2026-11-19T08:00:00Z"})", kq);
  KIEM(kq.trangThai == TQ_CONFIRMED && kq.foodId == 12 && !strcmp(kq.qr, "san://scan/q3Vx9_LmTe2bQa"));
  // 5. confirmed nhung duoi nguong
  doc(R"({"status":"confirmed","scan":{"results":[{"rank":1,"food_id":3,"food_name":"Bánh mì","confidence":0.41}],"recognized":false}})", kq);
  KIEM(kq.trangThai == TQ_CONFIRMED && !kq.recognized && kq.foodId == 3);
  // 6. co khoang trang / xuong dong (server khac dinh dang)
  doc("{ \"status\" : \"confirmed\" ,\n \"scan\" : { \"recognized\" : true , \"results\" : [ { \"rank\" : 1 , \"food_id\" : 9 , \"food_name\" : \"Pho\" , \"confidence\" : 1 } ] } }", kq);
  KIEM(kq.foodId == 9 && kq.conf == 1.0f && kq.recognized);
  // 7. rac / cat ngang
  doc("<html>502 Bad Gateway</html>", kq, false);
  doc(R"({"status":"confirmed","scan":{"results":[{"rank":1,"food_id":4)", kq);  // cat giua chung: khong treo
  KIEM(kq.trangThai == TQ_CONFIRMED);
  // 8. cat chuoi dai khong cat giua chu nhieu byte
  char out[8];
  const char *s = R"("Bún bò Huế")";
  jsn::chuoi(s, s + strlen(s), out, sizeof(out));
  KIEM(!strcmp(out, "Bún b"));  // "Bún bò" = 8 byte, bo dem 8 chi chua 7 -> bo nguyen chu "ò" (2 byte)
  printf("  cat 8 byte: [%s] (%zu byte)\n", out, strlen(out));
  // 9. mang rong, results null
  doc(R"({"status":"confirmed","scan":{"results":[],"recognized":false}})", kq);
  KIEM(kq.foodId == 0);
  doc(R"({"status":"confirmed","scan":{"results":null,"recognized":false}})", kq);
  KIEM(kq.foodId == 0);
  // 10. Doc luong GET /foods: chi giu food_id + label, bo qua mang con / mo ta co chu "label" / "food_id"
  {
    struct Thu { int id[8]; char lb[8][32]; int n = 0; } t;
    DocMon d;
    d.ud = &t;
    d.luu = [](int id, const char *lb, void *ud) {
      Thu *t = (Thu *)ud;
      if (t->n < 8) { t->id[t->n] = id; snprintf(t->lb[t->n], 32, "%s", lb); t->n++; }
    };
    const char *js = R"({"items":[{"food_id":1,"name":"Bánh bèo","label":"banh_beo","search_key":["a","b"],)"
                     R"("description":"co chu \"label\":\"sai\" va \"food_id\":99","images":["x.jpg"],"sizes":[]},)"
                     R"({"food_id":12,"name":"Bún bò Huế","label":"bun_bo_hue","search_key":[],"description":null,)"
                     R"("images":[],"sizes":["nho","lon"]},{"food_id":13,"name":"Thieu label","label":"","images":[]}],)"
                     R"("total":30,"page":1,"size":30})";
    for (const char *p = js; *p; p++) d.an(*p);  // tung ky tu nhu luong mang
    KIEM(t.n == 2);
    KIEM(t.id[0] == 1 && !strcmp(t.lb[0], "banh_beo"));
    KIEM(t.id[1] == 12 && !strcmp(t.lb[1], "bun_bo_hue"));
    KIEM(d.total == 30 && d.soMon == 2);
    printf("  doc luong /foods: %d mon, total %ld\n", t.n, d.total);
  }
  printf(loi ? "THU JSON: %d LOI\n" : "THU JSON: DAT (0 loi)\n", loi);
  return loi != 0;
}
