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

## STRIDE theo tính năng

Mỗi bảng xét sáu kiểu tấn công vào một tính năng, theo code tháng 12/2026: **S** giả danh, **T** sửa dữ liệu trái phép, **R** chối việc đã làm, **I** lộ thông tin, **D** làm nghẽn, **E** vượt quyền. Cột "Kiểm bằng" là tên test tự động. Cột "Còn lại" là rủi ro đang chấp nhận: sửa tính năng nào thì đọc lại bảng của tính năng đó và cập nhật.

Điểm chung cho mọi bảng: các bộ đếm giới hạn số lần nằm trong RAM của API, khởi động lại là đếm lại từ đầu. Lệnh đọc (GET) không giới hạn số lần. Giới hạn theo IP bỏ qua địa chỉ mạng riêng, nên phải khai đúng `TRUSTED_PROXIES`.

### 1. Đăng ký, đăng nhập, quên mật khẩu

App gửi email, mật khẩu, mã OTP hoặc ID token của Google tới `/api/v1/auth`. Mã OTP và nonce nằm trong RAM của API. Tài khoản và bản băm refresh token nằm trong MySQL.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Đoán mật khẩu hoặc mã OTP của nạn nhân. Tạo sẵn tài khoản mang email nạn nhân rồi chờ họ đăng nhập bằng Google. | Sai 5 lần với cùng IP và email thì phải chờ, từ 30 giây tới 15 phút. Email phải khớp từng chữ, thêm dấu không ra tài khoản khác. Mã 6 số sống 10 phút, sai 5 lần thì hủy. Google chỉ gắn vào email đã xác thực. | `TestLoginLockout`, `TestLoginLockoutCountsIPv6ByNetwork`, `TestOAuthLinksOnlyVerifiedEmail`, `TestGoogleSignIn`, `TestFlows` | Đổi IP là có lượt thử mới. Không báo cho chủ tài khoản khi có người thử sai nhiều lần. |
| T | Gửi thêm `role` khi đăng ký để tự làm admin. Lấy mã OTP của email mình dùng cho email người khác. | `role` chỉ nhận `user` hoặc `seller`. Mã gắn với đúng email và đúng việc, dùng một lần. | `TestRegisterCannotPickAdminRole`, `TestPasswordResetAndAccountChangesNeedOTP`, `TestInjectedTextStaysText` | Không có. |
| R | Tài khoản bị người khác đăng nhập mà không ai biết lúc nào, từ đâu. | Đăng nhập của tài khoản quản trị vào `audit_logs` kèm IP. Đổi mật khẩu có thư báo. Refresh token cũ bị dùng lại thì hủy cả chuỗi phiên. | `TestAdminActionsAreAudited`, `TestRefreshReuseRevokesFamily` | Người dùng thường: không ghi lần đăng nhập, không có thư báo đăng nhập từ máy lạ. |
| I | Thử hàng loạt email để biết ai có tài khoản. Đọc mã OTP hoặc dữ liệu cá nhân trong log. | Email có hay chưa có tài khoản đều nhận cùng câu trả lời, cùng thời gian, kể cả khi hàng đợi thư đầy. Log SQL không in giá trị. Token không nằm trong URL. | `TestOTPDoesNotRevealAccounts`, `TestLoginTimingDoesNotRevealAccounts`, `TestOAuthNeverPutsTokensInURL`, `TestAccessLogHidesQuery` | Ngoài production, để trống `SMTP_HOST` thì mã OTP in ra log (cố ý, để chạy thử). |
| D | Đăng ký với mã sai liên tục để đốt CPU băm mật khẩu. Xin mã, xin nonce tới đầy kho. | Kiểm mã trước rồi mới băm. Mỗi IP: thử 60 mã một giờ, xin 20 mã một giờ, 300 nonce trong 10 phút, 100 lần đăng nhập trong 15 phút. Mỗi email nhận tối đa 5 mã một giờ. | `TestRegisterChecksOTPBeforeHashing`, `TestOneMachineCannotFillLoginStores`, `TestOTPRateLimit`, `TestLoginSprayFromOneIP` | Người lạ vẫn dùng hết được 5 mã "quên mật khẩu" một giờ của một email. Chưa có trần thư mỗi ngày cho cả server. |
| E | Dùng Google hoặc "quên mật khẩu" trên email của admin để vào thẳng quyền quản trị. | Tài khoản quản trị không đăng nhập bằng Google được. Đặt lại mật khẩu xong vẫn phải nhập mã 2 lớp. | `TestGoogleSignIn`, `TestAdminTOTP`, `TestAdminTOTPRequired` | Admin chưa bật 2 lớp thì ai đọc được hộp thư là chiếm được tài khoản. Bật 2 lớp ngay khi nhận tài khoản. |

### 2. Phiên đăng nhập và xác thực 2 lớp của quản trị

Web quản trị giữ access token 15 phút trong localStorage và refresh token trong cookie HttpOnly. MySQL chỉ lưu bản băm của refresh token, khóa 2 lớp được mã hóa.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Lừa được mật khẩu admin. Chép refresh token để gia hạn mãi. Gửi link đăng nhập thật nhưng đăng nhập xong chuyển sang web giả. | Mã 2 lớp dùng một lần, thử tối đa 10 lần trong 15 phút. Refresh token đổi mỗi lần gia hạn. Phiên admin tối đa 12 giờ. Tham số `next` chỉ nhận trang của chính web quản trị. | `TestAdminTOTP`, `TestTOTPGuessingIsLimited`, `TestSessionHasAbsoluteLifetime`, `redirect.test.js` | Web giả vẫn chuyển tiếp được cả mã 2 lớp, muốn chặn phải dùng passkey. Mật khẩu đầu do superadmin đặt, không bắt đổi. |
| T | Sửa vai trò trong JWT. Trang lạ lợi dụng cookie của admin. Người mượn máy tự gắn 2 lớp của họ. | JWT chỉ nhận HS256, vai trò đọc từ DB ở mỗi lần gọi. Cookie chỉ nhận từ trang trong `ADMIN_WEB_URL`. Bật 2 lớp cần mật khẩu, tắt cần thêm mã. | `TestCurrentRoleAndTokenVersion`, `TestCookieSession`, `TestCORSAllowsCredentialsForAdminWebOnly` | `JWT_SECERT` vừa ký token vừa mã hóa khóa 2 lớp: lộ khóa này là giả được phiên admin. Cách xử lý ở [Lộ `JWT_SECERT`](docs/production.md). |
| R | Admin chối đã xóa bài, thêm admin hay gỡ 2 lớp của người khác. | `audit_logs` ghi mọi thao tác không phải GET, mọi lần đăng nhập đúng hay sai và mọi lần tải file: ai, làm gì, lúc nào, từ IP nào, kết quả. Chỉ superadmin đọc, không API nào sửa hay xóa. | `TestAdminActionsAreAudited`, `TestPermissionMatrix` | Không ghi lệnh `--reset-totp` trên máy chủ, lần gọi bị chặn vì quá số lần, lần gia hạn phiên. |
| I | JavaScript lạ chạy trong trang quản trị đọc trộm token. Lộ DB thì lấy được token. | Refresh token chỉ nằm trong cookie HttpOnly. CSP chỉ cho chạy script của chính web. DB chỉ có bản băm và bản mã hóa. | `TestCookieSession`, `TestSecurityHeaders`, `TestAdminTOTP` | Access token còn đọc được trong 15 phút. |
| D | Cố ý nhập sai để khóa admin. Admin mất điện thoại. | Khóa theo IP và email nên người ở nơi khác không khóa được admin. Có 8 mã dự phòng, superadmin gỡ 2 lớp hộ, hoặc chạy `--reset-totp` trên máy chủ. | `TestLoginLockout`, `TestLoginLockoutBehindProxy`, `TestWarnsWhenProxyNotTrusted` | Người chung mạng WiFi, hoặc kẻ đã biết mật khẩu, làm admin phải chờ tới 15 phút được. |
| E | Admin thường gọi API của superadmin. Người đã bị gỡ quyền dùng tiếp token cũ. | `/admin/admins` và `/admin/audit-logs` đòi superadmin. Gỡ quyền là token cũ hỏng ngay. Khi bắt buộc 2 lớp, admin chưa bật chỉ có quyền người dùng. | `TestSuperadminManagesAdmins`, `TestPermissionMatrix`, `TestAdminTOTPRequired` | Ngoài production, `ADMIN_TOTP_REQUIRED` mặc định là `false`. |

### 3. Hồ sơ, đổi email, số điện thoại, mật khẩu, xóa tài khoản

Việc nhạy cảm phải xin mã gửi tới email hiện tại rồi gửi kèm mã đó. Dữ liệu nằm trong MySQL, ảnh ở kho ảnh, xóa tài khoản dọn cả MongoDB.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Người mượn điện thoại đang đăng nhập đổi email sang của mình để chiếm tài khoản. | Đổi email cần mã ở cả hộp thư cũ và mới, hộp thư cũ nhận thư báo. Đổi mật khẩu thì mọi phiên bị đăng xuất. | `TestChangeEmailRequiresOTPSentToNewEmail`, `TestUpdateMeRejectsTakenEmailAndPhone` | Điện thoại mở sẵn cả hộp thư thì vẫn chiếm được. Đổi email không đăng xuất phiên cũ, không gỡ liên kết Google. |
| T | Gửi kèm `role` khi sửa hồ sơ. Đặt ảnh đại diện trỏ tới máy chủ lạ để theo dõi người xem. | Sửa hồ sơ chỉ ghi tên và ảnh. Ảnh phải do server lưu. Số điện thoại trùng bị chặn ở DB. | `TestProfileEditPreservesNewTokenVersionAndRole`, `TestAvatarMustBeStoredByServer`, `TestChangePhoneRacingAnotherAccountIs409` | Số điện thoại không kiểm bằng tin nhắn nên khai được số của người khác. |
| R | Tài khoản bị xóa hoặc đổi thông tin, chủ tài khoản nói không phải mình làm. | Đổi email, đổi mật khẩu có thư báo. Xóa tài khoản phải nhập mã gửi tới email. | `TestDeleteAccountNeedsOTPAndErasesPersonalData` | Đổi số điện thoại và xóa tài khoản chưa có thư báo. |
| I | Mở hồ sơ người khác để lấy email, số điện thoại. Tài khoản đã xóa mà dữ liệu còn nằm lại. | Hồ sơ công khai chỉ có tên và ảnh. Xóa tài khoản thì ẩn danh dòng `users`, xóa dữ liệu liên quan, bài viết, đánh giá và mọi ảnh người đó gửi lên. Đổi ảnh đại diện thì xóa file cũ. | `TestDeleteAccountNeedsOTPAndErasesPersonalData`, `TestMongoDeleteAccount`, `TestCleanup` | Ảnh quét món được giữ lại, đã gỡ tên và vị trí (có ghi ở `/privacy`). MongoDB lỗi đúng lúc xóa thì phải chạy `cleanup`. |
| D | Xin mã liên tục để chủ tài khoản hết lượt, hoặc để gửi thư rác tới email lạ. | Mã xin khi đang đăng nhập đếm riêng theo tài khoản, người lạ không dùng hết được. Đổi email gửi mã tới tối đa 5 địa chỉ một giờ. | `TestOTPRateLimit`, `TestEveryCreateRouteIsRateLimited` | Như bảng 1. |
| E | Sửa tài khoản người khác bằng cách đổi id, hoặc tự nâng mình thành admin. | Route `/users/me` lấy id từ token. Mã gắn với id tài khoản. Tự nâng chỉ được từ người dùng lên chủ quán. | `TestPermissionMatrix`, `TestSellerStoreFlow` | Mã xin để đổi số điện thoại dùng được luôn cho đổi mật khẩu hoặc xóa tài khoản. |

### 4. Quét món bằng điện thoại, lịch sử quét

App gửi ảnh hoặc từng khung hình kèm JWT. API hỏi dịch vụ AI, lưu lượt quét vào MySQL và ảnh vào kho ảnh. Lượt quét ở kiosk vào lịch sử của người quét mã QR trên màn hình.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Đoán mã QR để nhận lượt quét của người khác. Gửi khung hình vào phiên người khác đang mở. | Mã QR ngẫu nhiên 80 bit, sống 10 phút, một mã một người. Phiên của người khác trả 404. | `TestKioskScanClaimedByQR`, `TestPhoneSessionConfirms` | Mã hiện trên màn kiosk: người đứng cạnh quét trước là lấy mất lượt đó. |
| T | Đổi số trong địa chỉ để sửa món của người khác. Khai tọa độ giả. | Chỉ sửa được lượt quét của mình. Món phải có trong danh mục. Tọa độ khai khi quét không làm đánh giá được tính điểm. | `TestScansOfOthersAreNotFound`, `TestOnlyVisitorsCountTowardsStoreScore` | Tọa độ do điện thoại gửi nên sửa được, chỉ dùng cho thống kê. |
| R | Admin tải cả kho ảnh quét rồi chối. | Tải file ghi vào `audit_logs` kèm IP. Lượt quét lưu người, máy, giờ tạo, giờ xác nhận. | `TestAdminActionsAreAudited` | Mở trang danh sách quét không được ghi, nhưng trang đó không cho biết ai quét, ở đâu. |
| I | Xem ảnh, vị trí, lịch sử ăn uống của người khác. | Mỗi người chỉ xem được lượt của mình. Admin và chủ máy quét không thấy người quét và tọa độ. Ảnh bỏ EXIF, tên file ngẫu nhiên. | `TestScansOfOthersAreNotFound`, `TestAdminScanListHidesPeople`, `TestUploadDropsEXIFAndShrinks` | Ai có đường dẫn ảnh đều mở được ảnh. Người dùng chưa xóa được từng lượt quét. |
| D | Gửi ảnh, khung hình liên tục, hoặc ảnh nhỏ bung ra hàng tỷ điểm, để AI và ổ đĩa nghẽn. | 20 lượt quét một phút, 300 một ngày, 300 khung một phút, tài khoản mới ít hơn. Ảnh tối đa 5 MB, 25 triệu điểm. Gọi AI có hạn giờ. | `TestPostingIsRateLimited`, `TestUploadRejectsPixelBombs`, `TestTimeouts` | Vẫn làm đầy ổ đĩa dần dần được (300 ảnh 5 MB mỗi ngày). Chưa có báo động khi ổ sắp đầy. |
| E | Người dùng thường gọi API lượt quét của admin. | Nhóm `/admin` đòi vai trò admin, đọc từ DB ở mỗi lần gọi. | `TestPermissionMatrix`, `TestAdminTOTPRequired` | Không có. |

### 5. Kiosk và ESP32-CAM

Máy gửi từng khung ảnh kèm khóa thiết bị. Server chỉ giữ bản băm của khóa, máy giữ khóa trong bộ nhớ flash.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Lấy khóa từ máy, từ Git hoặc nghe lén WiFi rồi giả làm máy quét. | Khóa ngẫu nhiên 192 bit. Tạm khóa hoặc tạo lại khóa có hiệu lực ngay. `http://` chỉ nhận IP nội bộ, `https://` có kiểm chứng chỉ. ESP32-CAM hỏi lại khóa khi đổi server, hoặc khi đổi WiFi mà server dùng `http://`. | `TestRotateDeviceKeyInvalidatesOldKey`, `TestConcurrentDetailsEditCannotUnlockDevice` | Khóa nằm dạng thường trong flash, ai tháo máy ra là đọc được. Cách chống (đốt eFuse) không làm lại được nên chưa làm. |
| T | Vào trang cài đặt ESP32-CAM để đổi server. Có khóa thì bịa ra món. | Trang cài đặt chỉ trả lời máy đang nối WiFi riêng của camera, mỗi camera một mật khẩu ngẫu nhiên. Kiosk chỉ cài được qua cáp USB. | Đọc code và biên dịch firmware, chưa thử trên máy thật | Cắm được USB vào kiosk là đổi được server. Firmware chưa ký. |
| R | Thêm `X-Device-Key` vào lần đăng nhập để né nhật ký. Chủ máy đổi khóa rồi chối. | Đăng nhập luôn được ghi. Admin tạo, sửa, đổi khóa, xóa máy đều được ghi. | `TestAdminActionsAreAudited` | Nhật ký chỉ có đường dẫn và kết quả, không có nội dung đã đổi. |
| I | Xem địa chỉ mạng, kết quả quét của máy khác. Chủ máy dò khách nào vừa ăn món gì. | Máy của người khác trả 404, trừ admin. Trạng thái máy không kèm tài khoản khách. Khung chưa chốt không được lưu. | `TestDeviceHeartbeatStoresLanIP`, `TestDeviceScanStartAndLatest`, `TestDeviceFramesConfirmOnceViaAI` | Ảnh quét ở kiosk mà không ai nhận thì giữ mãi. |
| D | Tự tạo khóa rồi gửi ảnh liên tục để đầy ổ đĩa, nghẽn AI. | Mỗi chủ máy tối đa 300 khung, 30 ảnh hoặc kết quả, 60 lần báo hoạt động một phút. Máy do admin tạo thì mỗi máy một hạn. Khung tối đa 5 MB. | `TestDeviceKeyIsRateLimited` | Dịch vụ AI chỉ nhận 32 kết nối cùng lúc, dùng chung cho máy quét và điện thoại. |
| E | Dùng khóa của máy để gọi API quản trị. Sửa máy của người khác. | Khóa chỉ vào được các route của máy quét. Máy không phải của mình trả 404. | `TestPermissionMatrix`, `TestRotateDeviceKeyInvalidatesOldKey` | Tài khoản nào cũng tự tạo máy được qua API, dù app và web không dùng. |

### 6. Dịch vụ AI và huấn luyện thêm món

Admin duyệt ảnh ở trang Huấn luyện AI. API kiểm quyền rồi gọi dịch vụ AI kèm khóa nội bộ. Ảnh và các phiên bản model nằm trong volume riêng. Khách góp ảnh qua `/training-photos`: ảnh chờ duyệt nằm trong kho ảnh chung, admin nhận thì mới chép sang dịch vụ AI.

Train xong, AI chỉ ghi phiên bản mới kèm báo cáo số liệu, không tự đổi model đang dùng: admin đọc báo cáo rồi chọn (`test_bao_cao.py`, `test_train_flow.py`, `test_train_kaggle.py`).

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Gọi thẳng cổng AI, giả làm API để train hoặc đổi model. | Mọi route trừ `/health` đòi `X-AI-Key`. Chưa đặt khóa thì chỉ chính máy AI được train. Production bắt buộc có khóa và không mở cổng. | `TestInternalKey`, `TestProductionConfiguration`, `test_server.py` | Bản demo để trống `AI_INTERNAL_KEY` thì container khác trong mạng Docker vẫn gọi được phần nhận diện. |
| T | Nhiều tài khoản xác nhận sai món hoặc gửi ảnh sai để đưa vào bộ huấn luyện. Tráo file model. | Admin duyệt từng ảnh của khách. Không train đè 30 món gốc. Mỗi phiên bản có điểm chấm trên ảnh để riêng, quay về bản cũ được ngay. | `TestTrainingCandidates`, `test_danh_gia.py`, `test_train_flow.py` | Khách đổi được món đã xác nhận sau khi admin mở danh sách duyệt. Lúc nạp model không tính lại mã băm. |
| R | Admin đổi phiên bản model hoặc xóa ảnh huấn luyện rồi chối. | Lệnh đổi dữ liệu vào `audit_logs`. Lượt train lưu người bấm. Mỗi phiên bản model ghi lượt train, bản cha, mã từng ảnh, tham số. | `TestAdminActionsAreAudited`, `TestTrainingJobs`, `test_train_flow.py` | Nhật ký không ghi ảnh được nhận hay bỏ. |
| I | Đọc file khác của máy AI bằng tên ảnh kiểu `../../etc`. Thư viện AI tự gửi số liệu sử dụng ra ngoài. | Tên ảnh phải đúng 40 ký tự hex. Danh sách duyệt không kèm người quét, người góp hay vị trí. Khách tự bấm Gửi thì ảnh góp mới được gửi; bỏ ảnh hoặc xóa tài khoản thì xóa file. Đã tắt phần gửi số liệu của onnxruntime. | `TestTrainingModelsAndSamples`, `TestTrainingPhotoRejectDeletesFile`, `TestMongoDeleteAccount`, `test_sample_store.py`, `test_server.py` | Chưa hỏi ý riêng khi dùng ảnh lượt quét để huấn luyện: chủ dự án cần quyết. Ảnh góp đã nhận còn trong bộ huấn luyện sau khi xóa tài khoản, không gắn với ai. |
| D | Bấm huấn luyện nhiều lần, gửi ảnh rất lớn để máy AI hết CPU, hết ổ đĩa. | Mỗi lúc một lượt train. Mỗi lần gửi tối đa 8 MB, 20 ảnh. Khách góp tối đa 20 ảnh một phút, 100 một ngày. Quá 32 kết nối thì trả 503. | `TestTrainingJobs`, `TestEveryCreateRouteIsRateLimited`, `test_jobs.py`, `test_server.py` | Train chạy chung tiến trình với nhận diện món. Container chưa giới hạn CPU và RAM. |
| E | Người dùng hoặc chủ quán gọi thẳng API huấn luyện. | Mọi route train nằm trong nhóm `/admin`. Khách chỉ gửi được ảnh vào hàng chờ duyệt, ảnh lượt quét phải là của mình. Container AI chạy bằng tài khoản `nobody`. | `TestPermissionMatrix`, `TestTrainingModelsAndSamples`, `TestTrainingPhotoUpload` | Admin nào cũng đổi model được ngay, không cần người thứ hai duyệt. |

### 7. Bài đăng, bình luận, đánh giá, ảnh tải lên

App gửi ảnh lên trước, rồi gửi chữ kèm đường dẫn ảnh. Nội dung nằm trong MongoDB, điểm trung bình của quán nằm trong MySQL.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Lập loạt tài khoản ảo chấm 1 sao cho quán chưa từng tới. Đặt tên giống quán hoặc admin. | Chỉ đánh giá của người đã check-in tại quán mới tính vào điểm. Tên người viết lấy theo token. | `TestOnlyVisitorsCountTowardsStoreScore`, `TestDeletedUserBlockedEverywhere` | Tên hiển thị không duy nhất, không có nhãn admin hay chủ quán. Đánh giá món không cần tới quán. |
| T | Sửa bài của người khác. Gắn ảnh từ máy chủ lạ để theo dõi người xem. Chèn mã HTML hoặc lệnh MongoDB. | Câu lệnh sửa luôn kèm mã người gọi. Ảnh phải do server lưu, đường dẫn tối đa 512 ký tự. Nội dung lưu nguyên văn, web thoát ký tự HTML. | `TestMongoReviewsAndPosts`, `TestLongImageLinksAreRejected`, `TestInjectedTextStaysText` | Không kiểm ảnh đó do ai tải lên. |
| R | Đăng lời xúc phạm rồi sửa hoặc xóa và nói chưa từng viết. | Mỗi nội dung có người viết và giờ tạo. Admin xóa thì có trong `audit_logs`. | `TestAdminActionsAreAudited` | Không lưu bản cũ, không giữ nội dung đã xóa. Chưa có nút báo cáo nội dung. |
| I | Ảnh chụp ở nhà còn tọa độ GPS. Dò email từ bài đăng công khai. | Ảnh bị bỏ EXIF trước khi lưu, tên file ngẫu nhiên. API công khai chỉ trả mã, tên và ảnh đại diện. | `TestUploadDropsEXIFAndShrinks`, `TestUploadStripsWebP` | Xóa riêng một bài thì file ảnh còn mở được bằng đường dẫn cũ tới lần chạy `cleanup --apply`. |
| D | Script đăng bài, tải ảnh liên tục. Nhồi trả lời vào một bình luận cho tới khi không đọc được. | 5 bài, 20 bình luận, 30 ảnh một phút, tài khoản mới ít hơn. Mỗi bình luận tối đa 500 trả lời. Nội dung gửi lên tối đa 1 MB. | `TestPostingIsRateLimited`, `TestMongoRepliesAreBounded`, `TestJSONBodyLimit` | Admin không bị giới hạn số lần. |
| E | Xóa bài của người khác. Admin bị hạ quyền dùng token cũ để xóa tiếp. | Người thường chỉ xóa được bài của mình. Quyền admin đọc lại từ DB ở mỗi lần gọi. | `TestMongoReviewsAndPosts`, `TestCurrentRoleAndTokenVersion` | Không có. |

### 8. Quán, thực đơn, nhận quán, đề xuất

Chủ quán tạo quán hoặc gửi yêu cầu nhận quán có sẵn, người dùng gửi đề xuất, admin duyệt trên web.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Gửi giấy tờ giả để nhận quán của người khác. Tạo quán trùng tên quán nổi tiếng. | Nhận quán phải gửi ảnh, số điện thoại và chờ admin duyệt. Mỗi người tối đa một quán và một yêu cầu. | `TestSellerStoreFlow` | Quán tự tạo hiện ngay, không qua duyệt (nhóm đã chốt 23/11). Admin ẩn quán giả sau khi thấy. |
| T | Sửa thực đơn quán khác, đặt giá âm, chiếm mã địa điểm của quán khác. | Server tự tìm quán theo người gọi, không nhận số quán từ app. Giá phải lớn hơn 0 và dưới 100 triệu. | `TestSellerStoreFlow` | Chủ mới đổi được tên, địa chỉ, tọa độ mà vẫn giữ điểm và đánh giá của quán cũ. |
| R | Hai người tranh một quán, không ai biết ai đã duyệt. Chủ quán đổi giá rồi chối. | Duyệt, từ chối, ẩn quán đều vào `audit_logs`. Yêu cầu bị từ chối được giữ kèm lý do. | `TestAdminActionsAreAudited`, `TestSellerStoreFlow` | Duyệt xong thì yêu cầu và danh sách ảnh giấy tờ bị xóa khỏi DB. Chủ quán đổi giá, đổi tên không được ghi. |
| I | Dò số điện thoại, ảnh giấy phép của người nhận quán, mã QR check-in. | Yêu cầu nhận quán chỉ admin và người gửi xem được. Mã QR chỉ chủ quán và admin lấy được. | `TestPermissionMatrix`, `TestCheckinFlow`, `TestFoodSuggestionsGroupDuplicates` | Ảnh giấy phép nằm chung kho ảnh công khai, ai có đường dẫn đều mở được, tới lần chạy `cleanup` sau khi yêu cầu kết thúc. |
| D | Gửi đề xuất rác hàng loạt. Nhồi hàng nghìn ảnh vào một quán. | Đề xuất, tạo quán, gửi yêu cầu: 10 lần một phút, 30 một ngày, tài khoản mới bằng nửa. Mỗi quán tối đa 30 ảnh, mỗi trang 30 quán. | `TestEveryCreateRouteIsRateLimited`, `TestSellerStoreFlow` | Danh sách đề xuất của admin chưa chia trang. |
| E | Chủ quán tự chấm 5 sao, tự mở lại quán bị ẩn. Khách gọi API của chủ quán. | Chủ quán không đánh giá được quán mình, đánh giá viết trước lúc nhận quán bị loại khỏi điểm. Quán đang bị ẩn thì không bỏ rồi tạo lại được. | `TestSellerStoreFlow`, `TestOnlyVisitorsCountTowardsStoreScore`, `TestPermissionMatrix` | Quán tự tạo chưa bị ẩn thì chủ bỏ rồi tạo lại để xóa đánh giá xấu được. Quán đang bị ẩn thì phải xóa cả tài khoản mới tạo lại được. Quán bị ẩn vẫn đọc được ảnh, thực đơn, đánh giá nếu biết số quán. |

### 9. Check-in, quán gần, gợi ý quán, quán dọc đường

App gửi vị trí điện thoại trong nội dung yêu cầu, không nằm trên URL. Chỉ check-in lưu lại vị trí. Quán dọc đường gửi điểm đi, điểm đến cho Vietmap để hỏi đường khi có `VIETMAP_API_KEY`.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Ngồi nhà giả vị trí để check-in cho đánh giá ảo được tính điểm. | Phải cách quán dưới 100 m, kèm mã QR dán tại quán hoặc lượt quét món của chính mình. Hai lần check-in quá xa so với thời gian thì bị từ chối. | `TestCheckinFlow`, `TestCheckinRejectsImpossibleTravel` | Máy giả GPS vẫn qua được nếu có một lượt quét, và một lượt quét dùng được cho nhiều quán. |
| T | Dùng lại mã QR cũ. Gửi nhiều check-in cùng lúc để né luật đi quá nhanh. | Tạo mã QR mới thì mã cũ hết hiệu lực. Mỗi người một check-in mỗi quán. Các lần gửi cùng lúc của một người được xếp hàng. | `TestCheckinFlow`, `TestFlows` | Không có. |
| R | Quán tố người đánh giá check-in giả mà không có gì để đối chiếu. | Lưu người, quán, cách check-in, lượt quét, vị trí và giờ. Không có API sửa. | `TestCheckinFlow` | Lần check-in bị từ chối không được ghi, nên không thấy ai đang thử gian lận. |
| I | Xem lịch sử đi lại của người khác, đọc vị trí trong log. | Mỗi người chỉ xem được check-in của mình. Vị trí nằm trong nội dung yêu cầu, log không ghi tham số URL. Xóa tài khoản là xóa check-in. Điểm đi, điểm đến của quán dọc đường không lưu; gửi Vietmap không kèm tài khoản, lỗi ghi ra log không có khóa và tọa độ. | `TestCheckinFlow`, `TestRecommendEndpoint`, `TestAccessLogHidesQuery`, `TestRouteErrorsHideKeyAndPlaces` | Cách gọi cũ có vị trí trên URL vẫn mở cho app cũ. Vietmap nhận điểm đi, điểm đến trên URL. |
| D | Gọi dồn gợi ý quán hoặc quán gần để server phải tính khoảng cách mọi quán. | Quán gần cần đăng nhập, bán kính tối đa 5 km, trả tối đa 100 quán. Check-in 10 lần một phút. Quán dọc đường 10 lần một phút, 100 một ngày, chờ Vietmap tối đa 4 giây. | `TestCheckinFlow`, `TestRecommendEndpoint`, `TestEveryCreateRouteIsRateLimited` | Gợi ý quán mở cho khách và không giới hạn số lần, mỗi lần đọc mọi quán có bán món. Vietmap lỗi hoặc hết hạn mức thì quán dọc đường tính theo đường thẳng, app nói rõ. |
| E | Dùng lượt quét của người khác để check-in. Check-in quán đã ẩn. | Chỉ nhận lượt quét của chính người gọi. Quán ẩn trả 404. | `TestCheckinFlow`, `TestPermissionMatrix` | Chủ quán có thể đưa mã QR cho người quen check-in từ xa bằng vị trí giả. |

### 10. Dịch tự động

App gửi chữ cần dịch, API gọi lần lượt các nhà dịch đã cấu hình. Bản dịch chỉ nhớ 24 giờ trong RAM và trong bộ nhớ của app.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Tự khai `X-Forwarded-For` hoặc đổi địa chỉ liên tục để được tính là nhiều khách. | Chỉ đọc header này từ proxy đã khai. IPv6 gộp theo dải /64. | `TestHandlerSlowBodiesAndIPv6`, `TestWarnsWhenProxyNotTrusted` | Không có. |
| T | Nhà dịch trả câu làm hỏng chỗ điền số, tên. | Câu mất hoặc thừa dấu giữ chỗ bị bỏ ở cả server và app, app hiện chữ gốc. | `TestServiceRejectsCorruptPlaceholdersWithoutCaching`, `rejectsNewFormatterArgumentsInjectedByProvider` | Không kiểm được nghĩa của câu dịch. |
| R | Có người dùng hết phần dịch trong ngày mà không biết ai. | Ký tự đếm riêng theo IP hoặc tài khoản. | `TestDailyCharacterBudget` | Hết phần dịch trong ngày thì không có dòng log nào cho biết ai dùng nhiều. |
| I | Lộ khóa của nhà dịch. Thông tin riêng bị gửi ra ngoài. | Khóa chỉ nằm ở server. Số, tên, email chèn vào câu giao diện được giữ lại ở máy. `/privacy` ghi ai nhận nội dung dịch. | `TestMongoTranslate`, `TestGoogleFirstThenAzure` | Bài đăng và bình luận gửi nguyên văn. MyMemory nhận câu trên URL. |
| D | Gửi dồn câu dài để đốt tiền. Gửi thật chậm để giữ hết chỗ chờ. | 200.000 ký tự một ngày mỗi khách, 500.000 cả server. Đọc xong yêu cầu mới chiếm chỗ. Hết phần thì hiện chữ gốc. | `TestDailyCharacterBudget`, `TestHandlerSlowBodiesAndIPv6` | Ba địa chỉ IP là đủ dùng hết phần trong ngày của cả server. |
| E | Ép server gọi địa chỉ nội bộ. Dùng server làm máy dịch miễn phí. | Địa chỉ nhà dịch cố định trong cấu hình, trường lạ bị từ chối. | `TestHandlerPublicContractValidationAndRateLimit` | `POST /translations` nhận chữ bất kỳ mà không cần đăng nhập. |

### 11. Web quản trị: nhật ký, thống kê, xuất dữ liệu

Đăng nhập và phiên xem bảng 2. API đọc vai trò trong MySQL và ghi thao tác vào `audit_logs`.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Thay nội dung trang quản trị để lấy mật khẩu của admin. | Web dựng từ code trong kho, CSP chỉ cho chạy script của chính web, chặn nhúng khung. | `browser-smoke.mjs` | Ai chiếm được tài khoản GitHub đang chứa GitHub Pages là thay được trang. |
| T | Đặt tên có mã JavaScript để chạy trong trang quản trị. Sửa nhật ký. | Giá trị chèn vào trang được thoát ký tự HTML. Không route nào sửa nhật ký. | `TestInjectedTextStaysText`, `TestAdminActionsAreAudited` | `audit_logs` dùng chung tài khoản MySQL với API: ai chiếm được API là xóa được nhật ký. |
| R | Admin tải ảnh quét rồi chối. Đổi tên để nhật ký chỉ sang người khác. | Mọi lần tải file đều ghi. Nhật ký hiện cả mã tài khoản, không chỉ tên. | `TestAdminActionsAreAudited` | Xem trang thì không ghi. DB lỗi thì dòng nhật ký chỉ in ra log. |
| I | Người không phải admin gọi API thống kê. Một admin lấy hết ảnh quét. | Nhật ký và danh sách admin chỉ superadmin xem. File tải về và danh sách quét không có người quét, vị trí. | `TestPermissionMatrix`, `TestScanStatsAndExport`, `TestAdminScanListHidesPeople` | Admin nào cũng tải được gần hết ảnh quét, có ghi nhật ký. File zip không mã hóa. |
| D | Xin thống kê nhiều nghìn năm để API hết RAM. | Khoảng ngày tối đa 2 năm. Nhật ký chia trang. | `TestScanStatsAndExport`, `TestJSONBodyLimit` | `audit_logs` chưa có hạn giữ nên lớn dần. |
| E | Admin thường tự thêm admin. Có token superadmin rồi lặng lẽ tạo tài khoản quản trị mới. | Chỉ superadmin thêm, gỡ được. Thêm admin thì mọi superadmin nhận thư báo. | `TestSuperadminManagesAdmins`, `TestPermissionMatrix` | Thêm, gỡ admin không hỏi lại mật khẩu hay mã 2 lớp. |

### 12. Triển khai

Khách gọi qua reverse proxy có TLS tới API và web trong Docker. API nối MySQL, MongoDB, AI bằng mạng nội bộ. Bí mật nằm trong tệp môi trường ngoài Git.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Tự khai IP để né khóa đăng nhập. Nghe lén token trên WiFi chung. | Chỉ tin IP do proxy đã khai gửi. Production bắt buộc HTTPS và cookie `Secure`. | `TestLoginLockoutBehindProxy`, `TestProductionConfiguration` | Bản demo mở cổng API và web bằng HTTP trong mạng LAN. |
| T | Image gốc bị thay ruột dưới cùng tên. Chiếm được API rồi sửa chương trình. | Image ghim theo digest. API và AI chạy bằng `nobody`, file chương trình thuộc root. | `test_pins` | Container chưa đặt `read_only`, `cap_drop`. nginx của web chạy bằng root. |
| R | Người có quyền trên máy chủ gỡ 2 lớp của superadmin hoặc đổi bản đang chạy rồi chối. | Biên bản phát hành ghi commit, digest và người duyệt. | Làm tay theo [hướng dẫn triển khai](docs/production.md) | `--reset-totp` không ghi nhật ký, không gửi thư. `/health` không cho biết đang chạy commit nào. |
| I | Quét cổng MySQL, MongoDB, AI từ ngoài. Đọc biến môi trường lấy khóa. | Production không mở cổng DB, AI. API chỉ nhận các biến đã khai. `.env` không vào Git hay image. | `test_production_compose` | Bản demo đưa cả `.env` vào API. Đi qua ngrok thì ngrok đọc được nội dung. |
| D | Gọi dồn các route công khai, gửi nội dung rất lớn hoặc rất chậm. | Đọc cả yêu cầu tối đa 30 giây. Nội dung tối đa 1 MB, ảnh 25 triệu điểm. Log mỗi container tối đa 50 MB. | `TestJSONBodyLimit`, `TestUploadRejectsPixelBombs`, `test_production_compose` | Container chưa có trần RAM, CPU. Mẫu nginx chưa giới hạn số yêu cầu mỗi IP. |
| E | Chiếm được API rồi dùng luôn tài khoản quản trị MongoDB. | Production đòi tài khoản MongoDB riêng cho API, từ chối `root` và `MONGO_USER`. Mạng của DB và của AI tách nhau. | `TestProductionConfiguration`, `test_production_compose` | Bản demo cho API dùng tài khoản quản trị MongoDB. |

### 13. Sao lưu, phục hồi, thư viện và CI

Người vận hành chạy `scripts/backup_restore.py`. Code đi qua PR và CI rồi dựng thành image từ thư viện đã ghim phiên bản.

| | Có thể xảy ra | Đang chặn bằng | Kiểm bằng | Còn lại |
| --- | --- | --- | --- | --- |
| S | Kho của một thư viện, action hoặc image bị chiếm rồi đẩy bản độc dưới đúng số phiên bản cũ. | Action ghim theo commit, image ghim theo digest. Thư viện Python, npm, Go và bản Gradle được kiểm mã băm. | `test_pins` | Thư viện Android chưa kiểm mã băm. SDK bản đồ lấy từ JitPack. |
| T | Chèn sẵn một superadmin vào bản sao lưu rồi chờ nhóm khôi phục. | Đối chiếu SHA-256 của mọi file trước khi đụng tới đích. Chỉ khôi phục vào container riêng, đang trống. | `test_corrupt_and_missing_archives_rejected`, `test_partial_manifest_rejected` | File mã băm nằm cạnh bản sao và không ký: ai ghi được thư mục là sửa được cả hai. |
| R | Xóa bản cũ hoặc khôi phục nhầm bản rồi nói không phải mình. | File kê khai ghi giờ tạo, tên DB, mã băm. Diễn tập phải có biên bản và người nghiệm thu. | Làm tay theo [hướng dẫn phục hồi](docs/phuc-hoi-du-lieu.md) | Script không ghi ai chạy, trên máy nào. |
| I | Lấy được thư mục sao lưu là có email, số điện thoại, mật khẩu đã băm, vị trí của mọi người. | Thư mục chỉ chủ máy đọc được. Git bỏ qua bản sao. CI quét khóa lộ trong cả lịch sử. | `test_handoff` | Bản sao không mã hóa, phải tự chép sang ổ có mã hóa. |
| D | Sao lưu bị ngắt giữa chừng làm API tắt luôn. Lúc cần khôi phục mới biết bản sao hỏng. | Kiểm image, DB, volume trước khi dừng dịch vụ. Lỗi, bị tắt hoặc đóng terminal thì vẫn bật lại. Không cho hai lượt chạy cùng lúc. Giữ 7 bản ngày, 4 bản tuần. CI diễn tập khôi phục. | `test_missing_volume_does_not_stop_services`, `test_stop_signals_restart_services`, `test_daily_keeps_seven_days_and_four_weeks` | Lỡ lịch thì không ai báo. Bản sao nằm cùng ổ với dữ liệu gốc và không gồm ảnh ở R2. |
| E | PR lạ sửa workflow, hoặc gói npm độc chạy trên CI để lấy quyền ghi vào kho code. | CI chỉ có quyền đọc, không giữ token sau khi lấy code, không dùng bí mật. Mỗi PR quét khóa lộ và lỗ hổng thư viện. | `test_pins` | `npm ci` vẫn chạy script cài đặt của gói. Chưa quét lỗ hổng trong image. Cần bật bảo vệ nhánh `main` trên GitHub. |
