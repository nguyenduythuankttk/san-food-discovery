"""Nhận diện món ăn liên tục từ camera (bản demo, hiện cửa sổ OpenCV).

Chạy:
  python main.py                                   # webcam laptop
  python main.py --source http://<IP>:81/stream    # ESP32-CAM
  python main.py --image duong_dan_anh.jpg         # đoán 1 ảnh rồi thoát
Nhấn q trên cửa sổ hình (hoặc Ctrl+C trong terminal) để thoát.
"""
import argparse
import time

import cv2
import numpy as np

import config
from classifier import make_classifier
from console import use_utf8_output
from decision import DecisionMaker
from labels_map import to_dish_code
from preprocess import Preprocessor
from reporter import TOPK, Reporter
from stream_reader import LatestFrameReader

WINDOW = "PBL4 - nhan dien mon an"
GREEN, YELLOW, GRAY, WHITE = (0, 200, 0), (0, 200, 255), (170, 170, 170), (255, 255, 255)


def draw(frame, top, d):
    label, conf = top[0]
    if d.confirmed:
        text, color = f"DA CHOT: {d.confirmed}", GREEN
    elif d.streak:  # 0 = dưới ngưỡng, hoặc nhóm không phải món ăn
        text, color = f"Dang xac nhan: {label} ({d.streak}/{config.CONFIRM_FRAMES})", YELLOW
    else:
        text, color = "Khong nhan dien duoc", GRAY
    # OpenCV không vẽ được chữ có dấu nên dùng chữ không dấu
    # --- Bản cũ: hiện thêm danh sách top-3 bên dưới ---
    # cv2.rectangle(frame, (0, 0), (frame.shape[1], 36 + 22 * len(top)), (0, 0, 0), -1)
    # cv2.putText(frame, text, (10, 26), cv2.FONT_HERSHEY_SIMPLEX, 0.7, color, 2)
    # for i, (lb, c) in enumerate(top):
    #     cv2.putText(frame, f"{lb}: {c:.1%}", (10, 54 + 22 * i), cv2.FONT_HERSHEY_SIMPLEX, 0.55, WHITE, 1)
    # --- Bản mới: chỉ hiện 1 dòng (1 món) ---
    # Chỉ kèm % khi khung hiện tại đúng là món đang hiển thị
    if d.streak and (not d.confirmed or label == d.confirmed):
        text += f" - {conf:.1%}"
    cv2.rectangle(frame, (0, 0), (frame.shape[1], 40), (0, 0, 0), -1)
    cv2.putText(frame, text, (10, 28), cv2.FONT_HERSHEY_SIMPLEX, 0.8, color, 2)


def run_image(path, prep, clf):
    # np.fromfile + imdecode: đọc được cả đường dẫn có dấu tiếng Việt (cv2.imread thì không)
    frame = cv2.imdecode(np.fromfile(path, np.uint8), cv2.IMREAD_COLOR)
    if frame is None:
        raise SystemExit(f"Không đọc được ảnh: {path}")
    for label, conf in clf.predict(prep(frame), topk=5):
        print(f"{label:<18} {conf:6.1%}")


def run_live(source, prep, clf):
    def bo_chot():  # theo ngưỡng + các nhãn không phải món ăn của version model đang chạy
        return DecisionMaker(clf.threshold, config.CONFIRM_FRAMES, config.RESET_FRAMES, clf.not_dish)
    decider = bo_chot()
    reporter = Reporter()
    reader = LatestFrameReader(source).start()
    interval = 1.0 / config.INFER_FPS
    last_infer, last_id, top, d = 0.0, 0, None, None
    print("Đang chờ khung hình... (nhấn q trên cửa sổ hình để thoát)")
    try:
        while True:
            frame_id, frame = reader.read()
            if frame is None:
                time.sleep(0.05)
                continue
            now = time.monotonic()
            # Chỉ đoán trên khung MỚI: camera chậm thì không đếm 1 khung nhiều lần vào logic chốt
            if frame_id != last_id and now - last_infer >= interval:
                last_id, last_infer = frame_id, now
                if clf.dong_bo():  # admin đổi version trên web (server.py, process khác): đếm chốt lại theo ngưỡng mới
                    decider = bo_chot()
                top = clf.predict(prep(frame), topk=TOPK)  # top-5 để gửi Go; cửa sổ chỉ hiện món đứng đầu
                d = decider.update(top)
                if d.just_confirmed:
                    print(f"[CHỐT] {d.confirmed} -> {to_dish_code(d.confirmed)} ({top[0][1]:.1%})")
                    # nén ảnh ngay (trước khi draw vẽ chữ lên), gửi kèm kết quả + ngưỡng / version đã chốt ở luồng nền
                    reporter.report(frame, top, d.streak, threshold=decider.threshold, model_version=clf.version)
            draw(frame, top, d)
            cv2.imshow(WINDOW, frame)
            key = cv2.waitKey(15) & 0xFF
            if key == ord("q") or cv2.getWindowProperty(WINDOW, cv2.WND_PROP_VISIBLE) < 1:
                break
    finally:
        reader.stop()
        cv2.destroyAllWindows()


def main():
    use_utf8_output()  # chuyển hướng log ra file thì print tiếng Việt không làm dừng chương trình
    ap = argparse.ArgumentParser(description="Nhận diện món ăn Việt liên tục từ camera")
    ap.add_argument("--source", default=config.SOURCE, help="0 = webcam laptop, hoặc http://<IP>:81/stream")
    ap.add_argument("--image", help="đoán 1 ảnh rồi thoát (để kiểm tra model)")
    args = ap.parse_args()

    prep = Preprocessor(config.MODEL_DIR / "preprocess.json")
    clf = make_classifier()
    if args.image:
        run_image(args.image, prep, clf)
    else:
        source = int(args.source) if args.source.isdigit() else args.source
        run_live(source, prep, clf)


if __name__ == "__main__":
    main()
