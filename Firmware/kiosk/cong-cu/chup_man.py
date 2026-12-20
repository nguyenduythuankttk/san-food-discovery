"""Chup man kiosk qua Serial (lenh p trong kiosk_ui) va luu PNG.

Giao thuc (phan_cung.cpp): "\\nSNAP <ten> <w> <h> <stride> <so_byte> <crc32>\\n" + RGB565 little-endian + "\\nENDSNAP\\n".
115200 baud: ~14 giay / anh 320x240.

Chay:
  python -I chup_man.py COM6                 # du 8 man x 3 ngon ngu = 24 anh -> ../chup/<man>-<nn>.png
  python -I chup_man.py COM6 --chi "1 2" --nn v   # chi chup man 1, 2 bang tieng Viet
"""
import argparse, binascii, os, sys, time
import serial
from PIL import Image

GOC = os.path.dirname(os.path.abspath(__file__))
RA = os.path.join(GOC, "..", "chup")
TEN_MAN = ["khoi-dong", "cho-trong", "cho-co-mon", "dang-quet", "ket-qua", "chua-ro", "mat-ket-noi", "ma-qr"]
# cho them sau khi man hien (giay): Khoi dong chup luc thanh dang chay; Dang quet chup luc 3 cham / so 5 (giong mockup)
CHO_THEM = {0: 0.6, 3: 3.6}


class Cong:
    def __init__(self, port):
        s = serial.Serial()
        s.port, s.baudrate, s.timeout = port, 115200, 0.05
        s.dtr = False; s.rts = False  # khong reset bo
        s.open()
        self.s, self.buf = s, b""

    def doc_them(self, giay=0.05):
        d = self.s.read(65536)
        self.buf += d
        return d

    def gui(self, c):
        self.buf = b""
        self.s.write(c.encode())

    def doi_dong(self, tien_to, giay=6):
        het = time.time() + giay
        while time.time() < het:
            self.doc_them()
            i = self.buf.find(tien_to)
            if i >= 0:
                j = self.buf.find(b"\n", i)
                if j >= 0:
                    dong = self.buf[i:j].decode("utf-8", "replace").strip()
                    self.buf = self.buf[j + 1:]
                    return dong
        return None

    def chup(self, giay=40):
        self.gui("p")
        het = time.time() + giay
        while time.time() < het:
            self.doc_them()
            i = self.buf.find(b"\nSNAP ")
            if i >= 0:
                j = self.buf.find(b"\n", i + 1)
                if j < 0:
                    continue
                _, ten, w, h, stride, n, crc = self.buf[i + 1:j].decode().split()
                w, h, stride, n = int(w), int(h), int(stride), int(n)
                data = self.buf[j + 1:]
                while len(data) < n and time.time() < het:
                    data += self.s.read(n - len(data))
                data = data[:n]
                if len(data) < n:
                    raise RuntimeError(f"thieu du lieu {len(data)}/{n}")
                if f"{binascii.crc32(data) & 0xFFFFFFFF:08x}" != crc:
                    raise RuntimeError("sai CRC")
                self.buf = b""
                return ten, w, h, stride, data
            if b"SNAPLOI" in self.buf:
                raise RuntimeError("bo bao SNAPLOI (het bo nho)")
        raise RuntimeError("het gio cho anh")


def luu_png(ten, w, h, stride, data):
    im = Image.new("RGB", (w, h))
    px = im.load()
    for y in range(h):
        r0 = y * stride
        for x in range(w):
            v = data[r0 + 2 * x] | (data[r0 + 2 * x + 1] << 8)
            px[x, y] = (((v >> 11) & 0x1F) * 255 // 31, ((v >> 5) & 0x3F) * 255 // 63, (v & 0x1F) * 255 // 31)
    os.makedirs(RA, exist_ok=True)
    p = os.path.join(RA, f"{ten}.png")
    im.save(p)
    return p


def main():
    sys.stdout.reconfigure(encoding="utf-8")
    ap = argparse.ArgumentParser()
    ap.add_argument("port")
    ap.add_argument("--chi", default="0 1 2 3 4 5 6 7", help="cac man can chup (so 0-7)")
    ap.add_argument("--nn", default="v e j", help="ngon ngu: v e j")
    a = ap.parse_args()
    c = Cong(a.port)
    c.gui("K")  # co ket qua gia: luon bun bo Hue -> man Cho (co mon) / Ket qua co du lieu
    c.doi_dong(b"MAN ket-qua", 5)
    time.sleep(0.5)
    for nn in a.nn.split():
        c.gui(nn)
        print(c.doi_dong(b"NGON NGU", 3))
        for m in [int(x) for x in a.chi.split()]:
            c.gui("1" if m == 0 else "0") if m in (0, 1) else None  # dam bao man thay doi de co dong MAN
            if m in (0, 1):
                c.doi_dong(b"MAN ", 5)
                time.sleep(0.5)
            c.gui(str(m))
            dong = c.doi_dong(f"MAN {TEN_MAN[m]}".encode(), 6)
            if not dong:
                print(f"!! khong thay dong 'MAN {TEN_MAN[m]}'"); continue
            time.sleep(CHO_THEM.get(m, 0.3))
            t = time.time()
            ten, w, h, stride, data = c.chup()
            print(f"  {ten}: {w}x{h} -> {luu_png(ten, w, h, stride, data)} ({time.time() - t:.1f} s)")
    c.gui("1")


if __name__ == "__main__":
    main()
