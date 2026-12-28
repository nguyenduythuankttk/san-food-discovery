"""Thêm ảnh huấn luyện cho 1 món vào kho (khi trang web chưa xong). Dùng cùng kho với AI service (AI_DATA_DIR).

  python AI/tools/them_anh.py --food-id 31 --label tau_hu --folder "D:/anh/tau_hu_dot1" [--group dot1]
  python AI/tools/them_anh.py --food-id 31 --label tau_hu --video "D:/video/tau_hu_1.mp4" [--source kiosk]
  python AI/tools/them_anh.py --food-id 31 --xem            (chỉ in thống kê, không thêm)

- Thư mục ảnh: mỗi ảnh là 1 nhóm riêng, trừ khi đặt --group (cả thư mục = 1 nhóm, vd 1 đợt chụp cùng chỗ / ánh sáng).
- Video: tách 3 khung / giây, CẢ video = 1 nhóm (tên nhóm mặc định video-<tên file>).
- --source kiosk: nhóm quay bằng camera kiosk, được ưu tiên vào tập test (đúng camera chạy thật).
- Video điện thoại quay chế độ H.264 (iPhone mặc định HEVC, OpenCV trên Windows có thể không đọc được).
- Không chạy cùng lúc với lượt thêm ảnh trên web (2 tiến trình cùng ghi 1 kho).
Cần model đã tách (AI/tools/tach_model.py) để tính đặc trưng.
"""
import argparse
import sys
from pathlib import Path

import cv2

SERVICE = Path(__file__).resolve().parent.parent / "ai-service"
sys.path.insert(0, str(SERVICE))

import config  # noqa: E402
from console import use_utf8_output  # noqa: E402
from sample_store import SampleStore  # noqa: E402

IMAGE_EXT = {".jpg", ".jpeg", ".png", ".webp", ".bmp"}
BATCH = 20  # gửi vào kho từng đợt 20 ảnh như web


def frames_from_video(path, per_second):
    """Tách khung đều per_second khung / giây -> list JPEG bytes."""
    cap = cv2.VideoCapture(str(path))
    if not cap.isOpened():
        sys.exit(f"không mở được video {path} (đường dẫn có dấu tiếng Việt? video HEVC? thử chép sang thư mục không dấu / quay H.264)")
    fps = cap.get(cv2.CAP_PROP_FPS) or 30.0
    step = max(fps / per_second, 1.0)
    out, i, next_at = [], 0, 0.0
    while True:
        ok, frame = cap.read()
        if not ok:
            break
        if i >= next_at:
            out.append(cv2.imencode(".jpg", frame, [cv2.IMWRITE_JPEG_QUALITY, 95])[1].tobytes())
            next_at += step
        i += 1
    cap.release()
    if not out:
        sys.exit(f"video {path} không có khung nào đọc được")
    print(f"Video {Path(path).name}: {i} khung, {fps:.0f} khung/giây -> lấy {len(out)} khung")
    return out


def in_thong_ke(store, food_id):
    ok, ly_do, st = store.ready(food_id)
    print(f"\nMón {food_id} ({store.label(food_id) or 'chưa có nhãn'}): {st['images']} ảnh, {st['groups']} nhóm")
    for s in ("train", "val", "test"):
        print(f"  {s:<5} {st[s]['images']:>4} ảnh, {st[s]['groups']} nhóm")
    print("ĐỦ để train" if ok else f"CHƯA đủ để train: {ly_do}")


def main():
    use_utf8_output()
    ap = argparse.ArgumentParser(description="Thêm ảnh huấn luyện món mới vào kho AI")
    ap.add_argument("--food-id", type=int, required=True)
    ap.add_argument("--label", help="mã món, vd tau_hu (bắt buộc lần thêm đầu)")
    g = ap.add_mutually_exclusive_group()
    g.add_argument("--folder")
    g.add_argument("--video")
    g.add_argument("--xem", action="store_true", help="chỉ in thống kê")
    ap.add_argument("--group")
    ap.add_argument("--source", choices=["folder", "video", "kiosk", "cli"])
    ap.add_argument("--khong-tang-cuong", action="store_true", help="không sinh bản tăng cường (mặc định sinh config.SO_BAN_TANG_CUONG bản)")
    args = ap.parse_args()

    if args.xem:
        in_thong_ke(SampleStore(config.AI_DATA_DIR, config), args.food_id)
        return

    from classifier import make_classifier
    from preprocess import Preprocessor

    clf = make_classifier()
    if not clf.can_train:
        sys.exit(f"chưa có model 2 khúc: {clf.split_error}")
    prep = Preprocessor(config.MODEL_DIR / "preprocess.json")
    from tang_cuong import bo_tang_cuong
    from train_api import dang_chay
    store = SampleStore(config.AI_DATA_DIR, config, dang_chay(clf, prep),
                        augment=bo_tang_cuong(0 if args.khong_tang_cuong else config.SO_BAN_TANG_CUONG))
    if store.label(args.food_id) is None and not args.label:
        sys.exit("lần thêm đầu cho món này phải có --label (mã món, vd tau_hu)")

    if args.video:
        images = frames_from_video(args.video, config.VIDEO_KHUNG_MOI_GIAY)
        group = args.group or f"video-{Path(args.video).stem}"
        source = args.source or "video"
    elif args.folder:
        files = sorted(p for p in Path(args.folder).rglob("*") if p.suffix.lower() in IMAGE_EXT)
        if not files:
            sys.exit(f"không có ảnh trong {args.folder}")
        images = [p.read_bytes() for p in files]
        group, source = args.group, args.source or "folder"
    else:
        sys.exit("cần --folder, --video hoặc --xem")

    total = {"added": 0, "duplicate": 0, "near_duplicate": 0, "invalid": 0}
    for i in range(0, len(images), BATCH):
        r = store.add(args.food_id, images[i:i + BATCH], group=group, source=source, label=args.label)
        for k in total:
            total[k] += r[k]
    print(f"Thêm {total['added']}, bỏ {total['duplicate']} trùng, {total['near_duplicate']} gần trùng, "
          f"{total['invalid']} không đọc được (nhóm: {group or 'mỗi ảnh 1 nhóm'}, nguồn: {source})")
    in_thong_ke(store, args.food_id)


if __name__ == "__main__":
    main()
