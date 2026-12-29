"""Kiểm 1 lượt train toàn bộ ảnh trên Kaggle, từ lúc bấm nút tới lúc có báo cáo, bằng Kaggle giả (kaggle_gia.py):
python test_train_kaggle.py   (không cần tài khoản, mạng, GPU, PyTorch, file model)

Mọi thứ khác là thật: đóng gói, gửi, chờ, tải về, kiểm lại, ghi version, lập báo cáo, kho ảnh, kho model.
"""
import json
import os
import sys
import tempfile
import time
from pathlib import Path

import numpy as np

import train_flow
import train_kaggle
from classifier import Classifier
from jobs import DaHuy, Luot
from model_store import ModelStore, read_json, write_json
from sample_store import SampleStore
from test_train_flow import Cfg as CfgGoc
from test_train_flow import FakeSession, anh, featurize, ghi_base, setup
from train_api import dang_chay
from train_flow import JobFailed

GIA = [sys.executable, str(Path(__file__).resolve().parent / "kaggle_gia.py")]


class Phien(FakeSession):
    """Backbone giả: "ảnh" vào đã là đặc trưng; mỗi lần train lại (thêm 1 dấu + vào file) đảo ngược thứ tự các số."""
    def __init__(self, path):
        self.dao = Path(path).read_bytes().count(b"+") % 2

    def run(self, _, feed):
        return [feed["input"][:, ::-1] if self.dao else feed["input"]]


class Cfg(CfgGoc):
    KAGGLE_SO_ANH_GOC = {"train": 90, "val": 36}
    KAGGLE_HOI_LAI = KAGGLE_NGHI_GUI = 0.01
    KAGGLE_NGHE_LOG = 1.5
    HEAD_LR = 0.02  # ít ảnh giả: học nhanh hơn thì điểm kịp tăng trước khi dừng sớm (như kaggle_gia.train_gia)


def lat(bgr, sha1):
    return [bgr[:, ::-1]]


def loi(fn, *doan):
    """fn() phải báo JobFailed có đủ các đoạn chữ."""
    try:
        fn()
    except JobFailed as e:
        assert all(d in str(e) for d in doan), e
        return e
    raise AssertionError("phải lỗi")


class San:
    """1 máy chủ AI giả lập trong thư mục tạm + 1 tài khoản Kaggle giả."""

    def __init__(self, tmp):
        self.tmp = Path(tmp)
        clf, self.models, base, arrays, self.rng = setup(tmp)
        ghi_base(base, arrays)
        self.data = self.tmp / "data"
        Cfg.AI_DATA_DIR = self.data
        # v1 hay nhầm món thứ 3 (Phở) sang món khác -> train lại phải sửa được
        with np.load(self.models.vdir(1) / "head.npz") as z:
            W, b = z["W"], z["b"] + np.array([0, 0, -80], np.float32)
        np.savez(self.models.vdir(1) / "head.npz", W=W, b=b)
        Xv, yv = arrays[2].astype(np.float32), arrays[3]
        self.top1_v1 = float(((Xv @ W.T + b).argmax(1) == yv).mean())
        assert 0.5 < self.top1_v1 < 0.9, self.top1_v1
        write_json(self.models.vdir(1) / "metrics.json", {**self.models.info(1)["metrics"], "val_top1": self.top1_v1})
        self.clf = Classifier(self.tmp / "model", ModelStore(self.data), threshold=0.6, session_factory=Phien)
        self.models = self.clf.store
        self.prep = lambda bgr: featurize([bgr])
        self.samples = SampleStore(self.data, Cfg, dang_chay(self.clf, self.prep), augment=lat)
        self.kaggle = self.tmp / "kaggle"
        self.kaggle.mkdir()
        os.environ["KAGGLE_GIA"] = str(self.kaggle)
        np.savez(self.kaggle / "goc.npz", **dict(zip(("X_train", "y_train", "X_val", "y_val"), arrays)))
        self.bao = []

    def activate(self, v, ly_do):
        self.clf.reload(v)
        self.models.set_current(v, ly_do)

    def kich_ban(self, **kw):
        (self.kaggle / "kich_ban.json").write_text(json.dumps(kw), encoding="utf-8")

    def luot(self, job_id, viec=None, huy_khi=None):
        """huy_khi: admin bấm Dừng đúng lúc câu tiến độ có đoạn chữ này."""
        def luu(job):
            if job.get("progress") and (not self.bao or self.bao[-1] != job["progress"]):
                self.bao.append(job["progress"])
                if huy_khi and huy_khi in job["progress"]:
                    luot.huy()
        self.bao = []
        luot = Luot({"job_id": job_id, "viec": viec}, luu)
        return luot

    def chay(self, job_id, foods=(), luot=None, dung=True, **kw):
        """1 lượt train. dung: rồi admin bấm "Dùng bản này"."""
        truoc = self.clf.version
        out = train_kaggle.run(job_id, list(foods), luot or self.luot(job_id), self.clf, self.models, self.samples, self.prep, Cfg,
                               log=lambda s: None, lenh=GIA, **kw)
        assert self.clf.version == self.models.current() == truoc, "train xong không được tự đổi model đang chạy"
        if dung and out["version"]:
            self.activate(out["version"], "admin")
        return out

    def bao_cao(self, v):
        return read_json(self.models.vdir(v) / "bao_cao.json")

    def lenh(self):
        """Các lệnh Kaggle đã nhận từ lần hỏi trước."""
        p = self.kaggle / "nhat_ky.txt"
        out = p.read_text(encoding="utf-8").splitlines() if p.is_file() else []
        p.unlink(missing_ok=True)
        return [" ".join(x.split()[:2]) for x in out]

    def kho(self):
        """Mọi file của kho model + kho ảnh (kiểm lượt hỏng thì không ghi gì)."""
        return {str(p.relative_to(self.data)): p.read_bytes() for d in ("models", "samples", "base") for p in (self.data / d).rglob("*") if p.is_file()}

    def them(self, fid, nhom, n, label, source="video", ban_co=False):
        r = self.samples.add(fid, [anh(self.rng, 0, ban_co) for _ in range(n)], group=nhom, source=source, label=label)
        assert r["added"] == n, r


if __name__ == "__main__":
    t0 = time.monotonic()
    with tempfile.TemporaryDirectory() as tmp:
        s = San(tmp)

        # ---------- chưa có món mới: học lại 30 món gốc ----------
        out = s.chay(1, dung=False)
        assert out["version"] == 2 and out["skipped"] == [], out
        assert out["metrics"]["base_top1"] > s.top1_v1 + 0.05 and out["metrics"]["base_top1_before"] == s.top1_v1, out["metrics"]
        v2 = s.models.info(2)
        assert v2["manifest"]["source"] == "kaggle" and v2["manifest"]["job_id"] == 1 and v2["manifest"]["parent"] == 1
        h2 = v2["manifest"]["backbone"]
        assert h2 != s.models.info(1)["manifest"]["backbone"] and s.models.base_features(h2).is_file()
        assert v2["manifest"]["params"]["mode"] == "full" and v2["manifest"]["params"]["kaggle"].startswith("https://www.kaggle.com/code/ai-do/")
        cach = v2["manifest"]["params"]
        assert cach["optimizer"].startswith("AdamW") and "RandAugment" in cach["augment"] and "lặp lại" in cach["balance"], cach
        assert v2["metrics"]["val_top1"] == out["metrics"]["base_top1"] and "threshold" in v2["metrics"]
        # admin thấy được từng chặng, có cả tin từ trong lượt chạy của Kaggle
        assert any("gửi" in x for x in s.bao) and any("xếp hàng" in x for x in s.bao) and any("vòng 1/1" in x for x in s.bao), s.bao
        # gửi đúng chỗ: bộ dữ liệu + script riêng tư, có GPU, không Internet; ảnh nằm đúng gói vừa gửi
        meta = json.loads((s.kaggle / "lenh" / "kernel-metadata.json").read_text(encoding="utf-8"))
        assert meta["is_private"] is True and meta["enable_internet"] is False and meta["enable_gpu"] is True
        assert meta["machine_shape"] == "NvidiaTeslaT4" and "quandang/vietnamese-foods" in meta["dataset_sources"]
        cau_hinh = json.loads((s.kaggle / "goi" / "cau_hinh.json").read_text(encoding="utf-8"))
        assert f'MA_GOI = "{cau_hinh["ma_goi"]}"' in (s.kaggle / "lenh" / meta["code_file"]).read_text(encoding="utf-8")
        assert cau_hinh["top1_dang_chay"] == s.top1_v1 and cau_hinh["goc"] == ["banh_beo", "bun_bo_hue", "pho"]
        # dọn file nặng, giữ lại số đo để tra cứu
        con = {p.name for p in (s.data / "kaggle" / "1").rglob("*") if p.is_file()}
        assert "ket_qua.json" in con and not any(t.endswith((".onnx", ".npz")) for t in con), con

        # ---------- báo cáo so 2 bản có backbone khác nhau ----------
        bc = s.bao_cao(2)
        assert (bc["parent"], bc["source"], bc["mode"]) == (1, "kaggle", "full") and bc["images"] == {"train": 90, "val": 36, "test": 0}, bc["images"]
        so = {x["id"]: x for x in bc["sets"]}["base"]
        assert (so["before"]["top1"], so["now"]["top1"]) == tuple(round(out["metrics"][k], 6) for k in ("base_top1_before", "base_top1")), so

        # ---------- bấm lần nữa khi chưa có ảnh mới: báo ngay, không bắt chờ 2 giờ để ra bản gần như cũ ----------
        s.lenh()
        loi(lambda: s.chay(101), "v2 đã học đúng bộ ảnh này", "báo cáo")  # chưa dùng v2
        s.activate(2, "admin")
        loi(lambda: s.chay(101), "v2", "đã học đúng bộ ảnh này", "Thêm ảnh mới")
        assert s.lenh() == [], "không có gì mới thì không gọi Kaggle"

        # ---------- quay về v1 vẫn dùng đúng đặc trưng của v1, rồi trở lại v2 ----------
        x_pho = np.zeros((1, 16), np.float32)
        x_pho[0, 10:15] = 4
        assert s.clf.predict(x_pho, 1)[0][0] == "pho"
        s.activate(1, "rollback")

        # ---------- món mới + ảnh thêm món gốc + ảnh quét của khách ----------
        s.activate(2, "bật lại")
        for g in range(6):
            s.them(31, f"video-{g}", 6, "tau_hu")
        s.them(31, "scan-77", 3, "tau_hu", source="scan")
        for g in range(8):
            s.them(3, f"kiosk-{g}", 3, "pho", source="kiosk")
        s.them(3, "scan-78", 2, "pho", source="scan")
        s.them(40, "video-1", 4, "ga_nuong")
        s.them(40, "scan-79", 2, "ga_nuong", source="scan")
        foods = [{"food_id": 31, "label": "tau_hu", "name": "Tàu hũ", "not_dish": True}, {"food_id": 3, "label": "pho", "name": "Phở"},
                 {"food_id": 40, "label": "ga_nuong", "name": "Gà nướng"}]
        s.lenh()
        out = s.chay(2, foods)
        assert out["version"] == 3 and s.clf.labels == ["banh_beo", "bun_bo_hue", "pho", "tau_hu"], out
        assert s.clf.not_dish == {"tau_hu"}, "dấu không phải món ăn phải đi theo model về từ Kaggle"
        assert [x["food_id"] for x in out["skipped"]] == [40] and "có 4 ảnh (cần ≥ 20)" in out["skipped"][0]["reason"], out["skipped"]
        assert "2 ảnh quét của khách" in out["skipped"][0]["reason"], out["skipped"]
        assert [(f["food_id"], f["label"]) for f in out["metrics"]["foods"]] == [(31, "tau_hu")] and out["metrics"]["foods"][0]["top1"] >= 0.8
        x_moi = featurize([np.asarray(__import__("cv2").imdecode(np.frombuffer(anh(s.rng, 0), np.uint8), 1))])
        assert s.clf.predict(x_moi, 1)[0][0] == "tau_hu"
        lenh = s.lenh()
        assert lenh.count("datasets create") == 1 and lenh.count("datasets version") == 1, lenh  # lần 2: thay gói cũ
        # ảnh quét của khách và tập test KHÔNG rời máy chủ; ảnh thêm món gốc có phần để học, phần để chấm
        with np.load(s.kaggle / "goi" / "du_lieu.npz") as z:
            ten, tap, y = z["ten"].tolist(), z["tap"].tolist(), z["y"].tolist()
        hang = {f: {r["sha1"]: r for r in s.samples.index(f)} for f in (31, 3)}
        gui = {}
        for t, v, k in zip(ten, tap, y):
            f, sha = t.removesuffix(".jpg").split("/")
            r = hang[int(f)][sha]
            assert r["source"] != "scan" and r["split"] == ("val" if v else "train") and k == {31: 3, 3: 2}[int(f)], r
            gui.setdefault(int(f), []).append(r["group"])
        test31 = {g for g, t in s.samples.split(31).items() if t == "test"}
        assert test31 and not test31 & set(gui[31]) and len(set(gui[3])) == 8, (test31, gui)
        assert {t for g, t in s.samples.split(3).items() if g != "scan-78"} == {"train", "val"}
        assert out["metrics"]["added_base"]["images"] == sum(1 for t, v in zip(ten, tap) if t.startswith("3/") and v)
        assert set(s.models.info(3)["manifest"]["samples"]) == {"31", "3"}
        # bộ ảnh vừa học: ảnh quét của khách (không gửi đi) không tính là ảnh mới; thêm / bớt 1 ảnh hay đổi mã món thì được train
        def het(ds=foods):
            return train_kaggle.hoc_het_roi(*train_kaggle.chon_mon(ds, s.clf.version, s.models, s.samples, Cfg), s.models, s.clf.version)
        assert het()
        s.them(3, "scan-80", 1, "pho", source="scan")
        assert het() and not het([{**foods[0], "label": "tau_hu_da"}, *foods[1:]])
        s.them(3, "kiosk-8", 1, "pho", source="kiosk")
        assert not het()
        s.samples.delete(3, s.samples.index(3)[-1]["sha1"])
        assert het()
        # cùng ảnh mà đổi cách học, hoặc đổi dấu không phải món ăn: học lại là ra bản khác nên được train
        assert not het([{**foods[0], "not_dish": False}, *foods[1:]])
        cach = Cfg.KAGGLE_TRAIN
        Cfg.KAGGLE_TRAIN = {**cach, "nhan_mem": 0.2}
        assert not het()
        Cfg.KAGGLE_TRAIN = cach
        assert het()
        s.activate(1, "rollback")
        assert not het()
        s.activate(3, "bật lại")
        # đặc trưng của MỌI ảnh trong kho đã tính sẵn cho backbone mới trước khi đổi (Go chỉ chờ 15 giây lúc thêm ảnh)
        duoi = s.models.duoi_dac_trung(s.models.info(3)["manifest"]["backbone"])
        for f in (31, 3, 40):
            sha, _, aug = s.samples.feats(f, duoi)
            assert set(sha.tolist()) == {r["sha1"] for r in s.samples.index(f)} and sorted(set(aug.tolist())) == [0, 1], f

        # ---------- lượt nhanh vẫn chạy được trên backbone mới, và cả sau khi quay về backbone cũ ----------
        def nhanh(job_id):
            bb = s.clf.snapshot().backbone
            out = train_flow.run(job_id, foods[:1], s.clf, s.models, s.samples, s.models.base_features(bb), Cfg, log=lambda x: None)
            s.activate(out["version"], "admin")
            return out
        s.them(31, "video-7", 6, "tau_hu")
        out = nhanh(3)
        assert out["version"] == 4 and s.models.info(4)["manifest"]["backbone"] == s.models.info(3)["manifest"]["backbone"]
        assert out["metrics"]["foods"][0]["top1"] >= 0.8 and s.clf.predict(x_moi, 1)[0][0] == "tau_hu"
        s.activate(1, "rollback")
        out = nhanh(4)
        assert out["version"] == 5 and s.models.info(5)["manifest"]["backbone"] == s.models.info(1)["manifest"]["backbone"]
        assert s.clf.predict(x_moi, 1)[0][0] == "tau_hu" and out["metrics"]["foods"][0]["top1"] >= 0.8

    with tempfile.TemporaryDirectory() as tmp:
        s = San(tmp)
        s.them(3, "kiosk-1", 3, "pho", source="kiosk")
        truoc = s.kho()

        # ---------- kết quả đáng ngờ (không phải kém: là không tin được): không ghi gì vào kho ----------
        for i, (kieu, doan) in enumerate((("onnx_lech", ["khác lúc train"]), ("cu_lech", ["model đang dùng"]),
                                          ("thieu_file", ["thiếu", "kiem_tra.npz"]),
                                          ("loi:Kaggle không cấp GPU cho lượt này.", ["không cấp GPU"]))):
            s.kich_ban(ket_qua=kieu, trang_thai=["COMPLETE"])
            loi(lambda: s.chay(10 + i), *doan)
        # ---------- Kaggle báo lỗi / bị dừng trên trang Kaggle / chưa đăng nhập / hết giờ GPU ----------
        s.kich_ban(trang_thai=["RUNNING", "ERROR"])
        loi(lambda: s.chay(20), "allocate more memory")
        s.kich_ban(trang_thai=["CANCEL_ACKNOWLEDGED"])
        loi(lambda: s.chay(21), "dừng trên trang Kaggle")
        for kb, doan in (({"dang_nhap": False}, "kaggle auth login"), ({"gpu_con": "0.40h"}, "0.4 giờ")):
            s.kich_ban(**kb)
            s.lenh()
            loi(lambda: s.chay(22), doan)
            assert not [x for x in s.lenh() if x.startswith(("datasets", "kernels"))], "chưa chắc chạy được thì chưa gửi ảnh đi"
        # ---------- admin bấm Dừng lúc đang chờ ----------
        s.kich_ban(trang_thai=["QUEUED"])
        try:
            s.chay(23, luot=s.luot(23, huy_khi="Đang xếp hàng"))
            raise AssertionError("phải huỷ")
        except DaHuy:
            pass
        assert s.kho() == truoc and s.clf.version == 1 and s.models.version_numbers() == [1]

        # ---------- đang chờ mà AI tắt: bật lại thì nhận tiếp kết quả của đúng lượt đó, không gửi lại; mất mạng vài lần vẫn chờ ----------
        def tat_luc_cho(job_id, foods=()):
            """Gửi lượt đi rồi AI tắt ngang. Trả việc đã giao cho Kaggle, để bật lại thì nhận tiếp."""
            s.kich_ban(trang_thai=["QUEUED"])
            luot, nho = s.luot(job_id, huy_khi="Đang xếp hàng"), {}
            luot.nho = lambda viec: nho.update(viec)
            don = train_kaggle.don
            train_kaggle.don = lambda *_: None  # máy tắt ngang: không kịp dọn
            try:
                s.chay(job_id, foods, luot=luot)
            except DaHuy:
                pass
            train_kaggle.don = don
            s.lenh()
            return nho

        nho = tat_luc_cho(24)
        s.kich_ban(trang_thai=["RUNNING", "COMPLETE"], mat_mang={"kernels status": 2, "kernels output": 1})
        kh = s.data / "kaggle" / "24" / "ke_hoach.json"  # lượt gửi đi bằng bản AI cũ: kế hoạch chưa ghi nhóm không phải món ăn, cách học
        write_json(kh, {k: v for k, v in read_json(kh).items() if k not in ("not_dish", "params")})
        # ảnh bị xoá trong lúc chờ không làm hỏng lượt
        s.samples.delete(3, s.samples.index(3)[0]["sha1"])
        out = s.chay(24, luot=s.luot(24, viec=nho))
        assert out["version"] == 2 and not [x for x in s.lenh() if x.startswith("datasets") or x == "kernels push"]
        assert any("thử lại" in x for x in s.bao), s.bao

        # ---------- lên bản AI đổi cách học trong lúc chờ: version ghi cách học lúc GỬI, nên train lại theo cách mới vẫn được ----------
        s.them(3, "kiosk-2", 1, "pho", source="kiosk")
        pho = [{"food_id": 3, "label": "pho", "name": "Phở"}]
        nho, cach = tat_luc_cho(25, pho), Cfg.KAGGLE_TRAIN
        s.kich_ban(trang_thai=["COMPLETE"])
        Cfg.KAGGLE_TRAIN = {**cach, "nhan_mem": 0.2}
        v = s.chay(25, pho, luot=s.luot(25, viec=nho))["version"]
        assert s.models.info(v)["manifest"]["params"]["nhan_mem"] == cach["nhan_mem"] == 0.1, s.models.info(v)["manifest"]["params"]
        assert not train_kaggle.hoc_het_roi(*train_kaggle.chon_mon(pho, v, s.models, s.samples, Cfg), s.models, v)
        Cfg.KAGGLE_TRAIN = cach

        # ---------- món đang có trong model mà chỉ còn ảnh quét của khách: không âm thầm bỏ món đó ----------
        s.kich_ban(trang_thai=["COMPLETE"])
        for g in range(6):
            s.them(31, f"scan-{g}", 6, "tau_hu", source="scan")
        bb = s.clf.snapshot().backbone
        s.activate(train_flow.run(30, [{"food_id": 31, "label": "tau_hu"}], s.clf, s.models, s.samples, s.models.base_features(bb), Cfg,
                                  log=lambda x: None)["version"], "admin")
        assert s.clf.labels[-1] == "tau_hu"
        s.lenh()
        loi(lambda: s.chay(31, [{"food_id": 31, "label": "tau_hu", "name": "Tàu hũ"}]), "Tàu hũ", "ảnh quét của khách")
        assert not [x for x in s.lenh() if x.startswith(("datasets", "kernels"))]
        Cfg.KAGGLE_GUI_ANH_SCAN = True  # nhóm đã ghi Kaggle vào trang quyền riêng tư thì bật được
        s.chay(32, [{"food_id": 31, "label": "tau_hu", "name": "Tàu hũ"}], thu=True)
        with np.load(s.kaggle / "goi" / "du_lieu.npz") as z:
            assert any(t.startswith("31/") for t in z["ten"].tolist())
        Cfg.KAGGLE_GUI_ANH_SCAN = False

        # ---------- lượt thử (python train_kaggle.py --thu): đi hết đường, không đổi model ----------
        truoc, v = s.kho(), s.clf.version
        s.kich_ban(ket_qua="kem", trang_thai=["COMPLETE"])  # 1 vòng trên ít ảnh thì kém là bình thường, vẫn phải báo "đường chạy được"
        for r in s.samples.index(31):
            s.samples.delete(31, r["sha1"])
        truoc = s.kho()
        out = s.chay(33, thu=True)
        assert out["version"] is None and out["metrics"]["base_top1"] < 0.5 and s.kho() == truoc and s.clf.version == v, out
        t = json.loads((s.kaggle / "goi" / "cau_hinh.json").read_text(encoding="utf-8"))["train"]
        assert t["epoch"] == 1 and t["toi_da_moi_mon"] == 20, t

    with tempfile.TemporaryDirectory() as tmp:
        s = San(tmp)
        s.chay(1)
        # ---------- chỉ thêm ảnh món gốc (vd chụp từ kiosk): bộ ảnh cũ không còn gì để hơn, ảnh mới thêm thì đúng hơn hẳn -> nhận ----------
        for g in range(10):
            s.them(3, f"kiosk-{g}", 3, "pho", source="kiosk")
        out = s.chay(2, [{"food_id": 3, "label": "pho", "name": "Phở"}])
        a = out["metrics"]["added_base"]
        assert out["version"] == 3 and a["images"] == 6 and a["top1"] - a["top1_before"] >= 4 / 6, out["metrics"]
        assert out["metrics"]["base_top1"] - out["metrics"]["base_top1_before"] < 0.03, out["metrics"]
        # báo cáo tách riêng ảnh thêm của món gốc, không đếm 2 lần ảnh học
        bc = s.bao_cao(3)
        assert {x["id"]: x["n"] for x in bc["sets"]} == {"all": 42, "known": 42, "base": 36, "base_extra": 6}, bc["sets"]
        assert bc["images"] == {"train": 114, "val": 42, "test": 0} and bc["classes"][2]["images"]["train"] == 54, bc["images"]

        # ---------- ảnh thêm lúc đang dùng v3, rồi quay về v1 mới train: báo cáo vẫn chấm đủ ảnh món mới trên cả hai bản ----------
        for g in range(6):
            s.them(31, f"video-{g}", 6, "tau_hu")
        s.activate(1, "rollback")
        assert not len(s.samples.feats(31, "")[0]), "ảnh thêm lúc dùng v3 chỉ có đặc trưng của v3"
        v = s.chay(3, [{"food_id": 31, "label": "tau_hu", "name": "Tàu hũ"}], dung=False)["version"]
        tap = s.models.info(v)["manifest"]["samples"]["31"]
        so = {x["id"]: x["n"] for x in s.bao_cao(v)["sets"]}
        assert (so.get("added_val"), so.get("added_test")) == (len(tap["val"]), len(tap["test"])) and tap["val"] and tap["test"], (so, tap)

        # ---------- ảnh học bị hỏng trên đĩa: nói tên ảnh trước khi gửi, không để Kaggle lỗi sau khi đã xếp hàng ----------
        tau_hu = [{"food_id": 31, "label": "tau_hu", "name": "Tàu hũ"}]
        s.them(31, "video-6", 1, "tau_hu")
        s.lenh()
        hong = s.samples.image_path(31, tap["train"][0])
        nguyen = hong.read_bytes()
        hong.write_bytes(b"")
        loi(lambda: s.chay(7, tau_hu), "Tàu hũ", hong.name)
        assert not [x for x in s.lenh() if x.startswith(("datasets", "kernels"))]
        hong.write_bytes(nguyen)

        # ---------- thiếu file đặc trưng 30 món gốc thì không lập được báo cáo: báo ngay, không đợi học xong 2 giờ ----------
        s.models.base_features(s.models.info(1)["manifest"]["backbone"]).unlink()
        loi(lambda: s.chay(4, tau_hu), "base_features.npz")
        # bản train trên Kaggle có file riêng: phải nói đúng tên file đó, cả ở lượt nhanh
        s.activate(3, "bật lại")
        thieu = s.models.base_features(s.models.info(3)["manifest"]["backbone"])
        thieu.unlink()
        loi(lambda: s.chay(5, tau_hu), thieu.name, "bản đang dùng")
        loi(lambda: train_flow.run(6, tau_hu, s.clf, s.models, s.samples, thieu, Cfg, log=lambda x: None), thieu.name, "bản đang dùng")
        assert s.lenh() == [], "chưa gửi gì lên Kaggle"

    with tempfile.TemporaryDirectory() as tmp:
        s = San(tmp)
        # ---------- không hơn / hơn vài ảnh / kém hơn: vẫn ra version kèm báo cáo cho admin tự xem, model đang dùng giữ nguyên ----------
        for i, (kieu, sua, hong) in enumerate((("y_nguyen", 0, 0), ("hon_it", 8, 0), ("kem", None, None))):
            s.kich_ban(ket_qua=kieu, trang_thai=["COMPLETE"])
            s.them(3, f"kiosk-{i}", 1, "pho", source="kiosk")  # mỗi lượt có ảnh mới, không thì bị báo đã học rồi
            out = s.chay(10 + i, [{"food_id": 3, "label": "pho", "name": "Phở"}], dung=False)
            d = s.bao_cao(out["version"])["changes"]
            assert out["version"] == 2 + i and s.clf.version == 1, out
            assert (d["fixed"], d["broken"]) == (sua, hong) if sua is not None else d["broken"] > 20 > d["fixed"], (kieu, d)
    print(f"test_train_kaggle: đạt ({time.monotonic() - t0:.0f} giây)")
