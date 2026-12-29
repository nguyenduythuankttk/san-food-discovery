"""Tính ĐẶC TRƯNG 30 món gốc (train + val của 30VNFoods) bằng backbone đã tách. Chạy 1 lần, trên KAGGLE.

Vì sao chạy trên Kaggle: dataset 30VNFoods (~25 nghìn ảnh) nằm sẵn ở đó, không tải về máy, không đưa lên GitHub.
Vì sao phải đúng tập val gốc: đặc trưng val phải là ảnh backbone CHƯA TỪNG HỌC. Chia lại khác lúc train rn50_strong
thì "val" có thể lẫn ảnh đã học -> điểm 30 món gốc trong báo cáo đẹp giả. Script dùng nguyên thư mục Train / Validate của dataset
(30VNFoods chia sẵn: train 17.581 / val 2.515 / test 5.040, đúng số trong model_info.json). KHÔNG tính tập test.
Đã đối chiếu notebook 03-tune-resnet50-and-export (26/11): Ô 1 dùng datasets.ImageFolder(Images/Train | Images/Validate),
val_tf = Resize(256, BICUBIC) + CenterCrop(224) + ToTensor + Normalize. Script dùng ĐÚNG val_tf đó (torchvision có sẵn
trên Kaggle) để đặc trưng val trùng lúc train; không có torchvision thì dùng Prep (giống preprocess.py của service, lệch
tối đa 1 điểm ảnh do làm tròn kích thước khác torchvision).

Đầu vào (đưa lên Kaggle thành 1 dataset riêng tư, xem hướng dẫn trong báo cáo M1):
  backbone.onnx, head.npz (AI/tools/tach_model.py), labels.json, preprocess.json (AI/ai-service/model/)
Đầu ra (--out):
  base_features.npz : X_train, X_val (float16, n×2048), y_train, y_val (int16, chỉ số món theo labels.json),
                      files_train, files_val (đường dẫn tương đối), labels (tên lớp gốc theo index)
  base_split.csv    : file, split, label
Kiểm cuối script (bắt buộc đạt, không thì KHÔNG dùng file):
  - số ảnh train / val = 17.581 / 2.515
  - head v1 chấm X_val: top-1 ≈ 87,28% (val của rn50_strong), lệch > 0,5 điểm = chia tập hoặc tiền xử lý sai

Chạy trong ô notebook Kaggle MỚI (không dùng notebook tune_and_ship), các bước trong báo cáo M1 mục 3:
  !pip install -q onnxruntime-gpu      (không bật GPU thì: onnxruntime)
  !python build_base_features.py --dataset /kaggle/input/datasets/quandang/vietnamese-foods --model <thư mục san-backbone> --out /kaggle/working
"""
import argparse
import csv
import json
import re
import sys
import time
import unicodedata
from pathlib import Path

import numpy as np
from PIL import Image

EXPECTED = {"train": 17581, "val": 2515}
VAL_TOP1 = 0.8728  # model_info.json val_top1 của rn50_strong
SPLIT_DIRS = {"train": ("train",), "val": ("validate", "validation", "val", "valid")}
IMAGE_EXT = {".jpg", ".jpeg", ".png", ".webp", ".bmp"}
_INTERP = {"bicubic": Image.Resampling.BICUBIC, "bilinear": Image.Resampling.BILINEAR}


def code(name):
    """Giống labels_map.to_dish_code: "Bun bo Hue" -> "bun_bo_hue" (để khớp tên thư mục với labels.json)."""
    s = name.replace("đ", "d").replace("Đ", "D")
    s = unicodedata.normalize("NFKD", s).encode("ascii", "ignore").decode()
    return re.sub(r"[^a-z0-9]+", "_", s.lower()).strip("_")


class Prep:
    """GIỐNG HỆT AI/ai-service/preprocess.py (ảnh đọc bằng PIL nên đã là RGB, không cần đổi BGR)."""
    def __init__(self, path):
        p = json.loads(Path(path).read_text(encoding="utf-8"))
        self.resize, self.crop, self.interp = p["resize"], p["crop"], _INTERP[p["interpolation"]]
        self.mean, self.std = np.array(p["mean"], np.float32), np.array(p["std"], np.float32)

    def __call__(self, img):
        img = img.convert("RGB")
        w, h = img.size
        s = self.resize / min(w, h)
        img = img.resize((round(w * s), round(h * s)), self.interp)
        w, h = img.size
        left, top = (w - self.crop) // 2, (h - self.crop) // 2
        img = img.crop((left, top, left + self.crop, top + self.crop))
        x = (np.asarray(img, np.float32) / 255.0 - self.mean) / self.std
        return x.transpose(2, 0, 1)


def torchvision_prep(prep):
    """Đúng val_tf của notebook (Ô 2 build_loaders). None khi máy không có torchvision."""
    try:
        from torchvision import transforms
        from torchvision.transforms import InterpolationMode
    except ImportError:
        return None
    interp = {"bicubic": InterpolationMode.BICUBIC, "bilinear": InterpolationMode.BILINEAR}
    tf = transforms.Compose([
        transforms.Resize(prep.resize, interpolation=interp["bicubic" if prep.interp == Image.Resampling.BICUBIC else "bilinear"]),
        transforms.CenterCrop(prep.crop), transforms.ToTensor(), transforms.Normalize(prep.mean.tolist(), prep.std.tolist())])
    return lambda img: tf(img.convert("RGB")).numpy()


def find_split_dir(root, split):
    """Tìm thư mục Train / Validate ở bất kỳ độ sâu nào dưới root (tên không phân biệt hoa thường)."""
    hits = [p for p in Path(root).rglob("*") if p.is_dir() and p.name.lower() in SPLIT_DIRS[split]]
    if not hits:
        sys.exit(f"không thấy thư mục {SPLIT_DIRS[split]} dưới {root}")
    hits.sort(key=lambda p: len(p.parts))
    return hits[0]


def list_split(root, split, index_of):
    d = find_split_dir(root, split)
    files, ys, unknown = [], [], set()
    for cls in sorted(p for p in d.iterdir() if p.is_dir()):
        y = index_of.get(code(cls.name))
        if y is None:
            unknown.add(cls.name)
            continue
        for f in sorted(cls.rglob("*")):
            if f.suffix.lower() in IMAGE_EXT:
                files.append(f)
                ys.append(y)
    if unknown:
        sys.exit(f"{d}: thư mục không khớp nhãn nào trong labels.json: {sorted(unknown)}")
    print(f"{split}: {d} -> {len(files)} ảnh, {len(set(ys))} món")
    return d, files, np.array(ys, np.int16)


def features(session, prep, files, batch):
    name = session.get_inputs()[0].name
    out, bad, t0 = [], 0, time.time()
    for i in range(0, len(files), batch):
        xs = []
        for f in files[i:i + batch]:
            try:
                with Image.open(f) as im:
                    xs.append(prep(im))
            except OSError:
                bad += 1
                xs.append(np.zeros((3, prep.crop, prep.crop), np.float32))  # giữ đúng thứ tự; ảnh hỏng ghi ra sau
        out.append(session.run(None, {name: np.stack(xs)})[0].astype(np.float16))
        if (i // batch) % 20 == 0:
            print(f"  {i + len(xs)}/{len(files)} ảnh, {time.time() - t0:.0f} giây")
    if bad:
        print(f"  CẢNH BÁO: {bad} ảnh không đọc được (đặc trưng = ảnh đen)")
    return np.concatenate(out)


def main():
    ap = argparse.ArgumentParser(description="Tính đặc trưng 30 món gốc (train + val) cho cách A")
    ap.add_argument("--dataset", required=True, help="thư mục 30VNFoods (có Train / Validate bên trong)")
    ap.add_argument("--model", required=True, help="thư mục có backbone.onnx, head.npz, labels.json, preprocess.json")
    ap.add_argument("--out", default=".")
    ap.add_argument("--batch", type=int, default=32)
    args = ap.parse_args()
    import onnxruntime as ort

    model = Path(args.model)
    names = [x["label"] for x in sorted(json.loads((model / "labels.json").read_text(encoding="utf-8")), key=lambda x: x["index"])]
    index_of = {code(n): i for i, n in enumerate(names)}
    prep = Prep(model / "preprocess.json")
    tv = torchvision_prep(prep)
    print("Tiền xử lý:", "torchvision (đúng val_tf của notebook)" if tv else "Prep (giống preprocess.py, không có torchvision)")
    if tv:
        tv.crop = prep.crop  # features() cần .crop cho ảnh hỏng
        prep = tv
    # GPU nếu có (Kaggle cài onnxruntime-gpu), không thì CPU; bỏ qua bộ chạy khác (vd Azure) có trong danh sách
    providers = [p for p in ("CUDAExecutionProvider", "CPUExecutionProvider") if p in ort.get_available_providers()]
    session = ort.InferenceSession(str(model / "backbone.onnx"), providers=providers)
    print("onnxruntime chạy bằng:", session.get_providers()[0])

    data, rows = {}, []
    for split in ("train", "val"):
        d, files, y = list_split(args.dataset, split, index_of)
        X = features(session, prep, files, args.batch)
        rel = np.array([f.relative_to(d.parent).as_posix() for f in files])
        data[f"X_{split}"], data[f"y_{split}"], data[f"files_{split}"] = X, y, rel
        rows += [(r, split, names[k]) for r, k in zip(rel, y)]

    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    np.savez(out / "base_features.npz", labels=np.array(names), **data)
    with open(out / "base_split.csv", "w", newline="", encoding="utf-8") as f:
        csv.writer(f).writerows([("file", "split", "label"), *rows])

    # ---------- kiểm ----------
    with np.load(model / "head.npz") as h:
        W, b = h["W"], h["b"]
    logits = data["X_val"].astype(np.float32) @ W.T + b
    top1 = float((logits.argmax(1) == data["y_val"]).mean())
    counts = {s: len(data[f"y_{s}"]) for s in EXPECTED}
    ok_counts = counts == EXPECTED
    ok_top1 = abs(top1 - VAL_TOP1) <= 0.005
    size_mb = (out / "base_features.npz").stat().st_size / 1e6
    print(f"\nSố ảnh: {counts} (cần {EXPECTED}) -> {'ĐẠT' if ok_counts else 'KHÔNG ĐẠT'}")
    print(f"Head v1 trên val: top-1 = {top1:.2%} (cần {VAL_TOP1:.2%} ± 0,5 điểm) -> {'ĐẠT' if ok_top1 else 'KHÔNG ĐẠT'}")
    print(f"base_features.npz: {size_mb:.1f} MB")
    if not (ok_counts and ok_top1):
        print("KHÔNG dùng file này: kiểm lại thư mục dataset / tiền xử lý so với notebook tune_and_ship")
        sys.exit(1)
    print("ĐẠT: tải base_features.npz + base_split.csv về, đặt vào <AI_DATA_DIR>/base/")


if __name__ == "__main__":
    main()
