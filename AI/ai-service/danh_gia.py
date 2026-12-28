"""Cổng kiểm định G1–G4: model mới (vừa train) có được thay model đang chạy không. Dùng chung cho mọi cách train (A, B, C).

Chỗ dễ hiểu sai: thêm món thì bài toán khó hơn (31 lựa chọn thay vì 30), nên "độ chính xác chung" của model mới KHÔNG so
thẳng với model cũ. "Tốt hơn" nghĩa là: BIẾT THÊM món mới mà KHÔNG QUÊN món cũ. Vì vậy chấm 4 tiêu chí trên tập val:

  G1  Không quên món cũ (tổng):    top-1 val của 30 món GỐC giảm <= 1,5 điểm so với version đang chạy
                                    (sai số đo của 2.515 ảnh val ở mức 87% là ±1,3 điểm -> giảm <= 1,5 ≈ "không khác thật")
  G2  Không quên món cũ (từng món): không món nào của version đang chạy giảm > 5 điểm
                                    (món mới hay "nuốt" đúng 1 món cũ giống nó; G1 tính trung bình nên không thấy)
  G3  Học được món mới:             top-1 val TỪNG món mới >= 80%, đo trên >= 20 ảnh
  G4  Vẫn dùng được với ngưỡng:     ở ngưỡng mới (nguong.py), phần ảnh giữ lại đúng >= 93% và giữ lại >= 75% ảnh

Số mặc định ở config.py, là số khởi điểm (chỉnh sau thí nghiệm E1, E2). Không đạt -> câu giải thích tiếng Việt cho admin
(Go trả nguyên vào trường "error" của lượt train). Module thuần: chỉ numpy, không đọc / ghi file.
"""
import numpy as np

from nguong import bang_nguong, chon_nguong, tai_nguong


def _top1_theo_mon(pred_codes, true_codes, mon):
    m = true_codes == mon
    n = int(m.sum())
    return (float((pred_codes[m] == mon).mean()) if n else None), n


def ten(code, names):
    """Tên hiện cho admin: names[code] nếu có (Go / labels.json), không thì mã món bỏ gạch dưới."""
    return (names or {}).get(code) or code.replace("_", " ").capitalize()


def danh_gia(p_cu, nhan_cu, p_moi, nhan_moi, y_val, mon_goc, cfg, names=None):
    """Chấm model mới so với model đang chạy trên CÙNG tập val.

    p_cu (n, N_cu), nhan_cu: xác suất + danh sách mã món của version đang chạy (món mới không có trong đó).
    p_moi (n, N_moi), nhan_moi: của model mới.
    y_val (n,): mã món đúng của từng ảnh val (30 món gốc + món mới).
    mon_goc: 30 mã món gốc (cho G1). Món mới = có trong nhan_moi mà không có trong nhan_cu.
    Trả dict: pass, checks (G1..G4), messages (tiếng Việt), threshold, threshold_table, base_top1_cu / _moi, foods, cu.
    """
    y = np.asarray(y_val)
    pred_cu = np.asarray(nhan_cu)[np.asarray(p_cu).argmax(1)]
    pred_moi = np.asarray(nhan_moi)[np.asarray(p_moi).argmax(1)]
    mon_moi = [m for m in nhan_moi if m not in set(nhan_cu)]
    checks, msgs = [], []

    # G1: 30 món gốc
    goc = np.isin(y, list(mon_goc))
    t1_cu = float((pred_cu[goc] == y[goc]).mean()) if goc.any() else None
    t1_moi = float((pred_moi[goc] == y[goc]).mean()) if goc.any() else None
    giam = (t1_cu - t1_moi) * 100 if goc.any() else 0.0
    g1 = goc.any() and giam <= cfg.G1_GIAM_TOI_DA
    checks.append({"id": "G1", "pass": bool(g1), "value": round(giam, 2), "limit": cfg.G1_GIAM_TOI_DA,
                   "detail": f"top-1 val 30 món gốc {t1_cu:.2%} -> {t1_moi:.2%}" if goc.any() else "không có ảnh val 30 món gốc"})
    if not goc.any():
        msgs.append("Thiếu dữ liệu kiểm tra 30 món gốc (base_features): không chấm được, giữ model cũ.")
    elif not g1:
        msgs.append(f"Model mới làm 30 món gốc đúng ít đi {giam:.1f} điểm ({t1_cu:.1%} -> {t1_moi:.1%}, cho phép ≤ "
                    f"{cfg.G1_GIAM_TOI_DA:g})."
                    + (" Món mới đang lấn món cũ: kiểm lại ảnh món mới (sai món, lẫn món khác)." if mon_moi else ""))

    # G2: từng món của version đang chạy
    cu = []
    for m in nhan_cu:
        a, n = _top1_theo_mon(pred_cu, y, m)
        b, _ = _top1_theo_mon(pred_moi, y, m)
        if n:
            cu.append({"label": m, "n": n, "top1_cu": a, "top1_moi": b, "giam": round((a - b) * 100, 2)})
    te = max(cu, key=lambda r: r["giam"]) if cu else None
    g2 = te is None or te["giam"] <= cfg.G2_GIAM_TOI_DA
    checks.append({"id": "G2", "pass": bool(g2), "value": te["giam"] if te else 0.0, "limit": cfg.G2_GIAM_TOI_DA,
                   "detail": f"giảm nhiều nhất: {te['label']} {te['top1_cu']:.2%} -> {te['top1_moi']:.2%}" if te else ""})
    if not g2:
        # món mới nào hay bị đoán thay cho món cũ này
        m_te = y == te["label"]
        nham = [p for p in pred_moi[m_te] if p != te["label"]]
        thu_pham = max(set(nham), key=nham.count) if nham else None
        loi = f"{ten(thu_pham, names)} làm " if thu_pham in mon_moi else ""
        msgs.append(f"{loi}{ten(te['label'], names)} tụt {te['giam']:.0f} điểm ({te['top1_cu']:.0%} -> {te['top1_moi']:.0%}, "
                    f"cho phép ≤ {cfg.G2_GIAM_TOI_DA:g}): 2 món quá giống nhau, thêm ảnh khác biệt của 2 món.")

    # G3: từng món mới
    foods = []
    for m in mon_moi:
        a, n = _top1_theo_mon(pred_moi, y, m)
        ok = n >= cfg.MIN_VAL and a is not None and a >= cfg.G3_TOP1_TOI_THIEU
        foods.append({"label": m, "n": n, "top1": a, "pass": ok})
        if n < cfg.MIN_VAL:
            msgs.append(f"{ten(m, names)} chỉ có {n} ảnh kiểm tra (cần ≥ {cfg.MIN_VAL}). Thêm 1 nhóm ảnh nữa (video / đợt chụp khác).")
        elif not ok:
            msgs.append(f"{ten(m, names)} đạt {a:.0%} trên {n} ảnh kiểm tra (cần ≥ {cfg.G3_TOP1_TOI_THIEU:.0%}). "
                        f"Thêm ảnh chụp ở chỗ / ánh sáng / bát đĩa khác.")
    g3 = all(f["pass"] for f in foods)
    checks.append({"id": "G3", "pass": bool(g3), "value": min((f["top1"] or 0) for f in foods) if foods else None,
                   "limit": cfg.G3_TOP1_TOI_THIEU, "detail": f"{len(foods)} món mới"})

    # G4: ngưỡng mới
    idx = {m: i for i, m in enumerate(nhan_moi)}
    y_idx = np.array([idx.get(m, -1) for m in y])
    bang = bang_nguong(p_moi, y_idx, cfg.NGUONG_BUOC)
    t = chon_nguong(bang, cfg.NGUONG_MUC_TIEU, cfg.NGUONG_MIN, cfg.NGUONG_MAX)
    r = tai_nguong(bang, t)
    g4 = r["acc_kept"] >= cfg.G4_ACC_KEPT_TOI_THIEU and r["coverage"] >= cfg.G4_COVERAGE_TOI_THIEU
    checks.append({"id": "G4", "pass": bool(g4), "value": {"acc_kept": round(r["acc_kept"], 4), "coverage": round(r["coverage"], 4)},
                   "limit": {"acc_kept": cfg.G4_ACC_KEPT_TOI_THIEU, "coverage": cfg.G4_COVERAGE_TOI_THIEU},
                   "detail": f"ngưỡng {t:g}"})
    if not g4:
        vi_sao = ("model mới kém tự tin, khách sẽ hay gặp \"Chưa rõ\"" if r["coverage"] < cfg.G4_COVERAGE_TOI_THIEU
                  else "model mới đoán sai nhiều ngay cả khi tự tin")
        msgs.append(f"Ở ngưỡng {t:g}, model mới giữ lại {r['coverage']:.0%} ảnh và đúng {r['acc_kept']:.0%} trong số đó "
                    f"(cần ≥ {cfg.G4_COVERAGE_TOI_THIEU:.0%} / ≥ {cfg.G4_ACC_KEPT_TOI_THIEU:.0%}): {vi_sao}.")

    ok = all(c["pass"] for c in checks)
    return {
        "pass": bool(ok), "checks": checks, "messages": msgs,
        "threshold": t, "threshold_table": bang,
        "base_top1_cu": t1_cu, "base_top1_moi": t1_moi,
        "foods": foods, "cu": sorted(cu, key=lambda r: -r["giam"]),
    }
