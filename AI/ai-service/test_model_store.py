"""Kiểm kho version + classifier 2 khúc KHÔNG cần file model, onnx hay onnxruntime: python test_model_store.py

Backbone giả: "ảnh" đầu vào đã là đặc trưng, session giả trả nguyên x. Lớp cuối W, b tự đặt -> biết trước kết quả.
"""
import json
import tempfile
from pathlib import Path

import numpy as np

from classifier import Classifier, softmax
from model_store import ModelStore, StoreError

N, D = 3, 4
LABELS = [{"index": i, "label": n} for i, n in enumerate(["Banh beo", "Bun bo Hue", "Pho"])]


class FakeSession:
    """Như onnxruntime.InferenceSession: run trả [đầu ra]; backbone giả trả nguyên đặc trưng."""
    def __init__(self, path):
        self.path = Path(path)

    def get_inputs(self):
        return [type("I", (), {"name": "input"})()]

    def get_outputs(self):
        return [type("O", (), {"shape": ["batch", N]})()]

    def run(self, _, feed):
        return [feed["input"]]


def make_model_dir(root, W, b):
    d = Path(root) / "model"
    d.mkdir()
    (d / "labels.json").write_text(json.dumps(LABELS), encoding="utf-8")
    (d / "backbone.onnx").write_bytes(b"backbone gia")
    np.savez(d / "head.npz", W=W, b=b)
    return d


if __name__ == "__main__":
    rng = np.random.default_rng(0)
    W = rng.normal(size=(N, D)).astype(np.float32)
    b = rng.normal(size=N).astype(np.float32)
    with tempfile.TemporaryDirectory() as tmp:
        model_dir = make_model_dir(tmp, W, b)
        store = ModelStore(Path(tmp) / "data")
        assert store.current() is None and store.version_numbers() == []

        # lần chạy đầu: tự tạo v1 từ model/backbone.onnx + head.npz, nhãn đổi sang mã món
        clf = Classifier(model_dir, store, threshold=0.6, val_top1=0.8728, session_factory=FakeSession)
        assert clf.split_error is None and clf.version == 1 and clf.threshold == 0.6 and clf.can_train
        assert clf.labels == ["banh_beo", "bun_bo_hue", "pho"], clf.labels
        info = store.info(1)
        assert info["manifest"]["source"] == "factory" and info["metrics"]["val_top1"] == 0.8728
        assert (store.root / "backbones" / f"{info['manifest']['backbone']}.onnx").is_file()
        assert json.loads((store.root / "current.json").read_text())["version"] == 1

        # predict = softmax(f·Wᵀ + b), xếp giảm dần; features trả nguyên đặc trưng
        x = rng.normal(size=(1, D)).astype(np.float32)
        expect = softmax((x @ W.T + b).astype(np.float64))[0]
        top = clf.predict(x, topk=3)
        assert [lb for lb, _ in top] == [clf.labels[i] for i in expect.argsort()[::-1]], top
        assert abs(top[0][1] - expect.max()) < 1e-6
        assert clf.features(x).shape == (1, D)

        # chạy lại: v1 đã có thì không tạo thêm
        Classifier(model_dir, store, session_factory=FakeSession)
        assert store.version_numbers() == [1]

        # version mới (thêm 1 món, ngưỡng khác), nạp nóng rồi quay lại v1
        W2 = np.vstack([W, rng.normal(size=(1, D))]).astype(np.float32)
        b2 = np.append(b, 5.0).astype(np.float32)  # món mới thắng mọi ảnh
        labels2 = [{"index": i, "label": lb, "food_id": None} for i, lb in enumerate(clf.labels)]
        labels2.append({"index": N, "label": "tau_hu", "food_id": 31})
        v2 = store.new_version(W2, b2, labels2, {"threshold": 0.55}, {"backbone": info["manifest"]["backbone"], "source": "system"})
        assert v2 == 2 and store.current() == 1  # tạo version chưa có nghĩa là kích hoạt
        clf.reload(2)
        store.set_current(2, "thử")
        assert clf.version == 2 and clf.threshold == 0.55 and clf.predict(x, 1)[0][0] == "tau_hu"
        clf.reload(1)
        store.set_current(1, "quay lại")
        assert clf.version == 1 and clf.predict(x, 1)[0][0] != "tau_hu"
        assert len((store.root / "history.jsonl").read_text(encoding="utf-8").splitlines()) == 3

        # demo_web.py / main.py (process khác server.py): server.py đổi current.json -> dong_bo() nạp đúng version đó
        assert clf.dong_bo() is False
        store.set_current(2, "server.py kích hoạt")
        assert clf.dong_bo() is True and clf.version == 2 and clf.threshold == 0.55 and clf.predict(x, 1)[0][0] == "tau_hu"
        assert clf.dong_bo() is False
        store.set_current(1, "server.py rollback")
        assert clf.dong_bo() is True and clf.version == 1 and clf.snapshot().threshold == 0.6

        # đặc trưng tính bằng backbone nào chỉ dùng được với backbone đó: mỗi backbone 1 bộ file, backbone gốc giữ tên cũ
        goc = info["manifest"]["backbone"]
        assert store.duoi_dac_trung(goc) == "" and store.base_features(goc) == Path(tmp) / "data" / "base" / "base_features.npz"
        (Path(tmp) / "moi.onnx").write_bytes(b"backbone hoc lai")
        moi = store.add_backbone(Path(tmp) / "moi.onnx")
        assert store.duoi_dac_trung(moi) == f"-{moi}" and store.base_features(moi).name == f"base_features-{moi}.npz"
        # mở 1 backbone chưa vào kho để kiểm trước, model đang chạy không đổi
        assert (clf.mo_backbone(Path(tmp) / "moi.onnx")(x) == x).all() and clf.version == 1

        # version không có -> lỗi, version đang chạy giữ nguyên
        for bad in (lambda: clf.reload(9), lambda: store.set_current(9, "x")):
            try:
                bad()
                raise AssertionError("phải lỗi")
            except StoreError:
                pass
        assert clf.version == 1

        # không xoá được v1 và version đang chạy; xoá được v2 khi đang chạy v1
        for v in (1,):
            try:
                store.delete_version(v)
                raise AssertionError("phải lỗi")
            except StoreError:
                pass
        store.delete_version(2)
        assert store.version_numbers() == [1]

        # current.json hỏng -> bản được chọn gần nhất mà vẫn còn, KHÔNG lấy bản mới hơn mà chưa ai chọn
        def hong():
            (store.root / "current.json").write_text("hỏng", encoding="utf-8")
        hong()
        assert store.current() == 1
        assert store.new_version(W2, b2, labels2, {"threshold": 0.55}, {"backbone": goc, "source": "system"}) == 2
        assert store.current() == 1, "v2 mới train xong, admin chưa chọn"
        store.set_current(2, "admin")
        hong()
        assert store.current() == 2
        with open(store.root / "history.jsonl", "ab") as f:
            f.write("{\"version\": 1, \"reason\": \"chọ".encode()[:-1])  # mất điện lúc ghi: dòng cuối đứt giữa một chữ có dấu
        assert store.current() == 2, "bỏ qua dòng ghi dở, không được làm AI không bật lên nổi"
        (store.root / "history.jsonl").unlink()
        assert store.current() == 1, "không còn dấu vết nào thì về bản gốc"

    # thiếu cả file tách lẫn food30.onnx -> câu lỗi nói rõ thiếu gì
    with tempfile.TemporaryDirectory() as tmp:
        (Path(tmp) / "model").mkdir()
        try:
            ModelStore(Path(tmp) / "data").ensure_v1(Path(tmp) / "model", 0.6)
            raise AssertionError("phải lỗi")
        except StoreError as e:
            assert "food30.onnx" in str(e), e
    print("test_model_store: đạt")
