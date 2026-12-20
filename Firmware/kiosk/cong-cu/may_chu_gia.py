"""Server GIA cho kiosk (khong can MySQL / MongoDB / Go): gia 5 API ma firmware + gia_ket_qua.py dung,
tra JSON giong Server/internal/scan/session.go va food/dto.go (origin/main 18/11). Chi de thu, KHONG dung khi demo.

  POST /api/v1/devices/heartbeat     -> 204
  POST /api/v1/devices/scan-start    -> {"status":"scanning","timeout_s":8,"started_at":...}
  GET  /api/v1/devices/me/latest     -> {"status": idle|scanning|confirmed|not_recognized, "started_at", "scan"}
                                        (+ "qr_content" khi confirmed: QR ma nhan, server that chi co khi chua ai nhan)
  POST /api/v1/devices/recognitions  -> 201 scan (multipart: image, predictions, frames_confirmed)
  GET  /api/v1/foods?page=&size=     -> {"items":[{food_id,name,label,...}],"total":30,"page","size"} (size toi da 30)
  POST /api/v1/devices/frames        -> than = 1 khung JPEG. Dem khung tu lan scan-start; du --chot-sau khung thi
                                        "chot" mon --mon (tao scan nhu /recognitions) -> {"status":"confirmed",...}
                                        (giong scan/handler.go UploadFrame + AI /frames: none | confirming | confirmed)

Chay: python -I may_chu_gia.py [--port 8080] [--nguong 0.6] [--chot-sau 5] [--mon bun_bo_hue] [--conf 0.93]
      [--khong-chot]   (khung den nhung khong bao gio chot -> kiosk phai hien Chua ro sau timeout_s)
      [--giu-chot]     (giong AI that: da chot thi giu "confirmed", lan quet sau KHONG tao scan moi -> thu loi quet lai)
Moi API may quet can header X-Device-Key khac rong (khong kiem gia tri; dat $env:PBL4_DEVICE_KEY thi kiem dung bang).
"""
import argparse, json, os, subprocess, sys, threading, time
from datetime import datetime, timezone
from email.parser import BytesParser
from email.policy import HTTP
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

REPO = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", ".."))  # goc repo (Firmware/kiosk/cong-cu -> ../../..)
TIMEOUT = 8
khoa = threading.Lock()
trang_thai = {"started": None, "scans": [], "khung": 0, "da_chot": False, "tong_khung": 0}
CFG = {}  # scans: (thoi diem, scan dict)
MON = []  # [(food_id, label, ten VI)]
NGUONG = 0.6


def nap_mon():
    r = subprocess.run(["git", "-C", REPO, "show", "origin/main:i18n/foods.tsv"], capture_output=True)
    dong = r.stdout.decode("utf-8").splitlines()[1:]
    for d in dong:
        c = d.split("\t")
        if len(c) > 2 and c[1] == "vi":
            MON.append((len(MON) + 1, c[0], c[2]))


def iso(t):
    return datetime.fromtimestamp(t, timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z")


class H(BaseHTTPRequestHandler):
    def log_message(self, f, *a):
        sys.stdout.write("%s %s\n" % (time.strftime("%H:%M:%S"), f % a))

    def tra(self, ma, obj=None):
        b = b"" if obj is None else json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(ma)
        if obj is not None:
            self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def key_ok(self):
        k = self.headers.get("X-Device-Key", "")
        mong = os.environ.get("PBL4_DEVICE_KEY")
        if not k or (mong and k != mong):
            self.tra(401, {"error": "invalid device key"})
            return False
        return True

    def do_GET(self):
        u = urlparse(self.path)
        if u.path == "/api/v1/foods":
            q = parse_qs(u.query)
            page, size = int(q.get("page", ["1"])[0]), int(q.get("size", ["20"])[0])
            if not (1 <= size <= 30):
                return self.tra(400, {"error": "Key: 'ListQuery.Size' Error:Field validation for 'Size' failed on the 'max' tag"})
            ds = MON[(page - 1) * size: page * size]
            return self.tra(200, {"items": [{"food_id": i, "name": t, "label": l, "search_key": [t.lower()],
                                             "description": f"Mo ta \"{t}\" co chu label va food_id de thu", "images": [],
                                             "sizes": []} for i, l, t in ds], "total": len(MON), "page": page, "size": size})
        if u.path == "/api/v1/devices/me/latest":
            if not self.key_ok():
                return
            with khoa:
                st = trang_thai["started"]
                if st is None:
                    return self.tra(200, {"status": "idle", "started_at": None, "scan": None})
                sc = next((s for t, s in trang_thai["scans"] if st <= t <= st + TIMEOUT), None)
            if sc:  # ma gia: app quet se nhan 404 "invalid or expired claim code" (server gia khong co /scans/claim)
                return self.tra(200, {"status": "confirmed", "started_at": iso(st), "scan": sc,
                                      "qr_content": f"san://scan/GIA{sc['scan_id']:011d}"})
            return self.tra(200, {"status": "not_recognized" if time.time() - st > TIMEOUT else "scanning",
                                  "started_at": iso(st), "scan": None})
        self.tra(404, {"error": "not found"})

    def do_POST(self):
        u = urlparse(self.path)
        n = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(n) if n else b""
        if u.path == "/api/v1/devices/heartbeat":
            if self.key_ok():
                print("  heartbeat", body.decode("utf-8", "replace"))
                self.tra(204)
            return
        if u.path == "/api/v1/devices/scan-start":
            if self.key_ok():
                with khoa:
                    trang_thai["started"] = time.time()
                    trang_thai["khung"] = 0
                    if not CFG.get("giu_chot"):
                        trang_thai["da_chot"] = False
                self.tra(200, {"status": "scanning", "timeout_s": TIMEOUT, "started_at": iso(trang_thai["started"])})
            return
        if u.path == "/api/v1/devices/frames":
            if not self.key_ok():
                return
            if not body or body[:2] != bytes([0xFF, 0xD8]):
                return self.tra(400, {"error": "cannot decode image"})
            with khoa:
                trang_thai["tong_khung"] += 1
                if trang_thai["da_chot"]:
                    return self.tra(200, {"status": "confirmed", "streak": CFG["chot_sau"], "label": CFG["mon"],
                                          "confidence": CFG["conf"]})
                if CFG["khong_chot"]:
                    return self.tra(200, {"status": "none", "streak": 0})
                trang_thai["khung"] += 1
                k = trang_thai["khung"]
            if k < CFG["chot_sau"]:
                return self.tra(200, {"status": "confirming", "streak": k, "label": CFG["mon"], "confidence": CFG["conf"]})
            id_of = {l: (i, t) for i, l, t in MON}
            i, t = id_of.get(CFG["mon"], (1, "?"))
            now = time.time()
            sc = {"scan_id": len(trang_thai["scans"]) + 1, "results": [{"rank": 1, "food_id": i, "food_name": t,
                  "confidence": CFG["conf"]}], "recognized": CFG["conf"] >= NGUONG, "threshold": NGUONG,
                  "frames_confirmed": k, "source": "ESP32", "created_at": iso(now)}
            with khoa:
                trang_thai["scans"].append((now, sc))
                trang_thai["da_chot"] = True
            print(f"  CHOT sau {k} khung ({len(body)} byte/khung cuoi): {t} {CFG['conf']}")
            return self.tra(200, {"status": "confirmed", "streak": k, "label": CFG["mon"], "confidence": CFG["conf"],
                                  "scan_id": sc["scan_id"]})
        if u.path == "/api/v1/devices/recognitions":
            if not self.key_ok():
                return
            msg = BytesParser(policy=HTTP).parsebytes(
                b"Content-Type: " + self.headers.get("Content-Type", "").encode() + b"\r\n\r\n" + body)
            f = {p.get_param("name", header="content-disposition"): p.get_payload(decode=True) for p in msg.iter_parts()}
            try:
                preds = json.loads(f["predictions"])
                frames = int(f["frames_confirmed"])
                assert 1 <= len(preds) <= 10 and frames >= 1 and f.get("image")
            except Exception:
                return self.tra(400, {"error": "predictions must be a JSON array of 1 to 10 {label, confidence 0..1}"})
            id_of = {l: (i, t) for i, l, t in MON}
            res = [{"rank": r + 1, "food_id": id_of[p["label"]][0], "food_name": id_of[p["label"]][1],
                    "confidence": p["confidence"]} for r, p in enumerate(p for p in preds if p["label"] in id_of)]
            now = time.time()
            sc = {"scan_id": len(trang_thai["scans"]) + 1, "user_id": "00000000-0000-0000-0000-000000000000", "device_id": 1,
                  "image_url": "gia", "source": "ESP32", "latitude": None, "longitude": None, "confirmed_food_id": None,
                  "confirmed_at": None, "created_at": iso(now), "results": res,
                  "recognized": bool(res) and res[0]["confidence"] >= NGUONG, "threshold": NGUONG, "frames_confirmed": frames}
            with khoa:
                trang_thai["scans"].append((now, sc))
            print(f"  nhan scan: anh {len(f['image'])} byte, top1 {res[0] if res else None}, recognized {sc['recognized']}")
            return self.tra(201, sc)
        self.tra(404, {"error": "not found"})


def main():
    global NGUONG
    sys.stdout.reconfigure(encoding="utf-8")
    ap = argparse.ArgumentParser()
    ap.add_argument("--port", type=int, default=8080)
    ap.add_argument("--nguong", type=float, default=0.6)
    ap.add_argument("--chot-sau", type=int, default=5)
    ap.add_argument("--mon", default="bun_bo_hue")
    ap.add_argument("--conf", type=float, default=0.93)
    ap.add_argument("--khong-chot", action="store_true")
    ap.add_argument("--giu-chot", action="store_true")
    a = ap.parse_args()
    CFG.update(chot_sau=a.chot_sau, mon=a.mon, conf=a.conf, khong_chot=a.khong_chot, giu_chot=a.giu_chot)
    NGUONG = a.nguong
    nap_mon()
    print(f"Server GIA: {len(MON)} mon, cong {a.port}, nguong {NGUONG}. Ctrl+C de dung.")
    ThreadingHTTPServer(("0.0.0.0", a.port), H).serve_forever()


if __name__ == "__main__":
    main()
