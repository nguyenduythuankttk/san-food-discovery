AI SERVICE — NHẬN DIỆN MÓN + TRAIN THÊM MÓN (cập nhật 29/12/2026)

!!! BẢO MẬT !!!
Các route /samples (thêm / XOÁ ảnh), /train, /models/<v>/activate (ĐỔI model) chỉ dành cho backend Go:
  - Khoá: đặt AI_INTERNAL_KEY (openssl rand -hex 32) giống nhau ở Go và ở đây. Go gửi trong header X-AI-Key; thiếu hay sai
    thì 401 (trừ /health). Docker: 1 dòng trong .env ở gốc repo, docker-compose.yml chuyển cho cả 2 container.
  - Chưa đặt khoá: chỉ máy này gọi được mọi route; máy khác (kể cả container Go) chỉ gọi được /predict và /frames, và
    service in cảnh báo lúc khởi động.
  - Mặc định chỉ nghe 127.0.0.1. Docker nghe mọi card mạng trong container nhưng chỉ mở cổng 127.0.0.1:8001 ra máy chủ.
  - TUYỆT ĐỐI không mở cổng 8001 ra Internet. Web admin gọi qua Go (Go kiểm quyền admin rồi chuyển sang AI).

1. Chạy
  pip install -r requirements.txt
  python server.py                              -> http://127.0.0.1:8001
  Route nhận diện (Go gọi): POST /predict, POST /frames/<device_id>, POST /frames/<device_id>/reset, GET /health.
  /predict và /frames trả thêm "threshold", "model_version" (ngưỡng "Chưa rõ" + version của model đang chạy).

2. Model 2 khúc (bắt buộc để train thêm món)
  ảnh -> backbone.onnx (2048 số, đóng băng) -> lớp cuối W, b (head.npz) -> xác suất từng món
  Tách 1 lần từ model/food30.onnx:
    pip install -r ../tools/requirements.txt
    python ../tools/tach_model.py --images <thư mục >= 20 ảnh>      (kiểm: sai số <= 1e-4, top-5 giống hệt)
  Không có backbone.onnx + head.npz -> service vẫn chạy food30.onnx như cũ, chỉ không train / đổi version.
  Các file model không có trên GitHub và CHƯA có bản GitHub Release: xin người phụ trách AI.
    food30.onnx                 -> model/  (backbone.onnx + head.npz tự tách được bằng lệnh trên, hoặc xin luôn)
    base_features.npz           -> <AI_DATA_DIR>/base/base_features.npz (mục 3). Tính 1 lần trên Kaggle bằng
                                   ../tools/build_base_features.py với đúng model gốc; không tự tính lại trên máy.

3. Dữ liệu train thêm món: thư mục AI_DATA_DIR (máy Wang: AI/ai-service/data/, không commit; Docker: volume ai_data -> /data)
  models/    version model: backbones/<hash>.onnx, v1/ (bản gốc, không xoá được), v2/ ..., current.json, history.jsonl
  samples/   ảnh huấn luyện theo món: <food_id>/<sha1>.jpg (320px), index.jsonl, feats.npz, meta.json
             feats.npz = đặc trưng tính sẵn, chỉ đúng với backbone gốc; model train lại cả backbone có file riêng
             feats-<hash>.npz (base/ cũng vậy: base_features-<hash>.npz). Thiếu thì tự tính bù, đừng đổi tên hay chép lẫn.
  base/      base_features.npz: đặc trưng 30 món gốc (train + val), tính 1 lần trên Kaggle (../tools/build_base_features.py),
             xin từ người phụ trách AI (không có trên GitHub / Release)
  jobs/      lượt train: <job_id>.json
  kaggle/    mỗi lượt train toàn bộ ảnh 1 thư mục: kế hoạch, kết quả, log (file nặng tự xoá khi xong lượt), xem mục 7
  server.py tự tạo jobs/, base/ (và models/ khi đã có model 2 khúc) lúc khởi động, chạy được với user nobody trên /data.
  Docker: image có sẵn /data/base nên volume MỚI có thư mục này ngay khi tạo container; chép file vào volume:
    docker compose up -d ai
    docker compose cp base_features.npz ai:/data/base/base_features.npz
  Volume tạo từ image cũ (chưa có /data/base): đợi "docker compose logs ai" hiện dòng "AI service: http://" rồi mới chép.
  Sao lưu: chép cả thư mục AI_DATA_DIR cùng lúc với dump MySQL / MongoDB ("docker compose down -v" XOÁ volume).

4. Route train thêm món (train_api.py; JSON đúng docs/huong-dan-noi-endpoint-retrain.txt, "name" món do Go điền)
  GET    /models                       version đang chạy + danh sách version
  GET    /models/<v>/report            báo cáo số liệu của version đó, chấm cùng ảnh với version nó được train ra
  POST   /models/<v>/activate          đổi version / rollback (nạp nóng, không khởi động lại)
  GET    /samples/<food_id>            số ảnh, số nhóm, danh sách ảnh, ready / reason (đủ để train chưa: CÙNG cách kiểm
                                       của lượt train, gồm cả val >= 20, test >= 20, train >= 3 nhóm sau khi chia tập)
  POST   /samples/<food_id>?group=     multipart field "image" 1–20 ảnh (thêm &label=<mã món> lần đầu, &source=kiosk)
  GET    /samples/<food_id>/<sha1>.jpg
  DELETE /samples/<food_id>/<sha1>
  POST   /train                        {"job_id", "foods": [{"food_id", "label", "not_dish"?}], "mode"?: "head" | "full"}
                                       (1 lượt một lúc, trùng -> 409). head (mặc định): học lớp cuối trên máy này;
                                       full: học lại cả model từ toàn bộ ảnh trên Kaggle (mục 7)
                                       "not_dish": true là nhóm không phải món ăn (foods.not_dish, vd đồ điện tử): học như
                                       một món, labels.json ghi dấu này và /frames không chốt nhóm đó
  GET    /train/<job_id>               có "progress" (câu tiến độ) và "kaggle_url" với lượt full
  POST   /train/<job_id>/cancel        huỷ lượt đang chạy, model đang dùng không đổi

5. File
  classifier.py     chạy model 2 khúc, nạp nóng version
  model_store.py    kho version (snapshot, rollback)
  model_split.py    tách food30.onnx
  sample_store.py   kho ảnh, chia train / val / test THEO NHÓM (1 video = 1 nhóm)
  nguong.py         bảng ngưỡng mỗi version
  danh_gia.py       chấm model mới cùng ảnh với model đang dùng + chọn ngưỡng (chỉ đo, không phán đạt hay không đạt)
  bao_cao.py        báo cáo số liệu của 1 version, lưu ở models/v<N>/bao_cao.json
  train_head.py     cách A: train lại lớp cuối trên CPU
  train_flow.py     1 lượt train cách A: dữ liệu -> train -> chấm -> version mới + báo cáo
  train_kaggle.py   1 lượt train toàn bộ ảnh: gói ảnh + model -> gửi Kaggle -> chờ -> tải về, kiểm lại -> version mới + báo cáo
  kaggle_train.py   phần chạy TRÊN Kaggle (PyTorch); máy này chỉ gửi nó đi, không chạy
  kaggle_cli.py     gọi công cụ dòng lệnh `kaggle`
  kaggle_chay.py    chạy `kaggle` sau khi sửa lỗi xin khoá đăng nhập muộn 30 phút của nó
  kaggle_gia.py     Kaggle giả cho test, không dùng khi chạy thật
  jobs.py           chạy lượt train trong luồng nền, huỷ, chạy tiếp lượt full sau khi AI khởi động lại
  train_api.py      route HTTP train thêm món
  Công cụ chạy tay: ../tools/ (tach_model.py, build_base_features.py, them_anh.py, kiem_nguong.py)

6. Test (không cần model)
  python test_server.py && python test_reporter.py && python test_decision.py
  python test_model_store.py && python test_sample_store.py && python test_danh_gia.py && python test_bao_cao.py
  python test_jobs.py && python test_train_head.py && python test_train_flow.py
  python test_kaggle_cli.py && python test_train_kaggle.py && python test_kaggle_train.py
  (test_kaggle_train.py cần thêm torch + torchvision mới chạy phần train; thiếu thì chỉ kiểm phần còn lại)

7. Train lại cả model trên toàn bộ ảnh (nút "Huấn luyện toàn bộ ảnh", mode "full")
  Khác cách A: học lại cả backbone từ ảnh gốc (30VNFoods + mọi ảnh trong kho), nên học được cả ảnh thêm của 30 món gốc
  (vd ảnh chụp từ kiosk) và không cần có món mới. Máy này không có GPU nên việc nặng chạy trên Kaggle.

  Cài 1 lần trên máy chạy AI service (Python 3.12 trở lên; cùng Python dùng để chạy server.py):
    python -m pip install -r requirements-kaggle.txt
    python -m kaggle auth login            (mở trình duyệt, người có tài khoản tự đăng nhập; đoạn "Authentication required"
                                            in ra trước đó là bình thường. Thu lại quyền: python -m kaggle auth revoke)
    python train_kaggle.py --thu           (lượt thử 1 vòng, ít ảnh, KHÔNG đổi model: xem gửi / train / tải về có ổn không)
  Image Docker không có công cụ kaggle: nút này chỉ dùng được khi chạy AI bằng Python như trên.

  Một lượt: gói model đang dùng + ảnh trong kho -> bộ dữ liệu RIÊNG TƯ san-du-lieu-train -> script RIÊNG TƯ
  san-train-toan-bo chạy trên GPU -> tải model mới về -> máy này chạy lại, phải ra đúng kết quả lúc train -> version mới + báo cáo.
  - Cả 2 cách train đều KHÔNG tự đổi model đang dùng, hơn hay kém cũng ra version mới: admin đọc báo cáo (web: Huấn luyện AI ->
    Xem báo cáo) rồi bấm "Dùng bản này". Từ 29/12/2026 không còn cổng kiểm định tự loại model kém.
  - Ảnh thêm của món gốc: cứ 5 nhóm thì 1 nhóm để chấm, không học.
  - Muốn điểm tăng thì phải có thêm ảnh mới. Lượt 27/12/2026 chỉ thêm 132 ảnh Tàu hũ: tăng 0,84 điểm trên ảnh kiểm tra nhưng
    giảm 0,77 điểm trên 3.250 ảnh từ nguồn khác. Báo cáo ghi rõ mức chênh có thể chỉ là may rủi hay không: đọc trước khi đổi.
  - Đã có version học đúng bộ ảnh này từ model đang dùng thì báo ngay, không chạy: đọc báo cáo của version đó hoặc thêm ảnh mới.
  - Ảnh khách quét KHÔNG gửi đi. Muốn gửi: ghi tên Kaggle vào trang quyền riêng tư (Server/routes/privacy.html) trước, rồi
    mới bật KAGGLE_GUI_ANH_SCAN trong config.py. Tập test của món mới cũng không gửi, để dành cho số liệu báo cáo.
  - Điều khoản Kaggle: tài khoản của ai người đó dùng, phi thương mại. 30VNFoods: CC BY-NC-SA 4.0.
  - Thời gian: khoảng 2 giờ, tuỳ Kaggle bắt xếp hàng lâu hay nhanh. Lượt 27/12/2026 mất 2 giờ 11 phút: gửi 1,5 phút, xếp hàng
    chờ GPU 85 phút, chạy 43 phút, tải về và kiểm lại 1,5 phút. Tốn 0,71 giờ GPU trong 30 giờ mỗi tuần (xếp hàng không tính).
  - Tắt máy giữa chừng không sao: bật AI lại thì chờ tiếp lượt đang chạy trên Kaggle.
  - Nút "Dừng lượt này": máy này thôi chờ. Kaggle không có lệnh dừng từ xa, muốn dừng hẳn thì bấm dừng trên trang Kaggle của
    lượt đó.
