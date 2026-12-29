"""Chấm model mới (vừa train) và model đang chạy trên cùng tập val, chọn ngưỡng "Chưa rõ" cho model mới. Chỉ đo, không phán đạt
hay không đạt: lượt train nào chạy xong cũng ra version kèm báo cáo (bao_cao.py), admin đọc rồi chọn có dùng version đó không.

Chỗ dễ hiểu sai: thêm món thì bài toán khó hơn (31 lựa chọn thay vì 30), nên độ chính xác chung của model mới KHÔNG so thẳng với
model cũ. "Tốt hơn" nghĩa là BIẾT THÊM món mới mà KHÔNG QUÊN món cũ, nên phải tách ra 3 số: điểm 30 món gốc trước và sau, điểm
từng món cũ trước và sau, điểm từng món mới. Module thuần: chỉ numpy, không đọc / ghi file.
"""
import numpy as np

from nguong import bang_nguong, chon_nguong


def _top1_theo_mon(pred_codes, true_codes, mon):
    m = true_codes == mon
    n = int(m.sum())
    return (float((pred_codes[m] == mon).mean()) if n else None), n


def danh_gia(p_cu, nhan_cu, p_moi, nhan_moi, y_val, mon_goc, cfg):
    """Chấm model mới so với model đang chạy trên CÙNG tập val.

    p_cu (n, N_cu), nhan_cu: xác suất + danh sách mã món của version đang chạy (món mới không có trong đó).
    p_moi (n, N_moi), nhan_moi: của model mới.
    y_val (n,): mã món đúng của từng ảnh val (30 món gốc + món mới).
    mon_goc: 30 mã món gốc. Món mới = có trong nhan_moi mà không có trong nhan_cu.
    Trả dict: base_top1_cu / _moi (30 món gốc), foods (từng món mới), cu (từng món cũ, giảm nhiều nhất trước), threshold,
    threshold_table.
    """
    y = np.asarray(y_val)
    pred_cu = np.asarray(nhan_cu)[np.asarray(p_cu).argmax(1)]
    pred_moi = np.asarray(nhan_moi)[np.asarray(p_moi).argmax(1)]
    goc = np.isin(y, list(mon_goc))

    cu = []
    for m in nhan_cu:
        a, n = _top1_theo_mon(pred_cu, y, m)
        b, _ = _top1_theo_mon(pred_moi, y, m)
        if n:
            cu.append({"label": m, "n": n, "top1_cu": a, "top1_moi": b, "giam": round((a - b) * 100, 2)})
    foods = []
    for m in nhan_moi:
        if m not in nhan_cu:
            a, n = _top1_theo_mon(pred_moi, y, m)
            foods.append({"label": m, "n": n, "top1": a})

    idx = {m: i for i, m in enumerate(nhan_moi)}
    bang = bang_nguong(p_moi, np.array([idx.get(m, -1) for m in y]), cfg.NGUONG_BUOC)
    return {
        "base_top1_cu": float((pred_cu[goc] == y[goc]).mean()), "base_top1_moi": float((pred_moi[goc] == y[goc]).mean()),
        "foods": foods, "cu": sorted(cu, key=lambda r: -r["giam"]),
        "threshold": chon_nguong(bang, cfg.NGUONG_MUC_TIEU, cfg.NGUONG_MIN, cfg.NGUONG_MAX), "threshold_table": bang,
    }
