"""Train lại CẢ MODEL trên toàn bộ ảnh bằng GPU của Kaggle (mode "full" của POST /train).

  máy chủ AI (file này)                                       Kaggle (kaggle_train.py)
  1. chọn món, gói ảnh đã thu + model đang dùng ── gửi ──►    2. train cả model: 30VNFoods + ảnh đã thu (~45 phút)
  4. tải về, TỰ KIỂM LẠI, ghi version + báo cáo ◄── chờ ──    3. model mới + số liệu để kiểm

Khác cách A (train_flow.py, ~30 giây, chỉ học lớp cuối): học lại cả "mắt nhìn" của model, học được ảnh thêm của 30 món gốc
(vd ảnh chụp từ kiosk), và không cần có món mới.

- Ảnh khách quét (la_anh_quet) KHÔNG rời máy chủ, trừ khi bật config.KAGGLE_GUI_ANH_SCAN. Tập test của món mới cũng không
  gửi: để dành cho số liệu báo cáo.
- Model mới chạy trên máy này phải ra đúng kết quả lúc train, không thì coi là hỏng: kho model và kho ảnh không đổi gì. Còn hơn
  hay kém model đang dùng thì vẫn ghi version kèm báo cáo (bao_cao.py), KHÔNG tự đổi model: admin đọc báo cáo rồi chọn.
- AI tắt giữa chừng: bật lại thì JobRunner gọi lại run() với luot.viec đã nhớ, vào thẳng bước chờ, không gửi lại.

<AI_DATA_DIR>/kaggle/<job_id>/: goi/ (bộ dữ liệu gửi đi), lenh/ (script), ke_hoach.json, ket_qua/. Xong lượt thì xoá file nặng.

Thử đường gửi – train – tải về sau khi đăng nhập Kaggle (1 vòng, ít ảnh, KHÔNG đổi model):  python train_kaggle.py --thu
"""
import argparse
import contextlib
import hashlib
import json
import shutil
import sys
import time
import uuid
from pathlib import Path

import numpy as np

import kaggle_train
from bao_cao import lap_sau_train
from danh_gia import danh_gia
from kaggle_cli import LENH, Kaggle, LoiKaggle
from labels_map import to_dish_code
from model_store import file_tam, read_json, sha256_12, thay_file, write_json
from sample_store import doc_anh
from train_api import featurizer
from train_flow import JobFailed, anh_da_dung, chon_lop, da_hoc_roi, ghep_so_do, nhan_json, thieu_base
from train_head import softmax

BO_DU_LIEU, SCRIPT = "san-du-lieu-train", "san-train-toan-bo"  # tên trên Kaggle, trong tài khoản đang đăng nhập, riêng tư
FILE_KET_QUA = ("backbone.onnx", "head.npz", "base_features.npz", "kiem_tra.npz")


# ---------- 1. chọn ảnh, đóng gói, gửi ----------
def la_anh_quet(r):
    """Ảnh khách quét mà admin duyệt vào kho (Go đặt tên nhóm scan-<mã scan>, không gửi source)."""
    return r["source"] == "scan" or r["group"].startswith("scan-")


def chia_mon_goc(rows):
    """Tập của từng nhóm ảnh thêm của 1 món gốc: cứ 5 nhóm thì 1 nhóm để chấm, còn lại để học; nhóm đã dùng cho version
    trước giữ nguyên tập. Không có tập test: số liệu báo cáo của 30 món gốc lấy từ tập test của 30VNFoods."""
    tap = {r["group"]: r["split"] for r in rows if r.get("split")}
    moi = sorted({r["group"] for r in rows} - set(tap), key=lambda g: hashlib.sha1(g.encode()).hexdigest())
    thieu = (len(tap) + len(moi)) // 5 - sum(t == "val" for t in tap.values())
    return tap | {g: "val" if i < thieu else "train" for i, g in enumerate(moi)}


def chon_mon(foods, v, models, samples, cfg):
    """(ChonLop, kho chỉ gồm ảnh được gửi đi)."""
    kho = samples if cfg.KAGGLE_GUI_ANH_SCAN else samples.loc(lambda r: not la_anh_quet(r))
    chon = chon_lop(foods, v, models, kho, cfg)
    for s in chon.skipped:
        n = len(samples.index(s["food_id"])) - len(kho.index(s["food_id"]))
        if n:
            s["reason"] += f" (không tính {n} ảnh quét của khách: không gửi lên Kaggle)"
    for s in chon.bo:
        if {"train", "val"} <= set(samples.split(s["food_id"]).values()):
            raise JobFailed(f"{chon.names.get(s['label']) or s['label']} đang có trong model nhưng chỉ đủ ảnh khi tính cả ảnh "
                            "quét của khách, mà ảnh đó không gửi lên Kaggle: train kiểu này sẽ làm mất món đó. Thêm ảnh tự "
                            "chụp cho món này rồi bấm lại.", chon.skipped)
    return chon, kho


def cach_train(cfg):
    """Tham số học ghi vào manifest của version (báo cáo hiện lại, hoc_het_roi so)."""
    return {**kaggle_train.CACH_TRAIN, **cfg.KAGGLE_TRAIN}


def hoc_het_roi(chon, kho, models, v):
    """Version v đã là kết quả train toàn bộ trên đúng các món, các ảnh và cách học này: train nữa chỉ ra bản gần như cũ, mỗi lần
    tốn 45 phút GPU (cùng luật "không có gì mới thì không ra version" của train_flow)."""
    x = models.info(v)
    if (x["manifest"]["source"] != "kaggle" or not json.loads(json.dumps(cach_train(kho.cfg))).items() <= x["manifest"]["params"].items()
            or [(lb, lb in chon.not_dish) for lb, _, _ in chon.lop] != [(m["label"], m.get("not_dish", False)) for m in x["labels"]]):
        return False
    return anh_da_dung(x["manifest"]) == {f: {r["sha1"] for r in kho.index(f)} for f in [f for _, f, _ in chon.lop if f is not None] + list(chon.goc_them)}


def dong_goi(thu_muc, tai_khoan, chon, kho, models, v, cfg, thu):
    """Ghi goi/ (kaggle_train.doc_goi đọc), lenh/ và ke_hoach.json. Trả số ảnh gửi đi."""
    goi, lenh = thu_muc / "goi", thu_muc / "lenh"
    for d in (goi, lenh, thu_muc / "ket_qua"):
        shutil.rmtree(d, ignore_errors=True)
        d.mkdir(parents=True)
    backbone, W0, b0, *_ = models.load(v)
    nhan = [lb for lb, _, _ in chon.lop]
    anh, y, tap, ten, da_dung, tap_nhom, hong = [], [], [], [], {}, {}, []
    for fid, lb in [(fid, lb) for lb, fid, _ in chon.lop if fid is not None] + list(chon.goc_them.items()):
        rows = kho.index(fid)
        nhom = tap_nhom[fid] = chia_mon_goc(rows) if lb in chon.goc else kho.split(fid)
        da_dung[fid] = {t: sorted(r["sha1"] for r in rows if nhom[r["group"]] == t) for t in ("train", "val", "test")}
        for t in ("train", "val"):
            for s in da_dung[fid][t]:
                anh.append(kho.image_path(fid, s).read_bytes())
                if doc_anh(anh[-1]) is None:
                    hong.append(f"{chon.names.get(lb) or lb} ({fid}/{s}.jpg)")
                y.append(nhan.index(lb))
                tap.append(int(t == "val"))
                ten.append(f"{fid}/{s}.jpg")
    if hong:  # gửi đi thì Kaggle xếp hàng xong mới lỗi
        raise JobFailed(f"Kho có {len(hong)} ảnh hỏng, không đọc được nên chưa gửi gì lên Kaggle: {', '.join(hong[:5])}"
                        f"{'…' if len(hong) > 5 else ''}. Xoá các ảnh đó khỏi kho rồi bấm lại.", chon.skipped)
    np.savez(goi / "du_lieu.npz", W_cu=W0, b_cu=b0, anh=np.frombuffer(b"".join(anh), np.uint8),
             vi_tri=np.cumsum([0] + [len(a) for a in anh]), y=np.array(y, int), tap=np.array(tap, int), ten=np.array(ten, str))
    shutil.copyfile(backbone, goi / "backbone.onnx")

    ma_goi, so_do = uuid.uuid4().hex, models.info(v)["metrics"]
    chuan = read_json(cfg.MODEL_DIR / "preprocess.json")
    write_json(goi / "cau_hinh.json", {
        "ma_goi": ma_goi, "nhan": nhan, "nhan_cu": chon.nhan_cu, "goc": chon.goc, "giu": [i for _, _, i in chon.lop],
        "top1_dang_chay": so_do.get("val_top1"), "so_anh_goc": cfg.KAGGLE_SO_ANH_GOC,
        "tien_xu_ly": {k: chuan[k] for k in ("resize", "crop", "mean", "std")},
        "train": {**cfg.KAGGLE_TRAIN, **(cfg.KAGGLE_THU if thu else {})}})
    write_json(goi / "dataset-metadata.json", {"title": "SAN du lieu train", "id": f"{tai_khoan}/{BO_DU_LIEU}",
                                               "licenses": [{"name": "CC-BY-NC-SA-4.0"}]})  # như 30VNFoods
    dong = "\nMA_GOI = None "
    truoc, sau = Path(kaggle_train.__file__).read_text(encoding="utf-8").split(dong)
    (lenh / "train.py").write_text(f'{truoc}\nMA_GOI = "{ma_goi}" {sau}', encoding="utf-8")
    write_json(lenh / "kernel-metadata.json", {
        "id": f"{tai_khoan}/{SCRIPT}", "title": "SAN train toan bo", "code_file": "train.py", "language": "python",
        "kernel_type": "script", "is_private": True, "enable_gpu": True, "enable_internet": False,
        "machine_shape": cfg.KAGGLE_MAY, "dataset_sources": [f"{tai_khoan}/{BO_DU_LIEU}", cfg.KAGGLE_BO_ANH],
        "competition_sources": [], "kernel_sources": [], "model_sources": []})
    write_json(thu_muc / "ke_hoach.json", {
        "ma_goi": ma_goi, "version": v, "lop": chon.lop, "nhan_cu": chon.nhan_cu, "goc": chon.goc,
        "not_dish": sorted(chon.not_dish), "skipped": chon.skipped, "samples": da_dung, "tap": tap_nhom,
        "params": cach_train(cfg)})
    return len(anh)


def gui(thu_muc, kg, luot, foods, v, models, samples, cfg, thu):
    """Gói, gửi, cho Kaggle chạy. Trả việc đã giao {"ref", "url", "luc"} (đã nhớ vào lượt)."""
    chon, kho = chon_mon(foods, v, models, samples, cfg)
    if not thu:
        base = models.base_features(models.info(v)["manifest"]["backbone"])
        if not base.is_file():  # báo cáo cần file này: báo trước khi học 2 giờ
            raise JobFailed(thieu_base(base), chon.skipped)
        if hoc_het_roi(chon, kho, models, v):
            raise JobFailed(f"Model đang dùng (v{v}) đã học đúng bộ ảnh này ở lượt trước, train nữa cũng ra gần như cũ nên không "
                            "chạy. Thêm ảnh mới rồi bấm lại.", chon.skipped)
        for x in models.con_cua(v):
            if hoc_het_roi(chon, kho, models, x["version"]):
                raise JobFailed(da_hoc_roi(x["version"]), chon.skipped)
    luot.bao("Đang kiểm tài khoản Kaggle")
    tai_khoan, gio = kg.tai_khoan(), kg.gio_gpu_con()
    if gio is not None and gio < cfg.KAGGLE_GIO_GPU_TOI_THIEU:
        raise JobFailed(f"Tài khoản Kaggle chỉ còn {gio:g} giờ GPU tuần này, 1 lượt cần khoảng {cfg.KAGGLE_GIO_GPU_TOI_THIEU:g} "
                        "giờ. Kaggle cấp lại giờ mỗi tuần, bấm lại sau.", chon.skipped)
    n = dong_goi(thu_muc, tai_khoan, chon, kho, models, v, cfg, thu)
    luot.bao(f"Đang gửi model đang dùng{f' và {n} ảnh đã thu' if n else ''} lên Kaggle")
    kg.gui_goi(thu_muc / "goi", f"{tai_khoan}/{BO_DU_LIEU}", nghi=cfg.KAGGLE_NGHI_GUI)
    ref, url = kg.day(thu_muc / "lenh", f"{tai_khoan}/{SCRIPT}", cfg.KAGGLE_TRAIN["han_giay"] + 3600)
    viec = {"ref": ref, "url": url, "luc": time.time()}
    luot.nho(viec)
    luot.bao("Kaggle đã nhận, đang xếp hàng chờ GPU", url)
    return viec


# ---------- 2. chờ, tải về ----------
def thu_toi_khi_duoc(viec_lam, cau, luot, cfg, han):
    """Gọi viec_lam() tới khi nó trả True. Mất mạng thì hỏi lại, không bỏ lượt: Kaggle vẫn đang train."""
    while True:
        try:
            if viec_lam():
                return
            loi = "Kaggle chạy quá lâu"
        except LoiKaggle as e:
            loi = str(e)
            luot.bao(f"{cau}, sẽ thử lại ({e})")
        if time.time() > han:
            raise JobFailed(f"Đã chờ quá lâu mà chưa lấy được model mới: {loi}. Model đang dùng không đổi.")
        luot.cho(cfg.KAGGLE_HOI_LAI)


def cho_va_tai(kg, ref, ra, luot, cfg, han):
    def xong():
        trang_thai, loi = kg.trang_thai(ref)
        if trang_thai == "huy":
            raise JobFailed("Lượt này đã bị dừng trên trang Kaggle. Model đang dùng không đổi.")
        if trang_thai == "loi":
            raise JobFailed(f"Kaggle báo lượt train bị lỗi: {loi or 'mở trang Kaggle của lượt này để xem'}. "
                            "Model đang dùng không đổi.")
        if trang_thai == "cho":
            luot.bao("Đang xếp hàng chờ GPU của Kaggle, có khi mất cả giờ")
        elif trang_thai == "chay":
            luot.bao(kg.tien_do(ref, cfg.KAGGLE_NGHE_LOG) or "Kaggle đang chuẩn bị máy")
        return trang_thai == "xong"

    def tai():
        luot.bao("Kaggle đã train xong, đang tải model mới về")
        kg.tai_ket_qua(ref, ra)
        return True

    thu_toi_khi_duoc(xong, "Chưa hỏi được Kaggle", luot, cfg, han)
    thu_toi_khi_duoc(tai, "Chưa tải được model mới", luot, cfg, han)


# ---------- 3. kiểm lại, nhận model ----------
def khop(a, b):
    """Hai bên tính ra cùng một đặc trưng cho cùng các ảnh. Vài ảnh lệch nhẹ là bình thường: PIL và OpenCV giải nén JPEG khác."""
    cos = (a * b).sum(1) / np.maximum(np.linalg.norm(a, axis=1) * np.linalg.norm(b, axis=1), 1e-9)
    return float((cos > 0.99).mean()) >= 0.9


def kiem(thu_muc, kh, clf, models, prep, cfg):
    """Kiểm model mới chạy đúng trên máy này rồi chấm nó. Trả (W, b, hàm đặc trưng của backbone mới, số đo)."""
    ra = thu_muc / "ket_qua"
    kq = read_json(ra / "ket_qua.json") if (ra / "ket_qua.json").is_file() else {}
    if kq.get("ma_goi") != kh["ma_goi"]:
        raise JobFailed("Kaggle chạy xong nhưng không trả kết quả của lượt này. Mở trang Kaggle của lượt này để xem lỗi. "
                        "Model đang dùng không đổi.")
    if not kq["ok"]:
        raise JobFailed(kq["loi"])
    thieu = [t for t in FILE_KET_QUA if not (ra / t).is_file()]
    if thieu:
        raise JobFailed(f"Kết quả Kaggle trả về thiếu file {', '.join(thieu)}. Model đang dùng không đổi, bấm lại.")
    if clf.version != kh["version"]:
        raise JobFailed(f"Model đang dùng đã đổi từ v{kh['version']} sang v{clf.version} trong lúc train nên không so được. Bấm lại.")

    _, W0, b0, *_ = models.load(kh["version"])
    with np.load(ra / "head.npz") as z:
        W, b = z["W"], z["b"]
    with np.load(ra / "base_features.npz") as z:  # không đụng X_train (cả trăm MB)
        X_goc, y_goc = z["X_val"].astype(np.float32), np.array([to_dish_code(x) for x in z["labels"]])[z["y_val"]]
    with np.load(ra / "kiem_tra.npz") as z:
        X_goc_cu, hang, vi_tri, du_lieu = z["X_val_cu"].astype(np.float32), z["hang"], z["vi_tri"], z["anh"].tobytes()
    ft_cu, ft_moi = featurizer(clf.snapshot().features, prep), featurizer(clf.mo_backbone(ra / "backbone.onnx"), prep)
    mau = [doc_anh(du_lieu[i:j]) for i, j in zip(vi_tri, vi_tri[1:])]
    if not khop(ft_moi(mau), X_goc[hang]):
        raise JobFailed("Model mới chạy trên máy chủ ra kết quả khác lúc train trên Kaggle nên không dùng. Model đang dùng "
                        "không đổi, báo người phụ trách AI.")
    if not khop(ft_cu(mau), X_goc_cu[hang]):
        raise JobFailed("Kaggle chấm model đang dùng ra kết quả khác máy chủ nên không so được với model mới. Model đang dùng "
                        "không đổi, báo người phụ trách AI.")

    # ảnh val = 30 món gốc + các món đã thêm (điểm và ngưỡng của version tính trên phần này) + ảnh thêm của món gốc (chấm riêng,
    # không trộn vào điểm 30 món gốc)
    nhan, X_cu, X_moi, y = [lb for lb, _, _ in kh["lop"]], X_goc_cu, X_goc, y_goc
    them = kaggle_train.doc_goi(thu_muc / "goi")[1]["val"]
    if them:
        anh = [doc_anh(a) for _, a, _ in them]
        X_cu, X_moi = np.concatenate([X_cu, ft_cu(anh)]), np.concatenate([X_moi, ft_moi(anh)])
        y = np.concatenate([y, [nhan[k] for *_, k in them]])
    them_goc = np.isin(y, kh["goc"]) & (np.arange(len(y)) >= len(y_goc))
    p_cu, p_moi = softmax(X_cu @ W0.T + b0), softmax(X_moi @ W.T + b)
    g = danh_gia(p_cu[~them_goc], kh["nhan_cu"], p_moi[~them_goc], nhan, y[~them_goc], kh["goc"], cfg)
    dung_cu = np.array(kh["nhan_cu"])[p_cu.argmax(1)] == y
    dung_moi = np.array(nhan)[p_moi.argmax(1)] == y

    _, so_do = ghep_so_do(g, {lb: fid for lb, fid, _ in kh["lop"] if fid is not None})
    so_do["train"] = {k: kq.get(k) for k in ("vong", "so_anh", "may", "torch", "giay")}
    if them_goc.any():
        so_do["added_base"] = {"images": int(them_goc.sum()), "top1_before": float(dung_cu[them_goc].mean()),
                               "top1": float(dung_moi[them_goc].mean())}
    return W, b, ft_moi, so_do


def nhan_model(job_id, thu_muc, kh, viec, W, b, ft_moi, so_do, models, samples, cfg, log):
    """Đưa model mới vào kho và lập báo cáo. Trả số version."""
    ra = thu_muc / "ket_qua"
    backbone = models.add_backbone(ra / "backbone.onnx")
    dac_trung = models.base_features(backbone)
    dac_trung.parent.mkdir(parents=True, exist_ok=True)
    tam = file_tam(dac_trung, ".npz")
    shutil.copyfile(ra / "base_features.npz", tam)
    thay_file(tam, dac_trung)
    for fid in samples.foods():  # tính sẵn cho backbone mới: lúc thêm ảnh Go chỉ chờ 15 giây
        samples.bu_dac_trung(fid, (models.duoi_dac_trung(backbone), ft_moi))
    for fid in kh["samples"]:  # báo cáo chấm cả model đang dùng trên các ảnh này: ảnh thêm lúc dùng backbone khác thì chưa tính
        samples.bu_dac_trung(int(fid))
    nhan = nhan_json(kh["lop"], kh.get("not_dish", ()))  # lượt gửi đi bằng bản AI trước 28/12 chưa ghi not_dish
    v = models.new_version(W, b, nhan, so_do, {
        "backbone": backbone, "source": "kaggle", "job_id": job_id, "parent": kh["version"],
        "base_features": sha256_12(dac_trung), "samples": kh["samples"],
        "params": {"mode": "full", "kaggle": viec["url"], **(kh.get("params") or cach_train(cfg))}})
    for fid, tap in kh["tap"].items():
        samples.khoa_tap(int(fid), tap)
    lap_sau_train(models, samples, cfg, v, lambda x: log(f"[train {job_id}] {x}"))
    return v


def don(thu_muc):
    """Xoá file nặng của lượt đã kết thúc (cả trăm MB), giữ ke_hoach.json, ket_qua.json và log để tra cứu."""
    for p in list(thu_muc.rglob("*")):
        if p.suffix in (".onnx", ".npz"):
            with contextlib.suppress(OSError):
                p.unlink()


def run(job_id, foods, luot, clf, models, samples, prep, cfg, log=print, lenh=LENH, thu=False):
    """foods: như train_flow.run. Trả {"version", "skipped", "metrics"}; lỗi -> JobFailed; admin huỷ -> DaHuy.
    thu: lượt chạy thử, kiểm mọi thứ rồi dừng, không ghi version ("version": None)."""
    thu_muc = Path(cfg.AI_DATA_DIR) / "kaggle" / str(job_id)
    kg, skipped = Kaggle(lenh, luot.da_huy), []
    try:
        viec = luot.viec or gui(thu_muc, kg, luot, foods, clf.version, models, samples, cfg, thu)
        kh = read_json(thu_muc / "ke_hoach.json")
        skipped = kh["skipped"]
        # AI vừa bật lại sau cả đêm: mạng có thể chưa lên, vẫn cho thêm nửa giờ
        han = max(viec["luc"] + cfg.KAGGLE_CHO_TOI_DA, time.time() + 1800)
        cho_va_tai(kg, viec["ref"], thu_muc / "ket_qua", luot, cfg, han)
        luot.bao("Đã tải về, máy chủ đang kiểm lại model mới")
        W, b, ft_moi, so_do = kiem(thu_muc, kh, clf, models, prep, cfg)
        out = {"skipped": skipped, "metrics": {k: so_do[k] for k in ("base_top1", "base_top1_before", "foods", "added_base") if k in so_do}}
        if thu:
            return {"version": None, **out}
        luot.cho(0)  # từ đây ghi vào kho: bấm Dừng không dừng nữa
        v = nhan_model(job_id, thu_muc, kh, viec, W, b, ft_moi, so_do, models, samples, cfg, log)
        log(f"[train {job_id}] xong: version {v}, top-1 val 30 món {so_do['base_top1_before']:.2%} -> {so_do['base_top1']:.2%}, "
            f"model đang chạy vẫn là v{kh['version']}")
        return {"version": v, **out}
    except LoiKaggle as e:
        raise JobFailed(str(e), skipped) from None
    except JobFailed as e:
        e.skipped = e.skipped or skipped
        raise
    finally:
        don(thu_muc)


def main():
    ap = argparse.ArgumentParser(description="Lượt train thử trên Kaggle: 1 vòng, ít ảnh, không đổi model")
    ap.add_argument("--thu", action="store_true", required=True, help="bắt buộc ghi: lượt thật thì bấm nút trên web")
    ap.parse_args()
    import config
    from classifier import make_classifier
    from console import use_utf8_output
    from jobs import Luot
    from preprocess import Preprocessor
    from sample_store import SampleStore
    from train_api import dang_chay

    use_utf8_output()
    for p in (config.AI_DATA_DIR / "jobs").glob("*.json"):
        j = read_json(p)
        if j.get("mode") == "full" and j.get("status") == "Running":
            sys.exit(f"Lượt train {j['job_id']} đang chạy trên Kaggle, chờ xong rồi hãy chạy thử.")
    clf, prep = make_classifier(), Preprocessor(config.MODEL_DIR / "preprocess.json")
    if not clf.can_train:
        sys.exit(f"Chưa train được: {clf.split_error}")
    samples = SampleStore(config.AI_DATA_DIR, config, dang_chay(clf, prep))
    da_in = [""]

    def bao(job):
        if job.get("progress") not in (None, da_in[0]):
            da_in[0] = job["progress"]
            print(f"{time.strftime('%H:%M:%S')}  {da_in[0]}", flush=True)

    try:
        out = run("thu", [{"food_id": f, "label": samples.label(f)} for f in samples.foods()], Luot({"job_id": "thu"}, bao),
                  clf, clf.store, samples, prep, config, thu=True)
    except JobFailed as e:
        sys.exit(f"CHƯA CHẠY ĐƯỢC: {e}")
    except KeyboardInterrupt:
        sys.exit("Đã dừng ở máy này. Phần đã giao cho Kaggle vẫn chạy tới khi xong.")
    print(f"CHẠY ĐƯỢC: gửi, train, tải về và kiểm lại đều ổn. Model đang dùng không đổi.\n"
          f"(Lượt thử đúng {out['metrics']['base_top1']:.1%} ảnh 30 món gốc; điểm này không có ý nghĩa vì chỉ học 1 vòng trên ít ảnh.)")


if __name__ == "__main__":
    main()
