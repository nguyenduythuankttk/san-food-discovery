# Mô hình đe dọa PBL4
<!-- threat-model-format: 1 -->

Bản dự thảo cho môi trường công khai, cần người phụ trách xác nhận cấu hình thực tế và thời hạn giữ dữ liệu.

## System

App Android, kiosk và Web quản trị gọi API Go. API quyết định quyền, lưu dữ liệu trong MySQL, MongoDB, volume hoặc R2 và gọi dịch vụ AI. Reverse proxy cùng máy kết thúc TLS. Hạ tầng demo, công cụ nhập dữ liệu và bộ kiểm thử chỉ dùng ở môi trường tách biệt.

## Principals

- Khách chỉ được xem thông tin công khai. Người dùng đăng nhập chỉ được thay đổi dữ liệu của mình theo quy tắc từng tính năng.
- Chủ quán chỉ sửa quán và thực đơn đã được gán. Admin quản lý nội dung và thiết bị. Superadmin duyệt việc cấp quyền quản trị.
- Mỗi thiết bị có khóa riêng, có thể vô hiệu hóa và thay thế. Khóa không thay thế phiên quản trị.
- Người vận hành quản lý TLS, cơ sở dữ liệu, bản sao, khóa và các bản phát hành. Nhà cung cấp OAuth, SMTP, lưu trữ, bản đồ và dịch chỉ nhận dữ liệu cần thiết cho mục đích đã duyệt.

## Assets

Phiên và mã OTP, danh tính và quyền, ảnh, vị trí, lịch sử quét, bài đăng, đánh giá, bản sao, khóa thiết bị, mẫu huấn luyện và phiên bản model.

## Surfaces

- Ứng dụng và Web. paths: Mobile/, Web/
- Thiết bị. paths: Firmware/
- Quyền, tài khoản, phiên, ảnh và dữ liệu. paths: Server/
- AI và mô hình. paths: AI/
- Triển khai và phục hồi. paths: docker-compose.yml, docker-compose.production.yml, deploy/, scripts/, .github/

## Invariants

1. Quyền hiện hành và trạng thái tài khoản do API quyết định. Đổi mật khẩu, hạ quyền, khóa thiết bị và xóa tài khoản phải có hiệu lực theo chính sách của máy chủ.
2. Bản Android phát hành dùng API HTTPS, dữ liệu thật và chính sách loại trừ sao lưu. Thông tin xác thực không xuất hiện trong nhật ký, báo cáo hay tệp đưa lên Git.
3. Máy chủ chỉ công bố các dịch vụ đã được duyệt qua TLS. DB và AI nằm trên mạng nội bộ riêng. Tài khoản ứng dụng và tài khoản sao lưu được tách biệt.
4. Chỉ dùng ảnh có quyền sử dụng cho huấn luyện. Mỗi lần đổi model có phiên bản, người duyệt, bộ dữ liệu nguồn và phương án quay lại.
5. Bản sao được quản lý riêng, có thể khôi phục tại môi trường tách biệt. Không khôi phục đè lên dữ liệu hiện hữu.

## Validation

Dùng tài khoản, thiết bị và dữ liệu giả. Xem kiểm thử trong Server/routes, Server/integration, Mobile/app-v2/src/test, AI/ai-service, Web/scripts và scripts. Đối chiếu tài liệu [triển khai](docs/production.md) và [phục hồi](docs/phuc-hoi-du-lieu.md). Không ghi bí mật hoặc dữ liệu cá nhân vào bằng chứng.
