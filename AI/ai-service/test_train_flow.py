"""Kiểm 1 lượt train trọn vẹn bằng dữ liệu giả, không cần model / onnx / onnxruntime: python test_train_flow.py

- Thứ tự lỗi: chưa món nào đủ ảnh -> báo thiếu ảnh (kể cả khi thiếu base_features); có món đủ ảnh mà thiếu
  base_features.npz -> câu lỗi tiếng Việt cho admin (thiếu đặc trưng 30 món gốc).
- K3 (giao việc phần 2): thêm 1 món mới bằng dữ liệu giả -> v2; activate v1 -> chỉ còn món gốc, model_version = 1.
- Train xong luôn ra version kèm báo cáo, kể cả khi kém hơn; model đang chạy chỉ đổi khi admin chọn.
- Món mới 0 ảnh được nêu tên trong câu lỗi + skipped; đổi mã món đã train -> đổi tên lớp tại chỗ (không thành 2 lớp);
  món đã train dưới MIN_ANH vẫn train, không nêu trong skipped; hết ảnh -> bỏ lớp + nêu lý do; không món nào đủ -> không
  ra version.
- Đọc / ghi file đồng thời nhiều luồng trên Windows không lỗi (lỗi test_jobs lúc đạt lúc trượt 26/11).
"""
import json
import tempfile
import threading
import time
from pathlib import Path

import cv2
import numpy as np

import config
import train_flow
from classifier import Classifier
from model_store import ModelStore, read_json, write_json
from sample_store import SampleStore
from train_flow import THIEU_BASE, JobFailed

D = 16
GOC = ["Banh beo", "Bun bo Hue", "Pho"]  # 3 "món gốc" thay cho 30 món


class Cfg:  # config thật, chỉ hạ số ảnh tối thiểu cho dữ liệu giả nhỏ
    pass


for k in dir(config):
    if k.isupper():
        setattr(Cfg, k, getattr(config, k))
Cfg.MIN_ANH, Cfg.MIN_NHOM, Cfg.MIN_VAL, Cfg.MIN_TEST, Cfg.MIN_NHOM_TRAIN = 20, 5, 4, 4, 3


class FakeSession:
    """Backbone giả: "ảnh" đầu vào đã là đặc trưng."""
    def __init__(self, path):
        pass

    def get_inputs(self):
        return [type("I", (), {"name": "input"})()]

    def run(self, _, feed):
        return [feed["input"]]


def featurize(bgrs):
    """Đặc trưng giả của ảnh: màu trung bình 4×4 ô (16 số, chỉ dùng kênh xanh lá), cùng thang với base giả."""
    return np.array([cv2.resize(b[:, :, 1], (4, 4), interpolation=cv2.INTER_AREA).astype(np.float32).ravel() / 25
                     for b in bgrs], np.float32)


def anh(rng, k, ban_co=False):
    """Ảnh món mới: kênh xanh lá là 4×4 ô màu ngẫu nhiên phóng to (mỗi ảnh khác hẳn nhau, không gần trùng);
    đặc trưng trải đều 16 số, khác các cụm món gốc (mỗi cụm chỉ sáng 5 số).
    ban_co=True: món mới thứ 2, chỉ các ô kiểu bàn cờ sáng (8 số, 8 số còn lại = 0) -> khác món thứ nhất."""
    o = rng.integers(60, 255, (4, 4), dtype=np.uint8)
    if ban_co:
        o = o * (np.indices((4, 4)).sum(0) % 2 == 0).astype(np.uint8)
    img = np.zeros((64, 64, 3), np.uint8)
    img[:, :, 1] = cv2.resize(o, (64, 64), interpolation=cv2.INTER_NEAREST)
    return cv2.imencode(".png", img)[1].tobytes()


def setup(tmp):
    """model/ (v1 3 món gốc) + kho + classifier + base giả (cụm quanh từng hàng W)."""
    rng = np.random.default_rng(0)
    centers = np.zeros((3, D), np.float32)
    for k in range(3):
        centers[k, k * 5:(k + 1) * 5] = 4.0
    md = Path(tmp) / "model"
    md.mkdir()
    (md / "labels.json").write_text(json.dumps([{"index": i, "label": n} for i, n in enumerate(GOC)]), encoding="utf-8")
    (md / "backbone.onnx").write_bytes(b"gia")
    np.savez(md / "head.npz", W=centers, b=np.zeros(3, np.float32))
    models = ModelStore(Path(tmp) / "data")
    clf = Classifier(md, models, threshold=0.6, session_factory=FakeSession)

    def cum(n):
        X = np.concatenate([np.maximum(0, c + rng.normal(0, 0.3, (n, D))) for c in centers]).astype(np.float16)
        return X, np.repeat(np.arange(3), n).astype(np.int16)
    Xt, yt = cum(30)
    Xv, yv = cum(12)
    base = Path(tmp) / "data" / "base" / "base_features.npz"
    return clf, models, base, (Xt, yt, Xv, yv), rng


def ghi_base(base, arrays, labels=GOC):
    Xt, yt, Xv, yv = arrays
    base.parent.mkdir(parents=True, exist_ok=True)
    np.savez(base, X_train=Xt, y_train=yt, X_val=Xv, y_val=yv, labels=np.array(labels))


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        clf, models, base, arrays, rng = setup(tmp)
        samples = SampleStore(Path(tmp) / "data", Cfg, lambda: ("", featurize))

        def activate(v, reason):
            clf.reload(v)
            models.set_current(v, reason)

        def chay(job_id, foods, dung=True, **kw):
            """1 lượt train. dung: rồi admin bấm "Dùng bản này"."""
            truoc = clf.version
            out = train_flow.run(job_id, foods, clf, models, samples, base, Cfg, log=lambda s: None, **kw)
            assert clf.version == models.current() == truoc, "train xong không được tự đổi model đang chạy"
            assert read_json(models.vdir(out["version"]) / "bao_cao.json")["parent"] == truoc
            if dung:
                activate(out["version"], "admin")
            return out

        foods = [{"food_id": 31, "label": "tau_hu"}]

        # 1) chưa có ảnh nào, cũng chưa có base_features -> báo thiếu ẢNH (không phải thiếu base), nêu tên món mới
        #    (Go gửi cả món gốc "Pho": món gốc không có ảnh thêm thì không nêu)
        try:
            chay(1, [{"food_id": 3, "label": "Pho"}] + foods)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert str(e) == "Không có món nào đủ ảnh để train (tau_hu: có 0 ảnh (cần ≥ 20)).", e
            assert e.skipped == [{"food_id": 31, "label": "tau_hu", "images": 0, "groups": 0,
                                  "reason": "có 0 ảnh (cần ≥ 20)"}], e.skipped
        try:
            chay(1, [{"food_id": 31, "label": "tau_hu", "name": "Tàu hũ"}])
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert "(Tàu hũ: có 0 ảnh (cần ≥ 20))" in str(e), e

        # 2) có ảnh nhưng chưa đủ (5 ảnh, 1 nhóm), thiếu base -> vẫn báo thiếu ảnh, kèm skipped
        samples.add(31, [anh(rng, i) for i in range(5)], group="video-0", source="video", label="tau_hu")
        try:
            chay(2, foods)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert str(e).startswith("Không có món nào đủ ảnh để train") and "cần ≥ 20" in str(e), e
            assert e.skipped and e.skipped[0]["food_id"] == 31 and e.skipped[0]["images"] == 5, e.skipped
            assert "(tau_hu: " in str(e), e  # Go không gửi "name" -> dùng mã món như cũ
        # 2b) Go gửi kèm "name" (tên tiếng Việt từ foods.name) -> câu lỗi dùng tên đó
        try:
            chay(2, [{"food_id": 31, "label": "tau_hu", "name": "Tàu hũ"}])
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert "(Tàu hũ: " in str(e) and "tau_hu" not in str(e), e

        # 3) đủ ảnh (5 nhóm), THIẾU base_features -> câu lỗi rõ cho admin, version giữ nguyên
        for g in range(1, 5):
            samples.add(31, [anh(rng, 10 * g + i) for i in range(6)], group=f"video-{g}", source="video")
        assert samples.ready(31)[0], samples.ready(31)
        try:
            chay(3, foods)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert str(e) == THIEU_BASE and "base_features.npz" in str(e), e
        assert clf.version == 1 and models.version_numbers() == [1]

        # 4) base không khớp 30 món gốc -> lỗi, không train
        ghi_base(base, arrays, labels=["Banh beo", "Bun bo Hue", "Mon la"])
        try:
            chay(4, foods)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert "không khớp" in str(e), e

        # 5) K3: đủ ảnh + base đúng -> v2 có món mới, admin chọn thì chạy; rollback v1 -> chỉ còn món gốc
        ghi_base(base, arrays)
        out = chay(5, foods, dung=False)
        assert out["version"] == 2, out
        # chưa dùng v2 mà bấm train lần nữa: không train lại y hệt, chỉ chỗ xem báo cáo
        try:
            chay(5, foods)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert "v2 đã học đúng bộ ảnh này" in str(e) and "báo cáo" in str(e), e
        assert models.version_numbers() == [1, 2]
        activate(2, "admin")
        moi = read_json(models.vdir(2) / "metrics.json")["train"]["history"]
        assert moi[0] == [0, None, 1.0, 1.0] and [r[0] for r in moi] == list(range(len(moi))), moi
        assert out["metrics"]["foods"][0]["label"] == "tau_hu" and out["metrics"]["foods"][0]["food_id"] == 31, out
        assert clf.labels == ["banh_beo", "bun_bo_hue", "pho", "tau_hu"], clf.labels
        x_moi = featurize([cv2.imdecode(np.frombuffer(anh(rng, 99), np.uint8), cv2.IMREAD_COLOR)])
        assert clf.predict(x_moi, 1)[0][0] == "tau_hu", clf.predict(x_moi, 3)
        man = models.info(2)["manifest"]
        cach = man["params"]  # trang báo cáo hiện cho người kỹ thuật
        assert cach["optimizer"].startswith("Adam,") and "lật ngang" in cach["augment"] and "tỉ lệ nghịch" in cach["balance"], cach
        assert man["source"] == "system" and man["job_id"] == 5 and man["parent"] == 1 and "31" in man["samples"]
        assert all(r["split"] for r in samples.index(31)), "tập ảnh đã dùng phải được khoá"
        activate(1, "rollback")
        assert clf.version == 1 and clf.threshold == 0.6 and "tau_hu" not in clf.labels
        assert clf.predict(x_moi, 1)[0][0] in ("banh_beo", "bun_bo_hue", "pho")
        activate(2, "bật lại")
        # GET /models trả mã 30 món gốc (ở đây 3 món gốc giả) để web chỉ cho thêm ảnh món mới; món mới không nằm trong đó
        from train_api import TrainAPI
        m = TrainAPI(clf, samples, None, activate).models()
        assert m["base_labels"] == ["banh_beo", "bun_bo_hue", "pho"] and m["current"] == 2, m
        assert clf.version == 2

        def lop(v):
            return [(x["label"], x["food_id"]) for x in sorted(models.info(v)["labels"], key=lambda x: x["index"])]
        goc3 = [("banh_beo", None), ("bun_bo_hue", None), ("pho", None)]

        # 6) admin đổi mã món đã train (tau_hu -> "Dau hu"): đổi tên lớp TẠI CHỖ, 1 food_id chỉ 1 lớp; món đổi tên là món cũ,
        #    không phải món mới
        out = chay(6, [{"food_id": 31, "label": "Dau hu", "name": "Đậu hũ"}])
        assert out["version"] == 3 and out["skipped"] == [], out
        # món học lại (không phải món mới) vẫn có điểm trên ảnh kiểm tra (trước đây bảng version hiện "–")
        assert [(f["label"], f["food_id"]) for f in out["metrics"]["foods"]] == [("dau_hu", 31)] and out["metrics"]["foods"][0]["top1"] is not None, out
        assert lop(3) == goc3 + [("dau_hu", 31)] and clf.labels[-1] == "dau_hu", lop(3)
        assert clf.predict(x_moi, 1)[0][0] == "dau_hu"
        assert "dau_hu" in [r["label"] for r in models.info(3)["metrics"]["old_foods"]]

        # 7) món đã train tụt dưới MIN_ANH (còn ảnh train + val) + 1 món mới đủ ảnh: món cũ vẫn train, KHÔNG nêu trong skipped
        train_groups = sorted({r["group"] for r in samples.index(31) if r["split"] == "train"})
        for r in [r for r in samples.index(31) if r["group"] in train_groups[:2]]:
            samples.delete(31, r["sha1"])
        assert not samples.ready(31)[0] and samples.summary(31)["count"] < Cfg.MIN_ANH
        for g in range(5):
            samples.add(32, [anh(rng, 0, ban_co=True) for _ in range(6)], group=f"flan-{g}", source="video", label="banh_flan")
        assert samples.ready(32)[0], samples.ready(32)
        foods2 = [{"food_id": 31, "label": "dau_hu", "name": "Đậu hũ"}, {"food_id": 32, "label": "banh_flan", "name": "Bánh flan"}]
        out = chay(7, foods2)
        assert out["version"] == 4 and out["skipped"] == [], out
        assert lop(4) == goc3 + [("dau_hu", 31), ("banh_flan", 32)], lop(4)
        assert [f["label"] for f in out["metrics"]["foods"]] == ["banh_flan", "dau_hu"], out  # món mới trước, món học lại sau
        assert set(models.info(4)["manifest"]["samples"]) == {"31", "32"}  # ảnh món 31 được dùng để train thật

        # 8) không món Go gửi nào đủ ảnh (món đã train cũng không) -> lỗi, nêu từng món, KHÔNG ra version mới
        for r in samples.index(32):
            samples.delete(32, r["sha1"])
        try:
            chay(8, foods2)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert str(e).startswith("Không có món nào đủ ảnh để train (Đậu hũ: có 17 ảnh") and \
                "Bánh flan: có 0 ảnh (cần ≥ 20))." in str(e), e
            assert [s["food_id"] for s in e.skipped] == [31, 32], e.skipped
        assert models.version_numbers() == [1, 2, 3, 4] and clf.version == 4

        # 9) món đã train bị xoá hết ảnh: bỏ lớp khỏi version mới (W, b, labels khớp nhau) + nêu lý do trong skipped
        for g in range(2):
            samples.add(31, [anh(rng, 0) for _ in range(6)], group=f"them-{g}", source="video")
        assert samples.ready(31)[0], samples.ready(31)
        out = chay(9, foods2)
        assert out["version"] == 5 and lop(5) == goc3 + [("dau_hu", 31)], lop(5)
        assert out["skipped"] == [{"food_id": 32, "label": "banh_flan", "images": 0, "groups": 0,
                                   "reason": "không còn ảnh huấn luyện, bỏ khỏi version mới"}], out["skipped"]
        assert clf.labels == ["banh_beo", "bun_bo_hue", "pho", "dau_hu"] and clf.predict(x_moi, 1)[0][0] == "dau_hu"

        # 9b) không có gì mới (cùng ảnh, cùng mã món) + món mới yêu cầu bị bỏ qua vì 1 nhóm (Gà nướng 27/11):
        #     KHÔNG ra version thừa, câu báo nêu món bị bỏ qua và lý do
        samples.add(33, [anh(rng, 7 * i) for i in range(25)], group="anh-1-lan-chon", source="folder", label="ga_nuong")
        foods3 = foods2 + [{"food_id": 33, "label": "ga_nuong", "name": "Gà nướng"}]
        try:
            chay(10, foods3)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert str(e).startswith("Không có món mới hay ảnh mới nào để train nên không tạo version (vẫn dùng v5). Bỏ qua: ")                 and "Gà nướng: có 1 nhóm ảnh" in str(e), e
            assert 33 in [x["food_id"] for x in e.skipped], e.skipped
        assert models.version_numbers() == [1, 2, 3, 4, 5] and clf.version == 5
        # thêm ảnh cho món đã train -> có thay đổi -> ra version mới
        samples.add(31, [anh(rng, 3) for _ in range(6)], group="them-2", source="video")
        out = chay(11, foods2)
        assert out["version"] == 6, out

        # 9c) ảnh thêm cho món GỐC: lượt nhanh không học (chỉ đổi lớp cuối), phải nói rõ là cần lượt train toàn bộ ảnh
        samples.add(3, [anh(rng, 5) for _ in range(6)], group="kiosk-1", source="kiosk", label="pho")
        samples.add(31, [anh(rng, 3) for _ in range(6)], group="them-3", source="video")
        out = chay(12, foods2 + [{"food_id": 3, "label": "pho", "name": "Phở"}])
        bo_qua = {s["food_id"]: s for s in out["skipped"]}
        assert out["version"] == 7 and (bo_qua[3]["images"], bo_qua[3]["groups"]) == (6, 1), out
        assert "món gốc" in bo_qua[3]["reason"] and "toàn bộ ảnh" in bo_qua[3]["reason"], bo_qua[3]

        # 9d) admin tick "Không phải món ăn" cho nhóm đã train: là thay đổi (ra version mới dù không có ảnh mới), nhãn mang dấu
        #     để camera không chốt. Bấm lần nữa thì không còn gì mới; bỏ tick thì mất dấu
        nhom = [{"food_id": 31, "label": "dau_hu", "name": "Đậu hũ", "not_dish": True}]
        out = chay(13, nhom)
        assert out["version"] == 8 and models.info(8)["labels"][3] == {"index": 3, "label": "dau_hu", "food_id": 31, "not_dish": True}
        assert clf.not_dish == {"dau_hu"} and clf.predict(x_moi, 1)[0][0] == "dau_hu"  # vẫn học và nhận ra nhóm này
        try:
            chay(14, nhom)
            raise AssertionError("phải lỗi")
        except JobFailed as e:
            assert str(e).startswith("Không có món mới hay ảnh mới nào để train"), e
        out = chay(15, foods2)
        assert out["version"] == 9 and not clf.not_dish and not any("not_dish" in x for x in models.info(9)["labels"])

        # 9e) train ra bản kém hẳn (lớp cuối bị xáo): vẫn ra version và báo cáo nói rõ kém bao nhiêu, model đang chạy giữ nguyên
        def fit_hong(*a, **k):
            W, b, info = train_flow.train_head.fit(*a, **k)
            return np.roll(W, 1, 0), np.roll(b, 1), info
        samples.add(31, [anh(rng, 3) for _ in range(6)], group="them-4", source="video")
        out = chay(16, foods2, dung=False, fit=fit_hong)
        bc = read_json(models.vdir(10) / "bao_cao.json")
        assert out["version"] == 10 and clf.version == 9 and bc["changes"]["broken"] > 30 > bc["changes"]["fixed"], bc["changes"]
        assert out["metrics"]["base_top1"] < 0.5 < out["metrics"]["base_top1_before"], out["metrics"]

        # 10) đọc / ghi cùng 1 file JSON từ nhiều luồng (Windows: os.replace đè lúc luồng khác đang mở đọc)
        p = Path(tmp) / "data" / "tranh_chap.json"
        write_json(p, {"n": 0})
        loi = []

        def ghi():
            for i in range(150):
                try:
                    write_json(p, {"n": i})
                except Exception as e:  # noqa: BLE001
                    loi.append(e)

        def doc():
            for _ in range(300):
                try:
                    read_json(p)
                except Exception as e:  # noqa: BLE001
                    loi.append(e)

        ts = [threading.Thread(target=f) for f in (ghi, ghi, doc, doc, doc)]
        for t in ts:
            t.start()
        for t in ts:
            t.join()
        assert not loi, loi[:3]
        assert not list(p.parent.glob(".tranh_chap*")), "còn file tạm sót lại"
    # ---------- server.make_train_api: nút train nhanh gọi đúng hàm, đúng file đặc trưng của backbone đang chạy ----------
    with tempfile.TemporaryDirectory() as tmp:
        import server
        import train_kaggle
        clf, models, base, arrays, rng = setup(tmp)
        config.AI_DATA_DIR = Path(tmp) / "data"
        da_goi, that = [], train_flow.run
        train_flow.run = train_flow_gia = lambda *a, **k: da_goi.append(a) or {"version": 1, "skipped": [], "metrics": None}
        api = server.make_train_api(clf, lambda bgr: featurize([bgr]))
        api.jobs.start(1, [])
        while api.jobs.busy():
            time.sleep(0.01)
        train_flow.run = that
        assert api.jobs.get(1)["status"] == "Done", api.jobs.get(1)
        assert da_goi[0][5] == base, da_goi[0][5]
        # nút train toàn bộ ảnh
        that, train_kaggle.run = train_kaggle.run, train_flow_gia
        assert api.jobs.start(2, [], "full")["mode"] == "full"
        while api.jobs.busy():
            time.sleep(0.01)
        train_kaggle.run = that
        assert api.jobs.get(2)["status"] == "Done", api.jobs.get(2)
        assert da_goi[1][:2] == (2, []) and da_goi[1][2].job["job_id"] == 2 and da_goi[1][3] is clf, da_goi[1]
    print("test_train_flow: đạt (thứ tự lỗi, thiếu base_features, K3 rollback, đổi mã món, giữ / bỏ lớp cũ, đọc / ghi đồng thời)")
