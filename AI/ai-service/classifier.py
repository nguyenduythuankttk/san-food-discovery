"""Chạy model, trả về top-k (mã món, confidence).

Model 2 khúc (model_store.py):  ảnh ─► backbone.onnx ─► f (2048 số) ─► logits = f · Wᵀ + b ─► softmax.
  - backbone: onnxruntime, đóng băng, dùng chung giữa các version.
  - lớp cuối W, b: numpy, đổi được khi admin train thêm món (reload) mà không khởi động lại service.
  Kết quả trùng food30.onnx (đã kiểm bằng AI/tools/tach_model.py: sai số ~1e-6, top-5 giống hệt).

Chưa tách được (chưa có model/backbone.onnx + head.npz và máy không có thư viện onnx) thì chạy food30.onnx
nguyên khối như trước: /predict, /frames vẫn đúng, chỉ không train / đổi version được.
"""
import json
import threading
from dataclasses import dataclass

import numpy as np

from labels_map import to_dish_code


def softmax(logits):
    """logits (n, N) -> xác suất, tổng mỗi hàng = 1. Trừ max trước khi exp để không tràn số."""
    z = logits - logits.max(axis=-1, keepdims=True)
    e = np.exp(z)
    return e / e.sum(axis=-1, keepdims=True)


def _ort_session(path):
    import onnxruntime as ort  # import muộn: test không có onnxruntime vẫn chạy được
    return ort.InferenceSession(str(path), providers=["CPUExecutionProvider"])


@dataclass(frozen=True)
class _State:
    """Mọi thứ 1 lượt đoán cần, đổi cả gói 1 lần (gán 1 thuộc tính là nguyên tử trong Python):
    luồng /predict đang chạy dùng nốt gói cũ, lượt sau dùng gói mới, không bao giờ lẫn W mới với nhãn cũ.
    Lượt đoán lấy gói 1 lần (Classifier.snapshot()) rồi đọc cả kết quả lẫn version / ngưỡng từ CHÍNH gói đó."""
    session: object
    input_name: str
    W: np.ndarray | None      # None = chạy food30.onnx nguyên khối (chưa tách)
    b: np.ndarray | None
    labels: list
    version: int
    threshold: float
    backbone: str | None      # hash backbone đang nạp
    not_dish: frozenset = frozenset()  # nhãn không phải món ăn: decision.py không chốt

    def features(self, x):
        """Ảnh đã tiền xử lý (n, 3, 224, 224) -> đặc trưng (n, 2048) float32. Chỉ có ở model 2 khúc."""
        return self.session.run(None, {self.input_name: x})[0].astype(np.float32)

    def probs(self, x):
        """(n, 3, 224, 224) -> xác suất (n, N) theo self.labels."""
        out = self.session.run(None, {self.input_name: x})[0]
        logits = out @ self.W.T + self.b if self.W is not None else out
        return softmax(logits.astype(np.float64))

    def predict(self, x, topk=3):
        p = self.probs(x)[0]
        idx = p.argsort()[::-1][:topk]
        return [(self.labels[i], float(p[i])) for i in idx]


class Classifier:
    def __init__(self, model_dir, store=None, threshold=0.6, val_top1=None, session_factory=_ort_session):
        """model_dir: thư mục model/ gốc. store: ModelStore (None = chỉ chạy food30.onnx như cũ).
        threshold: ngưỡng dự phòng (config.CONF_THRESHOLD) cho bản nguyên khối / v1."""
        self.model_dir = model_dir
        self.store = store
        self._fallback_threshold = threshold
        self._make_session = session_factory
        self._backbone_cache = {}  # hash -> (session, input_name): rollback không phải nạp lại backbone 94 MB
        self._reload_lock = threading.Lock()
        self.split_error = None
        if store is not None:
            from model_store import StoreError
            try:
                store.ensure_v1(model_dir, threshold, val_top1)
            except StoreError as e:
                self.split_error = str(e)
                print(f"[AI] Chạy food30.onnx nguyên khối, CHƯA train / đổi version được: {e}")
        self._state = self._load_state(store.current() if store is not None and self.split_error is None else None)

    # ---------- nạp ----------
    def _load_state(self, version):
        if version is None:  # nguyên khối
            session = self._make_session(self.model_dir / "food30.onnx")
            names = json.loads((self.model_dir / "labels.json").read_text(encoding="utf-8"))
            labels = [to_dish_code(x["label"]) for x in sorted(names, key=lambda x: x["index"])]
            n_out = session.get_outputs()[0].shape[-1]
            if n_out != len(labels):
                raise ValueError(f"model có {n_out} lớp nhưng labels.json có {len(labels)} tên")
            return _State(session, session.get_inputs()[0].name, None, None, labels, 1, self._fallback_threshold, None)
        backbone_path, W, b, labels, threshold, manifest = self.store.load(version)
        h = manifest["backbone"]
        if h not in self._backbone_cache:
            s = self._make_session(backbone_path)
            self._backbone_cache[h] = (s, s.get_inputs()[0].name)
        session, input_name = self._backbone_cache[h]
        not_dish = frozenset(x["label"] for x in self.store.info(version)["labels"] if x.get("not_dish"))
        return _State(session, input_name, W, b, labels, int(version), threshold, h, not_dish)

    def reload(self, version):
        """Nạp version khác (rollback / version vừa train). Lỗi thì giữ nguyên version đang chạy và ném lỗi.
        Nơi gọi (server.py) phải xoá trạng thái chốt của mọi camera sau khi nạp: nhãn / ngưỡng đã đổi."""
        if self.store is None or self.split_error:
            raise RuntimeError(self.split_error or "classifier không có kho model")
        with self._reload_lock:
            self._state = self._load_state(version)

    def dong_bo(self):
        """Process KHÁC (server.py) đổi version đang chạy (admin activate / rollback) -> nạp version đó, trả True khi vừa
        đổi. demo_web.py / main.py gọi trước mỗi lượt đoán: chỉ đọc models/current.json (vài chục byte)."""
        if self.store is None or self.split_error:
            return False
        v = self.store.current()
        if v is None or v == self.version:
            return False
        try:
            self.reload(v)
        except Exception as e:  # noqa: BLE001 — luồng nhận diện không được chết: giữ version cũ, lượt sau thử lại
            print(f"[AI] không nạp được version {v}: {e}")
            return False
        print(f"[AI] đổi sang model version {v} (ngưỡng {self.threshold:g})")
        return True

    # ---------- thông tin ----------
    @property
    def version(self):
        return self._state.version

    @property
    def threshold(self):
        return self._state.threshold

    @property
    def labels(self):
        return list(self._state.labels)

    @property
    def not_dish(self):
        return self._state.not_dish

    @property
    def can_train(self):
        return self._state.W is not None

    # ---------- chạy ----------
    def features(self, x):
        """Ảnh đã tiền xử lý (n, 3, 224, 224) -> đặc trưng (n, 2048) float32. Chỉ có ở model 2 khúc."""
        st = self._state
        if st.W is None:
            raise RuntimeError(self.split_error or "chưa tách model: không tính được đặc trưng")
        return st.features(x)

    def mo_backbone(self, path):
        """Mở 1 file backbone chưa vào kho (vừa train xong, chờ kiểm) -> hàm đặc trưng. Model đang chạy không đổi."""
        s = self._make_session(path)
        ten = s.get_inputs()[0].name
        return lambda x: s.run(None, {ten: x})[0].astype(np.float32)

    def snapshot(self):
        """Gói model đang chạy (bất biến). Cần cả kết quả lẫn version / ngưỡng thì lấy gói 1 lần rồi dùng gói đó:
        admin đổi version giữa lượt đoán vẫn ra kết quả + version + ngưỡng của CÙNG 1 version."""
        return self._state

    def probs(self, x):
        """(n, 3, 224, 224) -> (xác suất (n, N), danh sách nhãn) của CÙNG một version."""
        st = self._state
        return st.probs(x), st.labels

    def predict(self, x, topk=3):
        return self._state.predict(x, topk)


def make_classifier():
    """Classifier của service: kho version ở config.AI_DATA_DIR, lần đầu tự tạo v1 từ model/ (đã tách)."""
    import config
    from model_store import ModelStore

    val_top1 = None
    try:  # số val của rn50_strong ghi trong model_info.json (87.28 -> 0.8728), để v1 có số so sánh
        val_top1 = json.loads((config.MODEL_DIR / "model_info.json").read_text(encoding="utf-8"))["val_top1"] / 100
    except (OSError, KeyError, ValueError):
        pass
    return Classifier(config.MODEL_DIR, ModelStore(config.AI_DATA_DIR), config.CONF_THRESHOLD, val_top1)
