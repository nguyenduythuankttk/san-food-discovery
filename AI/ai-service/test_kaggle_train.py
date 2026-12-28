"""Kiểm script train chạy trên Kaggle (kaggle_train.py): python test_kaggle_train.py

- Đọc / thay trọng số trong file ONNX (không dùng thư viện onnx): chạy file mới bằng onnxruntime ra đúng số tính tay.
- Phần PyTorch (tách Conv đã gộp thành Conv + BatchNorm rồi gộp lại) chỉ chạy khi máy có PyTorch; CI không có thì bỏ qua.
"""
import io
import json
import os
import tempfile
from pathlib import Path

import cv2
import numpy as np
from PIL import Image

import kaggle_train
from kaggle_train import (LoiTrain, chia_anh_goc, doc_conv, doc_goi, ghi_conv, gop_model, hang_mon_moi, lap_mon_it_anh, nap_model,
                          ten_bn, ten_lop, tim_goi, tim_tap)


# ---------- ghi file ONNX nhỏ bằng tay (protobuf) ----------
def so(n):
    out = b""
    while n > 127:
        out += bytes([n & 127 | 128])
        n >>= 7
    return out + bytes([n])


def khuc(truong, data):
    return so(truong << 3 | 2) + so(len(data)) + data


def nguyen(truong, n):
    return so(truong << 3) + so(n)


def tensor(ten, a):
    a = np.asarray(a, "<f4")
    return khuc(5, b"".join(nguyen(1, d) for d in a.shape) + nguyen(2, 1) + khuc(8, ten.encode()) + khuc(9, a.tobytes()))


def nut(op, vao, ra):
    return khuc(1, b"".join(khuc(1, v.encode()) for v in vao) + khuc(2, ra.encode()) + khuc(4, op.encode()))


def cong(truong, ten, dims):
    shape = b"".join(khuc(1, nguyen(1, d)) for d in dims)
    return khuc(truong, khuc(1, ten.encode()) + khuc(2, khuc(1, nguyen(1, 1) + khuc(2, shape))))


def ten_onnx(t):
    """Tên đầu ra nút Conv như trong backbone.onnx thật: layer1.0.conv1 -> /layer1/layer1.0/conv1/Conv_output_0."""
    p = t.split(".")
    duoi = p if len(p) == 1 else [p[0], f"{p[0]}.{p[1]}", *([p[2]] if len(p) == 3 else ["downsample", "downsample.0"])]
    return "/" + "/".join(duoi) + "/Conv_output_0"


A, B = "/conv1/Conv_output_0", "/layer1/layer1.0/conv1/Conv_output_0"


def onnx_nho(w1=2.0, b1=1.0, w2=3.0, b2=-4.0):
    """x -> Conv(w1, b1) -> Relu -> Conv(w2, b2), mỗi Conv 1×1 một kênh."""
    graph = (nut("Conv", ["input", "w1", "b1"], A) + nut("Relu", [A], "r") + nut("Conv", ["r", "w2", "b2"], B)
             + khuc(2, b"g")
             + tensor("w1", [[[[w1]]]]) + tensor("b1", [b1]) + tensor("w2", [[[[w2]]]]) + tensor("b2", [b2])
             + cong(11, "input", (1, 1, 1, 1)) + cong(12, B, (1, 1, 1, 1)))
    return nguyen(1, 8) + khuc(7, graph) + khuc(8, nguyen(2, 17))


def chay(data, x):
    import onnxruntime as ort
    s = ort.InferenceSession(data, providers=["CPUExecutionProvider"])
    return float(s.run(None, {"input": np.full((1, 1, 1, 1), x, np.float32)})[0].item())


if __name__ == "__main__":
    # tên lớp theo torchvision lấy từ tên đầu ra của nút Conv
    assert ten_lop("/conv1/Conv_output_0") == "conv1"
    assert ten_lop("/layer1/layer1.0/conv2/Conv_output_0") == "layer1.0.conv2"
    assert ten_lop("/layer4/layer4.0/downsample/downsample.0/Conv_output_0") == "layer4.0.downsample.0"

    goc = onnx_nho()
    assert chay(goc, 5) == 29.0  # (5·2 + 1)·3 − 4: file tự ghi trong test là ONNX đúng
    conv = doc_conv(goc)
    assert [c.ten for c in conv] == ["conv1", "layer1.0.conv1"], conv
    assert conv[0].W.shape == (1, 1, 1, 1) and conv[0].W.item() == 2.0 and conv[0].b.tolist() == [1.0]
    assert conv[1].W.item() == 3.0 and conv[1].b.tolist() == [-4.0]

    # thay trọng số cả 2 lớp: file mới chạy ra số tính tay, file cũ giữ nguyên
    moi = ghi_conv(goc, {"conv1": ([[[[1.0]]]], [0.5]), "layer1.0.conv1": ([[[[10.0]]]], [2.0])})
    assert chay(moi, 5) == 57.0 and len(moi) == len(goc)  # (5·1 + 0,5)·10 + 2
    assert chay(goc, 5) == 29.0

    # thiếu lớp / sai hình dạng: báo lỗi, không ghi ra file hỏng
    for hong in ({"conv1": ([[[[1.0]]]], [0.5])},
                 {"conv1": ([[[[1.0]]]], [0.5]), "layer1.0.conv1": ([[[[1.0, 2.0]]]], [2.0])}):
        try:
            ghi_conv(goc, hong)
            raise AssertionError("phải lỗi")
        except LoiTrain:
            pass
    # tên lớp BatchNorm đi sau từng Conv của torchvision
    assert [ten_bn(t) for t in ("conv1", "layer1.0.conv2", "layer4.0.downsample.0")] == [
        "bn1", "layer1.0.bn2", "layer4.0.downsample.1"]

    with tempfile.TemporaryDirectory() as tmp:
        vao = Path(tmp) / "input"

        # ---------- tìm gói ảnh SAN gửi: đúng mã gói mới dùng ----------
        goi = vao / "datasets" / "ai-do" / "san-train"
        goi.mkdir(parents=True)
        for ma, doan in ((None, "Không thấy gói"), ("moi", "gói cũ")):
            try:
                tim_goi(vao, "moi")
                raise AssertionError("phải lỗi")
            except LoiTrain as e:
                assert doan in str(e), e
            (goi / "cau_hinh.json").write_text(json.dumps({"ma_goi": "cu"}), encoding="utf-8")
        (goi / "cau_hinh.json").write_text(json.dumps({"ma_goi": "moi", "nhan": ["pho"]}), encoding="utf-8")
        np.savez(goi / "du_lieu.npz", anh=np.frombuffer(b"AABBBC", np.uint8), vi_tri=np.array([0, 2, 5, 6]),
                 y=np.array([0, 0, 1]), tap=np.array([0, 1, 0]), ten=np.array(["a", "b", "c"]), W_cu=np.eye(2), b_cu=np.zeros(2))
        cfg, them, W, b = doc_goi(tim_goi(vao, "moi"))
        assert cfg["nhan"] == ["pho"] and W.shape == (2, 2) and b.shape == (2,)
        assert them == {"train": [("a", b"AA", 0), ("c", b"C", 1)], "val": [("b", b"BBB", 0)]}, them

        # ---------- 30 món gốc: thư mục Train / Validate ở bất kỳ độ sâu nào, KHÔNG đụng Test ----------
        for tap, mon, n in (("Train", "Bún bò Huế", 3), ("Train", "Pho", 2), ("Validate", "Bún bò Huế", 1), ("Validate", "Pho", 1),
                            ("Test", "Pho", 5)):
            d = vao / "datasets" / "quandang" / "vietnamese-foods" / "Images" / tap / mon
            d.mkdir(parents=True)
            for i in range(n):
                cv2.imencode(".jpg", np.zeros((8, 8, 3), np.uint8))[1].tofile(d / f"{i}.jpg")
        (vao / "datasets" / "quandang" / "vietnamese-foods" / "Images" / "Train" / "Pho" / "ghi-chu.txt").write_text("x")
        tr, va = tim_tap(vao)
        assert (tr.name, va.name) == ("Train", "Validate")
        nhan = ["bun_bo_hue", "pho", "tau_hu"]
        goc = ["bun_bo_hue", "pho"]
        g = chia_anh_goc(vao, nhan, goc, {"train": 5, "val": 2})
        assert [y for _, _, y in g["train"]] == [0, 0, 0, 1, 1] and [y for _, _, y in g["val"]] == [0, 1], g
        assert g["train"][0][0] == "Train/Bún bò Huế/0.jpg" and Path(g["train"][0][1]).is_file(), g["train"][0]
        # giới hạn số ảnh mỗi món (lượt chạy thử): chỉ cắt tập train
        g1 = chia_anh_goc(vao, nhan, goc, {"train": 5, "val": 2}, toi_da=1)
        assert [y for _, _, y in g1["train"]] == [0, 1] and len(g1["val"]) == 2, g1
        # số ảnh khác lần train trước / thiếu món / có món lạ: dừng, không train trên bộ ảnh khác
        for so_anh, ds in (({"train": 6, "val": 2}, goc), ({"train": 5, "val": 2}, goc + ["mi_quang"]), ({"train": 5, "val": 2}, ["pho"])):
            try:
                chia_anh_goc(vao, nhan, ds, so_anh)
                raise AssertionError("phải lỗi")
            except LoiTrain:
                pass

    # món mới ít ảnh được lặp lại cho bằng món gốc ít ảnh nhất; món gốc giữ nguyên
    ds = [("g", None, 0)] * 6 + [("h", None, 1)] * 4 + [("m1", None, 2), ("m2", None, 2)]
    ds = lap_mon_it_anh(ds, {0, 1})
    dem = [sum(1 for x in ds if x[2] == k) for k in range(3)]
    assert dem == [6, 4, 4] and sum(1 for x in ds if x[0] == "m1") == 2, dem

    # ---------- hàng lớp cuối cho món mới: nhận ra món mới mà KHÔNG giành ảnh của món cũ ngay từ bước train đầu ----------
    rng = np.random.default_rng(5)
    tam = np.abs(rng.normal(0, 1, (6, 64))) + 1.5  # như đặc trưng thật: mọi món đều lớn hơn 0 và na ná nhau
    y = np.repeat(np.arange(5), 60)
    X = (tam[y] + rng.normal(0, 0.4, (300, 64))).astype(np.float32)
    mu = tam[:5].mean(0)
    W0 = (tam[:5] - mu).astype(np.float32) / 6
    b0 = (-W0 @ mu).astype(np.float32)
    assert ((X @ W0.T + b0).argmax(1) == y).mean() > 0.99
    X_moi = (tam[5] + rng.normal(0, 0.4, (40, 64))).astype(np.float32)
    w, bb = hang_mon_moi(X_moi[:20].mean(0), X, W0, b0)
    W1, b1 = np.vstack([W0, w]).astype(np.float32), np.append(b0, bb).astype(np.float32)
    assert ((X @ W1.T + b1).argmax(1) == y).mean() > 0.95 and ((X_moi[20:] @ W1.T + b1).argmax(1) == 5).mean() > 0.95

    try:
        import torch
        import torchvision
    except ImportError:
        print("test_kaggle_train: đạt (máy không có PyTorch, bỏ qua phần train)")
        raise SystemExit
    from kaggle_train import Conv

    # ---------- lúc chấm: xử lý ảnh GIỐNG HỆT preprocess.py của máy chủ (torchvision làm tròn kích thước lệch 1 điểm ảnh) ----------
    from preprocess import Preprocessor
    from sample_store import doc_anh
    f_chuan = Path(__file__).resolve().parent / "model" / "preprocess.json"
    may_chu, cham = Preprocessor(f_chuan), kaggle_train.bien_doi(json.loads(f_chuan.read_text(encoding="utf-8")))[1]
    rng = np.random.default_rng(3)
    for w, h, xoay in ((789, 452, 1), (576, 330, 1), (640, 400, 1), (300, 481, 6), (224, 224, 1), (100, 90, 1)):
        ex = Image.Exif()
        ex[274] = xoay  # ảnh điện thoại chụp dọc: máy chủ (OpenCV) tự xoay lại
        f = io.BytesIO()
        Image.fromarray(cv2.resize(rng.integers(0, 255, (9, 12, 3), dtype=np.uint8), (w, h))).save(f, "PNG", exif=ex)
        x_kaggle = kaggle_train.BoAnh([("a", f.getvalue(), 0)], cham)[0][0].numpy()
        x_may_chu = may_chu(doc_anh(f.getvalue()))[0]
        assert x_kaggle.shape == x_may_chu.shape and np.abs(x_kaggle - x_may_chu).max() < 1e-5, (w, h, xoay)

    # ---------- Conv đã gộp -> Conv + BatchNorm -> gộp lại ----------
    torch.manual_seed(0)
    m0 = torchvision.models.resnet18(weights=None)
    m0.fc = torch.nn.Identity()
    x = torch.randn(16, 3, 64, 64)
    m0.train()
    with torch.no_grad():
        for p in m0.parameters():
            if p.ndim == 1:
                p.uniform_(0.3, 1.5)
        for _ in range(30):
            m0(x)
    m0.eval()
    gop = gop_model(m0)
    conv = [Conv(t, W, b, None, None) for t, (W, b) in gop.items()]
    m1 = nap_model(conv, [x], torch.device("cpu"), "resnet18")
    with torch.no_grad():
        f0, f1 = m0(x), m1.eval()(x)
        lech = float((f0 - f1).abs().max() / f0.abs().max())
        assert lech < 1e-4, f"nạp xong phải ra đúng đặc trưng cũ, lệch {lech}"
        # lúc train (BatchNorm dùng số của lô): cùng lô ảnh vừa đo thì ra gần như cũ -> bước train đầu không làm hỏng model
        m1.train()
        ft = m1(x)
        lech = float((f0 - ft).abs().max() / f0.abs().max())
        assert lech < 0.02, f"bước train đầu lệch {lech}"
    m2 = nap_model(conv, [x], torch.device("cpu"), "resnet18")
    for t, (W, b) in gop_model(m2).items():
        assert np.allclose(W, gop[t][0], atol=1e-5) and np.allclose(b, gop[t][1], atol=1e-4), t
    # file ONNX không phải resnet này: báo lỗi
    try:
        nap_model(conv[:-1], [x], torch.device("cpu"), "resnet18")
        raise AssertionError("phải lỗi")
    except LoiTrain:
        pass

    # ---------- cả lượt train: 2 "món gốc" (đỏ, xanh lá) + 1 món mới (xanh dương), model nhỏ resnet18 ----------
    rng = np.random.default_rng(0)

    def anh_mau(kenh):  # BGR nhiễu, một kênh sáng hơn
        a = rng.integers(0, 110, (80, 96, 3), dtype=np.uint8)
        a[:, :, kenh] += 120
        return cv2.imencode(".jpg", a)[1].tobytes()

    with tempfile.TemporaryDirectory() as tmp:
        vao, ra = Path(tmp) / "input", Path(tmp) / "working"
        for tap, n in (("Train", 24), ("Validate", 6)):
            for mon, kenh in (("Banh beo", 2), ("Pho", 1)):
                d = vao / "anh" / tap / mon
                d.mkdir(parents=True)
                for i in range(n):
                    (d / f"{i:02d}.jpg").write_bytes(anh_mau(kenh))
        ds_goc = chia_anh_goc(vao, ["banh_beo", "pho", "tau_hu"], ["banh_beo", "pho"], {"train": 48, "val": 12})
        chuan = {"resize": 72, "crop": 64, "mean": [0.485, 0.456, 0.406], "std": [0.229, 0.224, 0.225]}
        cham = kaggle_train.bien_doi(chuan)[1]
        X = kaggle_train.dac_trung(m0, ds_goc["train"], cham, torch.device("cpu"))
        y = np.array([k for *_, k in ds_goc["train"]])
        tb = np.stack([X[y == k].mean(0) for k in (0, 1)])
        huong = tb[0] - tb[1]
        W_cu = np.stack([huong, -huong]).astype(np.float32) * 4 / float(huong @ huong)
        b_cu = -W_cu @ tb.mean(0)  # lớp cuối cũ: phân biệt đúng đỏ / xanh lá

        goi = vao / "goi"
        goi.mkdir()
        them = [("31/a%d.jpg" % i, anh_mau(0), 2, i >= 8) for i in range(12)] + [("7/b%d.jpg" % i, anh_mau(1), 1, False) for i in range(3)]
        np.savez(goi / "du_lieu.npz", W_cu=W_cu, b_cu=b_cu, anh=np.frombuffer(b"".join(a for _, a, _, _ in them), np.uint8),
                 vi_tri=np.cumsum([0] + [len(a) for _, a, _, _ in them]), y=np.array([k for _, _, k, _ in them]),
                 tap=np.array([int(v) for *_, v in them]), ten=np.array([t for t, *_ in them]))
        nut_conv = b"".join(nut("Conv", ["x", f"{t}.w", f"{t}.b"], ten_onnx(t)) for t in gop)
        (goi / "backbone.onnx").write_bytes(khuc(7, nut_conv + b"".join(tensor(f"{t}.w", W) + tensor(f"{t}.b", b)
                                                                          for t, (W, b) in gop.items())))
        cfg = {"ma_goi": "g1", "kien_truc": "resnet18", "nhan": ["banh_beo", "pho", "tau_hu"], "nhan_cu": ["banh_beo", "pho"],
               "goc": ["banh_beo", "pho"], "giu": [0, 1, None], "top1_dang_chay": 1.0, "so_anh_goc": {"train": 48, "val": 12},
               "tien_xu_ly": chuan,
               "train": {"epoch": 3, "batch": 8, "lr": 1e-3, "lr_dau": 1e-2, "wd": 1e-4, "nhan_mem": 0.1, "seed": 42,
                         "han_giay": 3600, "toi_da_moi_mon": None, "anh_do_bn": 48}}
        (goi / "cau_hinh.json").write_text(json.dumps(cfg), encoding="utf-8")
        kaggle_train.VAO, kaggle_train.RA, kaggle_train.MA_GOI = vao, ra, "g1"

        def chay_ca_luot():
            kaggle_train.main()
            return json.loads((ra / "ket_qua.json").read_text(encoding="utf-8"))

        # Kaggle không cấp GPU: không train bằng CPU (mất cả ngày), báo ngay
        os.environ.pop("SAN_CPU", None)
        if not torch.cuda.is_available():
            kq = chay_ca_luot()
            assert kq["ok"] is False and "GPU" in kq["loi"] and kq["ma_goi"] == "g1" and not (ra / "backbone.onnx").exists(), kq
        os.environ["SAN_CPU"] = "1"

        # điểm của model đang chạy trên Kaggle khác số máy chủ đã biết: ảnh / tiền xử lý khác, dừng
        (goi / "cau_hinh.json").write_text(json.dumps({**cfg, "top1_dang_chay": 0.8}), encoding="utf-8")
        kq = chay_ca_luot()
        assert kq["ok"] is False and "80.0%" in kq["loi"], kq
        (goi / "cau_hinh.json").write_text(json.dumps(cfg), encoding="utf-8")

        kq = chay_ca_luot()
        assert kq["ok"] and kq["ma_goi"] == "g1" and len(kq["vong"]) == 3, kq
        assert kq["so_anh"] == {"train": 48 + 8 + 3, "val": 12 + 4}, kq
        with np.load(ra / "head.npz") as z:
            W, b = z["W"], z["b"]
        with np.load(ra / "base_features.npz") as z:
            f = {k: z[k] for k in z.files}
        # đặc trưng 30 món gốc: gồm cả 3 ảnh thêm của món gốc (Pho), KHÔNG gồm ảnh món mới; val chỉ ảnh val gốc
        assert f["labels"].tolist() == ["banh_beo", "pho"] and len(f["X_train"]) == len(f["y_train"]) == 51
        assert f["files_train"][-3:].tolist() == ["7/b0.jpg", "7/b1.jpg", "7/b2.jpg"] and set(f["y_train"][-3:].tolist()) == {1}
        assert len(f["X_val"]) == 12 and f["y_val"].tolist() == [0] * 6 + [1] * 6
        # file ONNX xuất ra = đúng model đã tính đặc trưng (nạp lại rồi tính lại ra cùng số), và khác model cũ (đã train thật)
        moi = doc_conv((ra / "backbone.onnx").read_bytes())
        m3 = nap_model(moi, [x], torch.device("cpu"), "resnet18")
        X3 = kaggle_train.dac_trung(m3, ds_goc["val"], cham, torch.device("cpu"))
        assert np.allclose(X3, f["X_val"], atol=2e-2 * np.abs(X3).max()), np.abs(X3 - f["X_val"]).max()
        assert any(np.abs(c.W - gop[c.ten][0]).max() > 1e-3 for c in moi)
        # học được món mới mà không quên 2 món cũ
        X_moi = kaggle_train.dac_trung(m3, [t for t in doc_goi(goi)[1]["val"]], cham, torch.device("cpu"))
        assert ((X_moi @ W.T + b).argmax(1) == 2).all(), (X_moi @ W.T + b)
        assert ((X3 @ W.T + b).argmax(1) == f["y_val"]).mean() >= 0.9
        # số để máy chủ tự kiểm: đặc trưng val của model cũ + ảnh val mẫu
        with np.load(ra / "kiem_tra.npz") as z:
            k = {n: z[n] for n in z.files}
        X_cu = kaggle_train.dac_trung(m0, ds_goc["val"], cham, torch.device("cpu"))
        assert np.allclose(k["X_val_cu"], X_cu, atol=2e-2 * np.abs(X_cu).max())
        assert len(k["hang"]) == 4 and k["anh"][:k["vi_tri"][1]].tobytes() == Path(ds_goc["val"][k["hang"][0]][1]).read_bytes()

        # lỗi không lường trước: vẫn ghi ket_qua.json để máy chủ báo được, không im lặng
        (goi / "du_lieu.npz").write_bytes(b"hong")
        kq = chay_ca_luot()
        assert kq["ok"] is False and kq["loi"].startswith("Lỗi trong script train"), kq
    print("test_kaggle_train: đạt")
