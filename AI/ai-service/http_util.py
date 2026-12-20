"""HTTP server dùng chung cho server.py và demo_web.py: báo lỗi ngay khi cổng đã có chương trình khác nghe.

Vì sao cần: ThreadingHTTPServer bật SO_REUSEADDR. Trên Windows cờ này cho 2 chương trình cùng nghe 1 cổng
mà không báo lỗi, request rơi vào chương trình chạy trước (đã gặp: 2 bản demo_web.py cùng ở cổng 8002,
web đọc nhầm bản cũ đang mất tín hiệu ESP32).
"""
import errno
import os
import socket
import sys
import threading
from http.server import ThreadingHTTPServer


class ExclusiveHTTPServer(ThreadingHTTPServer):
    request_queue_size = 16
    max_workers = 32
    connection_timeout = 10

    def __init__(self, *args, **kwargs):
        self._slots = threading.BoundedSemaphore(self.max_workers)
        super().__init__(*args, **kwargs)

    def get_request(self):
        request, address = super().get_request()
        request.settimeout(self.connection_timeout)
        return request, address

    def process_request(self, request, client_address):
        if not self._slots.acquire(blocking=False):
            try:
                request.sendall(b"HTTP/1.0 503 Service Unavailable\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
            finally:
                self.shutdown_request(request)
            return
        try:
            super().process_request(request, client_address)
        except Exception:
            self._slots.release()
            raise

    def process_request_thread(self, request, client_address):
        try:
            super().process_request_thread(request, client_address)
        finally:
            self._slots.release()

    if os.name == "nt":
        allow_reuse_address = False

        def server_bind(self):
            # giữ cổng độc quyền: có chương trình nghe trước thì bind lỗi, chương trình chạy sau cũng không chen vào được
            self.socket.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE, 1)
            super().server_bind()


def bind_or_exit(host, port, handler, name):
    """Mở cổng; cổng đang bị dùng thì in hướng dẫn rồi thoát (gọi trước khi nạp model / mở camera)."""
    try:
        return ExclusiveHTTPServer((host, port), handler)
    except OSError as e:
        if e.errno not in (errno.EADDRINUSE, errno.EACCES) and getattr(e, "winerror", None) not in (10048, 10013):
            raise
        sys.exit(f"Cổng {port} đang có chương trình khác dùng (có thể là {name} chạy từ trước, "
                 f"ví dụ trong cửa sổ 'PBL4 ...'). Tắt chương trình đó (Ctrl+C) rồi chạy lại.\n"
                 f"Xem chương trình nào giữ cổng: netstat -ano | findstr :{port}")
