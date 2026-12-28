"""Kiểm tra logic chốt 6 khung, không cần model: python test_decision.py"""
from decision import DecisionMaker

PHO = [("Pho", 0.9), ("Bun bo Hue", 0.1)]
BUN = [("Bun bo Hue", 0.8), ("Pho", 0.2)]
LOW = [("Pho", 0.4), ("Bun bo Hue", 0.35)]
DIEN_TU = [("dien_tu", 0.95), ("Pho", 0.04)]


def feed(d, top, n):
    return [d.update(top) for _ in range(n)]


if __name__ == "__main__":
    d = DecisionMaker(threshold=0.6, confirm_frames=6, reset_frames=5)
    assert not any(x.just_confirmed for x in feed(d, PHO, 5))
    x = d.update([("Pho", 0.6), ("Banh mi", 0.3), ("Bun bo Hue", 0.1)])  # khung thứ 6 -> chốt
    assert x.just_confirmed and x.confirmed == "Pho"
    # trung bình đúng 6 khung, món chỉ có ở 1 khung tính 0 ở 5 khung còn lại
    assert x.result[0][0] == "Pho" and abs(x.result[0][1] - (0.9 * 5 + 0.6) / 6) < 1e-9, x.result
    assert dict(x.result)["Banh mi"] == 0.3 / 6 and len(x.result) == 3

    assert not any(x.just_confirmed for x in feed(d, PHO, 10))  # món vẫn nằm đó: không gửi lại

    # 1 khung dưới ngưỡng giữa chừng: đếm lại từ đầu, cần đủ 6 khung mới
    d = DecisionMaker(0.6, 6, 5)
    feed(d, PHO, 5)
    d.update(LOW)
    assert not any(x.just_confirmed for x in feed(d, PHO, 5))
    assert d.update(PHO).just_confirmed

    # đổi món không nhấc ra: món mới đủ 6 khung thì thay món cũ, kết quả chỉ tính khung của món mới
    x = feed(d, BUN, 6)[-1]
    assert x.just_confirmed and x.confirmed == "Bun bo Hue"
    assert [(lb, round(c, 6)) for lb, c in x.result] == [("Bun bo Hue", 0.8), ("Pho", 0.2)], x.result

    # nhấc món ra đủ 5 khung thì reset, đặt lại đúng món cũ vẫn chốt lại
    feed(d, LOW, 5)
    assert d.confirmed is None and feed(d, BUN, 6)[-1].just_confirmed

    # nhóm không phải món ăn: bao nhiêu khung cũng không chốt, mỗi khung tính như dưới ngưỡng
    d = DecisionMaker(0.6, 6, 5, not_dish={"dien_tu"})
    assert all((x.confirmed, x.streak, x.just_confirmed) == (None, 0, False) for x in feed(d, DIEN_TU, 10))
    feed(d, PHO, 5)
    d.update(DIEN_TU)  # lia qua đồ điện tử: đếm lại từ đầu
    assert not any(x.just_confirmed for x in feed(d, PHO, 5)) and d.update(PHO).just_confirmed
    assert feed(d, DIEN_TU, 5)[-1].confirmed is None  # để điện thoại vào chỗ món: như món đã bị nhấc ra
    print("ok")
