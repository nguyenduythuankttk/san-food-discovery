"""Kho ảnh huấn luyện món mới (admin thêm món -> thu ảnh -> train).

<AI_DATA_DIR>/samples/<food_id>/
  <sha1>.jpg     ảnh đã thu cạnh ngắn 320px, JPEG q90 (model chỉ nhìn 256px rồi cắt 224: 320px là đủ, ~27 KB/ảnh)
  index.jsonl    mỗi dòng 1 ảnh: sha1, group, source (folder|video|kiosk|scan|cli), created_at, split (train|val|test|null)
  feats.npz      đặc trưng float16 theo sha1: sha1 (n,), feat (n, 2048), aug (n,) 0 = bản gốc, k > 0 = bản tăng cường thứ k
  feats-<hash>.npz  như trên, tính bằng backbone train lại (model_store.duoi_dac_trung). Mỗi backbone 1 file; ảnh thêm lúc
                 chạy backbone khác thì tính bù từ .jpg khi cần
  meta.json      {"label": "tau_hu"}  mã món (ghi lúc thêm ảnh đầu tiên)

Thêm ảnh: thu về 320px -> sha1 trùng thì bỏ (duplicate) -> tính đặc trưng -> giống ảnh đã có (cosine > 0.98) thì bỏ
(near_duplicate) -> lưu. Kết quả đúng hợp đồng docs/huong-dan-noi-endpoint-retrain.txt mục 3.

NHÓM: 1 video / 1 lượt thu kiosk / 1 scan / 1 ảnh lẻ = 1 nhóm. Chia train / val / test THEO NHÓM, không theo ảnh:
các khung cùng 1 video rất giống nhau, nằm cả 2 phía thì điểm kiểm tra cao giả.
Quy tắc chia (chia_tap): nhóm nguồn kiosk ưu tiên vào test (đúng camera sẽ chạy thật); còn lại lấy nhóm NHỎ trước (hoà
nhau theo hash tên nhóm: thứ tự ổn định) cho tới khi test >= 20 ảnh / >= 1 nhóm, rồi val >= 20 ảnh / >= 1 nhóm, phần còn
lại là train -> ảnh lẻ vào val / test, video lớn ở lại train. Chưa đủ để train thì thử cách "vừa khít" (chia_tap).
Nhóm đã được dùng cho 1 version thì giữ nguyên tập (khoa_tap); thêm nhóm mới không xáo trộn tập cũ.
Đặc trưng / ảnh .jpg có sha1 không nằm trong index.jsonl (lần ghi trước hỏng giữa feats.npz và index.jsonl) là "mồ côi":
bỏ qua khi kiểm trùng, xoá ở lần ghi sau.
"""
import copy
import hashlib
import io
import json
import threading
from datetime import datetime, timezone
from pathlib import Path

import cv2
import numpy as np
from PIL import Image

from model_store import doc_npz, doc_text, file_tam, thay_file

SOURCES = {"folder", "video", "kiosk", "scan", "cli"}
SO_DIEM_ANH_TOI_DA = 25_000_000  # như maxPixels của Go (Server/internal/upload/clean.go)


def now_iso():
    return datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds")


def thu_nho(bgr, side, quality):
    """Ảnh BGR -> JPEG bytes cạnh ngắn = side (ảnh nhỏ hơn thì giữ nguyên)."""
    h, w = bgr.shape[:2]
    s = side / min(h, w)
    if s < 1:
        bgr = cv2.resize(bgr, (round(w * s), round(h * s)), interpolation=cv2.INTER_AREA)
    ok, buf = cv2.imencode(".jpg", bgr, [cv2.IMWRITE_JPEG_QUALITY, quality])
    if not ok:
        raise ValueError("không mã hoá được JPEG")
    return buf.tobytes()


def _don_vi(f):
    """Vector độ dài 1 (float32): tích vô hướng 2 vector đơn vị = cosine."""
    f = np.asarray(f, np.float32)
    return f / max(float(np.linalg.norm(f)), 1e-9)


def doc_anh(data):
    """bytes ảnh -> BGR, None khi không đọc được hoặc quá SO_DIEM_ANH_TOI_DA. PIL đọc cỡ ở phần đầu file rồi mới giải mã:
    file vài trăm KB có thể nở ra nhiều GB."""
    try:
        with Image.open(io.BytesIO(data or b"")) as im:
            w, h = im.size
    except Exception:  # không phải ảnh, hoặc PIL tự từ chối (DecompressionBombError)
        return None
    if w * h > SO_DIEM_ANH_TOI_DA:
        return None
    return cv2.imdecode(np.frombuffer(data, np.uint8), cv2.IMREAD_COLOR)


def chia_tap(groups, cfg, locked=None):
    """groups: {tên nhóm: (số ảnh, nguồn)} -> {tên nhóm: "train"|"val"|"test"}.

    locked: {tên nhóm: tập} đã dùng cho version trước, giữ nguyên. Hàm thuần, không I/O, cùng đầu vào ra cùng kết quả.
    Nhóm chưa khoá lấp test rồi val bằng nhóm NHỎ trước (nhóm kiosk vào test trước), hoà nhau theo hash tên nhóm.
    Chưa đạt kiem_du thì thử lại kiểu "vừa khít": test rồi val lấy 1 nhóm nhỏ nhất đủ số ảnh còn thiếu (không có thì
    gom nhóm LỚN trước). Lấy cách chia đạt kiem_du; không cách nào đạt thì lấy cách có ít lý do chưa đủ nhất.
    Vd 5 video 15/30/25/20/20 ảnh: nhỏ trước -> test 15+20, val 20, train 2 nhóm (chưa đủ); vừa khít -> test 20, val 20,
    train 15+25+30.
    """
    locked = {g: s for g, s in (locked or {}).items() if g in groups}
    free = sorted((g for g in groups if g not in locked), key=lambda g: (groups[g][0], hashlib.sha1(g.encode()).hexdigest()))
    need = {"test": cfg.MIN_TEST, "val": cfg.MIN_VAL}

    def chia(vua_khit):
        out = dict(locked)
        for s in ("test", "val"):
            n = sum(groups[g][0] for g in out if out[g] == s)
            k = sum(1 for g in out if out[g] == s)
            con = [g for g in free if g not in out]
            if s == "test":
                con.sort(key=lambda g: groups[g][1] != "kiosk")  # sort ổn định: kiosk lên đầu, vẫn nhỏ trước
            if vua_khit:
                g1 = next((g for g in con if groups[g][0] >= need[s] - n), None)
                # không nhóm nào đủ 1 mình: gom nhóm LỚN trước (ít nhóm nhất, train giữ nhiều nhóm); test vẫn kiosk trước
                con = [g1] if g1 is not None else sorted(
                    con, key=lambda g: (s == "test" and groups[g][1] != "kiosk", -groups[g][0]))
            for g in con:
                if n >= need[s] and k >= 1:
                    break
                out[g] = s
                n, k = n + groups[g][0], k + 1
        return {**out, **{g: "train" for g in free if g not in out}}

    a = chia(False)
    if not _ly_do(groups, a, cfg)[0]:  # thiếu gì cũng thử lại (nhóm khoá có thể đã đủ train mà val / test vẫn thiếu)
        return a
    return min((a, chia(True)), key=lambda c: len(_ly_do(groups, c, cfg)[0]))  # hoà -> cách nhỏ trước


def kiem_du(groups, split, cfg):
    """Món đủ để train chưa. Trả (đủ?, lý do tiếng Việt khi chưa đủ, thống kê từng tập)."""
    ly_do, stat = _ly_do(groups, split, cfg)
    return not ly_do, "; ".join(ly_do), stat


def _ly_do(groups, split, cfg):
    n = sum(c for c, _ in groups.values())
    stat = {s: {"images": 0, "groups": 0} for s in ("train", "val", "test")}
    for g, s in split.items():
        stat[s]["images"] += groups[g][0]
        stat[s]["groups"] += 1
    ly_do = []
    if n < cfg.MIN_ANH:
        ly_do.append(f"có {n} ảnh (cần ≥ {cfg.MIN_ANH})")
    if len(groups) < cfg.MIN_NHOM:
        ly_do.append(f"có {len(groups)} nhóm ảnh (cần ≥ {cfg.MIN_NHOM}: mỗi video / lượt thu / đợt chụp là 1 nhóm)")
    if not ly_do:
        if stat["val"]["images"] < cfg.MIN_VAL:
            ly_do.append(f"tập kiểm tra (val) có {stat['val']['images']} ảnh (cần ≥ {cfg.MIN_VAL})")
        if stat["test"]["images"] < cfg.MIN_TEST:
            ly_do.append(f"tập test có {stat['test']['images']} ảnh (cần ≥ {cfg.MIN_TEST})")
        if stat["train"]["groups"] < cfg.MIN_NHOM_TRAIN:
            ly_do.append(f"tập train có {stat['train']['groups']} nhóm (cần ≥ {cfg.MIN_NHOM_TRAIN})")
    return ly_do, {"images": n, "groups": len(groups), **stat}


class SampleStore:
    def __init__(self, data_dir, cfg, dang_chay=None, augment=None):
        """dang_chay() -> (đuôi file đặc trưng, featurize(list[BGR]) -> (n, 2048) float32) của backbone version đang chạy
        (train_api.dang_chay). None = chưa có model 2 khúc (thêm ảnh báo lỗi; vẫn đọc / xoá được).
        augment(bgr, sha1) -> list BGR: tăng cường mặc định khi thêm ảnh (tang_cuong.bo_tang_cuong), None = không."""
        self.root = Path(data_dir) / "samples"
        self.cfg = cfg
        self.dang_chay = dang_chay
        self.augment = augment
        self._lock = threading.Lock()

    # ---------- đường dẫn / đọc ----------
    def dir(self, food_id):
        return self.root / str(int(food_id))

    def foods(self):
        """food_id mọi món có thư mục trong kho."""
        return sorted(int(p.name) for p in self.root.glob("*") if p.name.isdigit()) if self.root.is_dir() else []

    def loc(self, giu):
        """Bản CHỈ ĐỌC của kho, chỉ thấy ảnh có giu(dòng index.jsonl) = True: đếm ảnh, chia tập, ready đều theo phần đó."""
        kho = copy.copy(self)
        kho.index = lambda food_id: [r for r in self.index(food_id) if giu(r)]
        return kho

    def index(self, food_id):
        p = self.dir(food_id) / "index.jsonl"
        if not p.is_file():
            return []
        return [json.loads(line) for line in doc_text(p).splitlines() if line.strip()]

    def label(self, food_id):
        p = self.dir(food_id) / "meta.json"
        return json.loads(doc_text(p)).get("label") if p.is_file() else None

    def feats(self, food_id, duoi=None):
        """(sha1 (n,), feat (n, D) float16, aug (n,)) đã lưu của backbone `duoi` (None: đang chạy), hoặc mảng rỗng."""
        if duoi is None:
            duoi = self.dang_chay()[0] if self.dang_chay else ""
        p = self.dir(food_id) / f"feats{duoi}.npz"
        if not p.is_file():
            return np.array([], dtype="<U40"), np.zeros((0, 0), np.float16), np.zeros(0, np.int8)
        z = doc_npz(p)
        return z["sha1"], z["feat"], z["aug"]

    def image_path(self, food_id, sha1):
        p = self.dir(food_id) / f"{sha1}.jpg"
        return p if len(sha1) == 40 and all(c in "0123456789abcdef" for c in sha1) and p.is_file() else None

    def groups(self, food_id):
        """{tên nhóm: (số ảnh, nguồn)}."""
        out = {}
        for r in self.index(food_id):
            n, src = out.get(r["group"], (0, r["source"]))
            out[r["group"]] = (n + 1, src)
        return out

    def summary(self, food_id):
        """Dạng GET /samples/<food_id> của hợp đồng (mục 3). ready / reason: CÙNG cách kiểm với lượt train (ready())."""
        rows = self.index(food_id)
        ok, ly_do, _ = self.ready(food_id)
        return {
            "food_id": int(food_id),
            "count": len(rows),
            "groups": len({r["group"] for r in rows}),
            "min_images": self.cfg.MIN_ANH,
            "min_groups": self.cfg.MIN_NHOM,
            "ready": ok,
            "reason": None if ok else ly_do,
            "samples": [{"sha1": r["sha1"], "group": r["group"], "created_at": r["created_at"]} for r in reversed(rows)],
        }

    def split(self, food_id):
        """Tập của từng nhóm: giữ tập đã khoá, chia nhóm mới theo chia_tap. Không ghi gì."""
        rows = self.index(food_id)
        locked = {r["group"]: r["split"] for r in rows if r.get("split")}
        return chia_tap(self.groups(food_id), self.cfg, locked)

    def ready(self, food_id):
        g = self.groups(food_id)
        return kiem_du(g, self.split(food_id), self.cfg)

    # ---------- ghi ----------
    def _write_index(self, food_id, rows):
        p = self.dir(food_id) / "index.jsonl"
        tmp = file_tam(p)
        tmp.write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in rows), encoding="utf-8")
        thay_file(tmp, p)

    def _write_feats(self, food_id, duoi, sha1, feat, aug):
        p = self.dir(food_id) / f"feats{duoi}.npz"
        tmp = file_tam(p, ".npz")  # np.savez tự thêm ".npz" nếu thiếu -> giữ đuôi .npz
        np.savez(tmp, sha1=np.asarray(sha1, dtype="<U40"), feat=np.asarray(feat, np.float16), aug=np.asarray(aug, np.int8))
        thay_file(tmp, p)

    def _feats_trong_index(self, food_id, rows, duoi):
        """feats() chỉ giữ dòng có sha1 trong index.jsonl: dòng mồ côi (ghi feats.npz xong thì hỏng trước khi kịp ghi
        index.jsonl) không được coi là ảnh đã có (không thì thêm lại đúng ảnh đó luôn bị báo gần trùng)."""
        sha_all, feat_all, aug_all = self.feats(food_id, duoi)
        m = np.isin(sha_all, [r["sha1"] for r in rows])
        return sha_all[m], feat_all[m], aug_all[m]

    def _tinh_bu(self, food_id, rows, duoi, featurize, tang_cuong=True):
        """[(sha1, đặc trưng, aug)] còn thiếu trong file của backbone `duoi`, tính từ .jpg đã lưu, KHÔNG ghi. Ảnh có mấy bản
        tăng cường thì xem ở file của các backbone khác. tang_cuong=False: chỉ bản gốc (web không chờ được lâu)."""
        trong = {r["sha1"] for r in rows}
        can = {(s, 0) for s in trong}
        if tang_cuong and self.augment:
            for p in self.dir(food_id).glob("feats*.npz"):
                z = doc_npz(p)
                can |= {(s, a) for s, a in zip(z["sha1"].tolist(), z["aug"].tolist()) if s in trong}
        sha_all, _, aug_all = self.feats(food_id, duoi)
        thieu = {}
        for s, a in sorted(can - set(zip(sha_all.tolist(), aug_all.tolist()))):
            thieu.setdefault(s, []).append(a)
        out = []
        for s, ban in thieu.items():
            p = self.image_path(food_id, s)
            if p is None:
                continue
            goc = doc_anh(p.read_bytes())
            if goc is None:  # ảnh hỏng trên đĩa: bỏ qua ảnh này, đừng làm mất cả lượt train đã xong
                continue
            anh = [goc, *(self.augment(goc, s) if any(ban) else [])]
            ban = [a for a in ban if a < len(anh)]
            out += [(s, np.asarray(f, np.float16), a) for a, f in zip(ban, featurize([anh[a] for a in ban]))]
        return out

    def bu_dac_trung(self, food_id, backbone=None):
        """Tính đủ đặc trưng mọi ảnh của món theo 1 backbone (đuôi, featurize) rồi lưu; None = backbone đang chạy."""
        duoi, featurize = backbone or self.dang_chay()
        moi = self._tinh_bu(food_id, self.index(food_id), duoi, featurize)  # tính ngoài khoá: có thể lâu cả phút
        if not moi:
            return
        with self._lock:
            rows = self.index(food_id)
            sha_all, feat_all, aug_all = map(list, self._feats_trong_index(food_id, rows, duoi))
            bo = {r["sha1"] for r in rows}
            da = set(zip(sha_all, aug_all))
            for s, f, a in moi:
                if s in bo and (s, a) not in da:
                    sha_all.append(s)
                    feat_all.append(f)
                    aug_all.append(a)
            if feat_all:
                self._write_feats(food_id, duoi, sha_all, np.stack(feat_all), aug_all)

    def _xoa_jpg_mo_coi(self, food_id, rows):
        giu = {r["sha1"] for r in rows}
        for p in self.dir(food_id).glob("*.jpg"):
            if p.stem not in giu:
                p.unlink(missing_ok=True)

    def add(self, food_id, images, group=None, source="folder", label=None, augment=None):
        """images: list bytes ảnh. group None = mỗi ảnh 1 nhóm (ảnh lẻ). augment(bgr, sha1) -> list BGR bản tăng cường
        (cách A); None = dùng self.augment, False = chỉ bản gốc. Trả {"added", "duplicate", "near_duplicate", "invalid",
        "count", "groups"}."""
        augment = self.augment if augment is None else (augment or None)
        if self.dang_chay is None:
            raise RuntimeError("chưa có model 2 khúc: không tính được đặc trưng (chạy AI/tools/tach_model.py)")
        if source not in SOURCES:
            raise ValueError(f"source phải là 1 trong {sorted(SOURCES)}")
        d = self.dir(food_id)
        res = {"added": 0, "duplicate": 0, "near_duplicate": 0, "invalid": 0}
        with self._lock:
            d.mkdir(parents=True, exist_ok=True)
            if label and not (d / "meta.json").is_file():
                (d / "meta.json").write_text(json.dumps({"label": label}, ensure_ascii=False), encoding="utf-8")
            duoi, featurize = self.dang_chay()
            rows = self.index(food_id)
            seen = {r["sha1"] for r in rows}
            sha_all, feat_all, aug_all = map(list, self._feats_trong_index(food_id, rows, duoi))
            for s, f, a in self._tinh_bu(food_id, rows, duoi, featurize, tang_cuong=False):
                sha_all.append(s)
                feat_all.append(f)
                aug_all.append(a)
            # đặc trưng BẢN GỐC đã chuẩn hoá độ dài = 1: tích vô hướng với ảnh mới = cosine (để bỏ ảnh gần trùng)
            # (đổi sang float32 TRƯỚC khi tính độ dài: bình phương 2048 số float16 dễ vượt 65504 -> tràn số)
            orig = [_don_vi(f) for f, a in zip(feat_all, aug_all) if a == 0]
            # 1) đọc, thu 320px, bỏ trùng sha1 (kể cả trùng trong cùng lượt)
            cands = []
            for data in images:
                bgr = doc_anh(data)
                if bgr is None:
                    res["invalid"] += 1
                    continue
                jpg = thu_nho(bgr, self.cfg.ANH_CANH_NGAN, self.cfg.ANH_JPEG_Q)
                sha1 = hashlib.sha1(jpg).hexdigest()
                if sha1 in seen:
                    res["duplicate"] += 1
                    continue
                seen.add(sha1)
                cands.append((sha1, jpg, doc_anh(jpg)))  # đặc trưng tính trên ĐÚNG ảnh 320px đã lưu
            # 2) đặc trưng bản gốc: 1 lô cho cả lượt (nhanh hơn nhiều so với từng ảnh)
            feats0 = featurize([c[2] for c in cands]) if cands else []
            keep = []
            for (sha1, jpg, small), f in zip(cands, feats0):
                fn = _don_vi(f)
                if orig and float((np.stack(orig) @ fn).max()) > self.cfg.GAN_TRUNG_COSINE:
                    res["near_duplicate"] += 1
                    continue
                orig.append(fn)
                keep.append((sha1, jpg, small, np.asarray(f, np.float32)))
            # 3) bản tăng cường của ảnh được giữ: 1 lô
            extras = [augment(small, sha1) if augment else [] for sha1, _, small, _ in keep]
            flat = [x for e in extras for x in e]
            feats_aug = list(featurize(flat)) if flat else []
            i = 0
            for (sha1, jpg, _, f), e in zip(keep, extras):
                (d / f"{sha1}.jpg").write_bytes(jpg)
                for k, ff in enumerate([f] + feats_aug[i:i + len(e)]):
                    sha_all.append(sha1)
                    feat_all.append(np.asarray(ff, np.float16))
                    aug_all.append(k)
                i += len(e)
                rows.append({"sha1": sha1, "group": group or f"img-{sha1[:10]}", "source": source,
                             "created_at": now_iso(), "split": None})
                res["added"] += 1
            if res["added"]:
                self._write_feats(food_id, duoi, sha_all, np.stack(feat_all), aug_all)
                self._write_index(food_id, rows)
                self._xoa_jpg_mo_coi(food_id, rows)
        g = self.groups(food_id)
        return {**res, "count": sum(n for n, _ in g.values()), "groups": len(g)}

    def delete(self, food_id, sha1):
        """Xoá 1 ảnh (cả đặc trưng gốc + tăng cường, của mọi backbone). Trả False khi không có."""
        with self._lock:
            rows = self.index(food_id)
            keep = [r for r in rows if r["sha1"] != sha1]
            if len(keep) == len(rows):
                return False
            for p in list(self.dir(food_id).glob("feats*.npz")):
                duoi = p.stem[len("feats"):]
                sha_all, feat_all, aug_all = self._feats_trong_index(food_id, keep, duoi)
                if len(sha_all):
                    self._write_feats(food_id, duoi, sha_all, feat_all, aug_all)
                else:
                    p.unlink(missing_ok=True)
            self._write_index(food_id, keep)
            self._xoa_jpg_mo_coi(food_id, keep)
            return True

    def khoa_tap(self, food_id, split):
        """Ghi tập vào index.jsonl khi ảnh được dùng cho 1 version: từ đó nhóm không đổi tập nữa."""
        with self._lock:
            rows = self.index(food_id)
            for r in rows:
                if not r.get("split") and r["group"] in split:
                    r["split"] = split[r["group"]]
            self._write_index(food_id, rows)

    def dataset(self, food_id, use_aug=True):
        """Đặc trưng theo tập (backbone đang chạy): {"train": (n, D) float32, "val": ..., "test": ...}. Val / test CHỈ bản gốc."""
        self.bu_dac_trung(food_id)
        split = self.split(food_id)
        group_of = {r["sha1"]: r["group"] for r in self.index(food_id)}
        sha_all, feat_all, aug_all = self.feats(food_id)
        out = {s: [] for s in ("train", "val", "test")}
        for s1, f, a in zip(sha_all, feat_all, aug_all):
            if s1 not in group_of:
                continue
            s = split[group_of[s1]]
            if a == 0 or (s == "train" and use_aug):
                out[s].append(f)
        dim = feat_all.shape[1] if feat_all.ndim == 2 and feat_all.shape[0] else 0
        return {s: (np.array(v, np.float32) if v else np.zeros((0, dim), np.float32)) for s, v in out.items()}
