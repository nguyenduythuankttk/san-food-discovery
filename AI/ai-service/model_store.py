"""Kho version model (snapshot) để admin train thêm món và quay lại bản cũ.

<AI_DATA_DIR>/models/
  backbones/<sha256 12 ký tự>.onnx   backbone dùng chung giữa các version (chỉ có bản mới khi train sâu B/C)
  v1/ head.npz labels.json metrics.json manifest.json
  v2/ ...
  current.json                       {"version": 2}  (không dùng symlink: Windows cần quyền admin mới tạo được)
  history.jsonl                      nhật ký đổi version: lúc nào, version nào, lý do

- head.npz: lớp cuối W (N×2048), b (N) float32. Chỉ đúng với ĐÚNG backbone ghi trong manifest.json.
- labels.json: [{"index": 0, "label": "banh_beo", "food_id": null}, ...]  (label = mã món của labels_map.to_dish_code)
- metrics.json: số đo trên val + "threshold" (ngưỡng của version, M2 tính lại mỗi version).
- Đặc trưng tính sẵn (base/base_features.npz, samples/<món>/feats.npz) chỉ đúng với backbone đã tính ra nó. Backbone gốc dùng
  tên trên; backbone train lại có bộ file riêng "-<hash>" (duoi_dac_trung), nên quay lại bản cũ vẫn train nhanh được.
- manifest.json: backbone, source (factory | system | kaggle), job_id, created_at, base_features, ảnh đã dùng, tham số train.
- v1 = bản gốc nhà máy (food30.onnx đã tách), tự tạo lần chạy đầu khi models/ trống. KHÔNG cho xoá v1.

File này không cần thư viện ngoài numpy (không cần onnx / onnxruntime) để test chạy được trên CI.
"""
import contextlib
import hashlib
import json
import os
import re
import shutil
import threading
import time
import uuid
from datetime import datetime, timezone
from pathlib import Path

import numpy as np

from labels_map import to_dish_code
from model_split import BACKBONE_FILE, HEAD_FILE

_VDIR = re.compile(r"^v(\d+)$")


class StoreError(Exception):
    """Lỗi kho model, câu đã đủ rõ để in cho người chạy service."""


def now_iso():
    return datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds")


def sha256_12(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()[:12]


def thu_lai(fn, lan=50, cho=0.02):
    """Chạy fn(), gặp PermissionError thì thử lại (tối đa ~1 giây).
    Vì sao: trên Windows, lúc 1 luồng os.replace đè file thì luồng khác MỞ file đó (đọc) bị từ chối, và ngược lại
    đang có luồng đọc thì os.replace bị từ chối (WinError 5 / Errno 13). Cả 2 phía chỉ giữ file vài mili giây."""
    for i in range(lan):
        try:
            return fn()
        except PermissionError:
            if i == lan - 1:
                raise
            time.sleep(cho)


def thay_file(tmp, dst):
    """os.replace (đổi tên đè, nguyên tử) có thử lại khi Windows đang khoá file (thu_lai)."""
    thu_lai(lambda: os.replace(tmp, dst))


def file_tam(path, suffix=".tmp"):
    """Tên file tạm RIÊNG cho mỗi lần ghi (pid + luồng + số ngẫu nhiên): 2 luồng ghi cùng lúc không dùng chung 1 file
    tạm, và không mở lại file tạm cũ có thể còn bị khoá (vd phần mềm diệt virus đang quét)."""
    path = Path(path)
    return path.with_name(f".{path.stem}.{os.getpid()}.{threading.get_ident()}.{uuid.uuid4().hex[:8]}{suffix}")


def doc_text(path):
    return thu_lai(lambda: Path(path).read_text(encoding="utf-8"))


def doc_npz(path):
    """np.load(...) -> dict mảng (đọc hết rồi đóng file ngay, có thử lại như doc_text)."""
    def _doc():
        with np.load(path) as z:
            return {k: z[k] for k in z.files}
    return thu_lai(_doc)


def write_json(path, obj):
    """Ghi file JSON kiểu "ghi tạm rồi đổi tên": service tắt giữa chừng cũng không để lại file nửa vời."""
    path = Path(path)
    tmp = file_tam(path)
    tmp.write_text(json.dumps(obj, ensure_ascii=False, indent=2), encoding="utf-8")
    thay_file(tmp, path)


def read_json(path):
    return json.loads(doc_text(path))


class ModelStore:
    def __init__(self, data_dir):
        self.root = Path(data_dir) / "models"
        self.backbones = self.root / "backbones"
        self._lock = threading.Lock()  # ghi current.json / tạo version: 1 việc một lúc

    # ---------- đọc ----------
    def version_numbers(self):
        if not self.root.is_dir():
            return []
        return sorted(int(m.group(1)) for p in self.root.iterdir() if p.is_dir() and (m := _VDIR.match(p.name)))

    def vdir(self, version):
        return self.root / f"v{int(version)}"

    def exists(self, version):
        return (self.vdir(version) / HEAD_FILE).is_file()

    def current(self):
        """Version đang chạy. current.json hỏng / trỏ version không còn thì lấy version được chọn gần nhất mà vẫn còn (nhật ký
        history.jsonl), không có nữa thì v1. Không lấy version mới nhất: bản đó có thể chưa ai đồng ý dùng."""
        try:
            v = int(read_json(self.root / "current.json")["version"])
            if self.exists(v):
                return v
        except (OSError, ValueError, KeyError, TypeError):
            pass
        da_chon = []
        with contextlib.suppress(OSError):
            for dong in thu_lai((self.root / "history.jsonl").read_bytes).splitlines():  # bytes: 1 dòng đứt giữa chữ có dấu chỉ hỏng dòng đó
                with contextlib.suppress(ValueError, KeyError, TypeError):
                    da_chon.append(int(json.loads(dong)["version"]))
        return next((v for v in [*reversed(da_chon), *self.version_numbers()] if self.exists(v)), None)

    def info(self, version):
        """manifest + metrics + labels của 1 version (không đọc head)."""
        d = self.vdir(version)
        if not self.exists(version):
            raise StoreError(f"không có version {version} ({d})")
        return {
            "version": int(version),
            "manifest": read_json(d / "manifest.json"),
            "metrics": read_json(d / "metrics.json"),
            "labels": read_json(d / "labels.json"),
        }

    def con_cua(self, version):
        """info() của các version train ra từ version này, mới nhất trước. Version hỏng thì bỏ qua."""
        out = []
        for v in reversed(self.version_numbers()):
            with contextlib.suppress(OSError, ValueError, StoreError):
                x = self.info(v)
                if x["manifest"].get("parent") == version:
                    out.append(x)
        return out

    def duoi_dac_trung(self, backbone):
        """Đuôi tên file đặc trưng của 1 backbone (hash): "" cho backbone gốc của v1, "-<hash>" cho backbone khác."""
        goc = read_json(self.vdir(1) / "manifest.json")["backbone"] if self.exists(1) else backbone
        return "" if backbone == goc else f"-{backbone}"

    def base_features(self, backbone):
        """File đặc trưng 30 món gốc tính bằng backbone đó (có thể chưa có)."""
        return self.root.parent / "base" / f"base_features{self.duoi_dac_trung(backbone)}.npz"

    def load(self, version):
        """Đủ để chạy model: (đường dẫn backbone, W, b, danh sách mã món theo index, ngưỡng, manifest)."""
        info = self.info(version)
        backbone = self.backbones / f"{info['manifest']['backbone']}.onnx"
        if not backbone.is_file():
            raise StoreError(f"version {version} cần backbone {backbone}, file không có")
        h = doc_npz(self.vdir(version) / HEAD_FILE)
        W, b = h["W"].astype(np.float32), h["b"].astype(np.float32)
        labels = [x["label"] for x in sorted(info["labels"], key=lambda x: x["index"])]
        if W.shape != (len(labels), W.shape[1]) or b.shape != (len(labels),):
            raise StoreError(f"version {version}: head {W.shape}/{b.shape} không khớp {len(labels)} nhãn")
        threshold = float(info["metrics"].get("threshold", 0.6))
        return backbone, W, b, labels, threshold, info["manifest"]

    # ---------- ghi ----------
    def set_current(self, version, reason):
        with self._lock:
            if not self.exists(version):
                raise StoreError(f"model version not found: {version}")
            write_json(self.root / "current.json", {"version": int(version)})
            with open(self.root / "history.jsonl", "a", encoding="utf-8") as f:
                f.write(json.dumps({"at": now_iso(), "version": int(version), "reason": reason}, ensure_ascii=False) + "\n")

    def add_backbone(self, onnx_path):
        """Chép backbone vào backbones/<hash>.onnx (đã có thì thôi), trả hash."""
        h = sha256_12(onnx_path)
        self.backbones.mkdir(parents=True, exist_ok=True)
        dst = self.backbones / f"{h}.onnx"
        if not dst.is_file():
            tmp = file_tam(dst)
            shutil.copyfile(onnx_path, tmp)
            thay_file(tmp, dst)
        return h

    def new_version(self, W, b, labels, metrics, manifest):
        """Ghi version mới (số kế tiếp), CHƯA kích hoạt. labels: [{"index", "label", "food_id"}]. Trả số version."""
        with self._lock:
            v = (max(self.version_numbers(), default=0)) + 1
            d = self.vdir(v)
            tmp = self.root / f".v{v}.tmp-{int(time.time() * 1000)}"
            tmp.mkdir(parents=True)
            np.savez(tmp / HEAD_FILE, W=np.asarray(W, np.float32), b=np.asarray(b, np.float32))
            write_json(tmp / "labels.json", labels)
            write_json(tmp / "metrics.json", metrics)
            write_json(tmp / "manifest.json", {**manifest, "version": v, "created_at": manifest.get("created_at") or now_iso()})
            os.replace(tmp, d)  # cả thư mục xuất hiện 1 lần: không có version nửa vời
            return v

    def delete_version(self, version):
        if int(version) == 1:
            raise StoreError("không được xoá v1 (bản gốc nhà máy)")
        if int(version) == self.current():
            raise StoreError(f"version {version} đang chạy, đổi sang version khác rồi mới xoá")
        shutil.rmtree(self.vdir(version))

    # ---------- tạo v1 lần chạy đầu ----------
    def ensure_v1(self, model_dir, threshold, val_top1=None):
        """models/ trống -> tạo v1 từ model/backbone.onnx + model/head.npz (đã tách bằng AI/tools/tach_model.py).

        Chưa tách mà máy có thư viện onnx thì tự tách food30.onnx. Trả True khi có ít nhất 1 version dùng được.
        Lỗi thiếu file -> StoreError nói rõ thiếu gì, ở đâu.
        """
        if self.current() is not None:
            return True
        model_dir = Path(model_dir)
        backbone, head = model_dir / BACKBONE_FILE, model_dir / HEAD_FILE
        if not (backbone.is_file() and head.is_file()):
            food30 = model_dir / "food30.onnx"
            if not food30.is_file():
                raise StoreError(f"thiếu {food30} (file model không có trên GitHub, chưa có bản Release: xin người phụ trách AI)")
            try:
                from model_split import tach
                tach(food30, model_dir)
            except ImportError as e:
                raise StoreError(
                    f"chưa tách model: thiếu {backbone} và {head}. Chạy 1 lần: "
                    f"pip install -r AI/tools/requirements.txt rồi python AI/tools/tach_model.py") from e
        names = read_json(model_dir / "labels.json")
        labels = [{"index": x["index"], "label": to_dish_code(x["label"]), "food_id": None}
                  for x in sorted(names, key=lambda x: x["index"])]
        with np.load(head) as h:
            W, b = h["W"], h["b"]
        h = self.add_backbone(backbone)
        metrics = {"threshold": float(threshold), "note": "bản gốc nhà máy (rn50_strong); số val đo trên Kaggle lúc train"}
        if val_top1 is not None:
            metrics["val_top1"] = float(val_top1)
        manifest = {"backbone": h, "source": "factory", "job_id": None, "base_features": None,
                    "from": "model/food30.onnx", "created_at": now_iso()}
        v = self.new_version(W, b, labels, metrics, manifest)
        self.set_current(v, "tạo v1 từ model gốc lần chạy đầu")
        return True
