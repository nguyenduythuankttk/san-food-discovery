"""Logic chốt: chỉ công nhận một món khi nó vượt ngưỡng ở CONFIRM_FRAMES lần đoán liên tiếp.

- Lọc nhiễu thoáng qua (tay đưa qua, camera rung).
- Món bị nhấc ra (nhiều lần liền dưới ngưỡng) -> reset, chờ món mới.
- Đổi sang món khác mà không nhấc ra -> món mới đủ số lần sẽ thay món cũ.
- Nhóm không phải món ăn (đồ điện tử, model học để khỏi gọi nhầm thành món): khung có nhóm này đứng đầu tính như dưới ngưỡng.
  Quét bằng điện thoại thì Go đếm khung: Server/internal/scan/session.go (decider). ĐỔI QUY TẮC THÌ SỬA CẢ 2 BÊN.
- Lúc chốt, kết quả là trung bình top-k của đúng các khung trong chuỗi đó (không lấy riêng khung cuối).
  server.py (/frames, camera ESP32) trả nguyên kết quả này cho Go lưu, nên số trong DB = số trên app.
"""
from collections import deque
from dataclasses import dataclass


@dataclass
class Decision:
    confirmed: str | None  # món đã chốt, None = chưa chốt
    streak: int            # số lần liên tiếp món hiện tại vượt ngưỡng
    just_confirmed: bool   # True đúng 1 lần, ngay lúc vừa chốt -> gửi sang backend Go
    result: list | None = None  # chỉ có lúc vừa chốt: [(label, confidence trung bình), ...] cao nhất trước


class DecisionMaker:
    def __init__(self, threshold, confirm_frames, reset_frames, not_dish=()):
        self.threshold = threshold
        self.confirm_frames = confirm_frames
        self.reset_frames = reset_frames
        self.not_dish = not_dish  # các nhãn có "not_dish" trong labels.json
        self.confirmed = None
        self.candidate = None
        self.streak = 0
        self.low_streak = 0
        self.window = deque(maxlen=confirm_frames)  # top-k của các khung trong chuỗi hiện tại

    def update(self, top):
        """top: kết quả 1 khung [(label, confidence), ...], cao nhất trước."""
        label, conf = top[0]
        just_confirmed = False
        if conf >= self.threshold and label not in self.not_dish:
            self.low_streak = 0
            if label != self.candidate:
                self.candidate, self.streak = label, 0
                self.window.clear()
            self.streak += 1
            self.window.append(top)
            if self.streak >= self.confirm_frames and label != self.confirmed:
                self.confirmed = label
                just_confirmed = True
        else:
            self.candidate, self.streak = None, 0
            self.window.clear()
            self.low_streak += 1
            if self.low_streak >= self.reset_frames:
                self.confirmed = None
        return Decision(self.confirmed, self.streak, just_confirmed, average(self.window) if just_confirmed else None)


def average(tops):
    """Trung bình confidence từng món qua các khung; món không lọt top-k của 1 khung tính 0 ở khung đó."""
    total = {}
    for top in tops:
        for label, conf in top:
            total[label] = total.get(label, 0.0) + conf
    ranked = sorted(((lb, c / len(tops)) for lb, c in total.items()), key=lambda x: x[1], reverse=True)
    return ranked[:len(tops[-1])]
