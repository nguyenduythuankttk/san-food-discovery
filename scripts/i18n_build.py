#!/usr/bin/env python3
"""
Một nguồn bản dịch (HOP-DONG-DA-NGON-NGU mục 5): đọc i18n/*.tsv, sinh file cho app, web, kiosk và file import món.

  python3 scripts/i18n_build.py                     sinh mọi đầu ra
  python3 scripts/i18n_build.py --targets web,kiosk  chỉ sinh vài đầu ra (app | web | kiosk | foods)
  python3 scripts/i18n_build.py --check              chỉ kiểm, không ghi gì (CI). Lỗi -> mã thoát 1
  python3 scripts/i18n_build.py --root /tmp/x        ghi đầu ra dưới thư mục khác (để so sánh)

ui.tsv: file | key | vi | en | ja | max_len | platforms | ghi_chu | ja_reviewed | android_attr
  - file: tên file strings*.xml của app (trống = không thuộc app). key "#" = dòng chú thích, "#!" = chú thích đầu file,
    key trống = dòng trống: giữ để strings.xml sinh ra giống hệt file viết tay trước đây.
  - Số nhiều: 2 dòng "ten#one" (chỉ en) + "ten#other" -> app <plurals>, web {"one": …, "other": …}. Kiosk không dùng.
  - Trong ô, "\\n" = xuống dòng. Chữ để nguyên (không thoát kiểu Android): script tự thoát ' " & < khi sinh XML.
Chỉ dùng thư viện chuẩn để CI chạy được ngay.
"""
import argparse
import json
import os
import re
import sys
import unicodedata

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
LANGS = ("vi", "en", "ja")
GEN = "FILE SINH TỰ ĐỘNG — sửa i18n/*.tsv rồi chạy: python3 scripts/i18n_build.py"
GEN_XML = f"<!-- {GEN} -->\n"
APP_RES = "Mobile/app-v2/src/main/res"
WEB_DIR = "Web/js/shared/i18n"
KIOSK_CHUOI = "Firmware/kiosk/kiosk_fw/chuoi.h"
KIOSK_MON = "Firmware/kiosk/kiosk_fw/mon.h"
# Tên chuỗi firmware kiosk đang dùng (giao_dien.cpp) <- khoá ui.tsv, kèm chú thích chỗ dùng. Thêm chuỗi kiosk
# mới: thêm dòng ui.tsv (platforms có kiosk) + 1 dòng ở đây + dùng trong giao_dien.cpp.
KIOSK_IDS = (
    ("S_QUET_MON", "kiosk_scan_button", "nut lon man Cho"),
    ("S_DAT_MON", "kiosk_place_dish", "tieu de man Dang quet"),
    ("S_HUY", "kiosk_cancel", "nut Huy man Dang quet"),
    ("S_QUET_TIEP", "kiosk_scan_next", "nut man Ket qua"),
    ("S_CHUA_NHAN_RA", "kiosk_unknown_title", "tieu de man Chua ro"),
    ("S_GOI_Y_CHUA_RO", "kiosk_unknown_body", "dong phu man Chua ro"),
    ("S_THU_LAI", "kiosk_rescan", "nut man Chua ro"),
    ("S_MAT_KET_NOI", "kiosk_offline", "tieu de man Mat ket noi"),
    ("S_DANG_THU_LAI", "kiosk_retrying", "dong phu man Mat ket noi"),
    ("S_MA_QR", "kiosk_qr_button", "nut Ma QR man Ket qua"),
    ("S_LUU_DIEN_THOAI", "kiosk_qr_title", "tieu de man Ma QR"),
    ("S_HUONG_DAN_QR", "kiosk_qr_body", "dong phu man Ma QR"),
    ("S_XONG", "kiosk_qr_done", "nut Xong man Ma QR"),
)
FOODS_JSON = "i18n/build/foods_import.json"
PLACEHOLDER = re.compile(r"%(?:\d+\$)?[sd]|%%|\{[a-z_]+\}")
POSITIONAL = re.compile(r"%\d+\$")  # %1$s: app có, printf của firmware không có
# Dạng số nhiều mỗi tiếng cần (quy tắc CLDR): tiếng Việt, tiếng Nhật không đổi theo số.
PLURAL_FORMS = {"vi": ("other",), "en": ("one", "other"), "ja": ("other",)}
REGIONS = {"", "bac", "trung", "nam"}
VEGETARIAN = {"", "yes", "no", "depends"}


def read_tsv(name):
    path = os.path.join(ROOT, "i18n", name)
    with open(path, encoding="utf-8") as f:
        lines = f.read().split("\n")
    head = lines[0].split("\t")
    rows = []
    for n, line in enumerate(lines[1:], start=2):
        if line == "":
            continue
        cells = line.split("\t")
        if len(cells) != len(head):
            sys.exit(f"{name}:{n}: có {len(cells)} cột, cần {len(head)} ({' | '.join(head)})")
        rows.append(dict(zip(head, (c.replace("\\n", "\n") for c in cells)), _line=n))
    return rows


def is_text(r):
    return r["key"] not in ("", "#", "#!")


def translatable(r):
    return 'translatable="false"' not in r.get("android_attr", "")


def text(r, lang):
    """Lùi về tiếng Việt khi thiếu bản dịch (hợp đồng mục 1.4)."""
    return r[lang] or r["vi"]


def plural(r):
    """'time_days#one' -> ('time_days', 'one'); chuỗi thường -> (key, None)."""
    base, _, form = r["key"].partition("#")
    return (base, form) if form else (r["key"], None)


def plural_groups(rows):
    groups = {}
    for r in rows:
        if is_text(r) and plural(r)[1]:
            groups.setdefault(plural(r)[0], []).append(r)
    return groups


def plural_forms(group, lang):
    """{dạng: chữ} của 1 tiếng, đúng thứ tự one, other. Thiếu bản dịch -> mọi dạng = dạng other tiếng Việt."""
    forms = {plural(r)[1]: r[lang] for r in group if r[lang]}
    if not forms:
        forms = dict.fromkeys(PLURAL_FORMS[lang], next(r["vi"] for r in group if plural(r)[1] == "other"))
    return {q: forms[q] for q in ("one", "other") if q in forms}


def width(s):
    """Số ký tự cho max_len: chữ rộng (Nhật, Hán) tính 2."""
    return sum(2 if unicodedata.east_asian_width(ch) in "WF" else 1 for ch in s)


# ---------------- app: strings*.xml ----------------

def android_escape(s):
    """Chữ thật -> nội dung <string> của Android. Có dấu cách ở đầu / cuối / liền nhau thì bọc "…" để Android giữ nguyên."""
    keep_spaces = s != s.strip() or "  " in s
    s = s.replace("\\", "\\\\").replace("&", "&amp;").replace("<", "&lt;").replace('"', '\\"').replace("\n", "\\n")
    if keep_spaces:
        return f'"{s}"'  # trong ngoặc kép, dấu ' không cần thoát
    s = s.replace("'", "\\'")
    return "\\" + s if s[:1] in ("@", "?") else s


def app_files(rows):
    files = {}
    for r in rows:
        if r["file"] and ("app" in r["platforms"].split(",") or not is_text(r)):
            files.setdefault(r["file"], []).append(r)
    groups = plural_groups(rows)
    out = {}
    for fname, items in files.items():
        for lang in LANGS:
            lines, header, done = [], None, set()
            for r in items:
                base, form = plural(r) if is_text(r) else (None, None)
                if r["key"] == "#!":
                    header = r["vi"]
                elif r["key"] == "":
                    lines.append("")
                elif r["key"] == "#":
                    lines.append(f"    <!--{r['vi']}-->")
                elif lang == "vi" or translatable(r):
                    attr = f" {r['android_attr']}" if r["android_attr"] else ""
                    if not form:
                        lines.append(f'    <string name="{r["key"]}"{attr}>{android_escape(text(r, lang))}</string>')
                    elif base not in done:  # cả nhóm số nhiều viết ở chỗ dòng đầu tiên của nhóm
                        done.add(base)
                        items_xml = "".join(f'\n        <item quantity="{q}">{android_escape(s)}</item>'
                                            for q, s in plural_forms(groups[base], lang).items())
                        lines.append(f'    <plurals name="{base}"{attr}>{items_xml}\n    </plurals>')
            folder = "values" if lang == "vi" else f"values-{lang}"
            top = f"<!--{header}-->\n" if header is not None and lang == "vi" else ""
            out[f"{APP_RES}/{folder}/{fname}"] = (
                '<?xml version="1.0" encoding="utf-8"?>\n' + GEN_XML + top + "<resources>" + render_body(lines) + "</resources>\n"
            )
    return out


def render_body(lines):
    out, blank = "", False
    for ln in lines:
        if ln == "":
            blank = True
            continue
        out += ("\n\n" if blank else "\n") + ln
        blank = False
    return out + "\n"


# ---------------- web: JSON ----------------

def web_files(rows):
    web = [r for r in rows if is_text(r) and "web" in r["platforms"].split(",")]
    groups = plural_groups(web)

    def entry(r, lang):  # số nhiều: {"one": …, "other": …}, chọn dạng bằng Intl.PluralRules
        base, form = plural(r)
        return (base, plural_forms(groups[base], lang)) if form else (r["key"], text(r, lang))

    return {
        f"{WEB_DIR}/{lang}.json": json.dumps({"_generated": GEN, **dict(entry(r, lang) for r in web)}, ensure_ascii=False, indent=2) + "\n"
        for lang in LANGS
    }


# ---------------- kiosk: chuoi.h + mon.h của firmware Firmware/kiosk/ ----------------

def c_str(s):
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n") + '"'


def kiosk_files(rows, foods):
    """Đúng bố cục firmware đang dùng (chuoi.h: CHUOI[S_SO][NN_SO]; mon.h: MON[] {ma, ten[3]}) nên không phải sửa code.
    Phông LVGL lấy chữ Nhật từ 2 file này: có chữ Nhật mới thì chạy lại Firmware/kiosk/cong-cu/tao_font.py."""
    by_key = {r["key"]: r for r in rows if is_text(r)}
    width = max(len(i) for i, _, _ in KIOSK_IDS)
    h = [f"// {GEN}", "// Bang chuoi man kiosk SAN - 3 ngon ngu. File UTF-8. \"\\n\" = xuong dong co chu dich.",
         "// Quy tac: dong to <= 18 ky tu, dong nho <= 32 (JA: 1 chu = 2) - max_len trong ui.tsv.",
         "// (Ten file la chuoi.h, KHONG dat strings.h: trung header chuan <strings.h> cua thu vien C.)",
         "#pragma once", "", "enum NgonNgu { NN_VI = 0, NN_EN = 1, NN_JA = 2, NN_SO = 3 };", "", "enum ChuoiId {"]
    h += [f"  {(i + ',').ljust(width + 1)}  // {ghi}" for i, _, ghi in KIOSK_IDS] + ["  S_SO", "};", "",
          "static const char *const CHUOI[S_SO][NN_SO] = {"]
    for i, key, _ in KIOSK_IDS:
        r = by_key.get(key) or sys.exit(f"ui.tsv thiếu khoá {key} (firmware kiosk dùng {i}, xem KIOSK_IDS)")
        h.append(f"  /* {i.ljust(width)} */ {{{', '.join(c_str(text(r, lang)) for lang in LANGS)}}},  // {key}")
    h += ["};", "", "// Chip chon ngon ngu: viet bang ten goc cua tung tieng, khong dich.",
          'static const char *const TEN_NGON_NGU[NN_SO] = {"VI", "EN", "日本語"};', ""]

    name = {(f["label"], f["lang"]): f["name"] for f in foods}
    m = [f"// {GEN}", '// Ten 30 mon VI / EN / JA tu i18n/foods.tsv. "" = chua co ban dich -> giao dien hien ten VI.', "#pragma once", "",
         "struct Mon {", "  const char *ma;  // label AI = ten file sticker /mon/<ma>.bin", "  const char *ten[3];", "};", "",
         "static const Mon MON[] = {"]
    for label in sorted({f["label"] for f in foods}):
        m.append(f"    {{{c_str(label)}, {{{', '.join(c_str(name.get((label, lang), '')) for lang in LANGS)}}}}},")
    m += ["};", "static const int SO_MON = sizeof(MON) / sizeof(MON[0]);", ""]
    return {KIOSK_CHUOI: "\n".join(h), KIOSK_MON: "\n".join(m)}


# ---------------- foods: file cho POST /admin/foods/import ----------------

def foods_files(foods, meta):
    by_label = {}
    for f in foods:
        if f["name"]:
            by_label.setdefault(f["label"], {})[f["lang"]] = {
                "name": f["name"], "description": f["description"] or None,
                "ingredients": [x.strip() for x in f["ingredients"].split(";") if x.strip()],
                "reviewed": f["reviewed"] == "1",
            }
    items = []
    for m in meta:
        items.append({
            "label": m["label"], "region": m["region"] or None, "vegetarian": m["vegetarian"] or None,
            "allergens": [a.strip() for a in m["allergens"].split(";") if a.strip()],
            "translations": by_label.get(m["label"], {}),
        })
    return {FOODS_JSON: json.dumps(items, ensure_ascii=False, indent=2) + "\n"}


# ---------------- kiểm tra ----------------

def check_plural(base, group, errors, warnings):
    """Số nhiều: vi, ja chỉ có other; en đủ one + other; ký hiệu giữ chỗ như dạng other tiếng Việt; không cho kiosk."""
    where = f"ui.tsv:{group[0]['_line']} {base}#"
    forms = {plural(r)[1]: r for r in group}
    for q in set(forms) - {"one", "other"}:
        errors.append(f"{where}{q}: dạng lạ (chỉ có one, other)")
    other = forms.get("other")
    if not other or not other["vi"]:
        errors.append(f"{where}other: thiếu vi")
        return
    if len({(r["file"], r["platforms"], r["android_attr"]) for r in group}) > 1:
        errors.append(f"{where}: các dạng phải cùng cột file, platforms, android_attr")
    if "kiosk" in other["platforms"].split(","):
        errors.append(f"{where}: kiosk không dùng số nhiều, viết câu tránh số ít / nhiều (vd \"5 s\")")
    ref = sorted(PLACEHOLDER.findall(other["vi"]))
    for lang in LANGS:
        have = tuple(q for q in ("one", "other") if q in forms and forms[q][lang])
        if have and have != PLURAL_FORMS[lang]:
            errors.append(f"{where}: {lang} cần đúng dạng {' + '.join(PLURAL_FORMS[lang])}, đang có {' + '.join(have)}")
        for q in have:
            s, max_len = forms[q][lang], forms[q]["max_len"]
            if sorted(PLACEHOLDER.findall(s)) != ref:
                errors.append(f"{where}{q}: ký hiệu giữ chỗ {lang} {PLACEHOLDER.findall(s)} khác vi {ref}")
            if max_len and width(s) > int(max_len):
                errors.append(f"{where}{q}: {lang} dài {width(s)} > max_len {max_len}: {s!r}")
    missing = [lang for lang in ("en", "ja") if not any(r[lang] for r in group)]
    if translatable(other) and missing:
        warnings.append(f"{where}: thiếu {', '.join(missing)} (đang lùi về vi)")


def check(rows, foods, meta, outputs):
    errors, warnings = [], []
    seen = {}
    allergen_codes = {r["key"][len("allergen_"):] for r in rows if r["key"].startswith("allergen_")}
    for r in rows:
        if not is_text(r):
            continue
        where = f"ui.tsv:{r['_line']} {r['key']}"
        if r["key"] in seen:
            errors.append(f"{where}: trùng key với dòng {seen[r['key']]}")
        seen[r["key"]] = r["_line"]
        if "kiosk" in r["platforms"].split(",") and any(POSITIONAL.search(r[lang]) for lang in LANGS):
            errors.append(f"{where}: chuỗi kiosk dùng %s, %d (printf của firmware), không dùng %1$s")
        if plural(r)[1]:
            continue  # số nhiều: kiểm cả nhóm ở check_plural
        if not r["vi"]:
            errors.append(f"{where}: thiếu vi")
            continue
        for lang in LANGS:
            if r["max_len"] and r[lang] and width(r[lang]) > int(r["max_len"]):
                errors.append(f"{where}: {lang} dài {width(r[lang])} > max_len {r['max_len']}: {r[lang]!r}")
            if lang != "vi" and r[lang] and sorted(PLACEHOLDER.findall(r[lang])) != sorted(PLACEHOLDER.findall(r["vi"])):
                errors.append(f"{where}: ký hiệu giữ chỗ {lang} {PLACEHOLDER.findall(r[lang])} khác vi {PLACEHOLDER.findall(r['vi'])}")
        if translatable(r):
            missing = [lang for lang in ("en", "ja") if not r[lang]]
            if missing:
                warnings.append(f"{where}: thiếu {', '.join(missing)} (đang lùi về vi)")
    for base, group in plural_groups(rows).items():
        if base in seen:
            errors.append(f"ui.tsv:{seen[base]} {base}: vừa là chuỗi thường vừa là số nhiều {base}#…")
        check_plural(base, group, errors, warnings)
    labels = {f["label"] for f in foods}
    for f in foods:
        if f["lang"] not in LANGS:
            errors.append(f"foods.tsv:{f['_line']}: lang lạ {f['lang']!r}")
    for label in labels:
        if not any(f["label"] == label and f["lang"] == "vi" and f["name"] for f in foods):
            errors.append(f"foods.tsv: món {label} thiếu tên vi")
    for m in meta:
        where = f"foods_meta.tsv:{m['_line']} {m['label']}"
        if m["label"] not in labels:
            errors.append(f"{where}: không có trong foods.tsv")
        if m["region"] not in REGIONS:
            errors.append(f"{where}: region {m['region']!r} không thuộc {sorted(REGIONS - {''})}")
        if m["vegetarian"] not in VEGETARIAN:
            errors.append(f"{where}: vegetarian {m['vegetarian']!r} không thuộc {sorted(VEGETARIAN - {''})}")
        bad = [a for a in m["allergens"].split(";") if a.strip() and a.strip() not in allergen_codes]
        if bad:
            errors.append(f"{where}: mã dị ứng lạ {bad} (có: {sorted(allergen_codes)})")
    if {m["label"] for m in meta} != labels:
        errors.append(f"foods_meta.tsv thiếu món: {sorted(labels - {m['label'] for m in meta})}")
    missing_food = sum(1 for f in foods if f["lang"] != "vi" and not f["name"])
    if missing_food:
        warnings.append(f"foods.tsv: {missing_food} dòng en/ja chưa có tên (đang lùi về vi)")
    unreviewed = sum(1 for r in rows if is_text(r) and translatable(r) and r["ja"] and r["ja_reviewed"] != "1")
    if unreviewed:
        warnings.append(f"ui.tsv: {unreviewed} chuỗi JA chưa duyệt (ja_reviewed=0)")

    # file sinh ra phải khớp TSV. File app chỉ kiểm khi đã áp (có dòng FILE SINH TỰ ĐỘNG): máy A tự áp lúc dùng bản dịch.
    for path, content in outputs.items():
        full = os.path.join(ROOT, path)
        old = open(full, encoding="utf-8").read() if os.path.exists(full) else None
        if path.startswith(APP_RES) and (old is None or GEN not in old):
            if "/values/" in path and old is not None and old != content.replace(GEN_XML, "", 1):
                warnings.append(f"{path}: chưa áp và khác ui.tsv (có chuỗi thêm/sửa trong app mà chưa đưa vào ui.tsv?)")
            continue
        if old != content:
            errors.append(f"{path}: cũ hơn i18n/*.tsv, chạy: python3 scripts/i18n_build.py")
    return errors, warnings


def main():
    # Console Windows mặc định cp1252: in "CẢNH BÁO" sẽ văng UnicodeEncodeError và thoát 1 dù không có lỗi.
    sys.stdout.reconfigure(encoding="utf-8")
    sys.stderr.reconfigure(encoding="utf-8")
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--targets", default="app,web,kiosk,foods")
    ap.add_argument("--root", help="ghi đầu ra dưới thư mục này thay cho repo")
    ap.add_argument("-v", "--verbose", action="store_true", help="in từng cảnh báo")
    args = ap.parse_args()

    rows, foods, meta = read_tsv("ui.tsv"), read_tsv("foods.tsv"), read_tsv("foods_meta.tsv")
    builders = {"app": lambda: app_files(rows), "web": lambda: web_files(rows),
                "kiosk": lambda: kiosk_files(rows, foods), "foods": lambda: foods_files(foods, meta)}
    targets = [t for t in args.targets.split(",") if t]
    unknown = set(targets) - set(builders)
    if unknown:
        sys.exit(f"--targets lạ: {sorted(unknown)} (có: {', '.join(builders)})")
    outputs = {}
    for t in targets:
        outputs.update(builders[t]())

    if args.check:
        errors, warnings = check(rows, foods, meta, outputs)
        for w in warnings if args.verbose else warnings[-2:]:
            print("CẢNH BÁO", w)
        if not args.verbose and len(warnings) > 2:
            print(f"... cộng {len(warnings) - 2} cảnh báo nữa (thêm -v để xem hết)")
        for e in errors:
            print("LỖI", e)
        print(f"i18n: {len(errors)} lỗi, {len(warnings)} cảnh báo")
        sys.exit(1 if errors else 0)

    base = args.root or ROOT
    for path, content in outputs.items():
        full = os.path.join(base, path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "w", encoding="utf-8", newline="\n") as f:
            f.write(content)
    print(f"đã sinh {len(outputs)} file vào {base}")


if __name__ == "__main__":
    main()
