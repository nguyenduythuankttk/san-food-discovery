"""Kiểm bộ chạy lượt train + đọc multipart + route khi chưa tách model, không cần model: python test_jobs.py"""
import json
import tempfile
import threading
import time
from pathlib import Path

from jobs import Busy, JobRunner, now_iso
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

    def ok(job_id, foods, luot):
        return {"version": 2, "skipped": [{"food_id": 32, "images": 12, "groups": 1}], "metrics": {"base_top1": 0.87, "foods": []}}

    def fail(job_id, foods, luot):
        raise JobFailed("Không có món nào đủ ảnh để train (Tàu hũ: có 12 ảnh (cần ≥ 100)).", skipped=[{"food_id": 33}])

    def slow(job_id, foods, luot):
        gate.wait(5)
        return ok(job_id, foods, luot)

    def crash(job_id, foods, luot):
        raise KeyError("lỗi lập trình")

    with tempfile.TemporaryDirectory() as tmp:
        r = JobRunner(tmp, {"head": ok, "fail": fail, "slow": slow, "crash": crash}, log=lambda s: None)
        j = r.start(1, [{"food_id": 31, "label": "tau_hu"}])
        assert j["status"] == "Running" and j["version"] is None and set(j) == {
            "job_id", "status", "created_at", "finished_at", "version", "error", "skipped", "metrics",
            "mode", "progress", "kaggle_url"}, j
        j = wait(r, 1)
        assert j["status"] == "Done" and j["version"] == 2 and j["finished_at"] and j["skipped"][0]["food_id"] == 32, j
        assert "foods" not in j and "viec" not in j and j["mode"] == "head"  # phần nội bộ không trả cho Go

        j = wait(r, r.start(2, [], "fail")["job_id"])
        assert j["status"] == "Failed" and j["error"].startswith("Không có món nào đủ ảnh") and j["metrics"] is None, j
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

        # trạng thái cuối và "hết bận" phải tới cùng lúc, dù luồng train khựng lại ngay trước hay ngay sau khi ghi file: thấy "Done"
        # là bắt đầu được lượt mới ngay (28/12 CI Linux đỏ vì bị Busy oan), hết bận là đọc được trạng thái cuối
        luu = r._save

        def luu_cham(job):
            nghi = 0.05 if job["status"] == "Done" else 0
            time.sleep(nghi)
            luu(job)
            time.sleep(nghi)
        r._save = luu_cham
        r.start(8, [])
        assert wait(r, 8)["status"] == "Done" and not r.busy()
        r.start(9, [])
        while r.busy():
            time.sleep(0.001)
        assert r.get(9)["status"] == "Done", r.get(9)
        del r._save

        # AI khởi động lại giữa lượt: lượt Running trong file thành Failed
        p = Path(tmp) / "jobs" / "7.json"
        p.write_text(json.dumps({"job_id": 7, "status": "Running", "created_at": "x"}), encoding="utf-8")
        r2 = JobRunner(tmp, {"head": ok}, log=lambda s: None)
        j = r2.get(7)
        assert j["status"] == "Failed" and "khởi động lại" in j["error"] and j["finished_at"], j

    # ---------- lượt dài (train trên Kaggle, mode "full"): tiến độ, huỷ, nối lại ----------
    with tempfile.TemporaryDirectory() as tmp:
        toi, tha = threading.Event(), threading.Event()

        def dai(job_id, foods, luot):
            luot.bao("Đang gửi ảnh")
            luot.bao("Đang train", url="https://www.kaggle.com/code/ai-do/x")
            luot.nho({"ma_goi": "abc"})
            luot.bao("Vòng 3/10")
            toi.set()
            luot.cho(30)
            raise AssertionError("đã huỷ thì không được chạy tiếp")

        r = JobRunner(tmp, {"head": lambda job_id, foods, luot: tha.wait(5) and ok(job_id, foods, luot), "full": dai}, log=lambda s: None)
        assert r.start(1, [], "full")["progress"] is None
        assert toi.wait(5)
        j = r.get(1)
        assert (j["status"], j["mode"], j["progress"], j["kaggle_url"]) == (
            "Running", "full", "Vòng 3/10", "https://www.kaggle.com/code/ai-do/x"), j
        try:
            r.start(2, [])
            raise AssertionError("đang train trên Kaggle thì lượt khác phải chờ")
        except Busy:
            pass
        t = time.monotonic()
        j = r.cancel(1)
        assert time.monotonic() - t < 5 and j["status"] == "Failed" and j["finished_at"] and not r.busy(), j
        assert j["error"].startswith("Đã dừng") and "Kaggle vẫn chạy" in j["error"] and j["progress"] is None, j
        assert r.cancel(1)["status"] == "Failed" and r.cancel(99) is None  # bấm Dừng lần nữa / lượt không có
        # lượt nhanh không dừng giữa chừng được: huỷ không làm hỏng nó
        r.start(3, [])
        assert r.cancel(3, cho=0.1)["status"] == "Running"
        tha.set()
        assert wait(r, 3)["status"] == "Done"

        # AI tắt giữa lúc Kaggle đang train rồi bật lại: chạy tiếp đúng việc đã nhớ, không báo hỏng, không train lại
        p = Path(tmp) / "jobs" / "8.json"
        p.write_text(json.dumps({"job_id": 8, "status": "Running", "created_at": now_iso(), "mode": "full", "foods": [{"food_id": 31}],
                                 "viec": {"ma_goi": "xyz"}, "progress": "Vòng 3/10", "kaggle_url": "u"}), encoding="utf-8")
        nhan = []

        def noi_lai(job_id, foods, luot):
            nhan.append((job_id, foods, luot.viec))
            return ok(job_id, foods, luot)
        r2 = JobRunner(tmp, {"head": ok, "full": noi_lai}, log=lambda s: None)
        assert wait(r2, 8)["status"] == "Done" and nhan == [(8, [{"food_id": 31}], {"ma_goi": "xyz"})], nhan
        # xong rồi thì bật lại lần nữa không chạy lại
        JobRunner(tmp, {"head": ok, "full": noi_lai}, log=lambda s: None)
        time.sleep(0.1)
        assert len(nhan) == 1
        # tắt lúc chưa gửi xong (chưa có gì để nối): hỏng như lượt nhanh
        p.write_text(json.dumps({"job_id": 8, "status": "Running", "created_at": now_iso(), "mode": "full", "foods": []}), encoding="utf-8")
        assert JobRunner(tmp, {"full": noi_lai}, log=lambda s: None).get(8)["status"] == "Failed" and len(nhan) == 1

        # route huỷ
        class Chay:
            def cancel(self, job_id):
                return {"job_id": job_id, "status": "Failed"} if job_id == 8 else None
        api = TrainAPI(type("C", (), {"can_train": True})(), None, Chay(), None)
        assert api.handle("POST", "/train/8/cancel", {}, lambda n: b"") == (200, {"job_id": 8, "status": "Failed"})
        assert api.handle("POST", "/train/9/cancel", {}, lambda n: b"") == (404, {"error": "training job not found"})

    # Làm lại cơ sở dữ liệu của Go: số lượt quay về 1, trùng với lượt cũ còn trong kho AI. Lệnh mới phải train thật, không trả lại
    # kết quả cũ (28/12: bấm Huấn luyện lại ra "Xong" ngay mà không train gì). Chỉ lệnh gửi lặp mới nhận lại lượt đã có.
    with tempfile.TemporaryDirectory() as tmp:
        so_lan, mo = [], threading.Event()

        def dem(job_id, foods, luot):
            so_lan.append(job_id)
            mo.wait(5)
            return {"version": 3 + len(so_lan), "skipped": [], "metrics": None}
        r = JobRunner(tmp, {"head": dem}, log=lambda s: None)
        api = TrainAPI(type("C", (), {"can_train": True})(), None, r, None)
        (r.dir / "1.json").write_text(json.dumps({"job_id": 1, "status": "Done", "version": 3, "created_at": "2026-11-27T10:00:00+07:00"}),
                                      encoding="utf-8")  # lượt của AI bản cũ, chưa ghi hạn chót
        han = time.time() + 14

        def gui(expires_at):
            return api.handle("POST", "/train", {}, lambda n: json.dumps({"job_id": 1, "foods": [], "expires_at": expires_at}).encode())
        ma, j = gui(han)
        assert (ma, j["status"], j["version"]) == (201, "Running", None), j
        assert gui(han)[1]["status"] == "Running"  # gửi lặp lúc đang chạy: vẫn là lượt đó
        assert gui(han + 60) == (409, {"error": "training already running"})  # lượt khác trùng số: chờ, không nhận nhầm
        mo.set()
        assert wait(r, 1)["version"] == 4
        assert gui(han)[1]["version"] == 4 and so_lan == [1]  # gửi lặp sau khi xong: không train lần 2
        assert gui(han + 60)[1]["status"] == "Running" and wait(r, 1)["version"] == 5
        # lượt cũ được cất lại, không mất; bật lại AI thì vẫn đọc đúng lượt mới nhất
        assert sorted(json.loads(p.read_text(encoding="utf-8"))["version"] for p in r.dir.glob("cu/1-*.json")) == [3, 4]
        assert JobRunner(tmp, {"head": dem}, log=lambda s: None).get(1)["version"] == 5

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
    stub = type("J", (), {"start": lambda self, j, f, m, han: started.append(j) or {"job_id": j}})()
    api = TrainAPI(type("C", (), {"can_train": True})(), None, stub, None)
    lenh = lambda **kw: (lambda n: json.dumps({"job_id": 7, "foods": [], **kw}).encode())
    assert api.handle("POST", "/train", {}, lenh(expires_at=time.time() - 1)) == (410, {"error": "train request expired"})
    assert started == []
    assert api.handle("POST", "/train", {}, lenh(expires_at=time.time() + 14))[0] == 201 and started == [7]
    assert api.handle("POST", "/train", {}, lenh())[0] == 201 and started == [7, 7]  # không có hạn (CLI, curl): vẫn nhận
    assert api.handle("POST", "/train", {}, lenh(expires_at="abc"))[0] == 400
    print("test_jobs: đạt")
