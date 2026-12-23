## Thay đổi

<!-- Làm gì, vì sao. -->

## Đã kiểm tra

<!-- Lệnh đã chạy và kết quả. Sửa giao diện thì kèm ảnh, che dữ liệu thật. -->

## Bảo mật

Đánh dấu mục đã xem. Mục không liên quan thì ghi "không có" ở cuối dòng.

- [ ] Route mới có kiểm tra quyền, `TestPermissionMatrix` chạy qua.
- [ ] Dữ liệu người dùng nhập có giới hạn độ dài và khoảng giá trị. SQL dùng tham số. HTML trên web đi qua hàm `h`, không đưa vào `raw()`.
- [ ] Commit không có khóa, mật khẩu, bản dump hay ảnh người dùng.
- [ ] Vị trí, email, mã OTP và token không nằm trong URL hay log.
- [ ] Route tốn tiền hoặc tốn CPU (gửi OTP, dịch, AI) có giới hạn số lần gọi.
- [ ] Thu thêm dữ liệu cá nhân thì đã sửa trang `/privacy` và phần xóa tài khoản.
- [ ] Thư viện, image, GitHub Action mới đã ghim phiên bản, workflow "Bảo mật" chạy qua.
- [ ] Đổi luồng đăng nhập, quyền hoặc nơi lưu dữ liệu thì đã sửa bảng STRIDE trong `THREAT-MODEL.md`.
- [ ] Đổi bảng DB thì đã sao lưu trước, và app bản cũ vẫn chạy.
