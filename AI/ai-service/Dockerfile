FROM python:3.12-slim@sha256:d348349087e79cfc52b4a3eda389c62ff9cee8f71f01cafb9e0f4e3e7eb70c14
WORKDIR /app
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
COPY requirements-headless.txt .
RUN pip install --no-cache-dir --require-hashes -r requirements-headless.txt
# cần model/food30.onnx (không có trên GitHub, chưa có bản Release: xin người phụ trách AI) trong thư mục này trước khi build;
# train thêm món cần thêm model/backbone.onnx + model/head.npz (AI/tools/tach_model.py, hoặc xin người phụ trách AI).
# Thiếu 2 file này thì service vẫn chạy như cũ, chỉ không train / đổi version được.
COPY . .
# /data = named volume ai_data (docker-compose.yml): tạo sẵn (cả /data/base) và giao cho nobody để volume mới lấy đúng
# quyền ghi. Volume mới chép nội dung này lúc tạo container nên có ngay /data/base cho "docker compose cp"
# base_features.npz, không phải đợi service nạp model xong. Lần đầu volume trống -> service tự tạo v1 từ model/ trong image.
RUN mkdir -p /data/base && chown -R nobody /data
ENV AI_DATA_DIR=/data
USER nobody
EXPOSE 8001
# trong container phải nghe mọi card mạng thì container Go mới gọi được; khoá AI_INTERNAL_KEY lấy từ docker-compose.yml
CMD ["python", "server.py", "--host", "0.0.0.0"]
