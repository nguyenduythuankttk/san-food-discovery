"""Chạy lượt train trong luồng nền, MỘT lượt một lúc. Trạng thái: Pending -> Running -> Done | Failed.

- Mỗi lượt ghi <AI_DATA_DIR>/jobs/<job_id>.json (xem lại được sau khi khởi động lại).
- AI khởi động lại giữa lượt: lượt đó thành Failed "AI khởi động lại giữa lượt, bấm Train lại" (đọc lại lúc khởi động).
- Đang có lượt Pending / Running mà gọi thêm -> Busy (server trả 409 "training already running", đúng hợp đồng).
- job_id do Go cấp (bảng training_jobs), AI chỉ dùng lại.
Dạng 1 lượt trả cho Go (hợp đồng docs/huong-dan-noi-endpoint-retrain.txt mục 2; "name" của món do Go điền):
  {"job_id", "status", "created_at", "finished_at", "version", "error", "skipped": [...], "metrics": {...} | null}
"""
import threading
import traceback
from datetime import datetime, timezone
from pathlib import Path

from model_store import read_json, write_json


class Busy(Exception):
    pass


def now_iso():
    return datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds")


class JobRunner:
    def __init__(self, data_dir, modes, log=print):
        """modes: {"head": hàm(job_id, foods) -> {"version", "skipped", "metrics"}} (lỗi: train_flow.JobFailed)."""
        self.dir = Path(data_dir) / "jobs"
        self.dir.mkdir(parents=True, exist_ok=True)
        self.modes = modes
        self.log = log
        self._lock = threading.Lock()
        self._running = None
        for p in self.dir.glob("*.json"):  # lượt dở từ lần chạy trước
            try:
                j = read_json(p)
            except (OSError, ValueError):
                continue
            if j.get("status") in ("Pending", "Running"):
                j.update(status="Failed", finished_at=now_iso(), error="AI khởi động lại giữa lượt, bấm Train lại")
                self._save(j)

    def _path(self, job_id):
        return self.dir / f"{int(job_id)}.json"

    def _save(self, job):
        p = self._path(job["job_id"])
        write_json(p, job)  # file tạm riêng + thử lại khi Windows khoá file (model_store)

    @staticmethod
    def public(job):
        """Bỏ phần nội bộ (mode, foods) trước khi trả cho Go."""
        return {k: job.get(k) for k in ("job_id", "status", "created_at", "finished_at", "version", "error", "skipped", "metrics")}

    def get(self, job_id):
        p = self._path(job_id)
        if not p.is_file():
            return None
        return self.public(read_json(p))

    def busy(self):
        return self._running is not None

    def start(self, job_id, foods, mode="head"):
        if mode not in self.modes:
            raise ValueError(f"mode không hỗ trợ: {mode}")
        with self._lock:
            existing = self.get(job_id)
            if existing is not None:
                return existing  # job_id is the idempotency key, including completed jobs
            if self._running is not None:
                raise Busy()
            job = {"job_id": int(job_id), "status": "Running", "created_at": now_iso(), "finished_at": None,
                   "version": None, "error": None, "skipped": [], "metrics": None, "mode": mode, "foods": foods}
            self._save(job)
            self._running = job["job_id"]
        out = self.public(job)  # chụp TRƯỚC khi luồng nền chạy: luồng sửa chính đối tượng job
        threading.Thread(target=self._run, args=(job,), daemon=True, name=f"train-{job_id}").start()
        return out

    def _run(self, job):
        from train_flow import JobFailed
        try:
            out = self.modes[job["mode"]](job["job_id"], job["foods"])
            job.update(status="Done", version=out["version"], skipped=out["skipped"], metrics=out["metrics"])
        except JobFailed as e:
            job.update(status="Failed", error=str(e), skipped=e.skipped)
            self.log(f"[train {job['job_id']}] KHÔNG ĐẠT: {e}")
        except Exception as e:  # lỗi lập trình / thiếu file: giữ model cũ, ghi lỗi để xem lại
            traceback.print_exc()
            job.update(status="Failed", error=f"Lỗi hệ thống khi train: {e}")
        finally:
            job["finished_at"] = now_iso()
            try:
                self._save(job)
            finally:  # ghi file lỗi cũng phải nhả khoá, không thì không train được nữa tới khi khởi động lại
                with self._lock:
                    self._running = None
