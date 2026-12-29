"""Một lượt train (dùng chung cho mọi cách; cách A = mode "head" gọi train_head.fit).

Thứ tự:
  1. Món trong yêu cầu /train (ngoài 30 món gốc) chưa đủ ảnh (>= 100 ảnh, >= 5 nhóm, val / test >= 20; kể cả món chưa có
     ảnh nào) -> "skipped". Lượt cần ít nhất 1 món đủ ảnh, không thì lỗi, không ra version.
     Lớp ngoài 30 món gốc của version đang chạy đi theo food_id: Go đổi mã món -> đổi tên lớp tại chỗ (1 food_id không bao
     giờ thành 2 lớp); còn ảnh train + val thì giữ và train tiếp (không nêu trong skipped dù đã dưới 100 ảnh), không thì
     bỏ khỏi version mới (nêu trong skipped).
     Nhóm không phải món ăn (Go: foods.not_dish, vd đồ điện tử) học như một món, chỉ khác là labels.json ghi thêm dấu để
     camera không chốt nhóm đó.
  2. Ghép dữ liệu: đặc trưng 30 món gốc (base_features.npz, train + val) + món mới (train có bản tăng cường, val bản gốc).
     Tập test của món mới KHÔNG dùng ở đây (để dành cho số liệu báo cáo).
  3. Train -> xác suất val của model mới; model đang chạy chấm CÙNG tập val.
  4. Chấm so với model đang chạy, chọn ngưỡng mới (danh_gia.py). Không có mức đạt hay không đạt.
  5. Ghi version mới (backbone giữ nguyên) -> khoá tập ảnh đã dùng -> lập báo cáo (bao_cao.py). Model đang chạy KHÔNG đổi:
     admin đọc báo cáo rồi chọn có dùng version mới không (POST /models/<v>/activate).
"""
from dataclasses import dataclass
from pathlib import Path

import numpy as np

import train_head
from bao_cao import lap_sau_train
from danh_gia import danh_gia
from labels_map import to_dish_code
from model_store import sha256_12
from tang_cuong import MO_TA


class JobFailed(Exception):
    """Lượt train không chạy được. str(e) là câu cho admin (Go trả nguyên vào "error")."""

    def __init__(self, message, skipped=None):
        super().__init__(message)
        self.skipped = skipped or []


THIEU_BASE = ("Chưa train được: máy chủ AI thiếu file base_features.npz (đặc trưng 30 món gốc). Người kỹ thuật xin file "
              "này từ người phụ trách AI (tính 1 lần trên Kaggle bằng AI/tools/build_base_features.py), đặt vào "
              "<AI_DATA_DIR>/base/base_features.npz rồi bấm Train lại.")


def thieu_base(path):
    """Câu cho admin khi thiếu file đặc trưng 30 món gốc của bản đang dùng. Bản train trên Kaggle có file riêng, chỉ có ở máy
    đã nhận lượt train đó: xin file base_features.npz về cũng không dùng được."""
    ten = Path(path).name
    if ten == "base_features.npz":
        return THIEU_BASE
    return (f"Chưa train được: máy chủ AI thiếu file {ten} (đặc trưng 30 món gốc của bản đang dùng). Chép file đó từ máy đã "
            f"train ra bản này vào <AI_DATA_DIR>/base/{ten}, hoặc chọn dùng bản khác, rồi bấm lại.")


def doc_base(path, skipped=None):
    """base_features.npz -> dict X_train, y_train (mã món), X_val, y_val (mã món), codes (30 mã gốc theo index)."""
    if not Path(path).is_file():
        raise JobFailed(thieu_base(path), skipped)
    with np.load(path) as z:
        codes = [to_dish_code(x) for x in z["labels"]]
        c = np.array(codes)
        return {"X_train": z["X_train"].astype(np.float32), "y_train": c[z["y_train"]],
                "X_val": z["X_val"].astype(np.float32), "y_val": c[z["y_val"]], "codes": codes}


GOC_KHONG_HOC = "món gốc: ảnh thêm chỉ được học khi train toàn bộ ảnh"


@dataclass
class ChonLop:
    """Các lớp của model mới, chọn từ món Go gửi + kho ảnh + version đang chạy (chon_lop)."""
    lop: list       # [(mã món, food_id | None = món gốc, hàng W0 | None = món mới)] theo thứ tự lớp; món mới đứng cuối
    nhan_cu: list   # mã món theo hàng W0, đã đổi tên theo Go: để so với model cũ ĐẦY ĐỦ
    goc: list       # 30 mã món gốc theo thứ tự lớp của v1
    goc_them: dict  # food_id -> mã món gốc có ảnh thêm trong kho
    du: list        # food_id các món Go gửi (ngoài 30 món gốc) đủ ảnh
    chua_du: list   # các món Go gửi chưa đủ ảnh, kèm lý do (kể cả món đang có trong version)
    skipped: list   # món không có trong model mới, kèm lý do cho admin
    bo: list        # phần của skipped: lớp đang có mà version mới phải bỏ
    names: dict     # mã món -> tên tiếng Việt cho câu lỗi
    not_dish: set   # mã các nhóm không phải món ăn

    def ly_do(self, ds):
        return "; ".join(f"{self.names.get(s['label']) or s['label'] or s['food_id']}: {s['reason']}" for s in ds)


def nhan_json(lop, not_dish):
    """labels.json của version mới. Chỉ nhóm không phải món ăn mới có "not_dish"."""
    return [{"index": i, "label": lb, "food_id": fid, **({"not_dish": True} if lb in not_dish else {})}
            for i, (lb, fid, _) in enumerate(lop)]


def anh_da_dung(manifest):
    """{food_id: tập sha1 mọi ảnh (học, kiểm tra, để dành) mà 1 version đã dùng}."""
    return {int(f): {s for anh in tap.values() for s in anh} for f, tap in (manifest.get("samples") or {}).items()}


def da_hoc_roi(v):
    """Câu cho admin khi lượt này chỉ train lại y hệt version v, version đó train ra từ model đang dùng và chưa được chọn."""
    return (f"Bản v{v} đã học đúng bộ ảnh này nên không train lại. Mở báo cáo của v{v} để xem rồi chọn có dùng không, "
            "hoặc thêm ảnh mới rồi bấm lại.")


def chon_lop(foods, v_cur, models, samples, cfg):
    """Món nào vào model mới. Chỉ xét kho ảnh, chưa cần base_features: thiếu ảnh thì báo thiếu ảnh trước."""
    names = {}  # mã món -> tên tiếng Việt cho câu lỗi
    for f in foods:
        code, name = to_dish_code(str(f.get("label") or "")), str(f.get("name") or "").strip()
        if code and name:
            names[code] = name
    lop0 = sorted(models.info(v_cur)["labels"], key=lambda x: x["index"])  # cùng thứ tự hàng W0
    # 30 món gốc = nhãn không có food_id của bản gốc nhà máy (v1); không cần đọc base_features ở bước này
    goc = [x["label"] for x in sorted(models.info(1 if models.exists(1) else v_cur)["labels"], key=lambda x: x["index"])
           if x.get("food_id") is None]

    go, du, chua_du, goc_them, not_dish = {}, [], [], {}, set()  # go: food_id -> mã món Go đang dùng (ngoài 30 món gốc)
    for f in foods:
        fid = int(f["food_id"])
        label = to_dish_code(str(f.get("label") or "")) or to_dish_code(samples.label(fid) or "")
        if not label:
            continue
        if f.get("not_dish"):
            not_dish.add(label)
        if label in goc:
            if samples.index(fid):
                goc_them[fid] = label
            continue
        go[fid] = label
        if samples.index(fid):
            ok, ly_do, st = samples.ready(fid)
        else:  # món chưa có ảnh nào: vẫn nêu tên để admin biết vì sao chưa train
            ok, ly_do, st = False, f"có 0 ảnh (cần ≥ {cfg.MIN_ANH})", {"images": 0, "groups": 0}
        if ok:
            du.append(fid)
        else:
            chua_du.append({"food_id": fid, "label": label, "images": st["images"], "groups": st["groups"], "reason": ly_do})

    # Lớp ngoài 30 món gốc của version đang chạy đi theo food_id: Go đổi mã món -> đổi tên lớp tại chỗ (hàng W0 cũ làm điểm
    # xuất phát); món đã xoá mà mã món nay thuộc món khác -> lớp theo mã món. 1 food_id / 1 mã món chỉ có 1 lớp. Còn ảnh
    # train + val thì giữ và train tiếp (không nêu trong skipped dù đã dưới MIN_ANH), không thì bỏ khỏi version mới.
    chu = {lb: fid for fid, lb in go.items()}
    lop, nhan_cu, bo, seen = [], [], [], set()
    for i, x in enumerate(lop0):
        lb, fid = x["label"], x.get("food_id")
        if lb not in goc:
            lb, fid = (go[fid], fid) if fid in go else (lb, chu.get(lb, fid))
        nhan_cu.append(lb)
        if lb in goc:
            lop.append((lb, None, i))
            continue
        if fid is None or fid in seen or lb in {m for m, _, _ in lop}:
            continue  # lớp trùng (hoặc không có kho ảnh): bỏ
        seen.add(fid)
        if {"train", "val"} <= set(samples.split(fid).values()):
            lop.append((lb, fid, i))
            continue
        nhom = samples.groups(fid)
        bo.append({"food_id": fid, "label": lb, "images": sum(n for n, _ in nhom.values()), "groups": len(nhom),
                   "reason": "thiếu ảnh train / val sau khi chia tập, bỏ khỏi version mới" if nhom
                   else "không còn ảnh huấn luyện, bỏ khỏi version mới"})
    for fid in du:
        if fid not in seen and go[fid] not in {m for m, _, _ in lop}:
            lop.append((go[fid], fid, None))
    skipped = [s for s in chua_du if s["food_id"] not in seen] + bo
    return ChonLop(lop, nhan_cu, goc, goc_them, du, chua_du, skipped, bo, names, not_dish)


def ghep_so_do(g, food_of):
    """Kết quả danh_gia() -> (điểm từng món đã thêm, metrics.json của version). food_of: mã món -> food_id."""
    foods = [{"food_id": food_of.get(f["label"]), "label": f["label"], "top1": f["top1"], "test_images": f["n"]}
             for f in g["foods"]]
    # món đã thêm ở version trước, lượt này học lại: điểm trên ảnh kiểm tra lấy từ bảng món cũ (trước đây hiện "–")
    moi_lb = {f["label"] for f in g["foods"]}
    foods += [{"food_id": food_of[r["label"]], "label": r["label"], "top1": r["top1_moi"], "test_images": r["n"]}
              for r in g["cu"] if r["label"] in food_of and r["label"] not in moi_lb]
    return foods, {"base_top1": g["base_top1_moi"], "base_top1_before": g["base_top1_cu"], "val_top1": g["base_top1_moi"],
                   "foods": foods, "threshold": g["threshold"], "threshold_table": g["threshold_table"], "old_foods": g["cu"][:10]}


def run(job_id, foods, clf, models, samples, base_path, cfg, use_aug=True, log=print, fit=train_head.fit):
    """foods: [{"food_id", "label", "name"?}] (mọi món Go đang có). Trả {"version", "skipped", "metrics"}; lỗi -> JobFailed.

    "name" (tên tiếng Việt Go lấy từ foods.name) chỉ dùng cho câu lỗi gửi admin; thiếu thì dùng mã món như cũ.
    """
    v_cur = clf.version
    _, W0, b0, _, _, manifest0 = models.load(v_cur)
    lop0 = sorted(models.info(v_cur)["labels"], key=lambda x: x["index"])

    # 1. chọn món (kiểm TRƯỚC khi đọc base_features: thiếu ảnh thì báo thiếu ảnh)
    chon = chon_lop(foods, v_cur, models, samples, cfg)
    goc_bo_qua = [{"food_id": fid, "label": lb, "images": len(samples.index(fid)), "groups": len(samples.groups(fid)),
                   "reason": GOC_KHONG_HOC} for fid, lb in chon.goc_them.items()]
    if not chon.du:
        skipped = chon.chua_du + goc_bo_qua
        ly_do = chon.ly_do(skipped)
        raise JobFailed("Không có món nào đủ ảnh để train" + (f" ({ly_do})." if ly_do else ": chưa thêm ảnh cho món nào."), skipped)
    lop, skipped = chon.lop, chon.skipped + goc_bo_qua
    # Chỉ ra version mới khi có gì đổi so với version đang chạy: món mới được train, món đã có thêm / bớt ảnh, lớp đổi tên,
    # đổi dấu không phải món ăn hoặc bị bỏ. Không thì lượt này chỉ học lại y nguyên (v3 ≈ v2, 27/11: Gà nướng bị bỏ qua mà
    # vẫn "Xong") -> báo rõ, giữ model.
    anh = {fid: {r["sha1"] for r in samples.index(fid)} for _, fid, _ in lop if fid is not None}
    da_dung = anh_da_dung(manifest0)
    doi = [fid for _, fid, i in lop if fid is not None and (i is None or anh[fid] != da_dung.get(fid, set()))]
    if not (doi or chon.bo or any(i is not None and (lb != lop0[i]["label"] or (lb in chon.not_dish) != lop0[i].get("not_dish", False))
                                  for lb, _, i in lop)):
        ly_do = chon.ly_do(skipped)
        raise JobFailed(f"Không có món mới hay ảnh mới nào để train nên không tạo version (vẫn dùng v{v_cur})"
                        + (f". Bỏ qua: {ly_do}." if ly_do else "."), skipped)
    labels_json = nhan_json(lop, chon.not_dish)
    for x in models.con_cua(v_cur):
        if x["manifest"]["source"] == "system" and x["labels"] == labels_json and anh_da_dung(x["manifest"]) == anh:
            raise JobFailed(da_hoc_roi(x["version"]), skipped)
    labels = [lb for lb, _, _ in lop]
    food_of = {lb: fid for lb, fid, _ in lop if fid is not None}
    giu = [i for _, _, i in lop if i is not None]  # hàng W0 của lớp giữ lại, đứng trước món mới (train_head.khoi_tao)
    base = doc_base(base_path, skipped)  # có món đủ ảnh rồi mới cần đặc trưng 30 món gốc
    if set(base["codes"]) != set(chon.goc):
        raise JobFailed("Dữ liệu đặc trưng 30 món gốc (base_features.npz) không khớp danh sách món của model gốc: "
                        "xin lại đúng file từ người phụ trách AI (AI/tools/build_base_features.py).", skipped)

    # 2. ghép dữ liệu
    ds = {fid: samples.dataset(fid, use_aug=use_aug) for _, fid, _ in lop if fid is not None}
    Xs, ys, Xv, yv = [base["X_train"]], [base["y_train"]], [base["X_val"]], [base["y_val"]]
    for lb, fid, _ in lop:
        if fid is not None:
            Xs.append(ds[fid]["train"])
            ys.append(np.array([lb] * len(ds[fid]["train"])))
            Xv.append(ds[fid]["val"])
            yv.append(np.array([lb] * len(ds[fid]["val"])))
    used = {fid: samples.split(fid) for fid in ds}
    X, y_code = np.concatenate(Xs), np.concatenate(ys)
    X_val, yv_code = np.concatenate(Xv), np.concatenate(yv)
    idx = {lb: i for i, lb in enumerate(labels)}
    y = np.array([idx[c] for c in y_code])
    y_val = np.array([idx[c] for c in yv_code])
    log(f"[train {job_id}] {len(labels)} món ({len(labels) - len(giu)} món mới), {len(y)} ảnh train, {len(y_val)} ảnh val")

    # 3. train + chấm (model cũ chấm bằng W0 đầy đủ, kể cả lớp vừa bỏ)
    W, b, info = fit(X, y, X_val, y_val, W0[giu], b0[giu], len(labels), cfg, log=lambda s: log(f"[train {job_id}] {s}"))
    p_old = train_head.softmax(X_val @ W0.T + b0)
    p_new = train_head.softmax(X_val @ W.T + b)

    # 4. so với model đang chạy, chọn ngưỡng
    g = danh_gia(p_old, chon.nhan_cu, p_new, labels, yv_code, base["codes"], cfg)
    foods_metrics, metrics = ghep_so_do(g, food_of)
    metrics["train"] = info

    # 5. ghi version + báo cáo
    manifest = {
        "backbone": manifest0["backbone"], "source": "system", "job_id": job_id, "parent": v_cur,
        "base_features": sha256_12(base_path),
        "samples": {str(fid): {s: sorted(r["sha1"] for r in samples.index(fid) if sp.get(r["group"]) == s)
                               for s in ("train", "val", "test")} for fid, sp in used.items()},
        "params": {"mode": "head", "augment": use_aug and MO_TA,
                   **{k: info[k] for k in ("optimizer", "balance", "lr", "l2", "max_iter", "early_stop", "init")}},
    }
    v = models.new_version(W, b, labels_json, metrics, manifest)
    for fid, sp in used.items():
        samples.khoa_tap(fid, sp)
    lap_sau_train(models, samples, cfg, v, lambda x: log(f"[train {job_id}] {x}"))
    log(f"[train {job_id}] xong: version {v}, top-1 val 30 món {g['base_top1_cu']:.2%} -> {g['base_top1_moi']:.2%}, "
        f"ngưỡng {g['threshold']:g}, model đang chạy vẫn là v{v_cur}")
    return {"version": v, "skipped": skipped,
            "metrics": {"base_top1": g["base_top1_moi"], "base_top1_before": g["base_top1_cu"], "foods": foods_metrics}}
