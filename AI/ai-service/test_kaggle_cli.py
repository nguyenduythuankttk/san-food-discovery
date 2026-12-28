"""Kiểm phần gọi công cụ Kaggle bằng Kaggle giả (kaggle_gia.py), không cần tài khoản hay mạng: python test_kaggle_cli.py"""
import importlib.util
import json
import os
import sys
import tempfile
import threading
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path

from jobs import DaHuy
from kaggle_cli import LENH, Kaggle, LoiKaggle

GIA = [sys.executable, str(Path(__file__).resolve().parent / "kaggle_gia.py")]
# thư viện Kaggle thu nhỏ: đăng nhập ngay lúc import, và phép so giờ hết hạn chép nguyên từ kagglesdk 0.1.40
THU_VIEN = {
    "kagglesdk.py": """
import os
from datetime import datetime, timedelta, timezone
class KaggleCredentials:
    _access_token_expiration = datetime.now(timezone.utc) + timedelta(minutes=int(os.environ["KHOA_CON_PHUT"]))
    def access_token_has_expired(self):
        return not self._access_token_expiration or self._access_token_expiration < datetime.now(timezone.utc) - timedelta(minutes=30)
    def get_access_token(self):
        return "xin khoá mới" if self.access_token_has_expired() else "dùng khoá cũ"
""",
    "kaggle/__init__.py": "import kagglesdk\nkhoa = kagglesdk.KaggleCredentials().get_access_token()\n",
    "kaggle/cli.py": "import sys\nimport kaggle\ndef main():\n    print(kaggle.khoa, sys.argv[1:])\n",
}


def loi(fn, *doan):
    """fn() phải báo LoiKaggle có đủ các đoạn chữ."""
    try:
        fn()
    except LoiKaggle as e:
        assert all(d in str(e) for d in doan), e
        return str(e)
    raise AssertionError("phải lỗi")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        goc = Path(tmp) / "kaggle"
        goc.mkdir()
        os.environ.update(KAGGLE_GIA=str(goc), AI_INTERNAL_KEY="khoa-noi-bo", PBL4_DEVICE_KEY="khoa-may",
                          KAGGLE_GIA_TRAIN=json.dumps([sys.executable, "-c", "print('[SAN] vòng 1/2'); print('nhiễu'); print('[SAN] Đang train, xong vòng 2/2 à')"]))
        k = Kaggle(GIA)

        def kich_ban(**kw):
            (goc / "kich_ban.json").write_text(json.dumps(kw), encoding="utf-8")

        # ---------- chưa cài / chưa đăng nhập: nói rõ phải làm gì, không phải câu lỗi tiếng Anh ----------
        loi(Kaggle([LENH[0], "-S", *LENH[1:]]).tai_khoan, "chưa cài", "requirements-kaggle.txt")  # -S: coi như chưa cài gói nào
        kich_ban(dang_nhap=False)
        loi(k.tai_khoan, "chưa đăng nhập", "kaggle auth login")
        kich_ban()
        assert k.tai_khoan() == "ai-do"
        # khoá của SAN không được đưa cho chương trình ngoài
        bien = (goc / "bien_moi_truong.txt").read_text(encoding="utf-8").split("\n")
        assert "KAGGLE_GIA" in bien and "AI_INTERNAL_KEY" not in bien and "PBL4_DEVICE_KEY" not in bien

        # ---------- khoá đăng nhập phải được xin lại TRƯỚC khi hết hạn ----------
        for ten, ma in THU_VIEN.items():
            (Path(tmp) / "thu-vien" / ten).parent.mkdir(parents=True, exist_ok=True)
            (Path(tmp) / "thu-vien" / ten).write_text(ma, encoding="utf-8")
        os.environ["PYTHONPATH"] = str(Path(tmp) / "thu-vien")
        for con, mong in ((-29, "xin khoá mới"), (20, "xin khoá mới"), (60, "dùng khoá cũ")):
            os.environ["KHOA_CON_PHUT"] = str(con)
            assert Kaggle().chay("config", "view").strip() == f"{mong} ['-W', 'config', 'view']", (con, Kaggle().chay("config", "view"))
        del os.environ["PYTHONPATH"]
        if importlib.util.find_spec("kagglesdk"):  # máy có cài gói thật: chỗ kaggle_chay.py sửa còn đúng với bản đang cài
            from kaggle_chay import KaggleCredentials
            for con, mong in ((-29, True), (20, True), (60, False)):
                khoa = KaggleCredentials(None, access_token_expiration=datetime.now(timezone.utc) + timedelta(minutes=con))
                assert khoa.access_token_has_expired() is mong, con

        # ---------- giờ GPU còn lại trong tuần ----------
        assert k.gio_gpu_con() == 29.5
        kich_ban(gpu_con=None)
        assert k.gio_gpu_con() is None
        kich_ban(loi={"quota": "500 Server Error"})
        assert k.gio_gpu_con() is None  # không hỏi được hạn mức thì không chặn lượt train

        # ---------- gửi gói: lần đầu tạo mới, lần sau thêm bản và xoá bản cũ; chờ tới khi Kaggle xử lý xong ----------
        kich_ban(goi_cham=3)
        goi = Path(tmp) / "goi"
        goi.mkdir()
        (goi / "dataset-metadata.json").write_text(json.dumps({"id": "ai-do/san-train"}), encoding="utf-8")
        for lan in ("mot", "hai"):
            (goi / "a.txt").write_text(lan, encoding="utf-8")
            k.gui_goi(goi, "ai-do/san-train", nghi=0.01)
            assert (goc / "goi" / "a.txt").read_text(encoding="utf-8") == lan, "phải chờ gói mới dùng được rồi mới trả về"
        nk = (goc / "nhat_ky.txt").read_text(encoding="utf-8").splitlines()
        assert [x for x in nk if "datasets version" in x and " -d" in x], nk
        # Kaggle báo dùng được mà số bản không đổi: chờ thêm một lúc rồi đi tiếp (script tự kiểm mã gói), không chờ mãi
        kich_ban(ban_khong_tang=True)
        (goi / "a.txt").write_text("ba", encoding="utf-8")
        t = time.monotonic()
        k.gui_goi(goi, "ai-do/san-train", nghi=0.01, cho_ban=1)
        assert (goc / "goi" / "a.txt").read_text(encoding="utf-8") == "ba" and 1 < time.monotonic() - t < 15
        kich_ban(loi={"datasets create": "403 Client Error: Forbidden for url: https://api.kaggle.com"})
        loi(lambda: k.gui_goi(goi, "ai-do/san-train", nghi=0.01), "gửi ảnh", "403 Client Error")

        # ---------- đẩy script ----------
        kich_ban()
        lenh = Path(tmp) / "lenh"
        lenh.mkdir()
        (lenh / "train.py").write_text("", encoding="utf-8")
        meta = {"id": "ai-do/san-train-toan-bo", "code_file": "train.py", "is_private": True, "enable_internet": False,
                "dataset_sources": ["ai-do/san-train", "quandang/vietnamese-foods"]}
        (lenh / "kernel-metadata.json").write_text(json.dumps(meta), encoding="utf-8")
        ref, url = k.day(lenh, "ai-do/san-train-toan-bo", 3600)
        assert ref == "ai-do/san-train-toan-bo/1" and url == "https://www.kaggle.com/code/ai-do/san-train-toan-bo", (ref, url)
        # công cụ Kaggle bỏ qua bộ ảnh không gắn được mà vẫn thoát 0: phải coi là lỗi
        (lenh / "kernel-metadata.json").write_text(json.dumps({**meta, "dataset_sources": ["ai-do/khong-co"]}), encoding="utf-8")
        loi(lambda: k.day(lenh, "ai-do/san-train-toan-bo", 3600), "không gắn được", "ai-do/khong-co")
        (lenh / "kernel-metadata.json").write_text(json.dumps(meta), encoding="utf-8")
        kich_ban(loi={"kernels push": "Kernel push error: Maximum weekly GPU quota of 30.00 hours reached."})
        loi(lambda: k.day(lenh, "ai-do/san-train-toan-bo", 3600), "Maximum weekly GPU quota")

        # ---------- trạng thái ----------
        for chu, mong in (("QUEUED", "cho"), ("NEW_SCRIPT", "cho"), ("RUNNING", "chay"), ("COMPLETE", "xong"),
                          ("CANCEL_REQUESTED", "huy"), ("CANCEL_ACKNOWLEDGED", "huy")):
            kich_ban(trang_thai=[chu])
            ref, _ = k.day(lenh, "ai-do/san-train-toan-bo", 3600)
            assert k.trang_thai(ref) == (mong, ""), (chu, k.trang_thai(ref))
        kich_ban(trang_thai=["ERROR"])
        assert k.trang_thai(ref) == ("loi", "Your notebook tried to allocate more memory than is available.")
        loi(lambda: k.trang_thai("ai-do/khac"), "Cannot access kernel")

        # ---------- tiến độ: dòng [SAN] mới nhất của lượt ĐANG chạy (luồng log không tự hết) ----------
        t = time.monotonic()
        assert k.tien_do(ref, giay=1.5) == "Đang train, xong vòng 2/2 à", k.tien_do(ref, giay=1.5)
        assert time.monotonic() - t < 6
        assert k.tien_do("ai-do/khac", giay=1.5) is None  # không xem được log thì thôi, không hỏng lượt train
        # công cụ cắt dòng ở byte \x85 nên câu tiến độ có chữ "ễ" sẽ cụt giữa chừng: script không được dùng chữ đó
        script = Path(GIA[1]).with_name("kaggle_train.py").read_text(encoding="utf-8")
        assert not [x for x in script.splitlines() if "noi(" in x and b"\x85" in x.encode()]

        # ---------- tải kết quả ----------
        (goc / "output" / "ket_qua.json").write_text("{}", encoding="utf-8")
        k.tai_ket_qua(ref, Path(tmp) / "ket-qua")
        assert (Path(tmp) / "ket-qua" / "ket_qua.json").is_file()

        # ---------- công cụ treo: hết hạn thì dừng nó, báo lỗi; admin bấm Dừng thì dừng ngay ----------
        kich_ban(treo="config view")
        t = time.monotonic()
        loi(lambda: k.chay("config", "view", han=1.5), "không trả lời")
        assert time.monotonic() - t < 6
        huy = threading.Event()
        threading.Timer(1, huy.set).start()
        t = time.monotonic()
        try:
            Kaggle(GIA, da_huy=huy.is_set).chay("config", "view", han=60)
            raise AssertionError("phải huỷ")
        except DaHuy:
            assert time.monotonic() - t < 6
    print("test_kaggle_cli: đạt")
