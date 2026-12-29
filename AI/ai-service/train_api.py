"""Route train thêm món của AI service (Go gọi sau khi kiểm quyền admin, chuyển nguyên JSON cho web).

Hợp đồng: docs/huong-dan-noi-endpoint-retrain.txt mục 1–3 ("name" của món do Go điền từ bảng foods).
  GET    /models                         {"current", "versions": [...] mới nhất trước, "base_labels": [30 mã món gốc]}
  POST   /models/<v>/activate            {"current": v} | 404 {"error": "model version not found"}
  GET    /models/<v>/report              báo cáo số liệu của version đó (bao_cao.py) + "ms_per_image": mili giây nhận 1 ảnh trên máy này
                                         | 404 "model version not found" | 404 "model report not available" (kho thiếu dữ liệu)
  GET    /samples/<food_id>              {"food_id", "count", "groups", "min_images", "min_groups", "ready", "reason", "samples"}
                                         ready / reason (tiếng Việt, null khi đủ): cùng cách kiểm với lượt train
  POST   /samples/<food_id>[?group=&source=]  multipart, field "image" lặp 1..20 lần -> {"added", "duplicate", "near_duplicate", "count", "groups"}
  GET    /samples/<food_id>/<sha1>.jpg   ảnh 320px
  DELETE /samples/<food_id>/<sha1>       204
  POST   /train                          {"job_id", "foods": [{"food_id", "label"}], "mode"?: "head" (nhanh, mặc định) | "full"
                                          (toàn bộ ảnh, trên Kaggle: train_kaggle.py), "expires_at"?: unix giây}
                                         -> 201 job | 409 "training already running" | 410 "train request expired"
                                         Cùng job_id và cùng expires_at = lệnh gửi lặp: trả lượt đã có. Khác expires_at = lượt
                                         khác trùng số (cơ sở dữ liệu của Go làm lại từ đầu): train bình thường (jobs.py)
  GET    /train/<job_id>                 1 lượt | 404 "training job not found"
  POST   /train/<job_id>/cancel          yêu cầu dừng, trả lượt đó (đã xong thì giữ nguyên) | 404 "training job not found"

Các route này xoá ảnh / đổi model: server.py đòi khoá AI_INTERNAL_KEY, chưa đặt khoá thì chỉ máy này gọi được. Khoá chỉ
chứng minh người gọi là Go; quyền admin do Go kiểm, nên mọi truy cập từ web phải đi qua Go, không mở cổng AI ra ngoài.
"""
import json
import re
import time
from email.parser import BytesParser
from urllib.parse import parse_qs, urlsplit

import numpy as np

import bao_cao
from jobs import Busy

MAX_SAMPLE_BODY = 9 << 20  # Go giới hạn 8 MB (http.MaxBytesReader), chừa thêm cho header multipart
MAX_SAMPLE_FILES = 20


def read_images(content_type, body):
    """Mọi part tên "image" của multipart/form-data -> list bytes."""
    if not content_type.startswith("multipart/form-data"):
        return None
    msg = BytesParser().parsebytes(b"Content-Type: " + content_type.encode() + b"\r\n\r\n" + body)
    if not msg.is_multipart():
        return None
    return [p.get_payload(decode=True) or b"" for p in msg.get_payload()
            if p.get_param("name", header="content-disposition") == "image"]


class TrainAPI:
    def __init__(self, clf, samples, jobs, activate, prep=None):
        self.clf, self.samples, self.jobs, self.activate, self.prep = clf, samples, jobs, activate, prep

    # ---------- GET /models ----------
    def models(self):
        store = self.clf.store
        versions = []
        for v in reversed(store.version_numbers()):
            try:
                info = store.info(v)
            except Exception:  # version hỏng: bỏ qua, không làm hỏng cả danh sách
                continue
            man, met = info["manifest"], info["metrics"]
            top = {f["label"]: f for f in met.get("foods", [])}
            foods = [{"food_id": x["food_id"], "label": x["label"], "top1": top.get(x["label"], {}).get("top1"),
                      "test_images": top.get(x["label"], {}).get("test_images")}
                     for x in info["labels"] if x.get("food_id") is not None]
            versions.append({"version": v, "created_at": man.get("created_at"), "source": man.get("source"),
                             "job_id": man.get("job_id"), "base_top1": met.get("base_top1", met.get("val_top1")),
                             "threshold": met.get("threshold"), "foods": foods})
        # 30 món gốc = nhãn không có food_id của bản nhà máy (v1): web dùng để chỉ cho thêm ảnh món mới
        try:
            base = sorted(x["label"] for x in store.info(1 if store.exists(1) else self.clf.version)["labels"]
                          if x.get("food_id") is None)
        except Exception:  # thiếu v1 / version hỏng: web quay về hiện mọi món
            base = []
        return {"current": self.clf.version, "versions": versions, "base_labels": base}

    # ---------- GET /models/<v>/report ----------
    def toc_do(self):
        """Mili giây nhận 1 ảnh trên máy này (cả tiền xử lý), lần nhanh nhất trong 5 lần. Mọi version cùng kiến trúc nên đo bằng
        version đang chạy."""
        anh, lan = np.zeros((self.samples.cfg.ANH_CANH_NGAN, self.samples.cfg.ANH_CANH_NGAN, 3), np.uint8), []
        for _ in range(5):
            t = time.perf_counter()
            self.clf.probs(self.prep(anh))
            lan.append(time.perf_counter() - t)
        return round(min(lan) * 1000, 1)

    # ---------- định tuyến ----------
    def handle(self, method, raw_path, headers, read_body):
        """Trả (mã HTTP, đối tượng JSON | (bytes, content-type) | None) hoặc None nếu không phải route của file này."""
        u = urlsplit(raw_path)
        path, q = u.path.rstrip("/"), parse_qs(u.query)
        if not re.match(r"^/(models|samples|train)(/|$)", path):
            return None
        if not self.clf.can_train:
            return 503, {"error": "model not split: run AI/tools/tach_model.py"}

        if method == "GET" and path == "/models":
            return 200, self.models()
        m = re.fullmatch(r"/models/(\d+)/activate", path)
        if m and method == "POST":
            v = int(m.group(1))
            if not self.clf.store.exists(v):
                return 404, {"error": "model version not found"}
            if self.jobs.busy():
                return 409, {"error": "training already running"}
            self.activate(v, "admin chọn version (rollback / đổi version)")
            return 200, {"current": v}

        m = re.fullmatch(r"/models/(\d+)/report", path)
        if m and method == "GET":
            v = int(m.group(1))
            if not self.clf.store.exists(v):
                return 404, {"error": "model version not found"}
            try:
                return 200, {**bao_cao.lay(self.clf.store, self.samples, self.samples.cfg, v), "ms_per_image": self.toc_do()}
            except bao_cao.ThieuSoLieu as e:
                print(f"[AI] chưa lập được báo cáo của version {v}: {e}")
                return 404, {"error": "model report not available"}

        m = re.fullmatch(r"/samples/(\d+)", path)
        if m:
            fid = int(m.group(1))
            if method == "GET":
                return 200, self.samples.summary(fid)
            if method == "POST":
                body = read_body(MAX_SAMPLE_BODY)
                if body is None:
                    return 413, {"error": "request too large (max 8MB)"}
                images = read_images(headers.get("Content-Type", ""), body)
                if not images:
                    return 400, {"error": "image required"}
                if len(images) > MAX_SAMPLE_FILES:
                    return 400, {"error": f"too many images (max {MAX_SAMPLE_FILES})"}
                group = (q.get("group") or [None])[0]
                source = (q.get("source") or ["video" if group else "folder"])[0]
                if source not in ("folder", "video", "kiosk", "scan", "cli"):
                    return 400, {"error": "invalid source"}
                label = (q.get("label") or [None])[0]
                r = self.samples.add(fid, images, group=group, source=source, label=label)
                return 200, {k: r[k] for k in ("added", "duplicate", "near_duplicate", "invalid", "count", "groups")}
        m = re.fullmatch(r"/samples/(\d+)/([0-9a-f]{40})(\.jpg)?", path)
        if m:
            fid, sha1, jpg = int(m.group(1)), m.group(2), m.group(3)
            if method == "GET" and jpg:
                p = self.samples.image_path(fid, sha1)
                return (200, (p.read_bytes(), "image/jpeg")) if p else (404, {"error": "sample not found"})
            if method == "DELETE" and not jpg:
                return (204, None) if self.samples.delete(fid, sha1) else (404, {"error": "sample not found"})

        if path == "/train" and method == "POST":
            body = read_body(1 << 20)
            try:
                req = json.loads(body or b"{}")
                job_id, foods = int(req["job_id"]), list(req.get("foods") or [])
                mode = req.get("mode", "head")
                han = None if req.get("expires_at") is None else float(req["expires_at"])
            except (ValueError, KeyError, TypeError):
                return 400, {"error": "malformed request"}
            # Go gửi hạn chót (unix giây). Từ chối lệnh chưa được nhận trước hạn; Go giữ lịch sử để đối soát:
            # chạy tiếp sẽ ra lượt (có khi version mới) ngoài lịch sử Go (SV-TRAIN-017). Lệnh không có hạn (CLI) vẫn nhận.
            if han is not None and time.time() > han:
                return 410, {"error": "train request expired"}
            try:
                return 201, self.jobs.start(job_id, foods, mode, han)
            except Busy:
                return 409, {"error": "training already running"}
            except ValueError as e:
                return 400, {"error": str(e)}
        m = re.fullmatch(r"/train/(\d+)(/cancel)?", path)
        if m and method == ("POST" if m.group(2) else "GET"):
            j = (self.jobs.cancel if m.group(2) else self.jobs.get)(int(m.group(1)))
            return (200, j) if j else (404, {"error": "training job not found"})
        return 404, {"error": "not found"}


def featurizer(features, prep):
    """featurize(list BGR) -> (n, 2048) từ hàm đặc trưng của 1 backbone. Từng lô 32 ảnh: vài trăm ảnh 1 lần thì tốn cả GB RAM."""
    return lambda bgrs: np.concatenate([features(np.concatenate([prep(b) for b in bgrs[i:i + 32]])) for i in range(0, len(bgrs), 32)])


def dang_chay(clf, prep):
    """Cho SampleStore: () -> (đuôi file đặc trưng, featurize) của version ĐANG chạy, lấy từ cùng 1 gói model: admin đổi version
    giữa lượt thêm ảnh cũng không ghi đặc trưng của backbone này vào file của backbone kia."""
    def lay():
        st = clf.snapshot()
        return clf.store.duoi_dac_trung(st.backbone), featurizer(st.features, prep)
    return lay
