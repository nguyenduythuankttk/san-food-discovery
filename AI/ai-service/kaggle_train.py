"""Train lại CẢ MODEL (backbone + lớp cuối) trên toàn bộ ảnh. File này chạy TRÊN KAGGLE, không chạy ở máy chủ AI.

train_kaggle.py gửi nguyên văn file này lên Kaggle (chỉ thay dòng MA_GOI = None), nên file phải tự đủ: chỉ dùng thư viện có sẵn
trên Kaggle (numpy, PIL, torch, torchvision), không import file khác của AI service, không cần Internet.

Vào  (/kaggle/input):   bộ ảnh 30VNFoods (thư mục Train + Validate, KHÔNG đọc Test) + gói SAN gửi:
       cau_hinh.json  danh sách món, thông số train, mã gói
       backbone.onnx  backbone của version đang chạy (điểm xuất phát, không train lại từ đầu)
       du_lieu.npz    lớp cuối đang chạy (W_cu, b_cu) + ảnh thêm đã thu 320px (JPEG nối liền: anh, vi_tri, y, tap, ten)
Ra   (/kaggle/working): ket_qua.json {"ok", "loi", "ma_goi", ...}; ok thì có thêm backbone.onnx, head.npz,
       base_features.npz (đặc trưng 30 món gốc bằng backbone mới, cùng dạng AI/tools/build_base_features.py) và
       kiem_tra.npz (đặc trưng val của model cũ + vài chục ảnh val để máy chủ tính lại, xem có khớp không).
Máy chủ không tin số ở đây: nó tự chấm lại rồi mới ghi version và báo cáo (train_kaggle.py).
Lỗi lường trước vẫn thoát 0 và ghi câu lỗi vào ket_qua.json, để máy chủ báo đúng câu đó cho admin.

Công thức = lượt rn50_strong (28/09: RandAugment, RandomErasing, label smoothing 0,1, AdamW, cosine), khác 2 chỗ: bắt đầu từ
model đang chạy thay vì ImageNet, nên tốc độ học thấp hơn; giữ vòng tốt nhất theo ảnh val.
"""
import io
import json
import math
import os
import random
import re
import time
import traceback
import unicodedata
from dataclasses import dataclass
from pathlib import Path

import numpy as np
from PIL import Image, ImageOps

VAO = Path(os.environ.get("SAN_VAO", "/kaggle/input"))  # 2 biến này chỉ để chạy thử ở máy
RA = Path(os.environ.get("SAN_RA", "/kaggle/working"))
MA_GOI = None  # train_kaggle.py thay bằng mã của gói vừa gửi: khác mã trong cau_hinh.json = Kaggle còn gắn gói cũ
DUOI_ANH = {".jpg", ".jpeg", ".png", ".webp", ".bmp"}
TEN_TAP = {"train": ("train",), "val": ("validate", "validation", "val", "valid")}
ANH_KIEM_MOI_MON = 2


class LoiTrain(Exception):
    """Không train được, str(e) là câu cho admin."""


def noi(s):
    """Dòng tiến độ: máy chủ đọc log Kaggle lúc đang chạy và đưa dòng [SAN] cuối lên web."""
    print(f"[SAN] {s}", flush=True)


# ---------- đọc / thay trọng số trong file ONNX ----------
# Backbone đang chạy là file ONNX đã gộp BatchNorm vào Conv (53 nút Conv, mỗi nút có W và bias). Đọc W, bias ra để train
# tiếp, train xong ghi đè đúng chỗ cũ: đồ thị giữ nguyên nên máy chủ chạy được như file cũ, không cần thư viện onnx và
# không phụ thuộc torch.onnx.export của từng bản PyTorch.
def _so(b, i):
    n = dich = 0
    while True:
        c = b[i]
        i += 1
        n |= (c & 127) << dich
        if c < 128:
            return n, i
        dich += 7


def _truong(b, i, j):
    """Từng trường protobuf trong b[i:j]: (số trường, giá trị | vị trí đầu, vị trí cuối | None)."""
    while i < j:
        khoa, i = _so(b, i)
        kieu = khoa & 7
        if kieu == 0:
            v, i = _so(b, i)
            yield khoa >> 3, v, None
        else:
            n, i = _so(b, i) if kieu == 2 else (8 if kieu == 1 else 4, i)
            yield khoa >> 3, i, i + n
            i += n


def ten_lop(dau_ra):
    """"/layer1/layer1.0/conv2/Conv_output_0" -> "layer1.0.conv2" (tên lớp trong torchvision resnet50)."""
    p = dau_ra.strip("/").split("/")[:-1]
    return ".".join(a for a, sau in zip(p, p[1:] + [""]) if not sau.startswith(a + "."))


@dataclass
class Conv:
    ten: str
    W: np.ndarray
    b: np.ndarray
    cho_W: tuple  # (vị trí đầu, cuối) của W trong file
    cho_b: tuple


def doc_conv(data):
    """ONNX (bytes) -> mọi nút Conv theo thứ tự trong đồ thị."""
    graph = next((i, j) for f, i, j in _truong(data, 0, len(data)) if f == 7)
    nut, tensor = [], {}
    for f, i, j in _truong(data, *graph):
        if f == 1:
            vao, ra, op = [], "", ""
            for g, p, q in _truong(data, i, j):
                if g == 1:
                    vao.append(bytes(data[p:q]).decode())
                elif g == 2:
                    ra = bytes(data[p:q]).decode()
                elif g == 4:
                    op = bytes(data[p:q]).decode()
            if op == "Conv":
                nut.append((ten_lop(ra), vao))
        elif f == 5:
            dims, ten, cho, kieu = [], "", None, None
            for g, p, q in _truong(data, i, j):
                if g == 1 and q is None:
                    dims.append(p)
                elif g == 1:  # dims ghi gộp (packed)
                    while p < q:
                        v, p = _so(data, p)
                        dims.append(v)
                elif g == 2:
                    kieu = p
                elif g == 8:
                    ten = bytes(data[p:q]).decode()
                elif g == 9:
                    cho = (p, q)
            tensor[ten] = (dims, cho, kieu)

    def lay(ten):
        dims, cho, kieu = tensor.get(ten, (None, None, None))
        if cho is None or kieu != 1 or cho[1] - cho[0] != 4 * int(np.prod(dims)):
            raise LoiTrain(f"File backbone.onnx có dạng lạ (trọng số {ten}): không train tiếp được từ file này.")
        return np.frombuffer(bytes(data[cho[0]:cho[1]]), "<f4").reshape(dims), cho

    out = []
    for ten, vao in nut:
        if len(vao) != 3:
            raise LoiTrain(f"File backbone.onnx có dạng lạ (lớp {ten} không có bias): không train tiếp được từ file này.")
        (W, cho_W), (b, cho_b) = lay(vao[1]), lay(vao[2])
        out.append(Conv(ten, W, b, cho_W, cho_b))
    return out


def ghi_conv(data, moi):
    """File ONNX mới = file cũ với W, bias của MỌI lớp Conv thay bằng moi[tên lớp] = (W, b). File cũ giữ nguyên."""
    out = bytearray(data)
    for c in doc_conv(data):
        if c.ten not in moi:
            raise LoiTrain(f"Thiếu trọng số mới của lớp {c.ten}.")
        for a, cu, (i, j) in zip(moi[c.ten], (c.W, c.b), (c.cho_W, c.cho_b)):
            a = np.asarray(a, "<f4")
            if a.shape != cu.shape:
                raise LoiTrain(f"Trọng số mới của lớp {c.ten} có hình dạng {a.shape}, cần {cu.shape}.")
            out[i:j] = a.tobytes()
    return bytes(out)


# ---------- đọc gói + danh sách ảnh ----------
def tim_goi(vao, ma_goi):
    """Thư mục chứa cau_hinh.json có đúng mã gói."""
    thay = [p for p in Path(vao).rglob("cau_hinh.json")]
    for p in thay:
        if json.loads(p.read_text(encoding="utf-8")).get("ma_goi") == ma_goi:
            return p.parent
    raise LoiTrain("Kaggle vẫn gắn gói cũ, chưa thấy gói ảnh vừa gửi. Bấm train lại sau vài phút." if thay
                   else "Không thấy gói ảnh SAN gửi lên trong lượt chạy Kaggle.")


def doc_goi(thu_muc):
    """-> (cấu hình, {"train" | "val": [(tên, bytes JPEG, chỉ số món)]}, W_cu, b_cu)."""
    cfg = json.loads((thu_muc / "cau_hinh.json").read_text(encoding="utf-8"))
    them = {"train": [], "val": []}
    with np.load(thu_muc / "du_lieu.npz") as z:
        anh, vi_tri = z["anh"].tobytes(), z["vi_tri"].tolist()
        for i, (ten, y, tap) in enumerate(zip(z["ten"].tolist(), z["y"].tolist(), z["tap"].tolist())):
            them["val" if tap else "train"].append((ten, anh[vi_tri[i]:vi_tri[i + 1]], y))
        return cfg, them, z["W_cu"].astype(np.float32), z["b_cu"].astype(np.float32)


def tim_tap(vao):
    """(thư mục Train, thư mục Validate) của 30VNFoods, tên không phân biệt hoa thường."""
    for goc, con, _ in os.walk(vao):
        tap = {t: next((c for c in con if c.lower() in TEN_TAP[t]), None) for t in TEN_TAP}
        if all(tap.values()):
            return Path(goc) / tap["train"], Path(goc) / tap["val"]
    raise LoiTrain("Không thấy bộ ảnh 30VNFoods (quandang/vietnamese-foods) trong lượt chạy Kaggle.")


def ma_mon(ten):
    """Giống labels_map.to_dish_code: "Bun bo Hue" -> "bun_bo_hue"."""
    s = unicodedata.normalize("NFKD", ten.replace("đ", "d").replace("Đ", "D")).encode("ascii", "ignore").decode()
    return re.sub(r"[^a-z0-9]+", "_", s.lower()).strip("_")


def chia_anh_goc(vao, nhan, goc, so_anh, toi_da=None):
    """{"train" | "val": [(tên, đường dẫn, chỉ số trong nhan)]} của 30 món gốc, theo đúng cách chia có sẵn của bộ ảnh.

    so_anh: số ảnh phải có; khác thì dừng (bộ ảnh đã đổi: "val" có thể lẫn ảnh model cũ đã học, điểm sẽ cao giả).
    toi_da: chỉ lấy ngần này ảnh train mỗi món (lượt chạy thử)."""
    out = {}
    for tap, d in zip(("train", "val"), tim_tap(vao)):
        mon = {ma_mon(p.name): p for p in d.iterdir() if p.is_dir()}
        if set(mon) != set(goc):
            raise LoiTrain(f"Bộ ảnh 30VNFoods trên Kaggle đã đổi danh sách món (khác ở: "
                           f"{', '.join(sorted(set(mon) ^ set(goc)))}): dừng, không train.")
        ds = [[(f.relative_to(d.parent).as_posix(), str(f), nhan.index(m)) for f in sorted(mon[m].rglob("*"))
               if f.suffix.lower() in DUOI_ANH] for m in sorted(goc, key=nhan.index)]
        if sum(map(len, ds)) != so_anh[tap]:
            raise LoiTrain(f"Bộ ảnh 30VNFoods trên Kaggle đã đổi: tập {tap} có {sum(map(len, ds))} ảnh, "
                           f"lần trước {so_anh[tap]}. Dừng, không train.")
        out[tap] = [x for mot in ds for x in (mot[:toi_da] if tap == "train" else mot)]
    return out


def lap_mon_it_anh(ds, goc):
    """Món mới (chỉ số không nằm trong goc) ít ảnh: lặp lại cho bằng món gốc ít ảnh nhất, không thì món gốc lấn hết."""
    theo = {}
    for x in ds:
        theo.setdefault(x[2], []).append(x)
    can = min(len(v) for k, v in theo.items() if k in goc)
    return [x for k, v in theo.items() for x in (v if k in goc else [v[i % len(v)] for i in range(max(can, len(v)))])]


# ---------- model: ONNX đã gộp <-> PyTorch có BatchNorm ----------
def ten_bn(ten):
    """Lớp BatchNorm đứng ngay sau lớp Conv `ten` trong torchvision resnet."""
    return ten[:-1] + "1" if ten.endswith("downsample.0") else ten.replace("conv", "bn")


def nap_model(conv, lo_do, dev, kien_truc="resnet50"):
    """torchvision resnet (bỏ lớp cuối) cho ra ĐÚNG đặc trưng của file ONNX, và train tiếp được.

    File ONNX đã gộp BatchNorm vào Conv nên mất số thống kê của BatchNorm. Dựng lại: chạy model trên vài nghìn ảnh train
    (lo_do: các lô ảnh), đo trung bình m và phương sai v ở đầu ra từng Conv, rồi đặt BatchNorm (m, v, gamma = sqrt(v + eps),
    beta = bias + m). Lúc chấm: (x - m) / sqrt(v + eps) * gamma + beta = x + bias, đúng bằng file ONNX.
    Lúc train, số thống kê của lô ảnh ≈ m, v nên bước đầu tiên không làm hỏng những gì model đã học."""
    import torch
    import torchvision

    m = getattr(torchvision.models, kien_truc)(weights=None)
    m.fc = torch.nn.Identity()
    lop = dict(m.named_modules())
    if {c.ten: c.W.shape for c in conv} != {t: tuple(x.weight.shape) for t, x in lop.items() if isinstance(x, torch.nn.Conv2d)}:
        raise LoiTrain(f"Backbone đang chạy không phải {kien_truc}: script này không train tiếp được.")
    do = {}

    def ghi(ten):
        def hook(_, vao):  # x: đầu ra Conv = đầu vào BatchNorm
            x = vao[0].double()
            n, s, s2 = do.get(ten, (0, 0, 0))
            do[ten] = (n + x.numel() // x.shape[1], s + x.sum((0, 2, 3)), s2 + (x * x).sum((0, 2, 3)))
        return hook

    with torch.no_grad():
        for c in conv:  # tạm thời BatchNorm chỉ cộng bias: model chạy đúng như file ONNX để đo
            bn = lop[ten_bn(c.ten)]
            lop[c.ten].weight.copy_(torch.from_numpy(np.array(c.W)))
            bn.running_mean.zero_()
            bn.running_var.fill_(1 - bn.eps)
            bn.bias.copy_(torch.from_numpy(np.array(c.b)))
        m.to(dev).eval()
        moc = [lop[ten_bn(c.ten)].register_forward_pre_hook(ghi(ten_bn(c.ten))) for c in conv]
        for x in lo_do:
            m(x.to(dev))
        for k in moc:
            k.remove()
        for ten, (n, s, s2) in do.items():
            bn, tb = lop[ten], s / n
            v = (s2 / n - tb * tb).clamp(min=0)
            bn.bias.copy_((bn.bias.double() + tb).float())
            bn.weight.copy_(torch.sqrt(v + bn.eps).float())
            bn.running_mean.copy_(tb.float())
            bn.running_var.copy_(v.float())
    return m


def gop_model(m):
    """Ngược lại nap_model: {tên Conv: (W, bias)} sau khi gộp BatchNorm (số dùng lúc chấm), để ghi vào file ONNX."""
    import torch

    lop, out = dict(m.named_modules()), {}
    for ten, x in lop.items():
        if isinstance(x, torch.nn.Conv2d):
            bn = lop[ten_bn(ten)]
            k = bn.weight.detach().double() / torch.sqrt(bn.running_var.double() + bn.eps)
            out[ten] = ((x.weight.detach().double() * k.view(-1, 1, 1, 1)).float().cpu().numpy(),
                        (bn.bias.detach().double() - bn.running_mean.double() * k).float().cpu().numpy())
    return out


# ---------- ảnh -> đặc trưng ----------
class XuLyCham:
    """Ảnh -> tensor lúc chấm, GIỐNG HỆT preprocess.py của máy chủ: điểm đo ở đây là điểm lúc dùng thật. Không dùng
    T.Resize + T.CenterCrop: torchvision làm tròn kích thước lệch 1 điểm ảnh, đủ để đặc trưng lệch 1-2%."""

    def __init__(self, p):
        self.resize, self.crop = p["resize"], p["crop"]
        self.mean, self.std = np.array(p["mean"], np.float32), np.array(p["std"], np.float32)

    def __call__(self, img):
        import torch

        w, h = img.size
        s = self.resize / min(w, h)
        img = img.resize((round(w * s), round(h * s)), Image.Resampling.BICUBIC)
        w, h = img.size
        trai, tren = (w - self.crop) // 2, (h - self.crop) // 2
        x = np.asarray(img.crop((trai, tren, trai + self.crop, tren + self.crop)), np.float32) / 255
        return torch.from_numpy(((x - self.mean) / self.std).transpose(2, 0, 1))


def bien_doi(p):
    """(biến đổi lúc train = đúng công thức lượt rn50_strong, biến đổi lúc chấm) theo preprocess.json."""
    from torchvision import transforms as T
    from torchvision.transforms import InterpolationMode

    return (T.Compose([T.RandomResizedCrop(p["crop"], scale=(0.5, 1.0), interpolation=InterpolationMode.BICUBIC),
                       T.RandomHorizontalFlip(), T.RandAugment(num_ops=2, magnitude=7), T.ToTensor(),
                       T.Normalize(p["mean"], p["std"]), T.RandomErasing(p=0.25, scale=(0.02, 0.15))]), XuLyCham(p))


class BoAnh:
    """Dataset của PyTorch: ds = [(tên, đường dẫn | bytes JPEG, chỉ số món)]."""

    def __init__(self, ds, tf):
        self.ds, self.tf = ds, tf

    def __len__(self):
        return len(self.ds)

    def __getitem__(self, i):
        _, a, y = self.ds[i]
        with Image.open(a if isinstance(a, str) else io.BytesIO(a)) as im:
            return self.tf(ImageOps.exif_transpose(im).convert("RGB")), y  # OpenCV ở máy chủ cũng tự xoay ảnh theo EXIF


def lo_anh(ds, tf, batch, xao=False):
    import torch

    luong = os.cpu_count() or 1 if os.name == "posix" else 0
    return torch.utils.data.DataLoader(BoAnh(ds, tf), batch_size=batch, shuffle=xao, num_workers=luong,
                                       persistent_workers=xao and luong > 0, pin_memory=torch.cuda.is_available())


def dac_trung(m, ds, tf, dev, nhanh=False):
    """(n, 2048) float32, model ở chế độ chấm. nhanh: tính bằng float16 trên GPU (chỉ để so các vòng với nhau)."""
    import torch

    m.eval()
    out = []
    with torch.no_grad(), torch.autocast(dev.type, torch.float16, enabled=nhanh and dev.type == "cuda"):
        for x, _ in lo_anh(ds, tf, 64):
            out.append(m(x.to(dev, non_blocking=True)).float().cpu().numpy())
    return np.concatenate(out)


def diem(X, W, b, y):
    """(top-1, top-1 cân bằng = trung bình top-1 từng món)."""
    dung = (X @ W.T + b).argmax(1) == y
    return float(dung.mean()), float(np.mean([dung[y == k].mean() for k in np.unique(y)]))


def hang_mon_moi(tb, X, W, b):
    """(w, b) của lớp cuối cho 1 món mới. tb: trung bình đặc trưng ảnh train của món đó; X: đặc trưng ảnh val gốc; W, b: lớp cuối
    đang chạy.

    Đặt sao cho trên ảnh món khác, điểm món mới thấp như các món cũ chấm lẫn nhau; trên ảnh của chính nó thì cao như món đúng.
    Không lấy thẳng tb làm hàng mới như train_head.khoi_tao: cách A chỉ học lớp cuối nên tự sửa được, còn ở đây 92% ảnh 30 món
    bị nhận nhầm thành món mới lúc bắt đầu (đo 27/12 với Tàu hũ, loss 4,4), vài trăm bước đầu làm hỏng luôn backbone."""
    L = X @ W.T + b
    cao = L.max(1)
    khac = float((L.sum(1) - cao).mean()) / (L.shape[1] - 1)
    giua = X.mean(0)
    d = tb - giua
    w = d * (float(cao.mean()) - khac) / max(float(d @ d), 1e-9)
    return w, khac - float(w @ giua)


# ---------- train ----------
def chon_may():
    import torch

    if os.environ.get("SAN_CPU"):
        return torch.device("cpu")
    if not torch.cuda.is_available():
        raise LoiTrain("Kaggle không cấp GPU cho lượt này. Mở kaggle.com/settings xem tài khoản đã xác minh số điện thoại "
                       "và còn giờ GPU trong tuần không, rồi bấm lại.")
    try:
        torch.ones(8, device="cuda").sum().item()
    except RuntimeError as e:
        raise LoiTrain(f"GPU Kaggle cấp ({torch.cuda.get_device_name()}) không chạy được với PyTorch trên Kaggle: {e}") from e
    return torch.device("cuda")


# Máy chủ AI ghi vào báo cáo cho người kỹ thuật: sửa hoc(), bien_doi() hay lap_mon_it_anh() thì sửa câu ở đây
CACH_TRAIN = {"optimizer": "AdamW, learning rate giảm theo cosine",
              "augment": "RandomResizedCrop 50 đến 100%, lật ngang, RandAugment (2 phép, mức 7), RandomErasing 25%",
              "balance": "ảnh món thêm được lặp lại cho bằng món gốc ít ảnh nhất"}


def hoc(m, W, b, ds, ds_val, n_goc, chi_goc, tf, t, dev, han):
    """Train cả model tại chỗ (m giữ trọng số của vòng tốt nhất). Trả (W, b, số đo từng vòng).

    Chọn vòng theo top-1 cân bằng trên ảnh val (món mới chỉ có ~20 ảnh val, chọn theo top-1 chung thì gần như bị bỏ qua);
    không có món mới (chi_goc) thì theo top-1 chung, đúng số ghi là điểm của version."""
    import torch

    y_val = np.array([y for *_, y in ds_val])
    fc = torch.nn.Linear(W.shape[1], W.shape[0]).to(dev)
    with torch.no_grad():
        fc.weight.copy_(torch.from_numpy(W))
        fc.bias.copy_(torch.from_numpy(b))
    nap = lo_anh(ds, tf[0], t["batch"], xao=True)
    opt = torch.optim.AdamW([{"params": m.parameters(), "lr": t["lr"]}, {"params": fc.parameters(), "lr": t["lr_dau"]}],
                            weight_decay=t["wd"])
    tong, khoi_dong = t["epoch"] * len(nap), min(200, len(nap))
    lich = torch.optim.lr_scheduler.LambdaLR(
        opt, lambda i: min(1, (i + 1) / khoi_dong) * 0.5 * (1 + math.cos(math.pi * i / tong)))
    gpu = dev.type == "cuda"
    scaler = torch.amp.GradScaler("cuda", enabled=gpu)
    mat_mat = torch.nn.CrossEntropyLoss(label_smoothing=t["nhan_mem"])
    tot, vong = None, []
    for v in range(1, t["epoch"] + 1):
        t0, tong_loss = time.time(), 0.0
        m.train()
        for x, y in nap:
            x, y = x.to(dev, non_blocking=True), y.to(dev, non_blocking=True)
            with torch.autocast(dev.type, torch.float16, enabled=gpu):
                loss = mat_mat(fc(m(x)), y)
            opt.zero_grad(set_to_none=True)
            scaler.scale(loss).backward()
            scaler.step(opt)
            scaler.update()
            lich.step()
            tong_loss += loss.item() * len(y)
        if not math.isfinite(tong_loss):
            raise LoiTrain(f"Train bị hỏng số ở vòng {v} (loss không còn là số). Model đang dùng không đổi.")
        W, b = fc.weight.detach().cpu().numpy(), fc.bias.detach().cpu().numpy()
        X = dac_trung(m, ds_val, tf[1], dev, nhanh=True)
        chung, can_bang = diem(X, W, b, y_val)
        goc = diem(X[:n_goc], W, b, y_val[:n_goc])[0]
        vong.append({"vong": v, "loss": round(tong_loss / len(ds), 4), "top1_goc": goc, "top1": chung, "can_bang": can_bang,
                     "giay": round(time.time() - t0)})
        noi(f"Đang train trên Kaggle: xong vòng {v}/{t['epoch']}, 30 món gốc đúng {goc:.1%}")
        if tot is None or (chung if chi_goc else can_bang) > tot[0]:
            tot = (chung if chi_goc else can_bang, {k: x.detach().cpu().clone() for k, x in m.state_dict().items()}, W.copy(), b.copy())
        if time.time() + 1.2 * (time.time() - t0) > han and v < t["epoch"]:
            noi(f"Sắp hết giờ, dừng ở vòng {v}")
            break
    m.load_state_dict(tot[1])
    return tot[2], tot[3], vong


def train(vao, ra, ma_goi, t0):
    import torch

    dev = chon_may()
    goi = tim_goi(vao, ma_goi)
    cfg, them, W_cu, b_cu = doc_goi(goi)
    nhan, goc, t = cfg["nhan"], [cfg["nhan"].index(m) for m in cfg["goc"]], cfg["train"]
    random.seed(t["seed"])
    np.random.seed(t["seed"])
    torch.manual_seed(t["seed"])
    torch.backends.cudnn.benchmark = True
    noi("Kaggle đang đọc ảnh và nạp model đang dùng")
    anh = chia_anh_goc(vao, nhan, cfg["goc"], cfg["so_anh_goc"], t["toi_da_moi_mon"])
    ds, ds_val = lap_mon_it_anh(anh["train"] + them["train"], set(goc)), anh["val"] + them["val"]
    y_val = np.array([y for *_, y in anh["val"]])
    tf = bien_doi(cfg["tien_xu_ly"])

    # model đang chạy, chấm lại trên ảnh val gốc: phải ra đúng số máy chủ đã biết thì mới chắc ảnh + tiền xử lý không lệch
    onnx = (goi / "backbone.onnx").read_bytes()
    mau_do = random.sample(ds, min(len(ds), t["anh_do_bn"]))
    m = nap_model(doc_conv(onnx), (x for x, _ in lo_anh(mau_do, tf[0], 64)), dev, cfg.get("kien_truc", "resnet50"))
    X_cu = dac_trung(m, anh["val"], tf[1], dev)
    top1_cu = float((np.array(cfg["nhan_cu"])[(X_cu @ W_cu.T + b_cu).argmax(1)] == np.array(nhan)[y_val]).mean())
    biet = cfg["top1_dang_chay"]
    if biet is not None and abs(top1_cu - biet) > 0.01:
        raise LoiTrain(f"Chấm lại model đang dùng trên Kaggle được {top1_cu:.1%}, máy chủ ghi {biet:.1%}: ảnh kiểm tra hoặc "
                       "cách xử lý ảnh đã khác, dừng để không so nhầm.")

    # lớp cuối: hàng món cũ = đang chạy, hàng món mới = hang_mon_moi
    W = np.stack([W_cu[i] if i is not None else np.zeros(W_cu.shape[1], np.float32) for i in cfg["giu"]])
    b = np.array([b_cu[i] if i is not None else 0 for i in cfg["giu"]], np.float32)
    for k, i in enumerate(cfg["giu"]):
        if i is None:
            W[k], b[k] = hang_mon_moi(dac_trung(m, [a for a in them["train"] if a[2] == k], tf[1], dev).mean(0), X_cu, W_cu, b_cu)

    noi(f"Kaggle bắt đầu train {len(ds)} ảnh, {len(nhan)} món (model đang dùng đúng {top1_cu:.1%})")
    W, b, vong = hoc(m, W, b, ds, ds_val, len(anh["val"]), None not in cfg["giu"], tf, t, dev, t0 + t["han_giay"])

    noi("Đã train xong, đang tính đặc trưng 30 món gốc")
    ds_goc = anh["train"] + [a for a in them["train"] if a[2] in goc]  # ảnh thêm của món gốc cũng là ảnh train món gốc
    X_train, X_val = (dac_trung(m, x, tf[1], dev).astype(np.float16) for x in (ds_goc, anh["val"]))
    vi_tri_goc = {k: i for i, k in enumerate(goc)}
    ra.mkdir(parents=True, exist_ok=True)
    (ra / "backbone.onnx").write_bytes(ghi_conv(onnx, gop_model(m)))
    np.savez(ra / "head.npz", W=W, b=b)
    np.savez(ra / "base_features.npz", labels=np.array(cfg["goc"]),
             X_train=X_train, y_train=np.array([vi_tri_goc[y] for *_, y in ds_goc], np.int16), files_train=np.array([n for n, *_ in ds_goc]),
             X_val=X_val, y_val=np.array([vi_tri_goc[y] for y in y_val], np.int16), files_val=np.array([n for n, *_ in anh["val"]]))
    hang = [int(i) for k in goc for i in np.flatnonzero(y_val == k)[:ANH_KIEM_MOI_MON]]
    mau = [Path(anh["val"][i][1]).read_bytes() for i in hang]
    np.savez(ra / "kiem_tra.npz", X_val_cu=X_cu.astype(np.float16), hang=np.array(hang),
             anh=np.frombuffer(b"".join(mau), np.uint8), vi_tri=np.cumsum([0] + [len(a) for a in mau]))
    return {"top1_cu": top1_cu, "vong": vong, "so_anh": {"train": len(anh["train"]) + len(them["train"]), "val": len(ds_val)},
            "may": torch.cuda.get_device_name() if dev.type == "cuda" else "CPU", "torch": torch.__version__}


def main():
    t0 = time.time()
    try:
        kq = {"ok": True, **train(VAO, RA, MA_GOI, t0)}
    except LoiTrain as e:
        kq = {"ok": False, "loi": str(e)}
    except Exception as e:  # noqa: BLE001: mọi lỗi đều phải tới được admin
        traceback.print_exc()
        kq = {"ok": False, "loi": f"Lỗi trong script train: {type(e).__name__}: {e}"}
    RA.mkdir(parents=True, exist_ok=True)
    (RA / "ket_qua.json").write_text(json.dumps({**kq, "ma_goi": MA_GOI, "giay": round(time.time() - t0)}, ensure_ascii=False),
                                     encoding="utf-8")
    noi("Xong" if kq["ok"] else kq["loi"])


if __name__ == "__main__":
    main()
