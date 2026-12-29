"""Kiểm bảng ngưỡng + điểm model mới so với model đang chạy bằng số giả, không cần model: python test_danh_gia.py"""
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

    # ---------- thêm 1 món mới: điểm 30 món gốc trước / sau, điểm món mới, ngưỡng chọn từ chính các ảnh này ----------
    full = {"a": 36, "b": 35, "c": 36}
    r = danh_gia(*make_case(full, {"a": 32, "b": 33, "c": 36}, 24), config)
    assert set(r) == {"base_top1_cu", "base_top1_moi", "foods", "cu", "threshold", "threshold_table"}, "chỉ đo, không phán đạt hay không"
    assert abs(r["base_top1_cu"] - 107 / 120) < 1e-9 and abs(r["base_top1_moi"] - 101 / 120) < 1e-9, r
    assert r["foods"] == [{"label": "x", "n": 25, "top1": 24 / 25}], r["foods"]
    assert [(m["label"], m["n"], m["top1_cu"], m["top1_moi"]) for m in r["cu"]] == [
        ("a", 40, 0.9, 0.8), ("b", 40, 0.875, 0.825), ("c", 40, 0.9, 0.9)], r["cu"]  # món giảm nhiều nhất đứng đầu
    assert config.NGUONG_MIN <= r["threshold"] <= config.NGUONG_MAX and len(r["threshold_table"]) == len(config.NGUONG_BUOC)

    # ---------- model mới kém tự tin (mọi xác suất 0,35): vẫn chấm, ngưỡng lên mức chặt nhất ----------
    pc, nc, pm, nm, yv, goc = make_case(full, full, 24)
    assert danh_gia(pc, nc, one_hot_probs(pm.argmax(1), 4, 0.35), nm, yv, goc, config)["threshold"] == config.NGUONG_MAX

    # ---------- lượt chỉ thêm ảnh, không có món mới ----------
    pc, nc, _, _, yv, goc = make_case(full, full, 0, n_new=0)
    r = danh_gia(pc, nc, pc, nc, yv, goc, config)
    assert r["foods"] == [] and r["base_top1_cu"] == r["base_top1_moi"], r
    print("test_danh_gia: đạt")
