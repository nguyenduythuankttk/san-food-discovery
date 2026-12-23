# Sao lưu và phục hồi PBL4

Mục tiêu đề xuất cho môi trường demo: **RPO 24 giờ, RTO 60 phút**. Đây là mục tiêu vận hành, không phải cam kết đã đo trên dữ liệu sản xuất. Sao lưu trước mỗi migration/triển khai và ít nhất mỗi ngày; giữ 7 bản ngày, 4 bản tuần ở nơi riêng có kiểm soát truy cập. Không đưa dump vào Git.

## Sao lưu nhất quán

Dùng Python 3.12 (tối thiểu 3.11), Docker và đúng image Alpine ghi trong `HELPER` của `scripts/backup_restore.py`. Tải trước theo digest trong job `release-checks`. Công cụ kiểm tra phiên bản Python, image, trạng thái DB và volume trước khi dừng dịch vụ. Chọn giờ bảo trì: script dừng API, AI và web được chỉ định, dump hai DB, đóng gói `/data/uploads` và `/data` của AI rồi khởi động lại đúng các container trước đó đang chạy. Chặn các nguồn ghi trực tiếp vào DB trong khoảng này. AI job đang chạy có thể bị ngắt; chờ job kết thúc trước khi sao lưu.

Lấy tên bằng `docker compose ps`. `--mongo-db` phải bằng MONGO_DB của API; chỉ sao lưu DB ứng dụng, không sao lưu tài khoản quản trị Mongo. Container API phải mount volume tại `/data/uploads` như compose của dự án. Script dùng thông tin xác thực trong biến môi trường container, không ghi mật khẩu vào manifest.

```sh
python3.12 scripts/backup_restore.py backup /duong-dan-rieng/backup-YYYYMMDD \
  --mysql pbl4-mysql-1 --mongo pbl4-mongo-1 --mongo-db pbl4 \
  --api pbl4-api-1 --ai pbl4-ai-1 --web pbl4-web-1
python3.12 scripts/backup_restore.py verify /duong-dan-rieng/backup-YYYYMMDD
```

Chỉ bản có `manifest.json` và tất cả SHA-256 khớp mới hoàn tất. Không dùng thư mục dở dang sau lỗi. Mã nguồn, image/tag, `.env` và khóa dịch vụ cần được lưu riêng trong kho bảo mật; script không sao lưu bí mật. Khi dùng R2, cần sao lưu/versioning bucket riêng: archive local không bao gồm object trên R2.

## Lịch sao lưu tự động

Lệnh `daily` tạo bản `YYYYMMDD-HHMM` trong thư mục được chỉ định, kiểm checksum rồi dọn bản cũ: giữ bản mới nhất của 7 ngày và 4 tuần gần nhất. Lỗi giữa chừng thì lệnh xóa phần dở và bật lại dịch vụ. Sao lưu xong mà không bật lại được dịch vụ thì bản sao vẫn được giữ, nhật ký ghi `RESTART FAILED` kèm tên container cần bật tay. Đang có lượt sao lưu khác chạy thì lệnh dừng ngay. Lệnh chỉ dọn thư mục do chính nó đặt tên, bản tự tạo bằng `backup` với tên khác được giữ nguyên. API, AI và web dừng trong lúc sao lưu nên hãy đặt giờ vắng. Lượt train AI đang chạy sẽ bị ghi là hỏng, cần bấm train lại.

Tạo trước thư mục chứa bản sao, chỉ tài khoản này đọc được. Sau đó thêm dòng dưới bằng `crontab -e`, thay đường dẫn cho đúng máy. Ví dụ chạy lúc 3 giờ 30 mỗi đêm. Cron có `PATH` rất ngắn nên phải khai thư mục chứa `docker`.

```
30 3 * * * cd /duong-dan/PBL4 && PATH=/usr/local/bin:/usr/bin:/bin /duong-dan/python3.12 scripts/backup_restore.py daily /duong-dan-rieng/san --mysql pbl4-mysql-1 --mongo pbl4-mongo-1 --mongo-db pbl4 --api pbl4-api-1 --ai pbl4-ai-1 --web pbl4-web-1 >> /duong-dan-rieng/san/nhat-ky.log 2>&1
```

Máy ngủ hoặc Docker chưa mở vào giờ đó thì lượt ấy bị bỏ qua, và không có ai báo. Mỗi tuần mở thư mục xem bản mới nhất có đúng ngày không, rồi chép một bản sang ổ khác có mã hóa: bản sao nằm cùng ổ với dữ liệu gốc không cứu được khi hỏng ổ. Máy mất điện đúng lúc sao lưu thì API, AI và web có thể còn tắt, chạy `docker compose up -d` để bật lại.

## Phục hồi vào môi trường tách biệt

1. Tạo container MySQL 8, MongoDB 7, API và AI theo đúng image của bản sao lưu, tên bắt đầu bằng `pbl4-recovery-`. DB ứng dụng và các volume phải trống. Không dùng chung volume với hệ thống đang chạy. API, AI và web phải ở trạng thái dừng hoặc chưa khởi động; MySQL/Mongo phải sẵn sàng. `MYSQL_DATABASE` của đích phải là tên DB cần phục hồi.
2. Khi tạo volume đích, bật `volume-nocopy` để không chép thư mục mẫu từ image AI. Chạy lệnh dưới. Script kiểm checksum trước mọi thay đổi và từ chối đích không trống. Sau lỗi phục hồi, tạo lại **môi trường phục hồi riêng** trước khi thử lại. Không xóa volume sản xuất.

```sh
python3.12 scripts/backup_restore.py restore /duong-dan-rieng/backup-YYYYMMDD \
  --mysql pbl4-recovery-mysql --mongo pbl4-recovery-mongo \
  --api pbl4-recovery-api --ai pbl4-recovery-ai
```

3. Giữ API/AI/web tắt để kiểm: số dòng chính (users, foods, stores, scans), số document posts/comments/reviews, checksum ảnh mẫu và model/current.json. Tài khoản quản trị Mongo của đích được giữ nguyên; dùng tài khoản cấu hình trên môi trường phục hồi.
4. Bật AI rồi API bằng cấu hình trỏ tới DB phục hồi. Kiểm `/health`, đăng nhập, mở ảnh đã upload, xem bài/bình luận và nhận diện một ảnh mẫu. Không cho môi trường phục hồi gửi email thật.
5. Ghi thời điểm backup, thời điểm sự cố giả lập, thời điểm khôi phục xong, dung lượng và kết quả đối chiếu. RTO nghiệm thu phải tính cả dựng hạ tầng và kiểm luồng, không chỉ thời gian import. Chỉ chuyển lưu lượng sau khi người phụ trách kiểm kết quả.

## Kiểm tra tự động bằng dữ liệu giả

Chạy từ thư mục gốc trên máy thử nghiệm có Docker. Dùng đúng ba image ghim trong job `release-checks` của [.github/workflows/ci.yml](../.github/workflows/ci.yml). Công cụ không tự tải image trong lúc sao lưu.

```sh
python3.12 scripts/test_backup_restore.py
python3.12 scripts/recovery_drill.py
```

Bài diễn tập tạo hai nhóm container riêng, không kết nối mạng, với volume ẩn danh. Nó tạo một bản ghi mẫu ở mỗi DB và một tệp mẫu ở mỗi volume, sao lưu, xác minh, phục hồi vào nhóm đích, so sánh bốn kết quả và xác nhận từ chối ghi lại khi đích đã có dữ liệu. Nó dọn đúng các container và volume tạm vừa tạo. Không dùng thư mục sao lưu thật để chạy bài này.

Xác minh checksum giúp phát hiện sai lệch so với manifest. Chỉ phục hồi từ nơi lưu trữ được kiểm soát và đối chiếu manifest với bản đã lưu độc lập. Mã hóa kho sao lưu, tách quyền ghi và quyền khôi phục, không dùng chung mật khẩu với tài khoản ứng dụng. Bản sao bao gồm nội dung người dùng. Khi khôi phục, áp dụng lại các yêu cầu xóa phát sinh sau thời điểm sao lưu trước khi cấp quyền truy cập. Bản sao cũ cũng mang theo quyền admin đã gỡ, mật khẩu cũ và khóa thiết bị đã đổi: gỡ lại admin, tạo lại khóa các máy đã đổi sau thời điểm đó, rồi đăng xuất mọi người bằng cách tăng `token_version` của bảng `users`.

Diễn tập mỗi tháng và sau thay đổi schema hoặc nơi lưu dữ liệu. Ghi mã phát hành, thời điểm, số bản ghi, kết quả bốn phép so sánh, thời gian gián đoạn, thời gian phục hồi toàn hệ thống và người nghiệm thu. Tách kết quả thử bằng dữ liệu giả khỏi số liệu đo với khối lượng thực tế.
