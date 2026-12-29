"""K2 (giao việc phần 2): train lớp cuối trên dữ liệu giả tách rõ + kiểm tăng cường, không cần model:
python test_train_head.py"""
import cv2
import numpy as np

import config
import train_head
from tang_cuong import bo_tang_cuong, tang_cuong


def blobs(n_per, centers, rng, noise=0.4):
    X = np.concatenate([np.maximum(0, c + rng.normal(0, noise, (n_per, len(c)))) for c in centers]).astype(np.float32)
    y = np.repeat(np.arange(len(centers)), n_per)
    return X, y


def loss(W, b, X, y):
    P = train_head.softmax(X @ W.T + b)
    return float(-np.log(np.clip(P[np.arange(len(y)), y], 1e-12, 1)).mean())


if __name__ == "__main__":
    rng = np.random.default_rng(0)
    D = 64
    centers = [np.zeros(D) for _ in range(3)]
    for k in range(3):
        centers[k][k * 10:(k + 1) * 10] = 3.0
    X, y = blobs(80, centers, rng)
    Xv, yv = blobs(30, centers, rng)

    # K2: 3 lớp tách rõ, train từ đầu (version "trống": 0 lớp cũ) -> top-1 ≈ 100%, loss giảm
    W0, b0 = np.zeros((0, D), np.float32), np.zeros(0, np.float32)
    cfg = type("C", (), {"HEAD_LR": 0.05, "HEAD_L2": 1e-4, "HEAD_SO_VONG": 200, "HEAD_DUNG_SOM": 30})
    Wz, bz = np.zeros((3, D), np.float32), np.zeros(3, np.float32)
    l0 = loss(Wz, bz, X, y)
    W, b, info = train_head.fit(X, y, Xv, yv, W0, b0, 3, cfg, init="zero")
    assert info["val_top1"] >= 0.99 and train_head.top1(W, b, Xv, yv) >= 0.99, info
    assert loss(W, b, X, y) < l0 * 0.5, (loss(W, b, X, y), l0)

    # thêm 1 lớp mới vào model 3 lớp đã có: lớp cũ giữ hàng cũ lúc khởi tạo, lớp mới khởi tạo = trung bình đặc trưng
    c4 = np.zeros(D)
    c4[40:50] = 3.0
    X4, y4 = blobs(20, [c4], rng)
    Xn = np.concatenate([X, X4])
    yn = np.concatenate([y, y4 + 3])
    X4v, y4v = blobs(25, [c4], rng)
    Xnv, ynv = np.concatenate([Xv, X4v]), np.concatenate([yv, y4v + 3])
    Wi, bi = train_head.khoi_tao(W, b, Xn, yn, 4)
    assert np.allclose(Wi[:3], W) and np.allclose(bi[:3], b)
    assert abs(np.linalg.norm(Wi[3]) - np.linalg.norm(W, axis=1).mean()) < 1e-3
    # khởi tạo bằng trung bình đã nhận ra lớp mới ngay cả khi CHƯA train vòng nào
    assert train_head.top1(Wi, bi, X4v, y4v + 3) > 0.9
    W2, b2, info2 = train_head.fit(Xn, yn, Xnv, ynv, W, b, 4, cfg)
    assert info2["val_top1"] >= 0.99 and info2["val_top1"] >= info2["val_top1_start"], info2
    assert info2["init"] == "mean" and info2["n_train"] == len(yn)
    # đường học cho báo cáo: vòng 0 = trước khi học, mỗi vòng [vòng, loss, top-1, top-1 cân bằng]
    h = info2["history"]
    assert h[0] == [0, None, info2["val_top1_start"], info2["val_top1_balanced_start"]] and len(h) == info2["iterations"] + 1
    assert h[info2["best_iteration"]][2:] == [info2["val_top1"], info2["val_top1_balanced"]] and h[-1][1] < h[1][1], h[:2]

    # trọng số lớp: lớp ít ảnh nặng hơn; trung bình theo ảnh = 1
    w = train_head.trong_so_lop(yn, 4)
    assert w[3] > w[0] and abs(float(w[yn].mean()) - 1.0) < 1e-6, w

    # dừng sớm: lr = 0 thì không tiến bộ -> dừng sau HEAD_DUNG_SOM vòng, trả lại đúng W ban đầu
    cfg0 = type("C", (), {"HEAD_LR": 0.0, "HEAD_L2": 0.0, "HEAD_SO_VONG": 500, "HEAD_DUNG_SOM": 7})
    W3, _, info3 = train_head.fit(Xn, yn, Xnv, ynv, W, b, 4, cfg0)
    assert info3["iterations"] == 7 and info3["best_iteration"] == 0, info3

    # chọn vòng tốt nhất theo top-1 CÂN BẰNG: món mới N ít ảnh val (12 so với 400 của món cũ A), nằm sát A.
    # Theo top-1 chung thì vòng 0 (chưa học N, đoán A hết = 97%) luôn "tốt nhất" -> N không bao giờ được học.
    assert train_head.top1_hai_kieu(np.eye(2, dtype=np.float32), np.zeros(2, np.float32),
                                    np.array([[1, 0]] * 10, np.float32), np.array([0] * 9 + [1])) == (0.9, 0.5)
    rng1 = np.random.default_rng(1)

    def lay(n, c1):
        Z = rng1.normal(0, 0.7, (n, 8)).astype(np.float32)
        Z[:, 0] += 2.0
        Z[:, 1] += c1
        return Z
    XA, XN, XAv, XNv = lay(400, 0.0), lay(60, 1.5), lay(400, 0.0), lay(12, 1.5)
    WA = np.zeros((1, 8), np.float32)
    WA[0, 0] = 1.0
    cfgb = type("C", (), {"HEAD_LR": 0.05, "HEAD_L2": 1e-4, "HEAD_SO_VONG": 300, "HEAD_DUNG_SOM": 30})
    Wb, bb, infob = train_head.fit(np.concatenate([XA, XN]), np.r_[np.zeros(400, int), np.ones(60, int)],
                                   np.concatenate([XAv, XNv]), np.r_[np.zeros(400, int), np.ones(12, int)],
                                   WA, np.zeros(1, np.float32), 2, cfgb, init="zero")
    assert infob["best_iteration"] > 0 and train_head.top1(Wb, bb, XNv, np.ones(12, int)) >= 0.75, infob
    assert infob["val_top1_balanced"] > infob["val_top1_balanced_start"] == 0.5 and infob["val_top1"] < infob["val_top1_start"], infob

    # ---------- tăng cường ----------
    img = cv2.resize(rng.integers(0, 255, (24, 32, 3), dtype=np.uint8), (320, 240), interpolation=cv2.INTER_CUBIC)
    sha = "ab" * 20
    a1 = tang_cuong(img, sha, 5)
    a2 = tang_cuong(img, sha, 5)
    assert len(a1) == 5 and all(x.shape == img.shape and x.dtype == np.uint8 for x in a1)
    assert all(np.array_equal(p, q) for p, q in zip(a1, a2))          # cùng sha1 -> cùng bản (lặp lại được)
    assert all(not np.array_equal(x, img) for x in a1)                # bản nào cũng khác ảnh gốc
    assert not np.array_equal(tang_cuong(img, "cd" * 20, 1)[0], a1[0])  # sha1 khác -> bản khác
    # giảm sáng thì điểm tối bị kẹp về 0, không bị "lật" sáng hơn điểm vốn sáng hơn nó (convertScaleAbs: 0 -> 25, 10 -> 17)
    den, xam = np.zeros((40, 40, 3), np.uint8), np.full((40, 40, 3), 10, np.uint8)
    cap = [(p, q) for s in ("ab" * 20, "cd" * 20, "ef" * 20, "01" * 20) for p, q in zip(tang_cuong(den, s, 5), tang_cuong(xam, s, 5))]
    assert all(int(p.max()) <= int(q.min()) for p, q in cap) and any(p.max() == 0 for p, _ in cap)
    assert bo_tang_cuong(0) is None and len(bo_tang_cuong(config.SO_BAN_TANG_CUONG)(img, sha)) == config.SO_BAN_TANG_CUONG
    print("test_train_head: đạt (K2)")
