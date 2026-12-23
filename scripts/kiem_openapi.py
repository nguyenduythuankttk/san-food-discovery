"""Kiểm docs/openapi.yaml khớp các route server Go đăng ký (N11). Không chạy server, chỉ đọc mã nguồn.

  python scripts/kiem_openapi.py            so route trong code với openapi.yaml; thiếu / thừa -> mã thoát 1 (CI)
  python scripts/kiem_openapi.py --list     in danh sách route đọc được từ code (METHOD path)

Cách đọc route (Gin): bắt đầu từ Register() trong Server/routes/routes.go, theo các lời gọi registerX(api, admin, ...),
cộng dồn tiền tố của X := Y.Group("/p", ...), lấy X.GET/POST/PUT/PATCH/DELETE("/p", ...). Hiểu thêm 2 mẫu đang có:
vòng `for _, target := range []struct{...}{{"/stores", ...}, ...}` dùng `target.path`, và `replies.Register(g)`
(route lấy từ Replies.Register trong Server/internal/post/replies.go). Gặp mẫu lạ (Group / route không phải chuỗi cố định)
thì báo lỗi thay vì đoán, để người thêm route biết cập nhật script.

Tham số đường dẫn Gin `:id` tương ứng `{id}` trong OpenAPI.
"""
import argparse
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ROUTES = os.path.join(ROOT, "Server", "routes")
REPLIES = os.path.join(ROOT, "Server", "internal", "post", "replies.go")
SPEC = os.path.join(ROOT, "docs", "openapi.yaml")
METHODS = ("GET", "POST", "PUT", "PATCH", "DELETE")

FUNC = re.compile(r"^func (?:\([^)]*\) )?(\w+)\(([^)]*)\)[^{]*\{\s*$")
GROUP = re.compile(r"^\s*(\w+)\s*:?=\s*(\w+)\.Group\((\"[^\"]*\"|\w+\.\w+)")
ROUTE = re.compile(r"^\s*(\w+)\.(GET|POST|PUT|PATCH|DELETE)\((\"[^\"]*\"|[^,)]+)")
CALL = re.compile(r"^\s*(?:\w+ := )?(register\w+)\(([^)]*)\)")
REPLY = re.compile(r"^\s*\w+\.Register\((\w+)\.Group\(\"([^\"]*)\"")
LOOP = re.compile(r"^\s*for _, (\w+) := range \[\]struct")
LOOP_ITEM = re.compile(r"^\s*\{\s*\"([^\"]*)\"")
STATIC = re.compile(r"^\s*(\w+)\.Static\(\"([^\"]*)\"")


class Loi(Exception):
    pass


def read(path):
    with open(path, encoding="utf-8") as f:
        return f.read().splitlines()


def functions(lines, fname):
    """Tên hàm -> (danh sách tham số, các dòng thân hàm). Hàm Go trong repo đóng bằng dòng '}' ở cột 0."""
    out, i = {}, 0
    while i < len(lines):
        m = FUNC.match(lines[i])
        if m:
            name, params = m.group(1), m.group(2)
            body, i = [], i + 1
            while i < len(lines) and lines[i] != "}":
                body.append(lines[i])
                i += 1
            out[name] = (param_names(params), body, fname)
        i += 1
    return out


def param_names(params):
    """'api, admin *gin.RouterGroup, db *gorm.DB' -> [('api','*gin.RouterGroup'), ('admin','*gin.RouterGroup'), ('db','*gorm.DB')]"""
    names, out = [], []
    for part in [p.strip() for p in params.split(",") if p.strip()]:
        bits = part.split()
        names.append(bits[0])
        if len(bits) > 1:
            out += [(n, bits[1]) for n in names]
            names = []
    return out + [(n, "") for n in names]


def replies_routes():
    lines = read(REPLIES)
    body = functions(lines, "replies.go").get("Register")
    if not body:
        raise Loi("không thấy func (h *Replies) Register trong Server/internal/post/replies.go")
    out = []
    for line in body[1]:
        m = ROUTE.match(line)
        if m:
            out.append((m.group(2), literal(m.group(3), "replies.go", line)))
    return out


def literal(tok, where, line):
    tok = tok.strip()
    if not (tok.startswith('"') and tok.endswith('"')):
        raise Loi(f"{where}: đường dẫn không phải chuỗi cố định, script chưa hiểu: {line.strip()}")
    return tok[1:-1]


def walk(funcs, name, prefixes, routes, replies, stack=()):
    if name not in funcs:
        raise Loi(f"không thấy hàm {name} trong Server/routes/")
    if name in stack:
        raise Loi(f"gọi vòng {' -> '.join(stack + (name,))}")
    params, body, fname = funcs[name]
    pre = dict(prefixes)
    run(funcs, body, fname, pre, routes, replies, stack + (name,), {})


def run(funcs, body, fname, pre, routes, replies, stack, loopvars):
    i = 0
    while i < len(body):
        line = body[i]
        code = line.split("//", 1)[0]
        m = LOOP.match(code)
        if m:
            var = m.group(1)
            # đọc các phần tử {"...", ...} tới dòng "} {" mở thân vòng lặp
            items, i = [], i + 1
            while i < len(body) and not body[i].strip().startswith("} {"):
                im = LOOP_ITEM.match(body[i])
                if im:
                    items.append(im.group(1))
                i += 1
            depth, inner, i = 1, [], i + 1
            while i < len(body):
                depth += body[i].count("{") - body[i].count("}")
                if depth <= 0:
                    break
                inner.append(body[i])
                i += 1
            if not items:
                raise Loi(f"{fname}: vòng lặp {var} không đọc được danh sách đường dẫn")
            for item in items:
                run(funcs, inner, fname, dict(pre), routes, replies, stack, {**loopvars, f"{var}.path": item})
            i += 1
            continue
        m = GROUP.match(code)
        if m:
            new, parent, tok = m.groups()
            if parent not in pre:
                raise Loi(f"{fname}: Group trên biến lạ {parent!r}: {line.strip()}")
            path = loopvars.get(tok) if tok in loopvars else literal(tok, fname, line)
            pre[new] = pre[parent] + path
        m = ROUTE.match(code)
        if m:
            var, method, tok = m.groups()
            if var in pre:
                path = loopvars.get(tok.strip()) if tok.strip() in loopvars else literal(tok, fname, line)
                routes.add((method, pre[var] + path))
            elif var not in ("h",):
                raise Loi(f"{fname}: route trên biến lạ {var!r}: {line.strip()}")
        m = REPLY.match(code)
        if m:
            var, sub = m.groups()
            for method, path in replies:
                routes.add((method, pre[var] + sub + path))
        m = STATIC.match(code)
        if m and m.group(1) in pre:
            routes.add(("STATIC", pre[m.group(1)] + m.group(2)))
        m = CALL.match(code)
        if m:
            callee, args = m.group(1), [a.strip() for a in m.group(2).split(",")]
            if callee in funcs:
                cparams = funcs[callee][0]
                sub = {}
                for (pname, ptype), arg in zip(cparams, args):
                    if ptype.endswith("gin.RouterGroup") or ptype.endswith("gin.Engine"):
                        if arg not in pre:
                            raise Loi(f"{fname}: gọi {callee} với nhóm lạ {arg!r}")
                        sub[pname] = pre[arg]
                walk(funcs, callee, sub, routes, replies, stack)
        i += 1


def code_routes():
    funcs = {}
    for f in sorted(os.listdir(ROUTES)):
        if f.endswith(".go") and not f.endswith("_test.go"):
            funcs.update(functions(read(os.path.join(ROUTES, f)), f))
    if "Register" not in funcs:
        raise Loi("không thấy func Register trong Server/routes/")
    routes = set()
    params = funcs["Register"][0]
    engine = [n for n, t in params if t.endswith("gin.Engine")]
    walk(funcs, "Register", {engine[0]: ""}, routes, replies_routes())
    return routes


def to_openapi(path):
    return re.sub(r":(\w+)", r"{\1}", path)


def spec_routes(path=SPEC):
    """Đọc khối paths: của openapi.yaml (thụt 2 dấu cách cho đường dẫn, 4 cho phương thức). Không cần PyYAML."""
    out, cur, in_paths = set(), None, False
    for raw in read(path):
        line = raw.rstrip()
        if not line or line.lstrip().startswith("#"):
            continue
        if not line.startswith(" "):
            in_paths = line.startswith("paths:")
            continue
        if not in_paths:
            continue
        m = re.match(r"^  (['\"]?)(/[^'\":]*)\1:\s*$", line)
        if m:
            cur = m.group(2)
            continue
        m = re.match(r"^    (get|post|put|patch|delete):\s*$", line)
        if m and cur:
            out.add((m.group(1).upper(), cur))
    return out


def deep_check(path):
    """Có PyYAML (CI cài) thì đọc hẳn file: YAML hợp lệ, $ref có đích, tham số {x} trên đường dẫn có khai báo, mỗi route có mã thành công."""
    try:
        import yaml
    except ImportError:
        return None
    with open(path, encoding="utf-8") as f:
        spec = yaml.safe_load(f)
    errors = []
    comp = spec.get("components", {})

    def refs(node):
        if isinstance(node, dict):
            for k, v in node.items():
                if k == "$ref" and isinstance(v, str):
                    yield v
                else:
                    yield from refs(v)
        elif isinstance(node, list):
            for v in node:
                yield from refs(v)

    for r in set(refs(spec)):
        parts = r.split("/")
        if len(parts) != 4 or parts[0] != "#" or parts[3] not in comp.get(parts[2], {}):
            errors.append(f"$ref không có đích: {r}")
    for p, item in (spec.get("paths") or {}).items():
        names = set(re.findall(r"{(\w+)}", p))
        for m, o in item.items():
            declared = {x.get("name") for x in o.get("parameters", []) if x.get("in") == "path"}
            if declared != names:
                errors.append(f"{m.upper()} {p}: tham số đường dẫn khai báo {sorted(declared)}, cần {sorted(names)}")
            if not any(str(c)[:1] in "23" for c in o.get("responses", {})):
                errors.append(f"{m.upper()} {p}: không có mã thành công (2xx / 3xx)")
    return errors


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--list", action="store_true", help="in route đọc được từ code")
    ap.add_argument("--spec", default=SPEC)
    a = ap.parse_args()
    try:
        routes = code_routes()
    except Loi as e:
        print(f"LỖI đọc route: {e}")
        return 1
    api = {(m, to_openapi(p)) for m, p in routes if m != "STATIC"}
    if a.list:
        for m, p in sorted(api, key=lambda r: (r[1], METHODS.index(r[0]))):
            print(f"{m:6} {p}")
        print(f"{len(api)} route" + "".join(f" (+ thư mục tĩnh {p})" for m, p in routes if m == "STATIC"))
        return 0
    if not os.path.exists(a.spec):
        print(f"LỖI: không có {os.path.relpath(a.spec, ROOT)}")
        return 1
    spec = spec_routes(a.spec)
    missing = sorted(api - spec, key=lambda r: r[1])
    extra = sorted(spec - api, key=lambda r: r[1])
    for m, p in missing:
        print(f"THIẾU trong openapi.yaml: {m} {p}")
    for m, p in extra:
        print(f"THỪA trong openapi.yaml (code không có): {m} {p}")
    print(f"openapi: {len(api)} route trong code, {len(spec)} trong tài liệu, thiếu {len(missing)}, thừa {len(extra)}")
    try:
        deep = deep_check(a.spec)
    except Exception as e:  # YAML hỏng
        deep = [f"đọc YAML lỗi: {e}"]
    if deep is None:
        print("(không có PyYAML: bỏ qua kiểm sâu $ref / tham số; CI có cài)")
        deep = []
    for e in deep:
        print(f"LỖI tài liệu: {e}")
    return 1 if missing or extra or deep else 0


if __name__ == "__main__":
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    sys.exit(main())
