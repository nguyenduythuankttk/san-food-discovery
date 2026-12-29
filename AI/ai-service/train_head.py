"""Cách A: train LẠI LỚP CUỐI trên đặc trưng tính sẵn (CPU, vài giây tới ~1 phút).

Nguyên lý:
  ảnh ─► backbone (ĐÓNG BĂNG, không học) ─► f (2048 số) ─► logits = f · Wᵀ + b ─► softmax ─► xác suất N món
  Chỉ học W (N×2048) và b (N): đây là HỒI QUY SOFTMAX (multinomial logistic regression) — bài toán lồi, luôn hội tụ về
  cùng một nghiệm tốt nhất, nên ổn định, ít phải chỉnh tay. Không cần GPU, không cần ảnh gốc 30VNFoods, chỉ cần numpy.
  Lượt nào cũng train trên đặc trưng 30 món GỐC + món mới: train riêng món mới thì model quên món cũ (quên thảm hoạ,
  thí nghiệm E1 ở AI/tools/thi_nghiem_quen.py đo bằng số).

Các bước trong fit():
  1. Khởi tạo: hàng món cũ = W, b của version đang chạy. Hàng món mới = trung bình đặc trưng train của món đó, chuẩn hoá
     về cùng độ dài trung bình các hàng cũ (hội tụ nhanh hơn khởi tạo 0); bias = trung bình bias cũ.
  2. Trọng số lớp tỉ lệ nghịch số ảnh train mỗi món (30 món gốc ~586 ảnh/món, món mới ~100 -> món mới được "nói to" hơn).
  3. Hàm mất mát: cross-entropy có trọng số + phạt L2 nhẹ (giữ W nhỏ, đỡ học thuộc ảnh train).
  4. Tối ưu Adam trên cả lô, tối đa HEAD_SO_VONG vòng, DỪNG SỚM khi top-1 val CÂN BẰNG không tăng HEAD_DUNG_SOM vòng;
     trả về W, b TỐT NHẤT theo top-1 val cân bằng (trung bình top-1 từng món có ảnh val). Không chọn theo top-1 chung:
     2.515 ảnh val 30 món gốc + 20 ảnh val món mới -> món mới chỉ là 0,8% của top-1 chung, lớp mới gần như không học
     (lượt thật #12: dừng ở vòng 41, Tàu hũ val 60%; chọn theo cân bằng: 85%, 30 món 87,28% -> 86,60%).
"""
import time

import numpy as np


def softmax(z):
    z = z - z.max(axis=1, keepdims=True)
    e = np.exp(z)
    return e / e.sum(axis=1, keepdims=True)


def khoi_tao(W0, b0, X, y, n_classes):
    """W, b ban đầu (n_classes hàng): K0 hàng đầu chép từ version đang chạy, hàng món mới = trung bình đặc trưng."""
    K0, D = W0.shape
    W = np.zeros((n_classes, D), np.float32)
    b = np.zeros(n_classes, np.float32)
    W[:K0], b[:K0] = W0, b0
    norm = float(np.linalg.norm(W0, axis=1).mean()) if K0 else 1.0  # chưa có lớp cũ (test) -> độ dài 1
    bias = float(b0.mean()) if K0 else 0.0
    for k in range(K0, n_classes):
        m = X[y == k].mean(axis=0) if np.any(y == k) else np.zeros(D, np.float32)
        W[k] = m / max(float(np.linalg.norm(m)), 1e-9) * norm
        b[k] = bias
    return W, b


def trong_so_lop(y, n_classes):
    """w_c = n / (K · n_c): món ít ảnh được nhân hệ số lớn hơn; trung bình theo ảnh = 1."""
    counts = np.bincount(y, minlength=n_classes).astype(np.float64)
    w = np.where(counts > 0, len(y) / (n_classes * np.maximum(counts, 1)), 0.0)
    return w.astype(np.float32)


def top1(W, b, X, y):
    return float(((X @ W.T + b).argmax(1) == y).mean()) if len(y) else 0.0


def top1_hai_kieu(W, b, X, y):
    """(top-1 chung, top-1 cân bằng = trung bình top-1 từng món có trong y) trên cùng 1 lần tính logits."""
    if not len(y):
        return 0.0, 0.0
    dung = ((X @ W.T + b).argmax(1) == y).astype(np.float64)
    n = np.bincount(y)
    co = n > 0
    return float(dung.mean()), float((np.bincount(y, weights=dung)[co] / n[co]).mean())


def fit(X, y, Xv, yv, W0, b0, n_classes, cfg, init="mean", log=None):
    """X (n, D) float32, y (n,) chỉ số món; Xv, yv: val. W0 (K0, D), b0: version đang chạy (K0 <= n_classes).
    init: "mean" (mặc định) | "zero" (hàng món mới = 0, để so sánh). Trả (W, b, info)."""
    t0 = time.time()
    X = np.ascontiguousarray(X, np.float32)
    Xv = np.ascontiguousarray(Xv, np.float32)
    if init == "zero":
        W, b = khoi_tao(W0, b0, X[:0], y[:0], n_classes)
        W[len(W0):] = 0
        b[len(W0):] = 0
    else:
        W, b = khoi_tao(W0, b0, X, y, n_classes)
    cw = trong_so_lop(y, n_classes)
    sw = cw[y]                     # trọng số từng ảnh
    sw = sw / sw.sum()
    Y = np.zeros((len(y), n_classes), np.float32)
    Y[np.arange(len(y)), y] = 1

    lr, l2 = cfg.HEAD_LR, cfg.HEAD_L2
    b1, b2, eps = 0.9, 0.999, 1e-8
    mW, vW, mb, vb = np.zeros_like(W), np.zeros_like(W), np.zeros_like(b), np.zeros_like(b)
    acc, bal = top1_hai_kieu(W, b, Xv, yv)
    best = (bal, W.copy(), b.copy(), 0, acc)  # chọn theo top-1 CÂN BẰNG, giữ kèm top-1 chung của đúng vòng đó
    start_top1, start_bal = acc, bal
    lich_su = [[0, None, acc, bal]]
    con_lai = cfg.HEAD_DUNG_SOM
    for it in range(1, cfg.HEAD_SO_VONG + 1):
        P = softmax(X @ W.T + b)                     # (n, K)
        G = (P - Y) * sw[:, None]                    # đạo hàm cross-entropy có trọng số theo logits
        gW = G.T @ X + l2 * W
        gb = G.sum(axis=0)
        mW = b1 * mW + (1 - b1) * gW
        vW = b2 * vW + (1 - b2) * gW * gW
        mb = b1 * mb + (1 - b1) * gb
        vb = b2 * vb + (1 - b2) * gb * gb
        c1, c2 = 1 - b1 ** it, 1 - b2 ** it
        W -= lr * (mW / c1) / (np.sqrt(vW / c2) + eps)
        b -= lr * (mb / c1) / (np.sqrt(vb / c2) + eps)
        acc, bal = top1_hai_kieu(W, b, Xv, yv)
        if bal > best[0] + 1e-9:
            best, con_lai = (bal, W.copy(), b.copy(), it, acc), cfg.HEAD_DUNG_SOM
        else:
            con_lai -= 1
        loss = abs(float((np.log(np.clip(P[np.arange(len(y)), y], 1e-12, 1)) * sw).sum()))
        lich_su.append([it, round(loss, 5), acc, bal])
        if log and it % 25 == 0:
            log(f"vòng {it}: loss {loss:.4f}, top-1 val {acc:.2%} (cân bằng {bal:.2%})")
        if con_lai <= 0:
            break
    info = {"iterations": it, "best_iteration": best[3], "val_top1_start": start_top1, "val_top1": best[4],
            "val_top1_balanced_start": start_bal, "val_top1_balanced": best[0],
            "seconds": round(time.time() - t0, 2), "optimizer": "Adam, mỗi vòng học cả bộ ảnh",
            "balance": "món ít ảnh được tính nặng hơn (trọng số tỉ lệ nghịch số ảnh học)", "lr": lr, "l2": l2, "max_iter": cfg.HEAD_SO_VONG,
            "early_stop": cfg.HEAD_DUNG_SOM, "init": init, "n_train": int(len(y)), "n_val": int(len(yv)),
            "history": lich_su}  # [[vòng, loss, top-1 val, top-1 val cân bằng]], vòng 0 = trước khi học
    return best[1], best[2], info
