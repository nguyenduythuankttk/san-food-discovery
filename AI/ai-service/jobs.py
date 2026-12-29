"""Chạy lượt train trong luồng nền, MỘT lượt một lúc. Trạng thái: Pending -> Running -> Done | Failed.

- Mỗi lượt ghi <AI_DATA_DIR>/jobs/<job_id>.json (xem lại được sau khi khởi động lại).
- AI khởi động lại giữa lượt: lượt đó thành Failed "AI khởi động lại giữa lượt, bấm Train lại" (đọc lại lúc khởi động).
  Riêng lượt đã giao việc cho Kaggle (Luot.nho) thì chạy tiếp từ chỗ đang chờ: Kaggle vẫn train dù máy này tắt.
- Đang có lượt Pending / Running mà gọi thêm -> Busy (server trả 409 "training already running", đúng hợp đồng).
- job_id do Go cấp (bảng training_jobs), AI chỉ dùng lại. Cơ sở dữ liệu làm lại từ đầu thì số này trùng với lượt cũ: xem start().
Dạng 1 lượt trả cho Go (hợp đồng docs/huong-dan-noi-endpoint-retrain.txt mục 2; "name" của món do Go điền):
  {"job_id", "status", "created_at", "finished_at", "version", "error", "skipped": [...], "metrics": {...} | null,
   "mode": "head" | "full", "progress": câu tiến độ | null, "kaggle_url": trang của lượt trên Kaggle | null}
"""
import threading
import time
import traceback
from datetime import datetime, timezone
from pathlib import Path

from model_store import read_json, thay_file, write_json


class Busy(Exception):
    pass


class DaHuy(Exception):
    """Admin đã bấm dừng lượt đang chạy."""


HUY = "Đã dừng lượt này, model đang dùng không đổi."
HUY_KAGGLE = HUY + " Phần đã giao cho Kaggle vẫn chạy tới khi xong; muốn dừng hẳn thì mở trang Kaggle của lượt này."


def now_iso():
    return datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds")


class Luot:
    """Tay cầm của lượt đang chạy, đưa cho hàm train: báo tiến độ, hỏi đã bị huỷ chưa, nhớ việc để nối lại."""

    def __init__(self, job, save):
        self.job, self._save, self._huy = job, save, threading.Event()

    @property
    def viec(self):
        """Việc đã nhớ ở lần chạy trước (AI khởi động lại giữa lượt), None = lượt mới."""
        return self.job.get("viec")

    def nho(self, viec):
        self.job["viec"] = viec
        self._save(self.job)

    def bao(self, progress, url=None):
        self.job.update(progress=progress, kaggle_url=url or self.job.get("kaggle_url"))
        self._save(self.job)

    def huy(self):
        self._huy.set()

    def da_huy(self):
        return self._huy.is_set()

    def cho(self, giay=0):
        """Ngủ `giay` giây; admin bấm Dừng thì tỉnh ngay và ném DaHuy."""
        if self._huy.wait(giay):
            raise DaHuy()


class JobRunner:
    def __init__(self, data_dir, modes, log=print):
        """modes: {"head" | "full": hàm(job_id, foods, luot) -> {"version", "skipped", "metrics"}} (lỗi: train_flow.JobFailed)."""
        self.dir = Path(data_dir) / "jobs"
        self.dir.mkdir(parents=True, exist_ok=True)
        self.modes = modes
        self.log = log
        self._lock = threading.Lock()
        self._running = None  # Luot đang chạy
        for p in self.dir.glob("*.json"):  # lượt dở từ lần chạy trước
            try:
                j = read_json(p)
            except (OSError, ValueError):
                continue
            if j.get("status") not in ("Pending", "Running"):
                continue
            if j.get("viec") and j.get("mode") in self.modes and self._running is None:
                self._chay(j)
            else:
                j.update(status="Failed", finished_at=now_iso(), error="AI khởi động lại giữa lượt, bấm Train lại")
                self._save(j)

    def _path(self, job_id):
        return self.dir / f"{int(job_id)}.json"

    def _save(self, job):
        p = self._path(job["job_id"])
        write_json(p, job)  # file tạm riêng + thử lại khi Windows khoá file (model_store)

    @staticmethod
    def public(job):
        """Bỏ phần nội bộ (han, foods, viec) trước khi trả cho Go."""
        return {k: job.get(k) for k in ("job_id", "status", "created_at", "finished_at", "version", "error", "skipped", "metrics",
                                        "mode", "progress", "kaggle_url")}

    def get(self, job_id):
        p = self._path(job_id)
        if not p.is_file():
            return None
        return self.public(read_json(p))

    def busy(self):
        with self._lock:
            return self._running is not None

    def start(self, job_id, foods, mode="head", han=None):
        """han: hạn chót Go ghi trong lệnh (expires_at), mỗi lệnh một số. Cùng job_id và cùng han = lệnh gửi lặp: trả lượt đã có,
        không train lần nữa. Khác han = lượt khác trùng số, vì cơ sở dữ liệu của Go làm lại từ đầu thì số lượt quay về 1 còn kho
        AI thì giữ nguyên: cất bản ghi cũ vào jobs/cu/ rồi train. Lệnh không có han (gõ tay): chỉ nhận ra bằng job_id."""
        if mode not in self.modes:
            raise ValueError(f"mode không hỗ trợ: {mode}")
        with self._lock:
            p = self._path(job_id)
            cu = read_json(p) if p.is_file() else None
            if cu is not None and han in (None, cu.get("han")):
                return self.public(cu)
            if self._running is not None:
                raise Busy()
            if cu is not None:
                cat = self.dir / "cu" / f"{p.stem}-{time.time_ns()}.json"
                cat.parent.mkdir(exist_ok=True)
                thay_file(p, cat)
            job = {"job_id": int(job_id), "han": han, "status": "Running", "created_at": now_iso(), "finished_at": None,
                   "version": None, "error": None, "skipped": [], "metrics": None, "mode": mode, "foods": foods,
                   "progress": None, "kaggle_url": None}
            self._save(job)
            out = self.public(job)  # chụp TRƯỚC khi luồng nền chạy: luồng sửa chính đối tượng job
            self._chay(job)
        return out

    def _chay(self, job):
        self._running = luot = Luot(job, self._save)
        luot.luong = threading.Thread(target=self._run, args=(job, luot), daemon=True, name=f"train-{job['job_id']}")
        luot.luong.start()

    def cancel(self, job_id, cho=5):
        """Yêu cầu dừng lượt đang chạy, chờ nó dừng tối đa `cho` giây rồi trả trạng thái lúc đó (None: không có lượt này).
        Lượt đã xong thì giữ nguyên; lượt nhanh (vài chục giây) không hỏi tới việc huỷ nên vẫn chạy nốt."""
        luot = self._running
        if luot is not None and luot.job["job_id"] == int(job_id):
            luot.huy()
            luot.luong.join(cho)
        return self.get(job_id)

    def _run(self, job, luot):
        from train_flow import JobFailed
        try:
            out = self.modes[job["mode"]](job["job_id"], job["foods"], luot)
            job.update(status="Done", version=out["version"], skipped=out["skipped"], metrics=out["metrics"])
        except JobFailed as e:
            job.update(status="Failed", error=str(e), skipped=e.skipped)
            self.log(f"[train {job['job_id']}] không chạy được: {e}")
        except DaHuy:
            job.update(status="Failed", error=HUY_KAGGLE if job.get("kaggle_url") else HUY)
            self.log(f"[train {job['job_id']}] admin đã huỷ")
        except Exception as e:  # lỗi lập trình / thiếu file: giữ model cũ, ghi lỗi để xem lại
            traceback.print_exc()
            job.update(status="Failed", error=f"Lỗi hệ thống khi train: {e}")
        finally:
            job.update(finished_at=now_iso(), progress=None, viec=None)
            with self._lock:  # ghi trạng thái cuối và nhả chỗ trong 1 lần giữ khoá: thấy "Done" là bắt đầu được lượt mới ngay
                try:
                    self._save(job)
                finally:  # ghi file lỗi cũng phải nhả chỗ, không thì không train được nữa tới khi khởi động lại
                    self._running = None
