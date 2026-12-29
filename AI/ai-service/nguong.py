"""Bảng ngưỡng của 1 version model: ngưỡng tự tính lại mỗi lần train, admin chỉ xem.

Ngưỡng t: ảnh có xác suất cao nhất < t thì app báo "Chưa rõ" thay vì đoán bừa.
  coverage(t) = tỉ lệ ảnh được GIỮ LẠI (xác suất cao nhất >= t)
  acc_kept(t) = độ chính xác TRONG phần giữ lại
t càng cao: giữ lại ít ảnh hơn nhưng đúng hơn. Thêm món làm phân bố độ tự tin đổi, nên mỗi version chọn lại:
  ngưỡng NHỎ NHẤT có acc_kept >= mục tiêu (config.NGUONG_MUC_TIEU = mức của v1 ở 0,6, ~94,9%), kẹp trong [0.4, 0.9].
  Chất lượng giữ bằng v1, ngưỡng tự đổi.
Tính trên VAL (bảng cũ model/threshold_table.csv của notebook tính trên TEST, nên số hơi khác).
Module thuần: chỉ numpy, không đọc / ghi file.
"""
import numpy as np


def bang_nguong(probs, y, thresholds):
    """probs (n, N) xác suất, y (n,) chỉ số món đúng -> [{"t", "coverage", "acc_kept", "kept"}, ...]."""
    probs = np.asarray(probs)
    y = np.asarray(y)
    conf = probs.max(axis=1)
    correct = probs.argmax(axis=1) == y
    rows = []
    for t in thresholds:
        keep = conf >= t
        n = int(keep.sum())
        rows.append({
            "t": float(t),
            "coverage": float(keep.mean()) if len(y) else 0.0,
            "acc_kept": float(correct[keep].mean()) if n else 0.0,
            "kept": n,
        })
    return rows


def chon_nguong(bang, muc_tieu, lo, hi):
    """Ngưỡng nhỏ nhất có acc_kept >= muc_tieu, kẹp trong [lo, hi]. Không ngưỡng nào đạt -> hi (chặt nhất cho phép)."""
    for r in sorted(bang, key=lambda r: r["t"]):
        if r["kept"] and r["acc_kept"] >= muc_tieu:
            return float(min(max(r["t"], lo), hi))
    return float(hi)
