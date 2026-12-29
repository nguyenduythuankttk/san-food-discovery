"""Báo cáo số liệu của 1 version model (trang Báo cáo trên web quản trị).

Chỉ đọc kho: không train, không chạy backbone (đặc trưng mọi ảnh đã tính sẵn). Version được chấm cùng với version nó được train
ra (manifest "parent") trên CÙNG các ảnh không dùng để học, chia theo bộ:
  base        ảnh val của 30 món gốc (30VNFoods); đã dùng để chọn vòng train và chọn ngưỡng
  base_extra  ảnh thêm của món gốc, để riêng ra chấm (chỉ lượt train toàn bộ ảnh mới học ảnh thêm của món gốc)
  added_val   ảnh kiểm tra của món đã thêm; cũng đã dùng để chọn vòng và chọn ngưỡng nên điểm hơi đẹp hơn thực tế
  added_test  ảnh để dành của món đã thêm: chưa dùng vào việc gì trước báo cáo này
  known       mọi ảnh của các món cả 2 version đều biết (so 2 version thì so ở đây); all: tất cả

Trong mỗi bộ, "now" là version của báo cáo, "before" là version cha (null khi không có). Tên món để nguyên mã, web tự đổi.
Lượt train lập báo cáo ngay khi ghi version và lưu vào models/v<N>/bao_cao.json: sau này xoá ảnh thì số vẫn là của lúc đó.
Version cũ chưa có file này thì lập lúc admin mở lần đầu, chấm trên các ảnh còn trong kho.
"""
import contextlib
import math

import numpy as np

from labels_map import to_dish_code
from model_store import StoreError, read_json, write_json
from nguong import bang_nguong
from train_head import softmax

DANG = 1  # tăng khi đổi dạng báo cáo: file đã lưu theo dạng cũ sẽ được lập lại
Z95 = 1.959963984540054
FILE = "bao_cao.json"


class ThieuSoLieu(Exception):
    """Kho không còn đủ dữ liệu để lập báo cáo của version này."""


def wilson(dung, n):
    """Khoảng tin cậy 95% của tỉ lệ dung / n (Wilson: dùng được cả khi ít ảnh hoặc tỉ lệ sát 0% / 100%)."""
    p, d = dung / n, 1 + Z95 ** 2 / n
    giua = (p + Z95 ** 2 / (2 * n)) / d
    nua = Z95 / d * math.sqrt(p * (1 - p) / n + Z95 ** 2 / (4 * n * n))
    return [max(0.0, giua - nua), min(1.0, giua + nua)]


def mcnemar(a, b):
    """Phép thử McNemar chính xác, 2 phía: a ảnh chỉ version này đúng, b ảnh chỉ version kia đúng. Trả xác suất gặp mức chênh
    này (hoặc hơn) khi 2 version thật ra ngang nhau; nhỏ hơn 0,05 thì coi là khác nhau thật."""
    n = a + b
    return min(1.0, 2 * sum(math.comb(n, i) for i in range(min(a, b) + 1)) / 2 ** n)


def tron(o):
    """Làm tròn mọi số lẻ còn 6 chữ số: gọn file, và cộng khác thứ tự vẫn ra cùng một số."""
    if isinstance(o, dict):
        return {k: tron(v) for k, v in o.items()}
    if isinstance(o, list):
        return [tron(v) for v in o]
    return round(o, 6) if isinstance(o, float) else o


class Cham:
    """1 version chấm trên các ảnh: đoán món gì, chắc bao nhiêu, và khách sẽ thấy gì."""

    def __init__(self, X, W, b, nhan, nguong, khong_an, y):
        self.nhan, self.nguong = np.array(nhan), nguong
        self.p = softmax((X @ W.T + b).astype(np.float64))
        self.doan, self.tin = self.nhan[self.p.argmax(1)], self.p.max(1)
        self.dung = self.doan == y
        # app và kiosk chỉ nói tên món khi đủ chắc và đó là món ăn, còn lại báo "Chưa rõ"
        self.noi = (self.tin >= nguong) & ~np.isin(self.doan, khong_an)
        vi_tri = {m: i for i, m in enumerate(nhan)}
        self.cot = np.array([vi_tri.get(m, -1) for m in y], int)  # -1: version này không biết món đó


def theo_mon(n, doan_ra, dung):
    """(precision, recall, F1) của 1 món có n ảnh, được đoán ra doan_ra lần, trong đó dung lần đúng."""
    pr, rc = dung / doan_ra if doan_ra else 0.0, dung / n
    return pr, rc, 2 * pr * rc / (pr + rc) if dung else 0.0


def khoang_tin(c, m):
    """Độ chắc của AI so với tỉ lệ đúng thật, chia 10 khoảng đều."""
    tin, dung = c.tin[m], c.dung[m]
    o = np.minimum(np.floor(np.round(tin, 6) * 10).astype(int), 9)
    return [{"from": i / 10, "to": (i + 1) / 10, "n": int((o == i).sum()),
             "confidence": float(tin[o == i].mean()) if (o == i).any() else None,
             "accuracy": float(dung[o == i].mean()) if (o == i).any() else None} for i in range(10)]


def so_do(c, y, m, la_vat):
    """Mọi số đo của 1 version trên bộ ảnh m. Số theo món (precision, recall, F1) chỉ tính các món có ảnh trong bộ."""
    n, y, dung, tin, cot, p, doan = int(m.sum()), y[m], c.dung[m], c.tin[m], c.cot[m], c.p[m], c.doan[m]
    giu, biet = tin >= c.nguong, cot >= 0
    diem_dung = p[np.arange(n), cot]  # chỉ có nghĩa ở ảnh có biet
    mon = [(int((y == k).sum()), *theo_mon(int((y == k).sum()), int((doan == k).sum()), int((dung & (y == k)).sum())))
           for k in sorted(set(y.tolist()))]
    an, noi = ~la_vat[m], c.noi[m]
    return {
        "right": int(dung.sum()), "top1": float(dung.mean()), "ci": wilson(int(dung.sum()), n),
        "top5": float((biet & ((p > diem_dung[:, None]).sum(1) < 5)).mean()),
        "precision": sum(x[1] for x in mon) / len(mon), "recall": sum(x[2] for x in mon) / len(mon),
        "f1": sum(x[3] for x in mon) / len(mon), "f1_weighted": sum(x[0] * x[3] for x in mon) / n,
        "confidence": float(tin.mean()), "coverage": float(giu.mean()), "acc_kept": float(dung[giu].mean()) if giu.any() else None,
        "log_loss": float(-np.log(np.clip(diem_dung, 1e-12, 1)).mean()) if biet.all() else None,
        "ece": sum(k["n"] * abs(k["accuracy"] - k["confidence"]) for k in khoang_tin(c, m) if k["n"]) / n,
        "outcome": {"n": int(an.sum()), "right": int((an & noi & dung).sum()), "unsure": int((an & ~noi).sum()),
                    "wrong": int((an & noi & ~dung).sum())},
    }


def doc_goc(models, backbone):
    """(đặc trưng, mã món, tên file) của ảnh val 30 món gốc và mã món của từng ảnh học, theo 1 backbone."""
    p = models.base_features(backbone)
    if not p.is_file():
        raise ThieuSoLieu(f"thiếu {p}")
    with np.load(p) as z:  # không đụng X_train (cả trăm MB)
        ma = np.array([to_dish_code(x) for x in z["labels"]])
        ten = z["files_val"].tolist() if "files_val" in z.files else None
        return z["X_val"].astype(np.float32), ma[z["y_val"]], ten, ma[z["y_train"]]


def ghep_goc(moi, cu):
    """Đưa đặc trưng 30 món gốc của 2 backbone về cùng các ảnh, cùng thứ tự. Mỗi backbone 1 file, và Linux (Kaggle) xếp tên file
    khác Windows, nên ghép theo tên ảnh."""
    (X, y, ten, _), (X0, y0, ten0, _) = moi, cu
    if ten and ten0:
        o = {t: j for j, t in enumerate(ten0)}
        i = [k for k, t in enumerate(ten) if t in o]
        j = [o[ten[k]] for k in i]
        X, y, X0, y0 = X[i], y[i], X0[j], y0[j]
    if not len(y) or not np.array_equal(y, y0):
        raise ThieuSoLieu("ảnh kiểm tra 30 món gốc của 2 version không khớp nhau")
    return X, y, X0


def qua_trinh(man, met, mon_moi):
    """Cấu hình và đường học của lượt train. history: [[vòng, loss, top-1, top-1 cân bằng]] trên ảnh kiểm tra, vòng 0 = trước khi học."""
    t = met.get("train") or {}
    vong = [[x["vong"], x["loss"], x["top1"], x["can_bang"]] for x in t.get("vong") or []]  # lượt chạy trên Kaggle
    lich_su = t.get("history") or vong
    if not lich_su and "val_top1_start" in t:  # version train trước khi có báo cáo: chỉ còn điểm lúc đầu và lúc chọn
        lich_su = [[0, None, t["val_top1_start"], t.get("val_top1_balanced_start")],
                   [t["best_iteration"], None, t["val_top1"], t.get("val_top1_balanced")]]
    # kaggle_train.hoc: có món mới thì chọn vòng theo top-1 cân bằng, không thì theo top-1 chung
    tot = max(vong, key=lambda r: r[3 if mon_moi else 2])[0] if vong else t.get("best_iteration")
    return {"params": man.get("params") or {}, "seconds": t.get("seconds", t.get("giay")), "epochs": t.get("iterations", len(vong) or None),
            "best_epoch": tot, "machine": t.get("may"), "history": lich_su}


def lap(models, samples, cfg, v):
    """Lập báo cáo của version v (dict ghi được ra JSON). Thiếu dữ liệu -> ThieuSoLieu."""
    info = models.info(v)
    man, met, lop = info["manifest"], info["metrics"], sorted(info["labels"], key=lambda x: x["index"])
    file_backbone, W, b, nhan, nguong, _ = models.load(v)
    ma_them = {x["food_id"]: x["label"] for x in lop if x.get("food_id") is not None}
    khong_an = [x["label"] for x in lop if x.get("not_dish")]
    cha = man.get("parent") if man.get("parent") and models.exists(man["parent"]) else None

    # version cha: lớp ngoài 30 món gốc đi theo food_id, nên món đổi mã vẫn là món cũ
    goc = doc_goc(models, man["backbone"])
    X, y, y_hoc = goc[0], goc[1], goc[3]
    so_anh = {m: {"train": int((y_hoc == m).sum()), "val": int((y == m).sum()), "test": 0} for m in nhan}
    if cha:
        _, W0, b0, _, nguong0, man0 = models.load(cha)
        lop0 = sorted(models.info(cha)["labels"], key=lambda x: x["index"])
        nhan0 = [ma_them.get(x.get("food_id"), x["label"]) for x in lop0]
        khong_an0 = [m for m, x in zip(nhan0, lop0) if x.get("not_dish")]
        duoi0 = models.duoi_dac_trung(man0["backbone"])
        X0 = X
        if man0["backbone"] != man["backbone"]:
            X, y, X0 = ghep_goc(goc, doc_goc(models, man0["backbone"]))
    else:
        nhan0, duoi0, X0 = [], None, X

    # ảnh kiểm tra và ảnh để dành của các món có ảnh trong kho
    duoi = models.duoi_dac_trung(man["backbone"])
    Xs, X0s, ys, bo, thieu = [X], [X0], [y], [np.full(len(y), "base", "<U10")], 0
    for fid, tap in (man.get("samples") or {}).items():
        mon = ma_them.get(int(fid)) or to_dish_code(samples.label(fid) or "")
        if mon not in so_anh:
            continue
        them_goc = int(fid) not in ma_them
        for t in ("train", "val", "test"):
            if not (them_goc and t == "train"):  # ảnh học thêm của món gốc đã nằm trong file đặc trưng 30 món gốc
                so_anh[mon][t] += len(tap[t])
        ft = [{s: f for s, f, a in zip(*samples.feats(fid, d)) if a == 0} for d in ([duoi, duoi0] if cha else [duoi])]
        con = {r["sha1"] for r in samples.index(fid)}
        for t in ("val", "test"):
            sha = [s for s in tap[t] if all(s in f for f in ft)]
            thieu += len(con.intersection(tap[t]).difference(sha))
            if sha:
                Xs.append(np.array([ft[0][s] for s in sha], np.float32))
                X0s.append(np.array([ft[-1][s] for s in sha], np.float32))
                ys.append(np.full(len(sha), mon))
                bo.append(np.full(len(sha), "base_extra" if them_goc else f"added_{t}", "<U10"))
    if thieu:
        print(f"[AI] báo cáo v{v}: không chấm được {thieu} ảnh còn trong kho vì chưa tính đặc trưng cho cả hai bản")
    y, bo = np.concatenate(ys), np.concatenate(bo)
    c = Cham(np.concatenate(Xs), W, b, nhan, nguong, khong_an, y)
    c0 = Cham(np.concatenate(X0s), W0, b0, nhan0, nguong0, khong_an0, y) if cha else None

    la_vat, quen, tat = np.isin(y, khong_an), np.isin(y, nhan0), np.ones(len(y), bool)
    cac_bo = {"all": tat, "known": quen, **{t: bo == t for t in ("base", "base_extra", "added_val", "added_test")}}
    cm = np.zeros((len(nhan), len(nhan)), int)
    np.add.at(cm, (c.cot, c.p.argmax(1)), 1)

    mon_ds = []
    for i, x in enumerate(lop):
        mon, m, n, co = x["label"], y == x["label"], int(cm[i].sum()), x["label"] in nhan0
        pr, rc, f1 = theo_mon(n, int(cm[:, i].sum()), int(cm[i, i])) if n else (None, None, None)
        nham = sorted((-int(k), j) for j, k in enumerate(cm[i]) if k and j != i)
        mon_ds.append({
            "label": mon, "food_id": x.get("food_id"), "not_dish": bool(x.get("not_dish")),
            "kind": "base" if x.get("food_id") is None else "kept" if co else "new",
            "n": n, "right": int(cm[i, i]), "right_before": int((c0.dung & m).sum()) if co else None,
            "fixed": int((c.dung & ~c0.dung & m).sum()) if co else None, "broken": int((c0.dung & ~c.dung & m).sum()) if co else None,
            "predicted": int(cm[:, i].sum()), "precision": pr, "recall": rc, "ci": wilson(int(cm[i, i]), n) if n else None, "f1": f1,
            "confidence": float(c.tin[m].mean()) if n else None, "unsure": int((~c.noi & m).sum()),
            "wrong_sure": int((c.noi & ~c.dung & m).sum()),
            "mistaken_for": [{"label": nhan[j], "n": -k} for k, j in nham[:3]], "images": so_anh[mon]})

    chon_nguong = np.isin(bo, ["base", "added_val"])  # đúng các ảnh lượt train đã dùng để chọn ngưỡng
    goc_info = cfg.MODEL_DIR / "model_info.json"
    goc_info = read_json(goc_info) if goc_info.is_file() else {}
    bc = tron({
        "format": DANG, "version": int(v), "parent": cha, "created_at": man.get("created_at"), "source": man.get("source"),
        "job_id": man.get("job_id"), "mode": (man.get("params") or {}).get("mode"),
        "threshold": nguong, "threshold_before": nguong0 if cha else None,
        "threshold_rule": {"target": cfg.NGUONG_MUC_TIEU, "min": cfg.NGUONG_MIN, "max": cfg.NGUONG_MAX}, "labels": nhan,
        "dropped": [m for m in nhan0 if m not in nhan],
        "sets": [{"id": ten, "n": int(m.sum()), "now": so_do(c, y, m, la_vat), "before": so_do(c0, y, m, la_vat) if cha else None}
                 for ten, m in cac_bo.items() if m.any()],
        "not_dish": {"n": int(la_vat.sum()), "named": int((c.noi & la_vat).sum()),
                     "named_before": int((c0.noi & la_vat).sum()) if cha else None} if la_vat.any() else None,
        "classes": mon_ds, "confusion": [[int(i), int(j), int(cm[i, j])] for i, j in np.argwhere(cm)],
        "thresholds": bang_nguong(c.p[chon_nguong], c.cot[chon_nguong], cfg.NGUONG_BUOC), "calibration": khoang_tin(c, tat),
        "images": {t: sum(a[t] for a in so_anh.values()) for t in ("train", "val", "test")},
        "training": qua_trinh(man, met, any(x["kind"] == "new" for x in mon_ds)),
        "model": {"name": goc_info.get("model"), "input": goc_info.get("img_size"), "params_m": goc_info.get("params_M"),
                  "backbone": man["backbone"], "classes": len(nhan), "head_params": int(W.size + b.size),
                  "size_mb": file_backbone.stat().st_size / 1e6},
        # model gốc chấm 1 lần trên tập test của 30VNFoods lúc mới train (Kaggle); ảnh tập đó không có trên máy chủ
        "original_test": {"top1": goc_info["test_top1"] / 100, "top5": goc_info["test_top5"] / 100, "data": goc_info.get("trained_on")}
        if "test_top5" in goc_info else None,
    })
    bc["changes"] = None
    if cha:
        sua, hong = int((c.dung & ~c0.dung & quen).sum()), int((c0.dung & ~c.dung & quen).sum())
        bc["changes"] = {"n": int(quen.sum()), "fixed": sua, "broken": hong, "p": mcnemar(sua, hong)}
    return bc


def lay(models, samples, cfg, v):
    """Báo cáo đã lưu của version v; chưa có hoặc file hỏng thì lập rồi lưu."""
    p = models.vdir(v) / FILE
    with contextlib.suppress(ValueError):
        if p.is_file() and (bc := read_json(p)).get("format") == DANG:
            return bc
    try:
        bc = lap(models, samples, cfg, v)
    except StoreError as e:
        raise ThieuSoLieu(str(e)) from e
    write_json(p, bc)
    return bc


def lap_sau_train(models, samples, cfg, v, log):
    """Lượt train gọi ngay sau khi ghi version. Lập báo cáo bị lỗi thì version vẫn còn đó, không làm hỏng cả lượt: lúc admin mở
    báo cáo sẽ lập lại."""
    try:
        lay(models, samples, cfg, v)
    except Exception as e:  # noqa: BLE001
        log(f"chưa lập được báo cáo của version {v}: {e!r}")
