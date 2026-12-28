"""Kiểm bảng ngưỡng + cổng G1–G4 bằng số giả, không cần model: python test_danh_gia.py"""
import numpy as np

import config
from danh_gia import danh_gia
from nguong import bang_nguong, chon_nguong


def one_hot_probs(pred_idx, n_cls, conf):
    """Xác suất giả: món dự đoán nhận `conf` (số hoặc mảng theo từng ảnh), phần còn lại chia đều."""
    conf = np.broadcast_to(np.asarray(conf, float), (len(pred_idx),))
    p = np.repeat(((1 - conf) / (n_cls - 1))[:, None], n_cls, axis=1)
    p[np.arange(len(pred_idx)), pred_idx] = conf
    return p


def make_case(old_correct, new_correct_old, new_food_correct, n_per=40, n_new=25, conf=0.97, conf_sai=0.5):
    """3 món gốc (a, b, c) + 1 món mới (x).
    old_correct / new_correct_old: {món: số ảnh đúng / n_per}; new_food_correct: số ảnh x đúng / n_new.
    Ảnh sai của món gốc bị đoán là món kế tiếp; ảnh x sai bị đoán là 'a'."""
    goc = ["a", "b", "c"]
    y = [m for m in goc for _ in range(n_per)] + ["x"] * n_new
    nhan_cu, nhan_moi = goc, goc + ["x"]
    pc, pm = [], []
    for m in goc:
        for i in range(n_per):
            pc.append(goc.index(m) if i < old_correct[m] else (goc.index(m) + 1) % 3)
            pm.append(nhan_moi.index(m) if i < new_correct_old[m] else (goc.index(m) + 1) % 3)
    for i in range(n_new):
        pc.append(0)  # model cũ không biết x
        pm.append(3 if i < new_food_correct else 0)
    y = np.array(y)
    pc, pm = np.array(pc), np.array(pm)
    # đoán đúng thì tự tin (conf), đoán sai thì lưỡng lự (conf_sai): như model thật, ngưỡng mới lọc được ảnh sai
    cc = np.where(np.array(nhan_cu + ["?"])[np.minimum(pc, 3)] == y, conf, conf_sai)
    cm = np.where(np.array(nhan_moi)[pm] == y, conf, conf_sai)
    return one_hot_probs(pc, 3, cc), nhan_cu, one_hot_probs(pm, 4, cm), nhan_moi, y, goc


def check(res, id_):
    return next(c for c in res["checks"] if c["id"] == id_)["pass"]


if __name__ == "__main__":
    # ---------- bảng ngưỡng ----------
    probs = np.array([[0.9, 0.1], [0.7, 0.3], [0.55, 0.45], [0.2, 0.8]])
    y = np.array([0, 1, 0, 1])  # ảnh 2 sai (đoán 0, đúng 1)
    b = bang_nguong(probs, y, [0.5, 0.6, 0.75])
    assert b[0] == {"t": 0.5, "coverage": 1.0, "acc_kept": 0.75, "kept": 4}, b[0]
    assert b[1]["kept"] == 3 and abs(b[1]["acc_kept"] - 2 / 3) < 1e-9
    assert b[2]["kept"] == 2 and b[2]["acc_kept"] == 1.0
    assert chon_nguong(b, 0.95, 0.4, 0.9) == 0.75
    assert chon_nguong(b, 0.70, 0.6, 0.9) == 0.6       # 0.5 đạt nhưng kẹp lên mức thấp nhất cho phép
    assert chon_nguong(b, 1.01, 0.4, 0.9) == 0.9        # không ngưỡng nào đạt -> chặt nhất
    assert chon_nguong(bang_nguong(probs, y, [0.95]), 0.9, 0.4, 0.9) == 0.9  # không ảnh nào được giữ
    # mục tiêu = mức của v1: bảng val thật của v1 (0,55 / 0,6 / 0,65) phải chọn lại đúng 0,6
    v1 = [{"t": 0.55, "coverage": 0.8584, "acc_kept": 0.9393237610004632, "kept": 2159},
          {"t": 0.6, "coverage": 0.8274, "acc_kept": 0.9490629505045651, "kept": 2081},
          {"t": 0.65, "coverage": 0.8008, "acc_kept": 0.9563058589870904, "kept": 2014}]
    assert chon_nguong(v1, config.NGUONG_MUC_TIEU, config.NGUONG_MIN, config.NGUONG_MAX) == 0.6

    # ---------- đạt cả 4 ----------
    full = {"a": 36, "b": 35, "c": 36}
    r = danh_gia(*make_case(full, full, 24), config)
    assert r["pass"] and not r["messages"], r["messages"]
    assert r["foods"][0]["label"] == "x" and abs(r["foods"][0]["top1"] - 24 / 25) < 1e-9
    assert config.NGUONG_MIN <= r["threshold"] <= config.NGUONG_MAX

    # ---------- G1 trượt: 30 món gốc giảm 5 điểm tổng ----------
    r = danh_gia(*make_case(full, {"a": 32, "b": 33, "c": 36}, 24), config)
    assert not check(r, "G1") and check(r, "G3"), r["checks"]
    assert any("30 món gốc" in m and "Món mới đang lấn" in m for m in r["messages"])
    # train lại mà không thêm món nào: không đổ lỗi cho món mới
    pc, nc, pm, _, yv, goc = make_case(full, {"a": 32, "b": 33, "c": 36}, 0, n_new=0)
    r = danh_gia(pc, nc, pm[:, :3], nc, yv, goc, config)
    assert not check(r, "G1") and not any("Món mới" in m for m in r["messages"]), r["messages"]

    # ---------- G2 (giới hạn 10 điểm từ 27/11): b tụt đúng 10 điểm -> đạt; tụt 12,5 điểm -> trượt (G1 vẫn đạt do trung bình) ----------
    cfg = type("C", (), {k: getattr(config, k) for k in dir(config) if k.isupper()})
    cfg.G1_GIAM_TOI_DA = 5.0
    assert config.G2_GIAM_TOI_DA == 10.0
    r = danh_gia(*make_case(full, {"a": 36, "b": 31, "c": 36}, 24), cfg, names={"b": "Bánh khọt"})
    assert check(r, "G2"), r["checks"]
    r = danh_gia(*make_case(full, {"a": 36, "b": 30, "c": 36}, 24), cfg, names={"b": "Bánh khọt"})
    assert check(r, "G1") and not check(r, "G2"), r["checks"]
    cau = next(m for m in r["messages"] if "Bánh khọt tụt" in m)
    assert "thêm ảnh khác biệt" in cau and "cách B" not in cau, cau  # admin không biết "cách B / C" là gì

    # ---------- G3 trượt: món mới 18/25 = 72% ----------
    r = danh_gia(*make_case(full, full, 18), config, names={"x": "Tàu hũ"})
    assert not check(r, "G3"), r["checks"]
    assert any(m.startswith("Tàu hũ đạt 72% trên 25 ảnh") for m in r["messages"]), r["messages"]

    # ---------- G3 trượt vì quá ít ảnh kiểm tra ----------
    r = danh_gia(*make_case(full, full, 10, n_new=12), config, names={"x": "Tàu hũ"})
    assert not check(r, "G3") and any("chỉ có 12 ảnh kiểm tra" in m for m in r["messages"]), r["messages"]

    # ---------- G4 trượt: model mới kém tự tin (mọi xác suất 0.35) ----------
    pc, nc, pm, nm, yv, goc = make_case(full, full, 24)
    pm_low = one_hot_probs(pm.argmax(1), 4, 0.35)
    r = danh_gia(pc, nc, pm_low, nm, yv, goc, config)
    assert not check(r, "G4") and any("Chưa rõ" in m for m in r["messages"]), r["checks"]

    # ---------- lượt chỉ thêm ảnh, không món mới: G3 bỏ qua ----------
    pc, nc, _, _, yv, goc = make_case(full, full, 0, n_new=0)
    r = danh_gia(pc, nc, pc, nc, yv, goc, config)
    assert r["pass"] and r["foods"] == [], r["checks"]
    print("test_danh_gia: đạt")
