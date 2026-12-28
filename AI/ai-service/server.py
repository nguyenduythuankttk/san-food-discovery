"""HTTP service cho backend Go gọi:

  POST /predict              ảnh app tải lên (form-data field "file", hoặc ảnh thô trong body)
                             -> {"predictions": [{"label": "bun_bo_hue", "confidence": 0.92}, ...],
                                 "threshold": 0.6, "model_version": 1}
  POST /frames/<device_id>   1 khung JPEG thô của camera ESP32 (ESP gửi Go /devices/frames, Go chuyển sang đây).
                             Logic chốt (decision.py) chạy RIÊNG cho từng camera: cùng 1 món vượt ngưỡng
                             CONFIRM_FRAMES khung liền thì chốt. Trả về:
                             {"status": "none|confirming|confirmed", "streak": 3, "just_confirmed": false,
                              "top": [khung này], "result": [trung bình các khung đã chốt, chỉ khi just_confirmed]}
                             confirming = đang gom khung (ESP gửi nhanh hơn). Go lưu scan với "result" đúng 1 lần,
                             lúc just_confirmed, không đoán lại.
  POST /frames/<device_id>/reset   xoá trạng thái chốt của camera đó, trả {"status": "reset"}. Go gọi lúc máy quét
                             bấm "Quét" (POST /devices/scan-start): kiosk tắt camera giữa 2 lượt nên không thấy
                             món bị nhấc ra; không xoá thì quét lại cùng món không bao giờ just_confirmed.
label = mã món (labels_map.to_dish_code), phải khớp cột foods.label trong database. Nhóm không phải món ăn (đồ điện tử):
/predict trả như món thường cho Go lọc (foods.not_dish), /frames không bao giờ chốt ("status": "none").
threshold, model_version (thêm 26/11, có ở cả /predict và /frames): ngưỡng "Chưa rõ" và số version của model đã đoán ra
kết quả (cùng 1 gói model với predictions, kể cả khi admin đổi version giữa lượt đoán).
Mỗi version có ngưỡng riêng (nguong.py); Go nên dùng threshold này thay cho AI_MIN_CONFIDENCE cố định (việc của Go).
Train thêm món: /models, /samples, /train (train_api.py).

Khoá: đặt biến môi trường AI_INTERNAL_KEY giống nhau ở Go và ở đây (openssl rand -hex 32); Go gửi kèm trong header
X-AI-Key, thiếu hay sai thì 401 (trừ /health). Chưa đặt khoá thì chỉ máy này gọi được mọi route, máy khác chỉ gọi được
/predict và /frames. Dù có khoá cũng không mở cổng AI ra Internet: mặc định chỉ nghe 127.0.0.1.

Chạy:
  python server.py                  # http://127.0.0.1:8001, backend đặt AI_URL=http://localhost:8001
  python server.py --port 9000
  python server.py --host 0.0.0.0   # Go ở máy / container khác (Dockerfile): phải đặt AI_INTERNAL_KEY
Cổng 8000 đã dành cho web admin (Vite) nên mặc định dùng 8001.
"""
import argparse
import hmac
import ipaddress
import json
import threading
import time
from email.parser import BytesParser
from http.server import BaseHTTPRequestHandler

import config
from console import use_utf8_output
from decision import DecisionMaker
from http_util import bind_or_exit
from labels_map import to_dish_code
from sample_store import doc_anh

TOPK = 5
MAX_BODY = 6 << 20  # backend giới hạn ảnh 5 MB, chừa thêm cho header multipart
FRAMES = "/frames/"
RESET = "/reset"
prep = clf = None  # model, nạp trong main()
train_api = None  # route train thêm món (train_api.py), tạo trong main()
# ponytail: trạng thái chốt từng camera nằm trong RAM; khởi động lại server.py thì camera đếm lại từ đầu
deciders: dict[str, tuple[int, DecisionMaker]] = {}  # device -> (version model của các khung đang đếm, bộ chốt)
deciders_lock = threading.Lock()
decider_seen: dict[str, float] = {}
DECIDER_TTL = 300
MAX_DECIDERS = 1024


class RequestError(Exception):
    def __init__(self, status, message):
        self.status, self.message = status, message


def allowed(path, client, key):
    """Request này có được phục vụ không (xem phần "Khoá" ở đầu file)."""
    if path == "/health":
        return True
    if config.API_KEY:
        return hmac.compare_digest(key.encode(), config.API_KEY.encode())
    return ipaddress.ip_address(client).is_loopback or path == "/predict" or path.startswith(FRAMES)


def read_image(content_type, body):
    """Lấy bytes ảnh: field "file" nếu là multipart, ngược lại cả body là ảnh."""
    if not content_type.startswith("multipart/form-data"):
        return body
    msg = BytesParser().parsebytes(b"Content-Type: " + content_type.encode() + b"\r\n\r\n" + body)
    if not msg.is_multipart():
        return None
    for part in msg.get_payload():
        if part.get_param("name", header="content-disposition") == "file":
            return part.get_payload(decode=True)
    return None


def predictions(top):
    return [{"label": to_dish_code(lb), "confidence": round(c, 4)} for lb, c in top]


def model_meta(st):
    """Ngưỡng + version của gói model `st` (Classifier.snapshot()) đã đoán ra kết quả."""
    return {"threshold": float(st.threshold), "model_version": int(st.version)}


def decide(device, top, meta, not_dish=()):
    """Đưa top-k của 1 khung (đoán bằng model meta["model_version"]) vào logic chốt của camera `device`.
    not_dish: các nhãn không phải món ăn của model đó."""
    with deciders_lock:
        now = time.monotonic()
        for key in list(decider_seen):
            if key not in deciders or now - decider_seen[key] >= DECIDER_TTL:
                deciders.pop(key, None)
                decider_seen.pop(key, None)
        if device not in deciders and len(deciders) >= MAX_DECIDERS:
            oldest = min(deciders, key=lambda key: decider_seen.get(key, 0))
            deciders.pop(oldest, None)
            decider_seen.pop(oldest, None)
        decider_seen[device] = now
        v, d = deciders.get(device, (None, None))
        if d is None or v != meta["model_version"]:
            # camera mới, hoặc khung đầu tiên của version khác (admin đổi version giữa lúc đang đếm): đếm lại từ đầu
            # với ngưỡng của version này, không trộn khung của 2 version vào 1 lần chốt
            d = DecisionMaker(meta["threshold"], config.CONFIRM_FRAMES, config.RESET_FRAMES, not_dish)
            deciders[device] = (meta["model_version"], d)
        dec = d.update(top)
    # confirming = đang gom khung của 1 ứng viên (kể cả khi đổi món mà chưa nhấc món cũ ra)
    status = "confirming" if 0 < dec.streak < config.CONFIRM_FRAMES else "confirmed" if dec.confirmed else "none"
    out = {"status": status, "streak": dec.streak, "just_confirmed": dec.just_confirmed, "top": predictions(top), **meta}
    if dec.just_confirmed:
        out["result"] = predictions(dec.result)
        print(f"[CHỐT] camera {device}: {out['result'][0]['label']} {out['result'][0]['confidence']:.1%}"
              f" (trung bình {config.CONFIRM_FRAMES} khung)")
    return out


def activate(version, reason):
    """Đổi version model đang chạy (rollback / version vừa train) không khởi động lại service.
    Nạp trước (lỗi thì giữ nguyên bản cũ), ghi current.json, rồi xoá trạng thái chốt của MỌI camera:
    nhãn / ngưỡng đã đổi, chuỗi khung đang đếm theo model cũ không còn đúng."""
    clf.reload(version)
    clf.store.set_current(version, reason)
    with deciders_lock:
        deciders.clear()
        decider_seen.clear()


class Handler(BaseHTTPRequestHandler):
    def handle_one_request(self):
        try:
            super().handle_one_request()
        except RequestError as exc:
            self.close_connection = True
            self._json(exc.status, {"error": exc.message})

    def _content_length(self):
        values = self.headers.get_all("Content-Length", [])
        if self.headers.get("Transfer-Encoding") or len(values) > 1:
            raise RequestError(400, "unsupported body framing")
        raw = values[0] if values else "0"
        if len(raw) > 20 or not raw.isascii() or not raw.isdigit():
            raise RequestError(400, "invalid Content-Length")
        return int(raw)

    def _json(self, code, obj):
        data = json.dumps(obj, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _read_body(self, limit):
        size = self._content_length()
        if size > limit:
            raise RequestError(413, "request body too large")
        try:
            body = self.rfile.read(size) if size else b""
        except TimeoutError:
            raise RequestError(408, "request body timed out") from None
        if len(body) != size:
            raise RequestError(400, "incomplete request body")
        return body

    def _train(self, method):
        """Route train thêm món; trả True khi đã trả lời."""
        if train_api is None:
            return False
        res = train_api.handle(method, self.path, self.headers, self._read_body)
        if res is None:
            return False
        code, obj = res
        if obj is None:
            self.send_response(code)
            self.send_header("Content-Length", "0")
            self.end_headers()
        elif isinstance(obj, tuple):
            data, ctype = obj
            self.send_response(code)
            self.send_header("Content-Type", ctype)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        else:
            self._json(code, obj)
        return True

    def _allowed(self):
        if allowed(self.path, self.client_address[0], self.headers.get("X-AI-Key", "")):
            return True
        self._json(401, {"error": "unauthorized"})
        return False

    def do_GET(self):
        if not self._allowed():
            return
        if self.path == "/health":
            return self._json(200, {"status": "ok"})
        if self._train("GET"):
            return
        self._json(404, {"error": "not found"})

    def do_DELETE(self):
        if self._allowed() and not self._train("DELETE"):
            self._json(404, {"error": "not found"})

    def log_message(self, fmt, *args):
        if FRAMES not in self.path:  # camera gửi vài khung mỗi giây, không ghi log từng khung
            super().log_message(fmt, *args)

    def do_POST(self):
        if not self._allowed():
            return
        if not self.path.startswith((FRAMES, "/predict")) and self._train("POST"):
            return
        device = self.path[len(FRAMES):] if self.path.startswith(FRAMES) else ""
        if self.path != "/predict" and not device:
            return self._json(404, {"error": "not found"})
        if device.endswith(RESET):  # Go gọi lúc máy quét bấm "Quét": lượt mới đếm khung từ 0
            with deciders_lock:
                deciders.pop(device[:-len(RESET)], None)
                decider_seen.pop(device[:-len(RESET)], None)
            return self._json(200, {"status": "reset"})
        body = self._read_body(MAX_BODY)
        if not body:
            return self._json(400, {"error": "image required (max 5MB)"})
        image = body if device else read_image(self.headers.get("Content-Type", ""), body)
        frame = doc_anh(image)
        if frame is None:
            return self._json(400, {"error": "cannot decode image"})
        st = clf.snapshot()  # đọc gói model 1 lần: kết quả, ngưỡng, version luôn của cùng 1 version
        top = st.predict(prep(frame), topk=TOPK)
        meta = model_meta(st)
        self._json(200, decide(device, top, meta, st.not_dish) if device else {"predictions": predictions(top), **meta})


def make_train_api(clf, prep):
    """Kho ảnh + bộ chạy job + route. Chưa tách model thì route trả 503, /predict vẫn chạy."""
    import train_flow
    import train_kaggle
    from jobs import JobRunner
    from sample_store import SampleStore
    from tang_cuong import bo_tang_cuong
    from train_api import TrainAPI, dang_chay

    samples = SampleStore(config.AI_DATA_DIR, config, dang_chay(clf, prep) if clf.can_train else None,
                          augment=bo_tang_cuong(config.SO_BAN_TANG_CUONG))
    # tạo sẵn base/ cạnh models/, jobs/ (Docker chạy user nobody trên volume /data): "docker compose cp ... ai:/data/base/"
    # cần thư mục đích có sẵn
    (config.AI_DATA_DIR / "base").mkdir(parents=True, exist_ok=True)
    modes = {
        "head": lambda job_id, foods, luot: train_flow.run(
            job_id, foods, clf, clf.store, samples, clf.store.base_features(clf.snapshot().backbone), config, activate,
            use_aug=config.TRAIN_DUNG_TANG_CUONG),
        "full": lambda job_id, foods, luot: train_kaggle.run(
            job_id, foods, luot, clf, clf.store, samples, prep, config, activate),
    }
    return TrainAPI(clf, samples, JobRunner(config.AI_DATA_DIR, modes), activate)


def main():
    use_utf8_output()  # chuyển hướng log ra file thì print tiếng Việt không làm dừng service
    ap = argparse.ArgumentParser(description="AI service nhận diện món cho backend Go")
    ap.add_argument("--host", default="127.0.0.1", help="0.0.0.0 = cho máy khác gọi, phải đặt AI_INTERNAL_KEY")
    ap.add_argument("--port", type=int, default=8001)
    args = ap.parse_args()
    # mở cổng trước khi nạp model: cổng bị trùng thì báo lỗi ngay
    server = bind_or_exit(args.host, args.port, Handler, "server.py")

    from classifier import make_classifier
    from preprocess import Preprocessor

    global prep, clf, train_api
    prep = Preprocessor(config.MODEL_DIR / "preprocess.json")
    clf = make_classifier()
    train_api = make_train_api(clf, prep)
    if not config.API_KEY:
        print("[CẢNH BÁO] Chưa đặt AI_INTERNAL_KEY: chỉ máy này train / xoá ảnh / đổi model được, máy khác vẫn gọi được "
              "/predict và /frames. Đặt cùng 1 khoá ở Go và ở đây (openssl rand -hex 32).")
    # ponytail: onnxruntime chạy song song từ nhiều luồng được; tải nặng thì đặt sau hàng đợi / nhiều process
    print(f"AI service: http://{args.host}:{args.port}  /predict (ảnh app), /frames/<device_id> (camera)  (Ctrl+C để dừng)")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
