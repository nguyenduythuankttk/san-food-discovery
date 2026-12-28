"""Gọi công cụ dòng lệnh chính thức của Kaggle (gói `kaggle`, cài riêng bằng requirements-kaggle.txt).

Chạy như một chương trình con nên AI service không cần gói này để khởi động. Khoá đăng nhập nằm trong thư mục .kaggle của
người đang chạy AI service và chỉ công cụ Kaggle đọc: file này không đọc, không in, không gửi khoá đi đâu.
Các câu / mã thoát dưới đây theo mã nguồn kaggle 2.2.6. Công cụ đổi câu thì sửa ở đây và ở kaggle_gia.py.
"""
import contextlib
import csv
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

from jobs import DaHuy

# -P: không cho Python nhặt nhầm file trong thư mục đang đứng (config.py, server.py của AI service) thay cho thư viện
LENH = (sys.executable, "-P", str(Path(__file__).resolve().with_name("kaggle_chay.py")), "-W")
KHOA_CUA_SAN = {"AI_INTERNAL_KEY", "PBL4_DEVICE_KEY"}
TRANG_THAI = {"QUEUED": "cho", "NEW_SCRIPT": "cho", "RUNNING": "chay", "COMPLETE": "xong", "ERROR": "loi",
              "CANCEL_REQUESTED": "huy", "CANCEL_ACKNOWLEDGED": "huy"}
CHUA_CAI = ("Máy chủ AI chưa cài công cụ Kaggle. Người kỹ thuật mở PowerShell ở thư mục AI/ai-service, chạy "
            "python -m pip install -r requirements-kaggle.txt rồi python -m kaggle auth login, sau đó bấm lại.")
CHUA_DANG_NHAP = ("Máy chủ AI chưa đăng nhập Kaggle. Người có tài khoản mở PowerShell trên máy đó, chạy python -m kaggle auth login, "
                  "đăng nhập trên trang vừa mở rồi bấm lại.")


class LoiKaggle(Exception):
    """Công cụ Kaggle báo lỗi, str(e) là câu cho admin."""


class Kaggle:
    def __init__(self, lenh=LENH, da_huy=lambda: False):
        self.lenh, self.da_huy = list(lenh), da_huy

    def chay(self, *args, han=120, lay_do_dang=False):
        """Chạy 1 lệnh, trả những gì nó in ra. han: số giây tối đa; quá hạn thì dừng nó và báo lỗi (lay_do_dang: trả phần
        đã in được, cho luồng log không tự hết). Admin bấm Dừng thì dừng ngay và ném DaHuy."""
        moi_truong = {k: v for k, v in os.environ.items() if k not in KHOA_CUA_SAN} | {"PYTHONUTF8": "1"}
        p = subprocess.Popen([*self.lenh, *map(str, args)], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                             stderr=subprocess.PIPE, text=True, encoding="utf-8", errors="replace", env=moi_truong,
                             creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        het = time.monotonic() + han
        while True:
            try:
                ra, loi = p.communicate(timeout=0.5)
                break
            except subprocess.TimeoutExpired:
                qua_han = time.monotonic() > het
                if not (qua_han or self.da_huy()):
                    continue
                p.kill()
                ra, loi = p.communicate()
                if self.da_huy():
                    raise DaHuy() from None
                if lay_do_dang:
                    return ra
                raise LoiKaggle(f"Kaggle không trả lời sau {han / 60:.0f} phút (lệnh {' '.join(args[:2])}). "
                                "Kiểm tra mạng rồi bấm lại.") from None
        if p.returncode == 0:
            return ra
        if "No module named" in loi:
            raise LoiKaggle(CHUA_CAI)
        if "Authentication required" in ra:
            raise LoiKaggle(CHUA_DANG_NHAP)
        dong = [x.strip() for x in (loi.strip() or ra.strip()).splitlines() if x.strip()]
        raise LoiKaggle((dong[0] if dong else f"mã lỗi {p.returncode}")[:300])

    def tai_khoan(self):
        """Tên tài khoản đang đăng nhập."""
        m = re.search(r"^- username: (\S+)$", self.chay("config", "view"), re.M)
        if not m or m.group(1) == "None":
            raise LoiKaggle(CHUA_DANG_NHAP)
        return m.group(1)

    def gio_gpu_con(self):
        """Số giờ GPU còn trong tuần; None khi không hỏi được (không vì thế mà chặn lượt train)."""
        try:
            for r in csv.DictReader(self.chay("quota", "--csv").splitlines()):
                if r.get("resource") == "GPU":
                    return float(r["remaining"].rstrip("h"))
        except (LoiKaggle, ValueError, KeyError, AttributeError):
            pass
        return None

    def gui_goi(self, thu_muc, ref, nghi=10, han=3600, cho_ban=180):
        """Gửi thư mục lên bộ dữ liệu RIÊNG TƯ `ref`, chờ Kaggle xử lý xong. Bộ đã có thì thay bằng bản mới, xoá bản cũ
        (ảnh admin đã xoá khỏi SAN không nằm lại trên Kaggle)."""
        truoc = 0
        try:
            try:
                self.chay("datasets", "create", "-p", thu_muc, "-q", han=han)
            except LoiKaggle as e:
                if "already in use" not in str(e):
                    raise
                truoc = self._ban(ref)[1]
                self.chay("datasets", "version", "-p", thu_muc, "-m", "SAN", "-q", "-d", han=han)
        except LoiKaggle as e:
            raise LoiKaggle(f"Không gửi ảnh lên Kaggle được: {e}") from None
        het, san_sang = time.monotonic() + 1800, None
        while time.monotonic() < het:
            self._ngu(nghi)
            try:
                trang_thai, ban = self._ban(ref)
            except LoiKaggle:  # mạng chập chờn: hỏi lại
                continue
            if trang_thai == "failed":
                raise LoiKaggle("Kaggle không xử lý được gói ảnh vừa gửi. Bấm lại sau vài phút.")
            if trang_thai == "ready":
                san_sang = san_sang or time.monotonic()
                # chưa chắc Kaggle luôn tăng số bản khi thay bản cũ: chờ thêm rồi đi tiếp, script train tự kiểm mã gói
                if ban != truoc or time.monotonic() - san_sang > cho_ban:
                    return
        raise LoiKaggle("Kaggle xử lý gói ảnh quá 30 phút chưa xong. Bấm lại sau.")

    def _ban(self, ref):
        """(trạng thái, số bản) của bộ dữ liệu."""
        x = json.loads(self.chay("datasets", "status", ref, "--format", "json(status,current_version_number)"))
        return x["status"], x["current_version_number"]

    def _ngu(self, giay):
        het = time.monotonic() + giay
        while time.monotonic() < het:
            if self.da_huy():
                raise DaHuy()
            time.sleep(min(0.2, giay))

    def day(self, thu_muc, ref, han_giay):
        """Đẩy script và cho chạy. Trả (tham chiếu đúng bản vừa đẩy, địa chỉ trang)."""
        try:
            ra = self.chay("kernels", "push", "-p", thu_muc, "-t", int(han_giay), han=300)
        except LoiKaggle as e:
            raise LoiKaggle(f"Kaggle không nhận lượt train: {e}") from None
        m = re.search(r"not valid dataset sources[^\[]*(\[.*?\])", ra)  # vẫn thoát 0: script sẽ chạy mà thiếu ảnh
        if m:
            raise LoiKaggle(f"Kaggle không gắn được bộ ảnh {m.group(1)} vào lượt train.")
        m = re.search(r"Kernel version (\d+) successfully pushed\.\s+Please check progress at (\S+)", ra)
        if not m:
            raise LoiKaggle(f"Kaggle không nhận lượt train: {ra.strip()[-300:]}")
        return f"{ref}/{m.group(1)}", m.group(2)

    def trang_thai(self, ref):
        """("cho" | "chay" | "xong" | "loi" | "huy", câu lỗi của Kaggle)."""
        ra = self.chay("kernels", "status", ref)
        m = re.search(r'has status "(?:\w+\.)?(\w+)"', ra)
        if not m or m.group(1).upper() not in TRANG_THAI:
            raise LoiKaggle(f"Kaggle trả trạng thái lạ: {ra.strip()[:200]}")
        loi = re.search(r'Failure message: "(.*)"', ra, re.S)
        return TRANG_THAI[m.group(1).upper()], loi.group(1) if loi else ""

    def tien_do(self, ref, giay=10):
        """Dòng "[SAN] ..." mới nhất script đã in; None khi chưa có / không xem được log. Luồng log chỉ hết khi script chạy
        xong, và mỗi lần nối vào đều phát lại từ đầu, nên chỉ nghe vài giây rồi ngắt."""
        try:
            ra = self.chay("kernels", "logs", ref, "-f", han=giay, lay_do_dang=True)
        except LoiKaggle:
            return None
        dong = [x.partition("[SAN] ")[2] for x in ra.split("\n") if "[SAN] " in x]
        if not dong:
            return None
        cau = dong[-1]
        with contextlib.suppress(UnicodeError):  # 2.2.6 đọc nhầm luồng log UTF-8 thành latin-1; chữ đã đúng thì giữ nguyên
            cau = cau.encode("latin-1").decode("utf-8")
        return cau.strip()

    def tai_ket_qua(self, ref, thu_muc):
        Path(thu_muc).mkdir(parents=True, exist_ok=True)
        self.chay("kernels", "output", ref, "-p", thu_muc, "-o", "-q", han=3600)
