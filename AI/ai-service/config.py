"""Cấu hình AI service. Chỉnh thông số ở đây, không sửa trong code."""
import os
from pathlib import Path

# onnxruntime từ bản 1.31 mặc định gửi số liệu sử dụng về Microsoft. Chỉ tắt được trước khi nó khởi động (Privacy.md của nó).
os.environ["ORT_DISABLE_TELEMETRY"] = "1"

BASE_DIR = Path(__file__).resolve().parent
MODEL_DIR = BASE_DIR / "model"
# Dữ liệu train thêm món: models/ (version), samples/ (ảnh), base/ (đặc trưng 30 món gốc), jobs/ (lượt train).
# Máy Wang (không Docker): AI/ai-service/data/ (không commit). Docker: named volume gắn vào /data, đặt AI_DATA_DIR=/data.
AI_DATA_DIR = Path(os.environ.get("AI_DATA_DIR") or BASE_DIR / "data")

# Nguồn video: "0" = webcam laptop; ESP32-CAM: "http://<IP>:81/stream"
SOURCE = "0"

# Logic chốt (chỉnh lại sau khi thử thật)
# Ngưỡng DỰ PHÒNG: từ M2 mỗi version model có ngưỡng riêng trong metrics.json (v1 = 0.6), service dùng ngưỡng đó.
CONF_THRESHOLD = 0.6   # confidence dưới mức này = "không nhận diện được"
CONFIRM_FRAMES = 5     # cùng 1 món vượt ngưỡng bao nhiêu lần đoán liên tiếp thì chốt
RESET_FRAMES = 5       # dưới ngưỡng bao nhiêu lần liên tiếp thì coi như món đã được nhấc ra
INFER_FPS = 4          # số lần chạy model mỗi giây

# ===== Train thêm món (số khởi điểm, CHƯA chốt: chỉnh sau thí nghiệm E1, E2) =====
# Bảng ngưỡng mỗi version (nguong.py): chọn ngưỡng NHỎ NHẤT mà phần ảnh được giữ lại đúng >= NGUONG_MUC_TIEU,
# kẹp trong [NGUONG_MIN, NGUONG_MAX]. Tính trên val.
# Mục tiêu = mức của v1 (Wang chốt 26/11): v1 ở ngưỡng 0,6 trên val giữ lại đúng 94,906% (2.081 / 2.515 ảnh được giữ).
# Làm tròn XUỐNG 0.949 để chính bảng của v1 vẫn chọn 0,6 (0.9491 > 0.94906 sẽ đẩy v1 lên 0,65).
NGUONG_MUC_TIEU = 0.949
NGUONG_MIN, NGUONG_MAX = 0.4, 0.9
NGUONG_BUOC = [round(0.30 + 0.05 * i, 2) for i in range(14)]  # 0.30, 0.35 ... 0.95

# Kho ảnh huấn luyện (sample_store.py)
ANH_CANH_NGAN = 320     # thu cạnh ngắn về 320px: 40/40 ảnh scan thật giữ nguyên top-1 (kế hoạch 23/11 mục 3.2)
ANH_JPEG_Q = 90
GAN_TRUNG_COSINE = 0.98  # đặc trưng giống ảnh đã có hơn mức này = gần trùng, bỏ
VIDEO_KHUNG_MOI_GIAY = 3
MIN_ANH, MIN_NHOM = 100, 5        # món "đủ để train"
MIN_VAL = MIN_TEST = 20           # ảnh tối thiểu của tập val / test món mới (mỗi tập >= 1 nhóm riêng)
MIN_NHOM_TRAIN = 3

# Cổng kiểm định (danh_gia.py)
G1_GIAM_TOI_DA = 1.5    # điểm %: top-1 val 30 món gốc giảm tối đa so với version đang chạy
# điểm %: top-1 val TỪNG món cũ giảm tối đa. Nới 5 -> 10 (Wang chốt 27/11): cách A không học lại "mắt nhìn", món mới giống
# 1 món cũ (tàu hũ / bánh đúc: lượt 27/11 bánh đúc 70% -> 61%) thì món cũ đó tụt vài ảnh; chưa kịp làm cách B / C.
# Đổi lại món cũ giống món mới có thể bị nhận nhầm nhiều hơn; G1 (30 món gốc tổng) vẫn chặn ở 1,5 điểm.
G2_GIAM_TOI_DA = 10.0
G3_TOP1_TOI_THIEU = 0.80  # top-1 val từng món mới, trên >= MIN_VAL ảnh
G4_ACC_KEPT_TOI_THIEU = 0.93
G4_COVERAGE_TOI_THIEU = 0.75

# Tăng cường dữ liệu (tang_cuong.py): mỗi ảnh món mới sinh thêm ngần này bản lúc thêm vào kho (0 = tắt)
SO_BAN_TANG_CUONG = 5
TRAIN_DUNG_TANG_CUONG = True  # False = train chỉ bản gốc (thí nghiệm E4), không cần thêm ảnh lại

# Train lớp cuối (cách A, train_head.py)
HEAD_LR = 1e-3
HEAD_L2 = 1e-4
HEAD_SO_VONG = 300      # tối đa
HEAD_DUNG_SOM = 20      # top-1 val không tăng ngần này vòng thì dừng

# Train toàn bộ ảnh trên Kaggle (train_kaggle.py gửi việc, kaggle_train.py chạy trên Kaggle)
KAGGLE_BO_ANH = "quandang/vietnamese-foods"        # 30VNFoods, giấy phép CC BY-NC-SA 4.0: chỉ dùng phi thương mại
KAGGLE_SO_ANH_GOC = {"train": 17581, "val": 2515}  # khác số này = bộ ảnh trên Kaggle đã đổi: dừng, không so nhầm điểm
KAGGLE_MAY = "NvidiaTeslaT4"
# Tốc độ học đo 27/12 trên 480 ảnh thật, bắt đầu từ model đang dùng: 3e-5 giảm loss nhanh nhất (0,98 -> 0,90), 1e-4 gần như
# đứng yên (1,03 -> 1,03). Lượt đủ 10 vòng 27/12 (chỉ thêm 132 ảnh Tàu hũ): 30 món gốc 86,64 -> 87,48% trên 2.515 ảnh kiểm
# tra, nhưng 85,35 -> 84,58% trên 3.250 ảnh từ nguồn khác. Thiếu ảnh mới thì train lại chưa làm AI nhận đúng hơn.
KAGGLE_TRAIN = {"epoch": 10, "batch": 32, "lr": 3e-5, "lr_dau": 3e-5, "wd": 1e-4, "nhan_mem": 0.1, "seed": 42,
                "han_giay": 3 * 3600, "toi_da_moi_mon": None, "anh_do_bn": 3200}
KAGGLE_THU = {"epoch": 1, "toi_da_moi_mon": 20}    # python train_kaggle.py --thu
KAGGLE_GIO_GPU_TOI_THIEU = 1.5
KAGGLE_CHO_TOI_DA = 8 * 3600                       # giây, tính cả lúc xếp hàng
KAGGLE_HOI_LAI, KAGGLE_NGHI_GUI, KAGGLE_NGHE_LOG = 30, 10, 10  # giây
# Ảnh khách quét chỉ được gửi khi trang quyền riêng tư (Server/routes/privacy.html) đã ghi tên Kaggle.
KAGGLE_GUI_ANH_SCAN = False

# Gửi món đã chốt sang backend Go (reporter.py). Đọc từ biến môi trường, KHÔNG ghi key vào file này:
#   PBL4_DEVICE_KEY = device key lấy ở web admin, mục "Thiết bị ESP" (trống = không gửi)
GO_URL = os.environ.get("PBL4_GO_URL", "http://localhost:8080")
DEVICE_KEY = os.environ.get("PBL4_DEVICE_KEY", "")

# Khoá Go gửi kèm khi gọi service này (header X-AI-Key, server.py). Cùng tên biến với .env của Go, KHÔNG ghi khoá vào file.
API_KEY = os.environ.get("AI_INTERNAL_KEY", "")
