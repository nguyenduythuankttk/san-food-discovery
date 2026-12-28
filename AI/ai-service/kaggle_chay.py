"""Chạy công cụ Kaggle như `python -m kaggle`, sửa trước 1 lỗi của kagglesdk 0.1.40 (bản mới nhất ngày 27/12/2026).

Khoá lúc mới đăng nhập sống 3 giờ, các khoá xin lại sau đó sống 12 giờ (đo 27/12). Thư viện định xin khoá mới TRƯỚC khi hết
hạn 30 phút nhưng viết ngược dấu, thành ra chờ hết hạn QUÁ 30 phút mới xin: trong 30 phút đó mọi lệnh bị từ chối ("Permission
... was denied"). Kaggle sửa rồi thì xoá file này, cho kaggle_cli.LENH gọi lại "-m", "kaggle".
"""
from datetime import datetime, timedelta, timezone

from kagglesdk import KaggleCredentials


def sap_het_han(self):
    han = self._access_token_expiration
    return not han or han < datetime.now(timezone.utc) + timedelta(minutes=30)


KaggleCredentials.access_token_has_expired = sap_het_han

if __name__ == "__main__":
    from kaggle.cli import main  # gói kaggle đăng nhập ngay lúc import, nên chỉ import sau khi đã sửa ở trên

    main()
