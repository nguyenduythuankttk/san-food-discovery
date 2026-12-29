"""Tăng cường dữ liệu (data augmentation) cho ảnh món mới — làm LÚC THÊM ẢNH VÀO KHO, không phải lúc train.

Vì sao làm lúc thêm ảnh: cách A train trên ĐẶC TRƯNG tính sẵn (2048 số / ảnh). Đặc trưng đã tính rồi thì không lật / cắt /
đổi sáng được nữa. Nên khi thêm 1 ảnh, sinh thêm vài bản biến đổi, tính đặc trưng từng bản, lưu chung feats.npz
(cột aug: 0 = bản gốc, 1..k = bản tăng cường).
- Chỉ tập TRAIN dùng bản tăng cường; val / test chỉ dùng bản gốc (không thì điểm kiểm tra sai) — sample_store.dataset().
- Mỗi bản: lật ngang (50%), cắt ngẫu nhiên 80–100% cạnh rồi giữ khung hình, đổi sáng / tương phản ±20%.
  Giống kiểu tăng cường lúc train rn50_strong (RandomResizedCrop, HorizontalFlip, ColorJitter) nhưng nhẹ hơn.
- Seed lấy từ sha1 của ảnh -> chạy lại ra đúng các bản đó (đặc trưng tính lại được, kết quả lặp lại được).
- Tắt: config.SO_BAN_TANG_CUONG = 0 (lúc thêm ảnh) hoặc train với use_aug=False (thí nghiệm E4).
"""
import cv2
import numpy as np

MO_TA = "lật ngang, cắt 80 đến 100% mỗi cạnh, đổi sáng và tương phản 20% (chỉ ảnh học của món thêm)"  # ghi vào báo cáo


def tang_cuong(bgr, sha1, so_ban, cat_min=0.8, sang=0.2):
    """Ảnh BGR -> list so_ban ảnh BGR đã biến đổi (cùng kích thước ảnh vào)."""
    rng = np.random.default_rng(int(sha1[:16], 16))
    h, w = bgr.shape[:2]
    out = []
    for _ in range(so_ban):
        img = bgr
        if rng.random() < 0.5:
            img = cv2.flip(img, 1)
        s = rng.uniform(cat_min, 1.0)                      # tỉ lệ cạnh giữ lại
        ch, cw = max(1, int(h * s)), max(1, int(w * s))
        y0, x0 = int(rng.integers(0, h - ch + 1)), int(rng.integers(0, w - cw + 1))
        img = cv2.resize(img[y0:y0 + ch, x0:x0 + cw], (w, h), interpolation=cv2.INTER_LINEAR)
        a = rng.uniform(1 - sang, 1 + sang)                # tương phản
        b = rng.uniform(-sang, sang) * 255 * 0.5           # độ sáng (±25 mức trên thang 255)
        # tính số thực rồi kẹp [0, 255] (cv2.convertScaleAbs lấy TRỊ TUYỆT ĐỐI: b < 0 thì điểm tối bị "lật" sáng lên)
        img = np.clip(img.astype(np.float32) * a + b, 0, 255).round().astype(np.uint8)
        out.append(img)
    return out


def bo_tang_cuong(so_ban):
    """Hàm augment cho SampleStore.add; None khi tắt (so_ban = 0)."""
    if so_ban <= 0:
        return None
    return lambda bgr, sha1: tang_cuong(bgr, sha1, so_ban)
