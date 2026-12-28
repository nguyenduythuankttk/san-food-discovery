"""TRANG WEB DEMO: video ESP32 trực tiếp + kết quả nhận diện thật.

Chỉ dùng lại (import) các module có sẵn, không sửa file nào khác. Xóa file này là hết.
Web admin (trang "Camera nhận diện", Web/html/live/) đọc /video và /api/result của file này.
Đặt biến môi trường PBL4_DEVICE_KEY thì mỗi món đã chốt được gửi sang Go (reporter.py) để lưu DB.

Chạy:
  python demo_web.py --source http://<IP>:81/stream --open
  python demo_web.py --open                              # webcam laptop
  python demo_web.py --host 0.0.0.0                      # cho máy khác trong mạng LAN xem
Mở trình duyệt: http://127.0.0.1:8002  (Ctrl+C trong terminal để dừng). Cổng 8000 là web admin.
Không chạy cùng lúc với main.py (ESP32 chỉ phát luồng cho 1 bên).
"""
import argparse
import json
import threading
import time
import webbrowser
from http.server import BaseHTTPRequestHandler
from urllib.parse import urlparse

import cv2

import config
from classifier import make_classifier
from console import use_utf8_output
from decision import DecisionMaker
from http_util import bind_or_exit
from labels_map import to_dish_code
from preprocess import Preprocessor
from reporter import TOPK, Reporter
from stream_reader import LatestFrameReader

# Tên hiển thị có dấu cho 30 lớp của model
VI_NAMES = {
    "Banh beo": "Bánh bèo", "Banh bot loc": "Bánh bột lọc", "Banh can": "Bánh căn",
    "Banh canh": "Bánh canh", "Banh chung": "Bánh chưng", "Banh cuon": "Bánh cuốn",
    "Banh duc": "Bánh đúc", "Banh gio": "Bánh giò", "Banh khot": "Bánh khọt",
    "Banh mi": "Bánh mì", "Banh pia": "Bánh pía", "Banh tet": "Bánh tét",
    "Banh trang nuong": "Bánh tráng nướng", "Banh xeo": "Bánh xèo", "Bun bo Hue": "Bún bò Huế",
    "Bun dau mam tom": "Bún đậu mắm tôm", "Bun mam": "Bún mắm", "Bun rieu": "Bún riêu",
    "Bun thit nuong": "Bún thịt nướng", "Ca kho to": "Cá kho tộ", "Canh chua": "Canh chua",
    "Cao lau": "Cao lầu", "Chao long": "Cháo lòng", "Com tam": "Cơm tấm",
    "Goi cuon": "Gỏi cuốn", "Hu tieu": "Hủ tiếu", "Mi quang": "Mì Quảng",
    "Nem chua": "Nem chua", "Pho": "Phở", "Xoi xeo": "Xôi xéo",
}
TEN_THEO_MA = {to_dish_code(k): v for k, v in VI_NAMES.items()}  # classifier trả MÃ món ("pho"), không phải tên lớp gốc
LOST_AFTER_S = 5  # không có khung mới quá 5 giây -> báo mất tín hiệu


def dish(label, conf):
    code = to_dish_code(label)
    return {"code": code, "name": TEN_THEO_MA.get(code, code), "confidence": round(conf, 4)}  # món mới: hiện mã


class DemoApp:
    """Luồng nền: lấy khung mới nhất -> model -> logic chốt -> lưu trạng thái cho web đọc."""

    def __init__(self, source):
        self.source = source
        self.prep = Preprocessor(config.MODEL_DIR / "preprocess.json")
        self.clf = make_classifier()
        self.decider = self._bo_chot()
        self.reader = LatestFrameReader(source)
        self.reporter = Reporter()
        self.lock = threading.Lock()
        self.stop_event = threading.Event()
        self.state = {
            "status": "waiting", "current": None, "confirmed": None, "streak": 0, "top3": [],
            "history": [], "threshold": self.clf.threshold, "confirm_frames": config.CONFIRM_FRAMES,
            "source": str(source), "infer_ms": None, "report_to_go": bool(self.reporter.device_key),
        }
        self._jpg_lock = threading.Lock()
        self._jpg_id, self._jpg = 0, None

    def _bo_chot(self):
        """Đếm chốt lại từ đầu theo ngưỡng + các nhãn không phải món ăn của version model đang chạy."""
        return DecisionMaker(self.clf.threshold, config.CONFIRM_FRAMES, config.RESET_FRAMES, self.clf.not_dish)

    def start(self):
        self.reader.start()
        threading.Thread(target=self._loop, daemon=True).start()

    def stop(self):
        self.stop_event.set()
        self.reader.stop()

    def snapshot(self):
        with self.lock:
            return json.loads(json.dumps(self.state))

    def latest_jpeg(self):
        """JPEG của khung mới nhất, mã hóa 1 lần dùng chung cho mọi tab đang xem."""
        with self._jpg_lock:
            if self.reader._frame_id != self._jpg_id:  # chỉ đọc số thứ tự, không sửa stream_reader
                fid, frame = self.reader.read()
                ok, buf = cv2.imencode(".jpg", frame, [cv2.IMWRITE_JPEG_QUALITY, 85])
                if ok:
                    self._jpg_id, self._jpg = fid, buf.tobytes()
            return self._jpg_id, self._jpg

    def _loop(self):
        interval = 1.0 / config.INFER_FPS
        last_seen, seen_at, last_infer_id, last_infer = 0, time.monotonic(), 0, 0.0
        while not self.stop_event.is_set():
            fid, now = self.reader._frame_id, time.monotonic()
            if fid != last_seen:
                last_seen, seen_at = fid, now
            if fid == 0 or now - seen_at > LOST_AFTER_S:
                with self.lock:
                    self.state["status"] = "waiting" if fid == 0 else "lost"
                time.sleep(0.1)
                continue
            if fid == last_infer_id or now - last_infer < interval:
                time.sleep(0.02)
                continue
            last_infer_id, last_infer = fid, now
            _, frame = self.reader.read()
            if self.clf.dong_bo():  # admin đổi version trên web (server.py, process khác): đếm chốt lại theo ngưỡng mới
                self.decider = self._bo_chot()
                with self.lock:
                    self.state["threshold"] = self.clf.threshold
            t0 = time.perf_counter()
            top = self.clf.predict(self.prep(frame), topk=TOPK)  # top-5 để gửi Go; web vẫn chỉ hiện top-3
            infer_ms = (time.perf_counter() - t0) * 1000
            d = self.decider.update(top)
            if d.just_confirmed:
                # gửi đúng khung vừa chốt kèm kết quả (Go lưu đúng con số này), chạy ở luồng nền
                self.reporter.report(frame, top, d.streak, threshold=self.decider.threshold, model_version=self.clf.version)
            self._update_state(top, d, infer_ms)

    def _update_state(self, top, d, infer_ms):
        label, conf = top[0]
        mon = [dish(lb, c) for lb, c in top if lb not in self.decider.not_dish]  # nhóm không phải món ăn: không hiện như món
        with self.lock:
            s = self.state
            s["current"] = mon[0] if mon and label not in self.decider.not_dish else None
            s["top3"] = mon[:3]
            s["streak"] = d.streak
            s["infer_ms"] = round(infer_ms, 1)
            if d.just_confirmed:
                s["confirmed"] = {**dish(label, conf), "time": time.strftime("%H:%M:%S")}
                s["history"] = [s["confirmed"]] + s["history"][:7]
                print(f"[CHỐT] {s['confirmed']['name']} ({s['confirmed']['code']}) {conf:.1%}")
            elif d.confirmed is None:
                s["confirmed"] = None
            if d.confirmed:
                s["status"] = "confirmed"
            elif d.streak:
                s["status"] = "confirming"
            else:
                s["status"] = "none"


class Handler(BaseHTTPRequestHandler):
    app = None  # gán trong main()

    def log_message(self, *args):
        pass

    def do_GET(self):
        path = urlparse(self.path).path
        if path == "/":
            self._send(200, "text/html; charset=utf-8", PAGE.encode("utf-8"))
        elif path == "/api/result":
            body = json.dumps(self.app.snapshot(), ensure_ascii=False).encode("utf-8")
            self._send(200, "application/json; charset=utf-8", body)
        elif path == "/video":
            self._stream()
        else:
            self._send(404, "text/plain; charset=utf-8", b"not found")

    def _send(self, code, ctype, body):
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        # web admin (cổng 8000) đọc /api/result từ cổng khác; dữ liệu chỉ đọc, không có gì bí mật
        self.send_header("Access-Control-Allow-Origin", "*")
        self.end_headers()
        self.wfile.write(body)

    def _stream(self):
        # Phát lại video dạng MJPEG: nhiều tab cùng xem được, ESP32 vẫn chỉ có 1 người đọc
        self.send_response(200)
        self.send_header("Content-Type", "multipart/x-mixed-replace; boundary=frame")
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        last = 0
        try:
            while not self.app.stop_event.is_set():
                fid, jpg = self.app.latest_jpeg()
                if jpg is None or fid == last:
                    time.sleep(0.03)
                    continue
                last = fid
                head = f"--frame\r\nContent-Type: image/jpeg\r\nContent-Length: {len(jpg)}\r\n\r\n".encode()
                self.wfile.write(head + jpg + b"\r\n")
        except (BrokenPipeError, ConnectionResetError, ConnectionAbortedError):
            pass  # tab đã đóng


PAGE = r"""<!doctype html>
<html lang="vi">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Nhận diện món ăn · Demo</title>
<style>
  :root {
    --bg: #f4f1ea; --card: #ffffff; --ink: #1d1b16; --muted: #6b665c; --line: #e3ddd0;
    --ok: #1f7a4d; --ok-bg: #e2f3ea; --warn: #9a5b00; --warn-bg: #fdf0d8;
    --bad: #b3261e; --bad-bg: #fbe4e2; --idle-bg: #ece8df; --accent: #c2562c;
  }
  * { box-sizing: border-box; }
  body { margin: 0; background: var(--bg); color: var(--ink);
         font: 16px/1.45 "Segoe UI", system-ui, -apple-system, sans-serif; }
  header { display: flex; align-items: center; justify-content: space-between; gap: 12px;
           padding: 16px 24px; border-bottom: 1px solid var(--line); background: var(--card); }
  header h1 { margin: 0; font-size: 20px; }
  header .src { color: var(--muted); font-size: 13px; overflow-wrap: anywhere; }
  main { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(300px, 1fr); gap: 20px;
         padding: 20px 24px; max-width: 1400px; margin: 0 auto; }
  .card { background: var(--card); border: 1px solid var(--line); border-radius: 14px; padding: 18px; }
  .video-wrap { position: relative; display: block; width: 100%; background: #111; border-radius: 10px;
                overflow: hidden; }
  .video-wrap img { display: block; width: 100%; height: auto; min-height: 200px; }
  .guide { position: absolute; top: 50%; left: 50%; height: 87.5%; aspect-ratio: 1 / 1;
           transform: translate(-50%, -50%); border: 2px dashed rgba(255,255,255,.75); border-radius: 8px;
           pointer-events: none; }
  .hint { margin: 10px 0 0; color: var(--muted); font-size: 14px; }
  .badge { display: inline-block; padding: 4px 12px; border-radius: 999px; font-weight: 600; font-size: 14px;
           background: var(--idle-bg); color: var(--muted); }
  .badge.ok { background: var(--ok-bg); color: var(--ok); }
  .badge.warn { background: var(--warn-bg); color: var(--warn); }
  .badge.bad { background: var(--bad-bg); color: var(--bad); }
  .dish { margin: 14px 0 2px; font-size: 40px; line-height: 1.15; font-weight: 700; }
  .dish.dim { color: var(--muted); font-weight: 600; }
  .code { color: var(--muted); font-family: Consolas, monospace; font-size: 13px; min-height: 18px; }
  .conf-row { display: flex; align-items: baseline; justify-content: space-between; margin-top: 16px; }
  .conf-row strong { font-size: 28px; }
  .bar { position: relative; height: 10px; background: var(--idle-bg); border-radius: 999px; margin-top: 6px; }
  .bar > span { display: block; height: 100%; border-radius: 999px; background: var(--accent);
                transition: width .25s; }
  .bar .th { position: absolute; top: -4px; bottom: -4px; width: 2px; background: var(--ink); opacity: .5; }
  .dots { display: flex; gap: 6px; margin-top: 14px; }
  .dots i { width: 14px; height: 14px; border-radius: 50%; background: var(--idle-bg); }
  .dots i.on { background: var(--warn); }
  .dots.done i { background: var(--ok); }
  h3 { margin: 22px 0 8px; font-size: 15px; color: var(--muted); font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 0; }
  .top li { display: grid; grid-template-columns: 1fr auto; gap: 2px 10px; margin-bottom: 10px; }
  .top li .bar { grid-column: 1 / -1; height: 6px; margin: 0; }
  .hist li { display: flex; justify-content: space-between; padding: 7px 0; border-top: 1px solid var(--line); }
  .hist li span:last-child { color: var(--muted); font-size: 14px; }
  .empty { color: var(--muted); font-size: 14px; }
  footer { color: var(--muted); font-size: 13px; text-align: center; padding: 0 24px 24px; }
  @media (max-width: 860px) {
    main { grid-template-columns: 1fr; padding: 16px; }
    header { padding: 14px 16px; flex-wrap: wrap; }
    .dish { font-size: 32px; }
  }
</style>
</head>
<body>
<header>
  <h1>Nhận diện món ăn · Demo ESP32-CAM</h1>
  <span class="src" id="src"></span>
</header>
<main>
  <section class="card">
    <div class="video-wrap">
      <img id="video" src="/video" alt="Video trực tiếp từ camera">
      <div class="guide"></div>
    </div>
    <p class="hint">Đặt món vào trong khung vuông nét đứt, model chỉ nhìn phần này.</p>
  </section>
  <section class="card" aria-live="polite">
    <span class="badge" id="badge">Đang chờ camera…</span>
    <div class="dish dim" id="dish">—</div>
    <div class="code" id="code"></div>
    <div class="conf-row"><span>Độ tin cậy</span><strong id="conf">—</strong></div>
    <div class="bar"><span id="confbar" style="width:0%"></span><i class="th" id="th"></i></div>
    <div class="dots" id="dots"></div>
    <h3>Top 3 khung hiện tại</h3>
    <ul class="top" id="top"><li class="empty">Chưa có dữ liệu</li></ul>
    <h3>Món đã chốt</h3>
    <ul class="hist" id="hist"><li class="empty">Chưa chốt món nào</li></ul>
  </section>
</main>
<footer id="foot"></footer>
<script>
const $ = (id) => document.getElementById(id);
const pct = (x) => (x * 100).toFixed(1) + '%';
const STATUS = {
  waiting: ['Đang chờ camera…', ''], lost: ['Mất tín hiệu camera', 'bad'],
  none: ['Chưa nhận diện được', ''], confirming: ['Đang xác nhận', 'warn'], confirmed: ['Đã chốt món', 'ok'],
};

function item(text, right) {
  const li = document.createElement('li');
  const a = document.createElement('span'); a.textContent = text;
  const b = document.createElement('span'); b.textContent = right;
  li.append(a, b);
  return li;
}

function render(s) {
  const [label, cls] = STATUS[s.status] || STATUS.waiting;
  $('badge').textContent = s.status === 'confirming' ? `${label} ${s.streak}/${s.confirm_frames}` : label;
  $('badge').className = 'badge ' + cls;

  const shown = s.status === 'confirmed' ? s.confirmed : s.status === 'confirming' ? s.current : null;
  $('dish').textContent = shown ? shown.name : (s.status === 'none' ? 'Không phải món ăn / chưa rõ' : '—');
  $('dish').className = 'dish' + (s.status === 'confirmed' ? '' : ' dim');
  $('code').textContent = shown ? shown.code : '';
  $('conf').textContent = shown ? pct(shown.confidence) : '—';
  $('confbar').style.width = shown ? pct(shown.confidence) : '0%';
  $('th').style.left = pct(s.threshold);

  const dots = $('dots');
  dots.replaceChildren(...Array.from({ length: s.confirm_frames }, (_, i) => {
    const d = document.createElement('i');
    if (s.status === 'confirming' && i < s.streak) d.className = 'on';
    return d;
  }));
  dots.className = 'dots' + (s.status === 'confirmed' ? ' done' : '');

  const top = $('top');
  if (s.top3.length) {
    top.replaceChildren(...s.top3.map((t) => {
      const li = item(t.name, pct(t.confidence));
      const bar = document.createElement('div'); bar.className = 'bar';
      const fill = document.createElement('span'); fill.style.width = pct(t.confidence);
      bar.append(fill); li.append(bar);
      return li;
    }));
  }
  const hist = $('hist');
  if (s.history.length) hist.replaceChildren(...s.history.map((h) => item(h.name, `${pct(h.confidence)} · ${h.time}`)));

  $('src').textContent = 'Nguồn: ' + s.source;
  $('foot').textContent = `Ngưỡng ${pct(s.threshold)} · chốt sau ${s.confirm_frames} lần đoán liên tiếp · ResNet-50 (30 món)`
    + (s.infer_ms ? ` · ${s.infer_ms} ms/khung` : '');
}

async function tick() {
  try {
    const r = await fetch('/api/result', { cache: 'no-store' });
    render(await r.json());
  } catch (e) {
    $('badge').textContent = 'Mất kết nối tới demo_web.py'; $('badge').className = 'badge bad';
  }
  setTimeout(tick, 300);
}

// Video bị ngắt (demo_web.py khởi động lại...) -> tự nối lại sau 2 giây
$('video').addEventListener('error', () => setTimeout(() => { $('video').src = '/video?t=' + Date.now(); }, 2000));
tick();
</script>
</body>
</html>
"""


def main():
    use_utf8_output()  # chuyển hướng log ra file thì print tiếng Việt không làm dừng luồng nhận diện
    ap = argparse.ArgumentParser(description="Trang web demo tạm: video + kết quả nhận diện thật")
    ap.add_argument("--source", default=config.SOURCE, help="0 = webcam laptop, hoặc http://<IP>:81/stream")
    ap.add_argument("--host", default="127.0.0.1", help="0.0.0.0 = cho máy khác trong mạng LAN xem")
    ap.add_argument("--port", type=int, default=8002)
    ap.add_argument("--open", action="store_true", help="tự mở trình duyệt")
    args = ap.parse_args()
    # mở cổng trước khi mở camera: cổng bị trùng thì báo lỗi ngay, không giữ webcam / luồng ESP32
    server = bind_or_exit(args.host, args.port, Handler, "demo_web.py")

    source = int(args.source) if args.source.isdigit() else args.source
    app = DemoApp(source)
    app.start()
    Handler.app = app
    url = f"http://127.0.0.1:{args.port}"
    print(f"Demo web: {url}  (Ctrl+C để dừng)")
    if args.open:
        threading.Timer(1.0, lambda: webbrowser.open(url)).start()
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        app.stop()
        server.server_close()


if __name__ == "__main__":
    main()
