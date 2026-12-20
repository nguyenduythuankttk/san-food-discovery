"""Kiểm bộ chạy lượt train + đọc multipart + route khi chưa tách model, không cần model: python test_jobs.py"""
import json
import tempfile
import threading
import time
from pathlib import Path

from jobs import Busy, JobRunner
from train_api import TrainAPI, read_images
from train_flow import JobFailed


def wait(runner, job_id):
    for _ in range(200):
        j = runner.get(job_id)
        if j["status"] not in ("Pending", "Running"):
            return j
        time.sleep(0.02)
    raise AssertionError("lượt train không kết thúc")


if __name__ == "__main__":
    gate = threading.Event()

    def ok(job_id, foods):
        return {"version": 2, "skipped": [{"food_id": 32, "images": 12, "groups": 1}], "metrics": {"base_top1": 0.87, "foods": []}}

    def fail(job_id, foods):
        raise JobFailed("Tàu hũ đạt 71% trên 22 ảnh kiểm tra (cần ≥ 80%).", skipped=[{"food_id": 33}])

    def slow(job_id, foods):
        gate.wait(5)
        return ok(job_id, foods)

    def crash(job_id, foods):
        raise KeyError("lỗi lập trình")

    with tempfile.TemporaryDirectory() as tmp:
        r = JobRunner(tmp, {"head": ok, "fail": fail, "slow": slow, "crash": crash}, log=lambda s: None)
        j = r.start(1, [{"food_id": 31, "label": "tau_hu"}])
        assert j["status"] == "Running" and j["version"] is None and set(j) == {
            "job_id", "status", "created_at", "finished_at", "version", "error", "skipped", "metrics"}, j
        j = wait(r, 1)
        assert j["status"] == "Done" and j["version"] == 2 and j["finished_at"] and j["skipped"][0]["food_id"] == 32, j
        assert "foods" not in j and "mode" not in j  # phần nội bộ không trả cho Go

        j = wait(r, r.start(2, [], "fail")["job_id"])
        assert j["status"] == "Failed" and j["error"].startswith("Tàu hũ đạt 71%") and j["metrics"] is None, j
        j = wait(r, r.start(3, [], "crash")["job_id"])
        assert j["status"] == "Failed" and "Lỗi hệ thống" in j["error"], j

        # đang chạy 1 lượt -> lượt thứ 2 bị từ chối (409)
        r.start(4, [], "slow")
        assert r.start(4, [], "slow")["status"] == "Running"
        assert r.busy()
        try:
            r.start(5, [])
            raise AssertionError("phải Busy")
        except Busy:
            pass
        gate.set()
        assert wait(r, 4)["status"] == "Done" and not r.busy()
        assert r.start(4, [], "slow")["status"] == "Done"
        assert not r.busy()  # retry must not train a second version
        assert r.get(99) is None
        try:
            r.start(6, [], "kaggle")
            raise AssertionError("mode lạ phải lỗi")
        except ValueError:
            pass

        # AI khởi động lại giữa lượt: lượt Running trong file thành Failed
        p = Path(tmp) / "jobs" / "7.json"
        p.write_text(json.dumps({"job_id": 7, "status": "Running", "created_at": "x"}), encoding="utf-8")
        r2 = JobRunner(tmp, {"head": ok}, log=lambda s: None)
        j = r2.get(7)
        assert j["status"] == "Failed" and "khởi động lại" in j["error"] and j["finished_at"], j

    # multipart: nhiều part "image", bỏ part tên khác
    b = b"--B\r\nContent-Disposition: form-data; name=\"image\"; filename=\"a\"\r\n\r\nAAA\r\n" \
        b"--B\r\nContent-Disposition: form-data; name=\"other\"\r\n\r\nX\r\n" \
        b"--B\r\nContent-Disposition: form-data; name=\"image\"; filename=\"b\"\r\n\r\nBB\r\n--B--\r\n"
    assert read_images("multipart/form-data; boundary=B", b) == [b"AAA", b"BB"]
    assert read_images("image/jpeg", b"x") is None

    # chưa tách model: route train trả 503, route lạ không thuộc file này -> None
    clf = type("C", (), {"can_train": False})()
    api = TrainAPI(clf, None, None, None)
    assert api.handle("GET", "/models", {}, lambda n: b"")[0] == 503
    assert api.handle("GET", "/health", {}, lambda n: b"") is None
    assert api.handle("POST", "/predict", {}, lambda n: b"") is None

    # lệnh /train quá hạn chót Go gửi (AI bị treo rồi mới đọc): bỏ, không tạo lượt (SV-TRAIN-017)
    started = []
    stub = type("J", (), {"start": lambda self, j, f, m: started.append(j) or {"job_id": j}})()
    api = TrainAPI(type("C", (), {"can_train": True})(), None, stub, None)
    lenh = lambda **kw: (lambda n: json.dumps({"job_id": 7, "foods": [], **kw}).encode())
    assert api.handle("POST", "/train", {}, lenh(expires_at=time.time() - 1)) == (410, {"error": "train request expired"})
    assert started == []
    assert api.handle("POST", "/train", {}, lenh(expires_at=time.time() + 14))[0] == 201 and started == [7]
    assert api.handle("POST", "/train", {}, lenh())[0] == 201 and started == [7, 7]  # không có hạn (CLI, curl): vẫn nhận
    assert api.handle("POST", "/train", {}, lenh(expires_at="abc"))[0] == 400
    print("test_jobs: đạt")
