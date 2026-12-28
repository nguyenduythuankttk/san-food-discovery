"""Kaggle GIẢ để test train_kaggle.py mà không cần tài khoản, không cần mạng. KHÔNG dùng lúc chạy thật.

Đóng vai công cụ dòng lệnh `kaggle` 2.2.6: cùng lệnh, cùng câu in ra, cùng mã thoát (chép từ mã nguồn của nó).
Mọi thứ nằm trong thư mục ở biến môi trường KAGGLE_GIA:
  kich_ban.json   {"dang_nhap", "gpu_con", "loi": {lệnh: câu lỗi}, "mat_mang": {lệnh: số lần lỗi rồi mới chạy}, "treo": lệnh,
                   "trang_thai": [...], "goi_cham": n, "ban_khong_tang": true, "nen": true, "ket_qua": kiểu kết quả train (train_gia)} (thiếu = mặc định)
  goi/            bộ dữ liệu riêng tư đang có trên "Kaggle"
  lenh/           script vừa đẩy; output/ kết quả của script; nhat_ky.txt: mọi lệnh đã nhận
Đẩy script thì chạy luôn lệnh KAGGLE_GIA_TRAIN (danh sách JSON) với SAN_VAO, SAN_RA trỏ vào thư mục giả. Mặc định là
train_gia() bên dưới (chỉ numpy); chạy thử ở máy có PyTorch thì đặt lệnh chạy chính script thật.
"""
import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

GOC = Path(os.environ["KAGGLE_GIA"])


def doc(ten, mac_dinh):
    p = GOC / ten
    return json.loads(p.read_text(encoding="utf-8")) if p.is_file() else mac_dinh


def ghi(ten, x):
    (GOC / ten).write_text(json.dumps(x), encoding="utf-8")


def thoat(cau, ra=sys.stderr):
    print(cau, file=ra)
    sys.exit(1)


def train_gia(script):
    """Thay cho lượt train thật, chỉ cần numpy. Đọc gói bằng CHÍNH các hàm của script vừa đẩy nên gói sai dạng là lộ ngay.

    Đặc trưng 30 món gốc lấy từ goc.npz (test ghi sẵn). "Backbone mới" = backbone cũ thêm 1 dấu + vào file = đảo ngược thứ tự
    các số trong đặc trưng (test_train_kaggle.Phien làm y vậy): dùng nhầm đặc trưng của backbone kia là sai hết."""
    import importlib.util

    import cv2
    import numpy as np

    from test_train_flow import Cfg, featurize
    from train_head import fit

    class HocNhanh(Cfg):  # ít ảnh giả: học nhanh hơn thì điểm mới kịp tăng trước khi dừng sớm
        HEAD_LR = 0.02

    spec = importlib.util.spec_from_file_location("lenh", script)
    kt = sys.modules["lenh"] = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(kt)
    kieu = doc("kich_ban.json", {}).get("ket_qua", "tot")

    def train(vao, ra, ma_goi, t0):
        goi = kt.tim_goi(vao, ma_goi)
        cfg, them, W_cu, b_cu = kt.doc_goi(goi)
        if kieu.startswith("loi:"):
            raise kt.LoiTrain(kieu[4:])
        kt.noi("Đang train trên Kaggle: xong vòng 1/1")
        with np.load(GOC / "goc.npz") as z:
            g = {k: z[k] for k in z.files}
        onnx = (goi / "backbone.onnx").read_bytes()
        cu = (lambda x: x[:, ::-1]) if onnx.count(b"+") % 2 else (lambda x: x)
        moi = lambda x: cu(x)[:, ::-1]  # noqa: E731
        goc = [cfg["nhan"].index(m) for m in cfg["goc"]]
        anh = {t: featurize([cv2.imdecode(np.frombuffer(a, np.uint8), 1) for _, a, _ in ds]) if ds else np.zeros((0, 16), np.float32)
               for t, ds in them.items()}
        y = {t: np.array([k for *_, k in ds], int) for t, ds in them.items()}
        X, yt = np.concatenate([moi(g["X_train"]), moi(anh["train"])]), np.concatenate([np.array(goc)[g["y_train"]], y["train"]])
        Xv, yv = np.concatenate([moi(g["X_val"]), moi(anh["val"])]), np.concatenate([np.array(goc)[g["y_val"]], y["val"]])
        giu = [i for i in cfg["giu"] if i is not None]
        W, b = W_cu[giu][:, ::-1], b_cu[giu]
        if kieu == "hon_it":  # đúng thêm 8 ảnh kiểm tra: hơn 2,8 lần sai số, chưa tới 3 (train_kaggle.hon_ro)
            dich = ((Xv @ W.T + b).argmax(1) == yv).sum() + 8
            while ((Xv @ W.T + b).argmax(1) == yv).sum() < dich:
                b[goc[-1]] += 0.05
        elif kieu != "y_nguyen":
            W, b, _ = fit(X, yt, Xv, yv, W, b, len(cfg["nhan"]), HocNhanh)
        if kieu == "kem":
            W, b = np.roll(W, 1, 0), np.roll(b, 1)
        ra.mkdir(parents=True, exist_ok=True)
        (ra / "backbone.onnx").write_bytes(onnx + (b"" if kieu == "onnx_lech" else b"+"))
        np.savez(ra / "head.npz", W=W, b=b)
        la_goc = np.isin(yt, goc)
        np.savez(ra / "base_features.npz", labels=np.array(cfg["goc"]), X_train=X[la_goc].astype(np.float16),
                 y_train=np.array([goc.index(k) for k in yt[la_goc]], np.int16), X_val=moi(g["X_val"]).astype(np.float16), y_val=g["y_val"])
        hang = np.array([int(np.flatnonzero(g["y_val"] == k)[0]) for k in range(len(goc))])
        mau = []
        for x in g["X_val"][hang]:
            a = np.zeros((64, 64, 3), np.uint8)
            a[:, :, 1] = np.kron(np.clip(np.round(x.astype(float) * 25), 0, 255).reshape(4, 4), np.ones((16, 16)))
            mau.append(cv2.imencode(".png", a)[1].tobytes())
        X_cu = cu(g["X_val"])
        if kieu != "thieu_file":
            np.savez(ra / "kiem_tra.npz", X_val_cu=(np.roll(X_cu, 5, 1) if kieu == "cu_lech" else X_cu).astype(np.float16), hang=hang,
                     anh=np.frombuffer(b"".join(mau), np.uint8), vi_tri=np.cumsum([0] + [len(a) for a in mau]))
        return {"top1_cu": 0.0, "vong": [], "so_anh": {"train": len(yt), "val": len(yv)}, "may": "giả", "torch": "giả"}

    kt.train = train
    kt.main()


def bo_du_lieu(a, kb, tt):
    ref = json.loads((Path(a.path) / "dataset-metadata.json").read_text(encoding="utf-8"))["id"]
    slug = ref.split("/")[1]
    if a.viec == "create" and tt.get("dataset"):
        thoat(f'Dataset creation error: The requested slug "{slug}" is already in use by a dataset. Please choose another slug.')
    if a.viec == "version" and not tt.get("dataset"):
        thoat(f"404 Client Error: Not Found for url: https://api.kaggle.com/v1/{slug}")
    moi = GOC / "goi_moi"
    shutil.rmtree(moi, ignore_errors=True)
    moi.mkdir()
    for p in Path(a.path).iterdir():
        if p.is_file() and p.name != "dataset-metadata.json":
            shutil.copyfile(p, moi / p.name)
    tt.update(dataset=ref, ban=tt.get("ban", 0) + (not kb.get("ban_khong_tang")), cho=kb.get("goi_cham", 1))
    ghi("trang_thai.json", tt)
    print(f"{'Dataset version' if a.viec == 'version' else 'Your private Dataset'} is being created. "
          f"Please check progress at https://www.kaggle.com/datasets/{ref}")


def nhan_goi_moi(tt, lan=1):
    """Kaggle xử lý xong gói vừa gửi thì mới thay gói cũ."""
    if (GOC / "goi_moi").is_dir():
        tt["cho"] = tt.get("cho", 0) - lan
        if tt["cho"] <= 0:
            shutil.rmtree(GOC / "goi", ignore_errors=True)
            os.replace(GOC / "goi_moi", GOC / "goi")
        ghi("trang_thai.json", tt)


def trang_thai_goi(a, tt):
    if tt.get("dataset") != a.ref:
        thoat("403 Client Error: Forbidden for url: https://api.kaggle.com/v1/datasets.DatasetApiService/GetDatasetStatus")
    dang_cho = (GOC / "goi_moi").is_dir()
    out = {"status": "blobs_received" if dang_cho else "ready", "current_version_number": tt["ban"] - dang_cho}
    nhan_goi_moi(tt)
    print(json.dumps(out), end="")


def day(a, kb, tt):
    m = json.loads((Path(a.path) / "kernel-metadata.json").read_text(encoding="utf-8"))
    if m.get("enable_internet", True) or not m.get("is_private", True):
        thoat("test: script phải riêng tư và không dùng Internet")
    thieu = [d for d in m["dataset_sources"] if d not in (tt.get("dataset"), *kb.get("bo_cong_khai", ["quandang/vietnamese-foods"]))]
    if thieu:
        print(f"The following are not valid dataset sources and could not be added to the kernel: {thieu}")
    shutil.rmtree(GOC / "lenh", ignore_errors=True)
    shutil.copytree(a.path, GOC / "lenh")
    tt.update(kernel=m["id"], lan=tt.get("lan", 0) + 1, buoc=0)
    ghi("trang_thai.json", tt)
    ra = GOC / "output"
    shutil.rmtree(ra, ignore_errors=True)
    ra.mkdir()
    lenh = json.loads(os.environ.get("KAGGLE_GIA_TRAIN") or json.dumps([sys.executable, str(Path(__file__).resolve()), "--train"]))
    env = {**os.environ, "SAN_VAO": str(GOC), "SAN_RA": str(ra), "SAN_CPU": "1", "PYTHONUTF8": "1"}
    lenh = [*lenh, str(GOC / "lenh" / m["code_file"])]
    if kb.get("nen"):  # lượt train thật ở máy này lâu cả chục phút: trả lời ngay, trạng thái theo đúng lúc nó chạy xong
        (GOC / "xong").unlink(missing_ok=True)
        lenh = [sys.executable, "-c", f"import subprocess, pathlib; subprocess.run({lenh!r}); pathlib.Path({str(GOC / 'xong')!r}).touch()"]
    with open(GOC / "log.txt", "w", encoding="utf-8") as f:
        p = subprocess.Popen(lenh, env=env, stdin=subprocess.DEVNULL, stdout=f, stderr=subprocess.STDOUT)
        if not kb.get("nen"):
            p.wait()
    print(f"Kernel version {tt['lan']} successfully pushed.  Please check progress at https://www.kaggle.com/code/{m['id']}")


def lenh_script(a, kb, tt):
    ref, _, ban = a.ref.rpartition("/") if a.ref.count("/") == 2 else (a.ref, "", "")
    if ref != tt.get("kernel") or (ban and int(ban) != tt["lan"]):
        thoat(f"Cannot access kernel '{a.ref}' (Permission 'kernels.get' was denied).")
    ds = kb.get("trang_thai", ["QUEUED", "RUNNING", "COMPLETE"])
    if kb.get("nen"):
        ds = ["COMPLETE" if (GOC / "xong").is_file() else "RUNNING"]
    if a.viec == "status":
        s = ds[min(tt["buoc"], len(ds) - 1)]
        ghi("trang_thai.json", {**tt, "buoc": tt["buoc"] + 1})
        print(f'{a.ref} has status "KernelWorkerStatus.{s}"')
        if s == "ERROR":
            print('Failure message: "Your notebook tried to allocate more memory than is available."')
    elif a.viec == "logs":
        for dong in (GOC / "log.txt").read_text(encoding="utf-8").splitlines():
            if a.follow:  # công cụ thật đọc luồng này nhầm thành latin-1 ("đang" thành "Ä\x91ang") và cắt dòng ở \x85 (có trong chữ "ễ")
                dong = "".join(dong.encode().decode("latin-1").splitlines()[:1])
            if not (a.follow and dong == "[SAN] Xong"):  # lượt đang chạy thì chưa in tới dòng này
                print(dong, flush=True)
        while a.follow:  # lượt đang chạy: luồng log không tự hết
            time.sleep(0.1)
    elif a.viec == "output":
        Path(a.path).mkdir(parents=True, exist_ok=True)
        for p in (GOC / "output").iterdir():
            shutil.copyfile(p, Path(a.path) / p.name)
        shutil.copyfile(GOC / "log.txt", Path(a.path) / f"{ref.split('/')[1]}.log")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("-W", action="store_true")
    nhom = ap.add_subparsers(dest="nhom", required=True)
    for ten, viec in (("datasets", ("create", "version", "status")), ("kernels", ("push", "status", "logs", "output")),
                      ("config", ("view",)), ("quota", ())):
        n = nhom.add_parser(ten)
        n.add_argument("-v", "--csv", action="store_true")
        con = n.add_subparsers(dest="viec", required=bool(viec))
        for v in viec:
            c = con.add_parser(v)
            c.add_argument("ref", nargs="?")
            for co in ("-p --path", "-m --message", "-t --timeout", "--format"):
                c.add_argument(*co.split())
            for co in ("-q --quiet", "-d --delete-old-versions", "-o --force", "-f --follow"):
                c.add_argument(*co.split(), action="store_true")
    a = ap.parse_args()
    kb, tt = doc("kich_ban.json", {}), doc("trang_thai.json", {})
    ten = f"{a.nhom} {a.viec or ''}".strip()
    with open(GOC / "nhat_ky.txt", "a", encoding="utf-8") as f:
        f.write(" ".join(sys.argv[1:]) + "\n")
    (GOC / "bien_moi_truong.txt").write_text("\n".join(os.environ), encoding="utf-8")
    if not kb.get("dang_nhap", True):
        thoat("Authentication required to call the Kaggle API.\n\nFirst, you will need a Kaggle account.", sys.stdout)
    con = kb.get("mat_mang", {}).get(ten, 0)
    if con:
        kb["mat_mang"][ten] = con - 1
        ghi("kich_ban.json", kb)
        thoat("ConnectionError: HTTPSConnectionPool(host='api.kaggle.com', port=443): Max retries exceeded")
    if ten in kb.get("loi", {}):
        thoat(kb["loi"][ten])
    if kb.get("treo") == ten:
        time.sleep(600)
    if ten == "config view":
        print("Configuration values from C:\\Users\\ai-do\\.kaggle\n- username: ai-do\n- auth_method: OAUTH\n- path: None")
    elif ten == "quota":
        if kb.get("gpu_con", "29.50h") is None:
            print("No quota information available")
        else:
            print("resource,used,remaining,total,refreshAt\n"
                  f"GPU,0.50h,{kb.get('gpu_con', '29.50h')},30.00h,2027-01-02T00:00:00+00:00\nTPU,0.00h,20.00h,20.00h,")
    elif ten == "datasets status":
        trang_thai_goi(a, tt)
    elif a.nhom == "datasets":
        bo_du_lieu(a, kb, tt)
    elif ten == "kernels push":
        day(a, kb, tt)
    else:
        lenh_script(a, kb, tt)


if __name__ == "__main__":
    train_gia(sys.argv[2]) if sys.argv[1] == "--train" else main()
