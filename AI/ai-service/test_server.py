"""Kiểm tra server.py không cần file model: python test_server.py"""
import json
import os
import socket
import tempfile
import threading
import urllib.request
from http_util import ExclusiveHTTPServer
from pathlib import Path

import cv2
import numpy as np

import config
import server
from classifier import Classifier
from model_store import ModelStore


class FakeClassifier:
    threshold, version, can_train, not_dish = config.CONF_THRESHOLD, 1, False, frozenset()

    def snapshot(self):
        return self

    def predict(self, x, topk=3):
        return [("Bun bo Hue", 0.9), ("Pho", 0.1)][:topk]


vao, mo = threading.Event(), threading.Event()


class ChamSession:
    """Backbone giả chạy CHẬM: báo `vao` khi lượt đoán đã vào backbone rồi chờ `mo` (test đổi version ở giữa)."""
    def __init__(self, path):
        pass

    def get_inputs(self):
        return [type("I", (), {"name": "input"})()]

    def run(self, _, feed):
        vao.set()
        mo.wait(10)
        return [feed["input"]]


def multipart(field, data):
    b = b"BOUNDARY"
    body = (b"--" + b + b'\r\nContent-Disposition: form-data; name="' + field.encode()
            + b'"; filename="image"\r\nContent-Type: application/octet-stream\r\n\r\n' + data + b"\r\n--" + b + b"--\r\n")
    return "multipart/form-data; boundary=BOUNDARY", body


def post(url, ctype, body, key="", method=None):
    req = urllib.request.Request(url, body, {"Content-Type": ctype, "X-AI-Key": key}, method=method)
    try:
        with urllib.request.urlopen(req) as r:
            return r.status, json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read())


if __name__ == "__main__":
    # đặt từ lúc import config, trước khi classifier nạp onnxruntime: sau đó mới đặt thì không còn tác dụng
    assert os.environ.get("ORT_DISABLE_TELEMETRY") == "1", "onnxruntime sẽ gửi số liệu sử dụng về Microsoft"
    jpg = cv2.imencode(".jpg", np.zeros((240, 320, 3), np.uint8))[1].tobytes()
    assert server.read_image(*multipart("file", jpg)) == jpg
    assert server.read_image(*multipart("other", jpg)) is None
    assert server.read_image("image/jpeg", jpg) == jpg

    server.prep, server.clf = (lambda frame: frame), FakeClassifier()
    httpd = ExclusiveHTTPServer(("127.0.0.1", 0), server.Handler)
    threading.Thread(target=httpd.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{httpd.server_port}/predict"

    code, out = post(url, *multipart("file", jpg))
    assert code == 200 and out["predictions"][0] == {"label": "bun_bo_hue", "confidence": 0.9}, out
    # 26/11: thêm ngưỡng + version của model đang chạy (classifier giả không có -> giá trị dự phòng)
    assert out["threshold"] == config.CONF_THRESHOLD and out["model_version"] == 1, out
    assert post(url, "image/jpeg", jpg)[0] == 200
    assert post(url, "image/jpeg", b"not an image")[0] == 400

    # file vài chục KB nhưng hơn 25 triệu điểm ảnh: từ chối trước khi giải mã (ASVS 5.2.6)
    vua, qua = (cv2.imencode(".png", np.zeros((5000, w), np.uint8))[1].tobytes() for w in (5000, 5001))
    assert len(qua) < 200_000, len(qua)
    assert post(url, "image/png", vua)[0] == 200
    assert post(url, "image/png", qua)[0] == 400

    # khoá nội bộ Go <-> AI (ASVS 13.2.1): có khoá thì mọi route trừ /health đều cần
    root = url.removesuffix("/predict")
    config.API_KEY = "k" * 32
    for method, path in (("POST", "/predict"), ("POST", "/frames/7"), ("POST", "/frames/7/reset"), ("GET", "/models"),
                         ("POST", "/models/1/activate"), ("POST", "/train"), ("DELETE", "/samples/1/" + "0" * 40)):
        body = None if method == "GET" else jpg
        for key in ("", "sai", "k" * 31):
            assert post(root + path, "image/jpeg", body, key, method)[0] == 401, (method, path, key)
        assert post(root + path, "image/jpeg", body, "k" * 32, method)[0] != 401, (method, path)
    assert post(root + "/health", "", None)[0] == 200
    config.API_KEY = ""
    server.deciders.clear()
    # chưa đặt khoá: máy khác chỉ đoán món được, không train / xoá ảnh / đổi model được
    assert server.allowed("/train", "127.0.0.1", "") and server.allowed("/predict", "172.18.0.5", "")
    assert not any(server.allowed(p, "172.18.0.5", "") for p in ("/train", "/models", "/models/1/activate", "/samples/1", "/predictx"))

    assert post(url, "multipart/form-data; boundary=bad", b"broken")[0] == 400
    import http.client
    for length in ("-1", "abc", "9" * 21, str(server.MAX_BODY + 1)):
        conn = http.client.HTTPConnection("127.0.0.1", httpd.server_port, timeout=2)
        conn.request("POST", "/predict", body=b"", headers={"Content-Length": length})
        response = conn.getresponse()
        assert response.status == (413 if length.isdigit() and len(length) <= 20 else 400), response.status
        response.read()
        conn.close()
    assert post(url, "image/jpeg", jpg)[0] == 200
    # A slow body releases its worker after timeout; saturation is rejected, not unbounded threads.
    class ShortServer(ExclusiveHTTPServer):
        max_workers = 1
        connection_timeout = 0.2
    short = ShortServer(("127.0.0.1", 0), server.Handler)
    threading.Thread(target=short.serve_forever, daemon=True).start()
    slow = http.client.HTTPConnection("127.0.0.1", short.server_port, timeout=2)
    slow.request("POST", "/predict", body=b"x", headers={"Content-Length": "100"})
    import time
    deadline = time.monotonic() + 1
    while short._slots._value and time.monotonic() < deadline:
        time.sleep(0.005)
    busy = http.client.HTTPConnection("127.0.0.1", short.server_port, timeout=2)
    busy.request("GET", "/health")
    response = busy.getresponse()
    assert response.status == 503, response.status
    response.read()
    busy.close()
    response = slow.getresponse()
    assert response.status == 408, response.status
    response.read()
    slow.close()
    short.shutdown()
    short.server_close()

    # máy chủ từ chối xong ảnh mới tới (Go gửi ảnh lúc AI hết chỗ / sai khoá): phía gọi vẫn phải đọc được 503 / 401
    def gui_cham(port, key):
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        conn.putrequest("POST", "/predict")
        conn.putheader("X-AI-Key", key)
        conn.putheader("Content-Length", "2000")
        conn.endheaders()
        for _ in range(2):
            time.sleep(0.05)
            conn.send(b"x" * 1000)
        with conn.getresponse() as r:
            return r.status

    class FullServer(ExclusiveHTTPServer):
        max_workers, max_closing = 0, 5
    full = FullServer(("127.0.0.1", 0), server.Handler)
    threading.Thread(target=full.serve_forever, daemon=True).start()
    assert gui_cham(full.server_port, "") == 503
    config.API_KEY = "k" * 32
    assert gui_cham(httpd.server_port, "sai") == 401
    config.API_KEY = ""
    # 20 máy bị từ chối mà không chịu đóng kết nối: máy nào cũng được trả lời ngay, máy chủ tự đóng chứ không giữ mãi
    stuck = [socket.create_connection(("127.0.0.1", full.server_port), timeout=5) for _ in range(20)]
    assert all(s.recv(99).startswith(b"HTTP/1.0 503 ") for s in stuck)
    assert len(full._closing) <= full.max_closing + 1, len(full._closing)
    deadline = time.monotonic() + 5
    while full._closing and time.monotonic() < deadline:
        time.sleep(0.01)
    assert not full._closing
    for s in stuck:
        s.close()
    full.shutdown()
    full.server_close()

    # TTL và giới hạn số camera: ID mới không làm bộ nhớ tăng vô hạn.
    meta = {"threshold": 0.6, "model_version": 1}
    server.deciders.clear()
    for i in range(server.MAX_DECIDERS + 2):
        server.decide(f"bounded-{i}", [("pho", 0.1)], meta)
    assert len(server.deciders) == server.MAX_DECIDERS
    server.decider_seen["bounded-2"] = 0
    server.decide("fresh", [("pho", 0.1)], meta)
    assert "bounded-2" not in server.deciders
    server.deciders.clear()
    server.decider_seen.clear()

    # camera: 1 khung/lần vào /frames/<device_id>; chốt đúng 1 lần sau CONFIRM_FRAMES khung liền cùng món; mỗi camera đếm riêng
    frames = f"http://127.0.0.1:{httpd.server_port}/frames/7"
    outs = [post(frames, "image/jpeg", jpg)[1] for _ in range(config.CONFIRM_FRAMES + 1)]
    assert outs[0]["status"] == "confirming" and outs[0]["streak"] == 1 and not outs[0]["just_confirmed"], outs[0]
    done = outs[config.CONFIRM_FRAMES - 1]
    assert done["just_confirmed"] and done["status"] == "confirmed", done
    assert done["threshold"] == config.CONF_THRESHOLD and done["model_version"] == 1, done
    assert done["result"][0] == {"label": "bun_bo_hue", "confidence": 0.9} and len(done["result"]) == 2, done
    assert outs[-1]["status"] == "confirmed" and not outs[-1]["just_confirmed"] and "result" not in outs[-1], outs[-1]
    assert post(f"http://127.0.0.1:{httpd.server_port}/frames/8", "image/jpeg", jpg)[1]["streak"] == 1
    assert post(f"http://127.0.0.1:{httpd.server_port}/frames/", "image/jpeg", jpg)[0] == 404
    assert post(frames, "image/jpeg", b"not an image")[0] == 400

    # máy quét bấm "Quét" lần 2 cùng món: Go gọi /reset -> chốt lại được; camera khác giữ nguyên chuỗi khung
    again = [post(frames, "image/jpeg", jpg)[1] for _ in range(config.CONFIRM_FRAMES)]
    assert not any(o["just_confirmed"] for o in again), again  # không reset: món vẫn nằm đó, không chốt lại
    assert post(frames + "/reset", "", b"") == (200, {"status": "reset"})
    again = [post(frames, "image/jpeg", jpg)[1] for _ in range(config.CONFIRM_FRAMES)]
    assert again[0]["streak"] == 1 and again[-1]["just_confirmed"] and "result" in again[-1], again
    assert post(f"http://127.0.0.1:{httpd.server_port}/frames/9/reset", "", b"")[0] == 200  # camera chưa gửi khung nào
    assert post(f"http://127.0.0.1:{httpd.server_port}/frames/8", "image/jpeg", jpg)[1]["streak"] == 2

    # khung đầu tiên của version khác: đếm chốt lại từ đầu, không chốt bằng khung của 2 version trộn nhau
    m1, m2 = {"threshold": 0.6, "model_version": 1}, {"threshold": 0.55, "model_version": 2}
    for _ in range(config.CONFIRM_FRAMES - 1):
        server.decide("x", [("pho", 0.9)], m1)
    o = server.decide("x", [("pho", 0.9)], m2)
    assert o["streak"] == 1 and not o["just_confirmed"] and o["model_version"] == 2 and o["threshold"] == 0.55, o

    # admin đổi version (activate) GIỮA lượt đoán: kết quả + model_version + threshold vẫn của CÙNG 1 version
    with tempfile.TemporaryDirectory() as tmp:
        md = Path(tmp) / "model"
        md.mkdir()
        (md / "labels.json").write_text(json.dumps([{"index": 0, "label": "Banh beo"}, {"index": 1, "label": "Pho"}]))
        (md / "backbone.onnx").write_bytes(b"gia")
        np.savez(md / "head.npz", W=np.eye(2, dtype=np.float32), b=np.zeros(2, np.float32))
        store = ModelStore(Path(tmp) / "data")
        server.clf = Classifier(md, store, threshold=0.6, session_factory=ChamSession)
        lb2 = [{"index": 0, "label": "banh_beo", "food_id": None}, {"index": 1, "label": "pho", "food_id": None},
               {"index": 2, "label": "tau_hu", "food_id": 31}]
        store.new_version(np.vstack([np.eye(2), np.zeros((1, 2))]).astype(np.float32), np.array([0, 0, 5], np.float32),
                          lb2, {"threshold": 0.55}, {"backbone": store.info(1)["manifest"]["backbone"], "source": "system"})
        server.prep = lambda frame: np.array([[1.0, 0.0]], np.float32)  # v1 đoán banh_beo, v2 đoán tau_hu
        kq = {}
        t = threading.Thread(target=lambda: kq.update(r=post(url, "image/jpeg", jpg)))
        t.start()
        assert vao.wait(10), "lượt đoán không vào backbone"
        server.activate(2, "test: đổi version giữa lượt đoán")
        mo.set()
        t.join(10)
        code, out = kq["r"]
        assert code == 200 and out["predictions"][0]["label"] == "banh_beo", out
        assert out["model_version"] == 1 and out["threshold"] == 0.6, out  # trước khi sửa: model_version 2, ngưỡng 0.55
        code, out = post(url, "image/jpeg", jpg)
        assert out["predictions"][0]["label"] == "tau_hu" and out["model_version"] == 2 and out["threshold"] == 0.55, out

        # nhãn có dấu not_dish trong labels.json (admin tick "Không phải món ăn"): camera không bao giờ chốt, /predict vẫn trả
        # nguyên kết quả cho Go lọc
        store.new_version(store.load(2)[1], store.load(2)[2], [*lb2[:2], {**lb2[2], "not_dish": True}], {"threshold": 0.55},
                          store.info(2)["manifest"])
        for v, chot in ((2, True), (3, False)):
            server.activate(v, "test: có / không có dấu")
            outs = [post(frames, "image/jpeg", jpg)[1] for _ in range(config.CONFIRM_FRAMES + 1)]
            assert any(o["just_confirmed"] for o in outs) == chot, (v, outs)
        assert all(o["status"] == "none" and o["streak"] == 0 and o["top"][0]["label"] == "tau_hu" for o in outs), outs
        assert post(url, "image/jpeg", jpg)[1]["predictions"][0]["label"] == "tau_hu"
    httpd.shutdown()

    # demo_web ("Camera nhận diện"): classifier trả MÃ món -> tên có dấu theo mã; món mới chưa có tên thì hiện mã
    from demo_web import dish
    assert dish("pho", 0.9)["name"] == "Phở" and dish("bun_bo_hue", 0.9)["name"] == "Bún bò Huế"
    assert dish("tau_hu", 0.5) == {"code": "tau_hu", "name": "tau_hu", "confidence": 0.5}

    # để điện thoại trước camera: trang demo và cửa sổ OpenCV báo "không nhận diện được", không hiện tên nhóm như một món
    from decision import DecisionMaker
    from demo_web import DemoApp
    from main import draw
    dien_tu = [("dien_tu", 0.95), ("pho", 0.03), ("com_tam", 0.01), ("nem_chua", 0.005)]
    app = DemoApp.__new__(DemoApp)  # không mở camera, không nạp model
    app.lock, app.decider = threading.Lock(), DecisionMaker(0.6, 5, 5, {"dien_tu"})
    app.state = {"confirmed": None, "history": []}
    for _ in range(6):
        app._update_state(dien_tu, app.decider.update(dien_tu), 10.0)
    assert app.state["status"] == "none" and app.state["current"] is None and app.state["history"] == [], app.state
    assert [x["code"] for x in app.state["top3"]] == ["pho", "com_tam", "nem_chua"], app.state

    def ve(top):
        khung = np.zeros((60, 640, 3), np.uint8)
        draw(khung, top, DecisionMaker(0.6, 5, 5, {"dien_tu"}).update(top))
        return khung.tobytes()
    assert ve(dien_tu) == ve([("pho", 0.1)]) != ve([("pho", 0.95)])

    # khởi động service tạo sẵn base/ cạnh models/, jobs/ (Docker: "docker compose cp ... ai:/data/base/" cần thư mục có sẵn)
    with tempfile.TemporaryDirectory() as tmp:
        goc_dir, config.AI_DATA_DIR = config.AI_DATA_DIR, Path(tmp)
        try:
            server.make_train_api(FakeClassifier(), server.prep)
            assert (Path(tmp) / "base").is_dir() and (Path(tmp) / "jobs").is_dir()
        finally:
            config.AI_DATA_DIR = goc_dir
    print("ok")
