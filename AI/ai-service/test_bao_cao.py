"""Kiểm số liệu báo cáo của 1 version bằng 12 ảnh giả tính tay được, không cần model: python test_bao_cao.py

Mỗi "ảnh" ghi thẳng: món đúng, bản mới đoán gì và chắc bao nhiêu, bản trước đoán gì và chắc bao nhiêu.
"""
import contextlib
import io
import json
import math
import tempfile
from pathlib import Path

import numpy as np

import bao_cao
import config
from model_store import ModelStore, sha256_12
from sample_store import SampleStore
from train_api import TrainAPI

MOI, CU = ["a", "b", "x", "dien_tu"], ["a", "b"]  # a, b: món gốc; x: món vừa thêm; dien_tu: nhóm không phải món ăn
ANH_GOC = [("a", "a", .9, "a", .9), ("a", "a", .9, "b", .9), ("a", "b", .8, "a", .9), ("a", "x", .9, "a", .55),
           ("b", "b", .95, "b", .95), ("b", "b", .5, "b", .9)]
ANH_THEM = {31: {"val": [("x", "x", .9, "a", .9), ("x", "a", .7, "a", .9)], "test": [("x", "x", .8, "a", .9), ("x", "x", .4, "a", .9)]},
            33: {"val": [("dien_tu", "dien_tu", .9, "a", .9)], "test": [("dien_tu", "a", .9, "a", .9)]}}


def dac_trung(ds):
    """6 số mỗi ảnh: 4 số đầu là logits của bản mới, 2 số sau của bản trước (W của mỗi bản chỉ đọc phần của mình)."""
    def logits(nhan, doan, tin):
        return [math.log(tin if n == doan else (1 - tin) / (len(nhan) - 1)) for n in nhan]
    return np.array([logits(MOI, m, tm) + logits(CU, c, tc) for _, m, tm, c, tc in ds], np.float32)


class Kho:
    """models/ + base/ + samples/ giả: v1 (a, b) và v2 train từ v1 (thêm x, dien_tu)."""

    def __init__(self, tmp):
        self.data = Path(tmp)
        self.models, self.samples = ModelStore(self.data), SampleStore(self.data, config)
        (self.data / "bb.onnx").write_bytes(b"goc")
        self.bb = self.models.add_backbone(self.data / "bb.onnx")
        self.nhan = [{"index": i, "label": m, "food_id": {"x": 31, "dien_tu": 33}.get(m), **({"not_dish": True} if m == "dien_tu" else {})}
                     for i, m in enumerate(MOI)]
        self.ghi_goc(self.bb, np.arange(6))
        self.anh = {}
        for fid, tap in ANH_THEM.items():
            self.anh[fid] = {"train": [f"{fid}{i:038d}" for i in (7, 8, 9)], **{t: [f"{fid}{t}{i}".ljust(40, "0") for i in range(len(ds))] for t, ds in tap.items()}}
            d = self.samples.dir(fid)
            d.mkdir(parents=True)
            (d / "meta.json").write_text(json.dumps({"label": {31: "x", 33: "dien_tu"}[fid]}), encoding="utf-8")
            self.samples._write_index(fid, [{"sha1": s, "group": s, "source": "cli", "created_at": "", "split": t}
                                            for t, ds in self.anh[fid].items() for s in ds])
            self.ghi_dac_trung(fid, "", np.concatenate([np.zeros((3, 6), np.float32)] + [dac_trung(ds) for ds in tap.values()]))
        W = np.eye(6, dtype=np.float32)
        self.them_ban(1, W[4:], self.nhan[:2], {}, None, self.bb)
        self.them_ban(2, W[:4], self.nhan, self.anh, 1, self.bb)

    def ghi_goc(self, bb, thu_tu, y_hoc=(0, 0, 0, 1, 1)):
        p = self.models.base_features(bb)
        p.parent.mkdir(exist_ok=True)
        y = np.array([MOI.index(d[0]) for d in ANH_GOC], np.int16)
        np.savez(p, labels=np.array(["A", "B"]), X_train=np.zeros((len(y_hoc), 6), np.float16), y_train=np.array(y_hoc, np.int16),
                 X_val=dac_trung(ANH_GOC)[thu_tu], y_val=y[thu_tu], files_val=np.array([f"Validate/{i}.jpg" for i in thu_tu]))

    def ghi_dac_trung(self, fid, duoi, feat):
        """Thêm 1 bản tăng cường (aug = 1) của ảnh kiểm tra đầu tiên: báo cáo phải bỏ qua bản này."""
        sha = [s for ds in self.anh[fid].values() for s in ds]
        self.samples._write_feats(fid, duoi, sha + [sha[3]], np.concatenate([feat, np.full((1, feat.shape[1]), 9, np.float32)]), [0] * len(sha) + [1])

    def them_ban(self, v, W, nhan, anh, cha, bb, **metrics):
        assert self.models.new_version(W, np.zeros(len(W), np.float32), nhan, {"threshold": 0.6, **metrics}, {
            "backbone": bb, "source": "system" if cha else "factory", "job_id": 7 if cha else None, "parent": cha,
            "samples": {str(f): t for f, t in anh.items()}, "params": {"mode": "head", "lr": 0.001}}) == v

    def lap(self, v):
        return bao_cao.lap(self.models, self.samples, config, v)


def gan(a, b):
    assert abs(a - b) < 1e-6, (a, b)


def bo(bc, ten):
    return next(s for s in bc["sets"] if s["id"] == ten)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        k = Kho(tmp)
        bc = k.lap(2)
        assert (bc["version"], bc["parent"], bc["source"], bc["mode"], bc["job_id"]) == (2, 1, "system", "head", 7), bc
        assert bc["threshold"] == bc["threshold_before"] == 0.6 and bc["labels"] == MOI
        assert bc["threshold_rule"] == {"target": config.NGUONG_MUC_TIEU, "min": config.NGUONG_MIN, "max": config.NGUONG_MAX}

        # ---------- từng bộ ảnh ----------
        assert {s["id"]: s["n"] for s in bc["sets"]} == {"all": 12, "known": 6, "base": 6, "added_val": 3, "added_test": 3}
        goc = bo(bc, "base")
        moi, cu = goc["now"], goc["before"]
        assert (moi["right"], cu["right"]) == (4, 5)
        gan(moi["top1"], 4 / 6)
        gan(moi["ci"][0], 0.2999934)  # Wilson 95% của 4/6
        gan(moi["ci"][1], 0.9032287)
        gan(moi["coverage"], 5 / 6)
        gan(moi["acc_kept"], 3 / 5)
        gan(moi["confidence"], (.9 + .9 + .8 + .9 + .95 + .5) / 6)
        gan(moi["log_loss"], -(2 * math.log(.9) + math.log(.2 / 3) + math.log(.1 / 3) + math.log(.95) + math.log(.5)) / 6)
        gan(moi["precision"], (2 / 2 + 2 / 3) / 2)  # chỉ tính trên 6 ảnh này: a đoán 2 đúng 2, b đoán 3 đúng 2
        gan(moi["recall"], (2 / 4 + 2 / 2) / 2)
        gan(moi["f1"], (2 / 3 + 4 / 5) / 2)
        gan(moi["f1_weighted"], (4 * 2 / 3 + 2 * 4 / 5) / 6)
        # ECE 10 khoảng: [.5,.6) 1 ảnh đúng; [.8,.9) 1 ảnh sai; [.9,1] 4 ảnh đúng 3, tin trung bình 0,9125
        gan(moi["ece"], (1 * abs(1 - .5) + 1 * abs(0 - .8) + 4 * abs(3 / 4 - (.9 * 3 + .95) / 4)) / 6)
        tat = bo(bc, "all")
        assert tat["now"]["right"] == 8 and tat["before"]["right"] == 5
        assert tat["before"]["log_loss"] is None and tat["now"]["log_loss"] > 0  # bản trước chưa biết x: không có xác suất để tính
        assert bo(bc, "added_test")["now"]["right"] == 2 and bo(bc, "added_val")["now"]["right"] == 2

        # ---------- khách quét thì thấy gì (chỉ ảnh món ăn, theo ngưỡng của từng bản) ----------
        assert tat["now"]["outcome"] == {"n": 10, "right": 5, "unsure": 2, "wrong": 3}, tat["now"]["outcome"]
        assert tat["before"]["outcome"] == {"n": 10, "right": 4, "unsure": 1, "wrong": 5}, tat["before"]["outcome"]
        assert bc["not_dish"] == {"n": 2, "named": 1, "named_before": 2}, bc["not_dish"]

        # ---------- được và mất trên các món cả hai bản đều biết ----------
        assert bc["changes"] == {"n": 6, "fixed": 1, "broken": 2, "p": 1.0}, bc["changes"]
        gan(bao_cao.mcnemar(2, 10), 2 * (1 + 12 + 66) / 4096)
        assert bao_cao.mcnemar(0, 0) == 1.0

        # ---------- từng món ----------
        a, b, x, dt = bc["classes"]
        assert [c["label"] for c in bc["classes"]] == MOI and [c["kind"] for c in bc["classes"]] == ["base", "base", "new", "new"]
        assert (a["n"], a["right"], a["right_before"], a["predicted"], a["fixed"], a["broken"]) == (4, 2, 3, 4, 1, 2), a
        assert a["mistaken_for"] == [{"label": "b", "n": 1}, {"label": "x", "n": 1}] and b["mistaken_for"] == []
        gan(a["precision"], 0.5)
        gan(b["precision"], 2 / 3)
        gan(b["f1"], 0.8)
        gan(a["confidence"], 0.875)
        assert a["ci"] == [round(q, 6) for q in bao_cao.wilson(2, 4)], a["ci"]
        assert (b["unsure"], a["wrong_sure"]) == (1, 2)
        assert (x["n"], x["right"], x["right_before"], x["predicted"], x["unsure"]) == (4, 3, None, 4, 1), x
        assert dt["not_dish"] and not a["not_dish"] and (x["food_id"], a["food_id"]) == (31, None)
        assert a["images"] == {"train": 3, "val": 4, "test": 0} and x["images"] == {"train": 3, "val": 2, "test": 2}, (a, x)
        assert bc["images"] == {"train": 11, "val": 9, "test": 3}, bc["images"]
        # model gốc: đọc từ model/model_info.json
        assert (bc["model"]["name"], bc["model"]["input"], bc["model"]["params_m"]) == ("resnet50.a1_in1k", 224, 23.57), bc["model"]
        assert (bc["model"]["backbone"], bc["model"]["classes"], bc["model"]["head_params"]) == (k.bb, 4, 4 * 6 + 4), bc["model"]
        assert bc["original_test"] == {"top1": .8819, "top5": .9802, "data": "30VNFoods (Train 17581 / Val 2515 / Test 5040)"}, bc["original_test"]
        assert sorted(bc["confusion"]) == [[0, 0, 2], [0, 1, 1], [0, 2, 1], [1, 1, 2], [2, 0, 1], [2, 2, 3], [3, 0, 1], [3, 3, 1]], bc["confusion"]

        # ---------- bảng ngưỡng tính trên ảnh val (không lẫn ảnh test), độ tự tin theo khoảng ----------
        r = next(r for r in bc["thresholds"] if r["t"] == 0.6)
        assert r["kept"] == 8 and len(bc["thresholds"]) == len(config.NGUONG_BUOC), r
        assert sum(r["n"] for r in bc["calibration"]) == 12 and bc["calibration"][-1]["to"] == 1.0
        assert json.loads(json.dumps(bc, allow_nan=False)) == bc  # Go và web đọc được: không có NaN, không có kiểu numpy

        # ---------- lưu lại lúc train xong: sau này xoá ảnh thì báo cáo vẫn đúng lúc đó ----------
        lay = bao_cao.lay(k.models, k.samples, config, 2)
        assert lay == bc and (k.models.vdir(2) / "bao_cao.json").is_file()
        (k.models.vdir(2) / "bao_cao.json").write_bytes(bytes(20))  # mất điện lúc ghi
        assert bao_cao.lay(k.models, k.samples, config, 2) == bc, "file báo cáo hỏng thì lập lại"
        k.samples.delete(31, k.anh[31]["test"][0])
        assert bao_cao.lay(k.models, k.samples, config, 2) == bc
        ra = io.StringIO()
        with contextlib.redirect_stdout(ra):
            assert bo(k.lap(2), "all")["n"] == 11  # lập lại thì chỉ còn chấm trên ảnh chưa bị xoá
        assert not ra.getvalue(), "admin tự xoá ảnh thì không phải thiếu sót"
        # ảnh còn trong kho mà chưa tính đặc trưng: báo cáo thiếu ảnh đó, phải nói ra ở log
        sha, feat, aug = k.samples.feats(33, "")
        giu = sha != k.anh[33]["val"][0]
        k.samples._write_feats(33, "", sha[giu], feat[giu], aug[giu])
        with contextlib.redirect_stdout(ra):
            assert bo(k.lap(2), "all")["n"] == 10
        assert "v2" in ra.getvalue() and "1 ảnh" in ra.getvalue(), ra.getvalue()
        k.samples._write_feats(33, "", sha, feat, aug)

        # ---------- bản gốc: không có bản trước để so ----------
        bc1 = k.lap(1)
        assert bc1["parent"] is None and bc1["changes"] is None and bc1["not_dish"] is None and bc1["threshold_before"] is None
        assert {s["id"]: s["n"] for s in bc1["sets"]} == {"all": 6, "base": 6} and bo(bc1, "all")["before"] is None

        # ---------- train toàn bộ ảnh: backbone khác, ảnh trong file đặc trưng nằm thứ tự khác -> ghép theo tên ảnh ----------
        (k.data / "bb2.onnx").write_bytes(b"moi")
        bb2 = k.models.add_backbone(k.data / "bb2.onnx")
        k.ghi_goc(bb2, np.array([4, 2, 0, 5, 1, 3]))
        k2 = Kho(tempfile.mkdtemp(dir=tmp))  # ảnh đủ lại như ban đầu
        for fid in ANH_THEM:
            z = k2.samples.feats(fid, "")
            k.samples._write_feats(fid, k.models.duoi_dac_trung(bb2), *z)
            k.samples._write_index(fid, k2.samples.index(fid))
        k.ghi_dac_trung(31, "", k2.samples.feats(31, "")[1][:7].astype(np.float32))
        k.them_ban(3, np.eye(6, dtype=np.float32)[:4], k.nhan, {**k.anh}, 1, bb2, train={"history": [[0, None, .5, .5], [1, .7, .6, .6]]})
        bc3 = k.lap(3)
        for khoa in ("changes", "classes", "confusion", "not_dish"):
            assert bc3[khoa] == bc[khoa], khoa
        assert bc3["training"]["history"][1] == [1, .7, .6, .6] and bc3["training"]["params"] == {"mode": "head", "lr": 0.001}
        assert bc3["model"]["backbone"] == bb2 == sha256_12(k.data / "bb2.onnx") and bc3["model"]["classes"] == 4

        # ---------- đổi mã món đã học: vẫn là món cũ (đi theo food_id), không tính là món mới ----------
        k.them_ban(4, np.eye(6, dtype=np.float32)[:4], [{**n, "label": "x_da" if n["label"] == "x" else n["label"]} for n in k.nhan], k.anh, 2, k.bb,
                   train={"iterations": 36, "best_iteration": 16, "val_top1_start": .6, "val_top1": .8, "val_top1_balanced_start": .5,
                          "val_top1_balanced": .9, "seconds": 3.0})
        bc4 = k.lap(4)
        # version train trước khi có báo cáo không ghi đường học: còn điểm lúc đầu và lúc chọn
        assert bc4["training"]["history"] == [[0, None, .6, .5], [16, None, .8, .9]], bc4["training"]
        assert (bc4["training"]["epochs"], bc4["training"]["best_epoch"], bc4["training"]["seconds"]) == (36, 16, 3.0)
        assert [c["kind"] for c in bc4["classes"]] == ["base", "base", "kept", "kept"] and bc4["classes"][2]["right_before"] == 3
        assert bc4["changes"] == {"n": 12, "fixed": 0, "broken": 0, "p": 1.0}, bc4["changes"]

        # ---------- ảnh thêm cho món gốc (lượt toàn bộ ảnh): bộ riêng, tính vào món đó. Ảnh học thêm của món gốc đã nằm trong
        # file đặc trưng của backbone mới (kaggle_train), không được đếm 2 lần ----------
        k.ghi_goc(k.bb, np.arange(6), (0, 0, 0, 1, 1, 1))
        d = k.samples.dir(3)
        d.mkdir()
        (d / "meta.json").write_text(json.dumps({"label": "B"}), encoding="utf-8")
        them = {"train": ["b" * 40], "val": ["c" * 40], "test": []}
        k.anh[3] = them
        k.samples._write_index(3, [{"sha1": s, "group": s, "source": "kiosk", "created_at": "", "split": t} for t, ds in them.items() for s in ds])
        k.samples._write_feats(3, "", ["b" * 40, "c" * 40], dac_trung([("b", "b", .9, "b", .9), ("b", "a", .9, "b", .9)]), [0, 0])
        vong = [{"vong": i, "loss": .9 - i / 10, "top1_goc": .5, "top1": t, "can_bang": cb, "giay": 60} for i, t, cb in ((1, .8, .6), (2, .7, .75), (3, .7, .75))]
        k.them_ban(5, np.eye(6, dtype=np.float32)[:4], k.nhan, k.anh, 1, k.bb, train={"vong": vong, "may": "Tesla T4", "giay": 2700})
        bc5 = k.lap(5)
        # đường học của lượt trên Kaggle; có món mới nên vòng được chọn là vòng có top-1 cân bằng cao nhất (kaggle_train.hoc)
        assert bc5["training"] == {"params": {"mode": "head", "lr": .001}, "seconds": 2700, "epochs": 3, "best_epoch": 2, "machine": "Tesla T4",
                                   "history": [[1, .8, .8, .6], [2, .7, .7, .75], [3, .6, .7, .75]]}, bc5["training"]
        assert bo(bc5, "base_extra")["n"] == 1 and bo(bc5, "base")["n"] == 6 and bo(bc5, "known")["n"] == 7
        assert bc5["classes"][1]["images"] == {"train": 3, "val": 3, "test": 0} and bc5["classes"][1]["n"] == 3

        # ---------- API ----------
        class Clf:
            store, can_train, version = k.models, True, 2

            def probs(self, x):
                return x

        api = TrainAPI(Clf(), k.samples, None, None, prep=lambda bgr: bgr)
        ma, kq = api.handle("GET", "/models/2/report", {}, None)
        assert ma == 200 and kq["ms_per_image"] >= 0 and {x: v for x, v in kq.items() if x != "ms_per_image"} == bc, ma
        assert api.handle("GET", "/models/99/report", {}, None) == (404, {"error": "model version not found"})
        k.models.base_features(k.bb).unlink()
        assert api.handle("GET", "/models/4/report", {}, None) == (404, {"error": "model report not available"})
    print("test_bao_cao: đạt")
