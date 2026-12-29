"""Kiểm kho ảnh huấn luyện + chia tập theo nhóm, không cần model: python test_sample_store.py

Đặc trưng giả: ảnh thu về 16×16, trừ trung bình -> 2 ảnh gần giống nhau có cosine ~1, 2 ảnh ngẫu nhiên khác nhau ~0.
"""
import tempfile
from types import SimpleNamespace

import cv2
import numpy as np

import config
from sample_store import SampleStore, chia_tap, kiem_du


def featurize(bgrs):
    out = []
    for b in bgrs:
        v = cv2.resize(b, (16, 16), interpolation=cv2.INTER_AREA).astype(np.float32).ravel()
        out.append(v - v.mean())
    return np.array(out, np.float32)


def jpg(seed, size=(480, 640)):
    rng = np.random.default_rng(seed)
    img = cv2.resize(rng.integers(0, 255, (12, 16, 3), dtype=np.uint8), (size[1], size[0]), interpolation=cv2.INTER_CUBIC)
    return cv2.imencode(".jpg", img, [cv2.IMWRITE_JPEG_QUALITY, 95])[1].tobytes()


def gan_giong(data):
    """Cùng ảnh, sáng hơn 1 chút, nén lại chất lượng khác -> sha1 khác nhưng gần trùng."""
    img = cv2.imdecode(np.frombuffer(data, np.uint8), cv2.IMREAD_COLOR)
    return cv2.imencode(".jpg", cv2.convertScaleAbs(img, alpha=1.02, beta=3), [cv2.IMWRITE_JPEG_QUALITY, 80])[1].tobytes()


def lat(bgr, sha1):
    """Tăng cường giả: 2 bản (lật ngang, lật dọc)."""
    return [cv2.flip(bgr, 1), cv2.flip(bgr, 0)]


if __name__ == "__main__":
    # ---------- chia tập theo nhóm (hàm thuần) ----------
    cfg = SimpleNamespace(MIN_ANH=100, MIN_NHOM=5, MIN_VAL=20, MIN_TEST=20, MIN_NHOM_TRAIN=3)
    groups = {"video-1": (30, "video"), "video-2": (30, "video"), "video-3": (30, "video"),
              "video-4": (30, "video"), "kiosk-1": (25, "kiosk")}
    s1 = chia_tap(groups, cfg)
    assert s1["kiosk-1"] == "test", s1                          # kiosk ưu tiên vào test
    assert list(s1.values()).count("val") == 1 and list(s1.values()).count("train") == 3, s1
    assert chia_tap(groups, cfg) == s1                          # chạy lại ra y hệt (thứ tự theo hash)
    ok, ly_do, st = kiem_du(groups, s1, cfg)
    assert ok and st["images"] == 145 and st["test"]["images"] == 25, (ly_do, st)
    # thêm nhóm mới sau khi đã khoá tập: nhóm cũ giữ nguyên
    locked = dict(s1)
    s2 = chia_tap({**groups, "video-5": (30, "video")}, cfg, locked)
    assert all(s2[g] == s1[g] for g in s1) and s2["video-5"] == "train", s2
    # chưa đủ: lý do rõ ràng
    ok, ly_do, _ = kiem_du({"a": (40, "video")}, chia_tap({"a": (40, "video")}, cfg), cfg)
    assert not ok and "cần ≥ 100" in ly_do and "cần ≥ 5" in ly_do, ly_do
    small = {f"g{i}": (21, "video") for i in range(5)}
    ok, ly_do, st = kiem_du(small, chia_tap(small, cfg), cfg)
    assert ok and st["train"]["groups"] == 3, (ly_do, st)
    ok, ly_do, _ = kiem_du({f"g{i}": (25, "video") for i in range(4)} | {"lon": (5, "video")},
                           {"g0": "test", "g1": "val", "g2": "train", "g3": "train", "lon": "train"}, cfg)
    assert ok, ly_do
    # nhóm NHỎ trước: 5 video 15/30/25/20/20 -> chia được (test 20, val 20, train 3 nhóm) dù "nhỏ trước" thuần thì train thiếu
    nam = {"v15": (15, "video"), "v30": (30, "video"), "v25": (25, "video"), "v20a": (20, "video"), "v20b": (20, "video")}
    s5 = chia_tap(nam, cfg)
    ok, ly_do, st = kiem_du(nam, s5, cfg)
    assert ok and st["train"]["groups"] == 3 and st["test"]["images"] == st["val"]["images"] == 20, (s5, ly_do)
    assert chia_tap(nam, cfg) == s5
    # 128 ảnh lẻ + 1 video 60 khung: ảnh lẻ đi test / val (20 + 20), video ở lại train
    le = {f"img-{i:03d}": (1, "folder") for i in range(128)} | {"video-1": (60, "video")}
    ok, ly_do, st = kiem_du(le, s6 := chia_tap(le, cfg), cfg)
    assert ok and s6["video-1"] == "train" and st["test"] == st["val"] == {"images": 20, "groups": 20}, (ly_do, st)
    # nhóm đã khoá không bao giờ đổi tập, kể cả khi phải chia lại kiểu vừa khít
    for khoa in ({"v30": "train", "v20a": "test"}, {"v15": "val", "v25": "test"}):
        s7 = chia_tap(nam, cfg, khoa)
        assert all(s7[g] == s for g, s in khoa.items()), (khoa, s7)
    assert kiem_du(nam, chia_tap(nam, cfg, {"v30": "train", "v20a": "test"}), cfg)[0]
    # nhóm khoá, không nhóm nào đủ 1 mình: gom nhóm LỚN trước để train còn đủ nhóm (val 1+18+17, train 1/3/48);
    # nhóm khoá đã đủ 3 nhóm train mà val thiếu vẫn phải thử lại (test 58, val 1+16+3).
    for g8, khoa in (({"a": (3, "video"), "b": (59, "video"), "c": (17, "video"), "d": (18, "video"), "e": (1, "folder"),
                       "f": (1, "folder"), "k": (48, "kiosk")}, {"f": "val", "k": "train"}),
                     ({"a": (58, "folder"), "b": (16, "folder"), "c": (3, "scan"), "t1": (1, "folder"),
                       "t2": (1, "scan"), "t3": (36, "video"), "v": (1, "folder")},
                      {"t1": "train", "t2": "train", "t3": "train", "v": "val"})):
        s8 = chia_tap(g8, cfg, khoa)
        assert kiem_du(g8, s8, cfg)[0] and all(s8[x] == s for x, s in khoa.items()), (g8, s8)

    # ---------- kho ảnh ----------
    with tempfile.TemporaryDirectory() as tmp:
        store = SampleStore(tmp, config, lambda: ("", featurize))
        a = [jpg(i) for i in range(3)]
        r = store.add(31, a, label="tau_hu")
        assert (r["added"], r["duplicate"], r["near_duplicate"], r["count"], r["groups"]) == (3, 0, 0, 3, 3), r
        assert store.label(31) == "tau_hu"
        r = store.add(31, a)                                           # trùng hệt
        assert r["added"] == 0 and r["duplicate"] == 3, r
        r = store.add(31, [gan_giong(a[0]), b"khong phai anh"])        # gần trùng + hỏng
        assert r["added"] == 0 and r["near_duplicate"] == 1 and r["invalid"] == 1, r

        # 1 video = 1 nhóm, ảnh lưu cạnh ngắn 320px
        r = store.add(31, [jpg(100 + i) for i in range(25)], group="video-1", source="video", augment=lat)
        assert r["added"] == 25 and r["groups"] == 4, r
        rows = store.index(31)
        p = store.image_path(31, rows[-1]["sha1"])
        h, w = cv2.imread(str(p)).shape[:2]
        assert min(h, w) == 320, (h, w)
        assert store.image_path(31, "../../etc") is None

        # đặc trưng: bản gốc + 2 bản tăng cường cho ảnh video; GET /samples đúng hợp đồng, mới nhất trước
        sha, feat, aug = store.feats(31)
        assert len(sha) == 3 + 25 * 3 and feat.dtype == np.float16 and sorted(set(aug.tolist())) == [0, 1, 2]
        sm = store.summary(31)
        assert set(sm) == {"food_id", "count", "groups", "min_images", "min_groups", "ready", "reason", "samples"}
        assert sm["count"] == 28 and sm["groups"] == 4 and sm["samples"][0]["sha1"] == rows[-1]["sha1"]
        # ready / reason = đúng cách kiểm của lượt train (ready())
        assert sm["ready"] is False and sm["reason"] == store.ready(31)[1] and "cần ≥ 100" in sm["reason"], sm

        # dataset: val / test chỉ bản gốc, train có cả bản tăng cường
        split = store.split(31)
        ds = store.dataset(31)
        n_train_goc = sum(1 for r_ in rows if split[r_["group"]] == "train")
        aug_train = sum(1 for r_ in rows if split[r_["group"]] == "train" and r_["group"] == "video-1") * 2
        assert len(ds["train"]) == n_train_goc + aug_train, (len(ds["train"]), n_train_goc, aug_train)
        assert len(ds["val"]) + len(ds["test"]) + n_train_goc == 28
        assert len(store.dataset(31, use_aug=False)["train"]) == n_train_goc

        # khoá tập rồi thêm nhóm mới: nhóm cũ không đổi tập
        store.khoa_tap(31, split)
        store.add(31, [jpg(500 + i) for i in range(5)], group="video-2", source="video")
        split2 = store.split(31)
        assert all(split2[g] == split[g] for g in split), (split, split2)

        # xoá 1 ảnh: mất cả file, dòng index, đặc trưng gốc + tăng cường
        victim = [r_ for r_ in store.index(31) if r_["group"] == "video-1"][0]["sha1"]
        assert store.delete(31, victim) and not store.delete(31, victim)
        sha, _, _ = store.feats(31)
        assert victim not in set(sha.tolist()) and store.image_path(31, victim) is None
        assert store.summary(31)["count"] == 32

        # hỏng giữa lúc ghi feats.npz và index.jsonl: đặc trưng + .jpg mồ côi không chặn việc thêm lại đúng các ảnh đó
        moi = [jpg(900 + i) for i in range(3)]

        def hong(*_):
            raise OSError("mất điện giữa chừng")
        store._write_index = hong
        try:
            store.add(31, moi)
            raise AssertionError("phải lỗi")
        except OSError:
            pass
        del store._write_index
        mo_coi = set(store.feats(31)[0].tolist()) - {r_["sha1"] for r_ in store.index(31)}
        assert store.summary(31)["count"] == 32 and len(mo_coi) == 3, mo_coi
        r = store.add(31, moi[:2])
        assert r["added"] == 2 and r["near_duplicate"] == 0 and r["duplicate"] == 0, r
        idx_sha = {r_["sha1"] for r_ in store.index(31)}
        sha, _, aug = store.feats(31)
        assert set(sha.tolist()) == idx_sha and len(sha[aug == 0]) == len(idx_sha), "còn dòng đặc trưng mồ côi"
        assert {p.stem for p in store.dir(31).glob("*.jpg")} == idx_sha, "còn ảnh .jpg mồ côi"
        assert store.delete(31, store.index(31)[-1]["sha1"])

        # chỉ đọc 1 phần kho (vd bỏ ảnh quét của khách trước khi gửi ra ngoài): đếm, chia tập đều không thấy ảnh bị bỏ
        phan = store.loc(lambda r_: r_["group"] != "video-1")
        assert "video-1" not in phan.groups(31) and "video-1" not in phan.split(31)
        assert len(phan.index(31)) == sum(r_["group"] != "video-1" for r_ in store.index(31)) < len(store.index(31))

        # chưa có model 2 khúc: thêm ảnh báo lỗi rõ ràng
        try:
            SampleStore(tmp, config).add(31, a)
            raise AssertionError("phải lỗi")
        except RuntimeError as e:
            assert "tach_model" in str(e)

    # ---------- 2 backbone: đặc trưng của backbone này không bao giờ lẫn sang backbone kia ----------
    with tempfile.TemporaryDirectory() as tmp:
        dem = {"cu": 0, "moi": 0}

        def cu(bgrs):
            dem["cu"] += len(bgrs)
            return featurize(bgrs)

        def moi(bgrs):  # backbone học lại: cùng ảnh ra đặc trưng khác hẳn
            dem["moi"] += len(bgrs)
            return featurize(bgrs)[:, ::-1]
        chay = ["", cu]
        store = SampleStore(tmp, config, lambda: tuple(chay), augment=lat)
        a, b = [jpg(i) for i in range(6)], [jpg(50 + i) for i in range(4)]
        store.add(31, a, label="tau_hu")
        chay[:] = ["-moi", moi]
        dem["cu"] = 0
        # thêm ảnh lúc backbone mới đang chạy: vẫn thấy ảnh gần trùng với ảnh thêm từ trước (tính bù bản gốc của 6 ảnh cũ)
        r = store.add(31, b + [gan_giong(a[0])])
        assert (r["added"], r["near_duplicate"]) == (4, 1) and dem["cu"] == 0, (r, dem)
        assert dem["moi"] == 6 + 5 + 4 * 2, dem  # 6 bản gốc cũ + 5 ảnh vừa gửi + 2 bản tăng cường của 4 ảnh được giữ
        # lúc train: đủ mọi ảnh, đủ bản tăng cường, đúng giá trị của backbone đang chạy
        so_train = len([1 for r_ in store.index(31) if store.split(31)[r_["group"]] == "train"])
        n = store.dataset(31)
        assert len(n["train"]) == so_train * 3 and dem["moi"] == 6 + 5 + 8 + 6 * 2, (len(n["train"]), so_train, dem)
        chay[:] = ["", cu]
        c = store.dataset(31)
        assert len(c["train"]) == so_train * 3 and dem["cu"] == 4 * 3, dem  # quay lại backbone cũ: chỉ bù 4 ảnh thêm sau
        for s_ in ("train", "val", "test"):
            assert np.allclose(np.sort(c[s_], 0), np.sort(n[s_][:, ::-1], 0), atol=0.1), s_
        # bù rồi thì thôi, không tính lại
        dem["cu"] = 0
        store.dataset(31)
        assert dem["cu"] == 0

        # tính sẵn cho 1 backbone CHƯA chạy (trước khi kích hoạt model mới), không đụng file của backbone đang chạy
        truoc = {p.name: p.read_bytes() for p in store.dir(31).glob("feats*.npz")}
        assert store.foods() == [31]
        store.bu_dac_trung(31, ("-sau", moi))
        assert len(store.feats(31, "-sau")[0]) == 10 * 3
        assert all((store.dir(31) / t).read_bytes() == nd for t, nd in truoc.items())
        # 1 ảnh hỏng trên đĩa: tính đủ các ảnh còn lại, không làm hỏng cả lượt train vừa tải về
        anh_hong = store.image_path(31, store.index(31)[-1]["sha1"])
        nguyen = anh_hong.read_bytes()
        anh_hong.write_bytes(b"")
        store.bu_dac_trung(31, ("-hong", moi))
        assert set(store.feats(31, "-hong")[0].tolist()) == {r_["sha1"] for r_ in store.index(31)[:-1]}
        anh_hong.write_bytes(nguyen)
        # xoá ảnh: mất ở đặc trưng của MỌI backbone
        sha = store.index(31)[0]["sha1"]
        store.delete(31, sha)
        for duoi in ("", "-moi", "-sau"):
            assert sha not in store.feats(31, duoi)[0].tolist() and len(store.feats(31, duoi)[0]) == 9 * 3, duoi
    print("test_sample_store: đạt")
