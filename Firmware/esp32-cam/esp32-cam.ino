#include <Arduino.h>
#include <DNSServer.h>
#include <HTTPClient.h>
#include <NetworkClientSecure.h>
#include <Preferences.h>
#include <WebServer.h>
#include <WiFi.h>
#include "esp_camera.h"
#include "board_config.h"  // chọn mạch camera (AI Thinker) -> camera_pins.h
#include "kiem_url.h"      // http chỉ cho IP trong mạng nội bộ, ra Internet phải https

// ===========================================================================
// MỘT bản firmware cho mọi camera. WiFi của quán, địa chỉ server, device key KHÔNG nằm trong code:
// nhập 1 lần qua trang cài đặt của chính camera, lưu vào flash (Preferences), nạp lại firmware không mất.
//
//   1. Web admin > Thiết bị > Thêm: đặt tên, chọn vị trí trên bản đồ, nhận device key (hiện 1 lần).
//   2. Cắm điện. Trong 3 phút đầu (và chừng nào chưa vào được WiFi) camera phát WiFi "PBL4-CAM-xxxx"
//      (LED đỏ nhấp nháy). Mật khẩu WiFi này mỗi camera một khác, tự sinh ở lần chạy đầu và in ra Serial (115200)
//      mỗi lần cắm điện: nạp xong thì ghi lên nhãn dán ở máy. Nối điện thoại vào, trang cài đặt tự bật lên
//      (không thì mở http://192.168.4.1): nhập WiFi quán + địa chỉ server + device key -> Lưu -> tự khởi động lại.
//   3. Chạy: mỗi 0,25-1 giây gửi 1 khung JPEG lên POST <server>/api/v1/devices/frames (header X-Device-Key).
//      Go chuyển khung sang AI; AI chốt món khi 6 khung liền cùng 1 món; khung chốt được Go lưu thành scan,
//      app đọc GET /scans. Camera không phát video cho ai xem và không cần cùng mạng LAN với server.
//   Cài lại (đổi quán, đổi server, dán key mới): rút điện cắm lại, nối vào "PBL4-CAM-xxxx" trong 3 phút đầu.
// ===========================================================================

#if __has_include("secrets.h")  // tuỳ chọn, gitignored: giá trị nạp sẵn khi dev (xem secrets.example.h)
#include "secrets.h"
#endif
#ifndef WIFI_SSID
#define WIFI_SSID ""
#endif
#ifndef WIFI_PASSWORD
#define WIFI_PASSWORD ""
#endif
#ifndef SERVER_URL
#define SERVER_URL ""
#endif
#ifndef DEVICE_KEY
#define DEVICE_KEY ""
#endif

const framesize_t FRAME_SIZE = FRAMESIZE_QVGA;  // 320x240 như luồng cũ; VGA nếu muốn ảnh scan nét hơn (AI chậm hơn chút)
const uint32_t BUSY_MS = 250;                   // AI đang gom khung (đã thấy món): 4 khung/giây, 6 khung ≈ 1,5 giây là chốt
const uint32_t IDLE_MS = 1000;                  // chưa thấy món / đã chốt rồi: 1 khung/giây cho đỡ tốn AI
const uint32_t PORTAL_MS = 3 * 60 * 1000;       // trang cài đặt mở 3 phút đầu sau khi cắm điện (lâu hơn nếu chưa có WiFi)
const uint32_t WIFI_RETRY_MS = 30 * 1000;
const int STATUS_LED = 33;  // LED đỏ trên mạch AI Thinker, LOW = sáng. Nhấp nháy = chưa có WiFi, tắt = đang gửi khung

Preferences prefs;
String ssid, pass, server, key;  // cấu hình đã lưu trong flash
WebServer portal(80);
DNSServer dns;
WiFiClient tcp;  // giữ 1 kết nối TCP cho mọi khung (keep-alive), không bắt tay lại mỗi khung
NetworkClientSecure tls;  // thay tcp khi địa chỉ server là https://
HTTPClient http;
bool camOk = false, portalOn = false;
uint32_t lastWifiRetry = 0, nextFrameAt = 0;

bool initCamera() {
  camera_config_t c = {};
  c.ledc_channel = LEDC_CHANNEL_0;
  c.ledc_timer = LEDC_TIMER_0;
  c.pin_d0 = Y2_GPIO_NUM;
  c.pin_d1 = Y3_GPIO_NUM;
  c.pin_d2 = Y4_GPIO_NUM;
  c.pin_d3 = Y5_GPIO_NUM;
  c.pin_d4 = Y6_GPIO_NUM;
  c.pin_d5 = Y7_GPIO_NUM;
  c.pin_d6 = Y8_GPIO_NUM;
  c.pin_d7 = Y9_GPIO_NUM;
  c.pin_xclk = XCLK_GPIO_NUM;
  c.pin_pclk = PCLK_GPIO_NUM;
  c.pin_vsync = VSYNC_GPIO_NUM;
  c.pin_href = HREF_GPIO_NUM;
  c.pin_sccb_sda = SIOD_GPIO_NUM;
  c.pin_sccb_scl = SIOC_GPIO_NUM;
  c.pin_pwdn = PWDN_GPIO_NUM;
  c.pin_reset = RESET_GPIO_NUM;
  c.xclk_freq_hz = 20000000;
  c.pixel_format = PIXFORMAT_JPEG;
  c.frame_size = FRAME_SIZE;
  c.jpeg_quality = 12;
  c.fb_count = 1;
  c.fb_location = CAMERA_FB_IN_DRAM;
  c.grab_mode = CAMERA_GRAB_WHEN_EMPTY;
  if (psramFound()) {  // AI Thinker có PSRAM: 2 bộ đệm, luôn lấy khung mới nhất
    c.fb_location = CAMERA_FB_IN_PSRAM;
    c.fb_count = 2;
    c.grab_mode = CAMERA_GRAB_LATEST;
    c.jpeg_quality = 10;
  }
  // Nguồn yếu (cắm qua hub USB) làm lần khởi tạo lúc được lúc không: thử lại vài lần
  esp_err_t err = ESP_FAIL;
  for (int i = 1; i <= 5 && err != ESP_OK; i++) {
    if ((err = esp_camera_init(&c)) != ESP_OK) {
      Serial.printf("Camera init loi 0x%x (lan %d/5)\n", err, i);
      esp_camera_deinit();
      delay(1000);
    }
  }
  if (err != ESP_OK) return false;
  sensor_t *s = esp_camera_sensor_get();
  if (s->id.PID == OV3660_PID) {  // cảm biến này lật hình và hơi rực màu
    s->set_vflip(s, 1);
    s->set_brightness(s, 1);
    s->set_saturation(s, -2);
  }
  return true;
}

// ---------------------------------------------------------------- trang cài đặt (AP + captive portal)

String esc(String s) {  // cho value="..." trong HTML (tên WiFi có thể chứa " < &)
  s.replace("&", "&amp;");
  s.replace("\"", "&quot;");
  s.replace("<", "&lt;");
  return s;
}

String apName() {
  String mac = WiFi.macAddress();  // "AA:BB:CC:DD:EE:FF" -> 4 ký tự cuối, mỗi camera một tên
  mac.replace(":", "");
  return "PBL4-CAM-" + mac.substring(8);
}

// Repo công khai nên không để mật khẩu chung trong code: mỗi camera tự sinh một lần rồi giữ trong flash.
// Chỉ gọi khi WiFi đã bật (WiFi.mode): lúc đó esp_random() mới là số ngẫu nhiên thật.
String apPassword() {
  String p = prefs.getString("ap_pass");
  if (!p.length()) {
    const char chars[] = "abcdefghjkmnpqrstuvwxyz23456789";  // bỏ i l o 0 1 cho khỏi đọc nhầm
    for (int i = 0; i < 12; i++) p += chars[esp_random() % (sizeof(chars) - 1)];
    prefs.putString("ap_pass", p);
  }
  return p;
}

// WebServer nghe cả phía WiFi của quán, nơi khách nào cũng vào được: trang cài đặt chỉ trả lời máy đã nối vào WiFi
// cài đặt (biết mật khẩu trên nhãn).
bool tuWifiCaiDat() {
  IPAddress ap = WiFi.softAPIP(), may = portal.client().remoteIP();
  if (portal.client().localIP() == ap && may[0] == ap[0] && may[1] == ap[1] && may[2] == ap[2]) return true;
  portal.send(403, "text/plain", "");
  return false;
}

void handleForm() {
  if (!tuWifiCaiDat()) return;
  int n = WiFi.scanNetworks();  // ~2 giây; gợi ý WiFi quanh đây, vẫn gõ tay được
  String nets;
  for (int i = 0; i < n; i++) nets += "<option value=\"" + esc(WiFi.SSID(i)) + "\">";
  String html = R"html(<!doctype html><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1">
<title>PBL4 camera</title><style>body{font:16px system-ui;max-width:420px;margin:24px auto;padding:0 16px}
label{display:block;margin:14px 0 4px}input,button{width:100%;padding:10px;font-size:16px;box-sizing:border-box}
button{margin-top:18px;background:#c2562c;color:#fff;border:0;border-radius:8px}</style>
<h2>Cài đặt camera )html" + apName() + R"html(</h2><form method=post action=/save>
<label>WiFi tại quán</label><input name=ssid list=nets required value=")html" + esc(ssid) + R"html("><datalist id=nets>)html" + nets + R"html(</datalist>
<label>Mật khẩu WiFi</label><input name=pass type=password placeholder="để trống nếu WiFi không có mật khẩu">
<label>Địa chỉ server</label><input name=server required placeholder="https://ten-mien hoặc http://192.168.1.10:8080" value=")html" + esc(server) + R"html(">
<label>Device key (web admin › Thiết bị)</label><input name=key placeholder=")html"
    + (key.length() ? "đã có, để trống = giữ key cũ" : "dán key hiện 1 lần lúc tạo thiết bị") + R"html(">
<button>Lưu và khởi động lại</button></form>)html";
  portal.send(200, "text/html; charset=utf-8", html);
}

void handleSave() {
  if (!tuWifiCaiDat()) return;
  String s = portal.arg("ssid"), sv = portal.arg("server"), k = portal.arg("key");
  s.trim();
  sv.trim();
  k.trim();
  while (sv.endsWith("/")) sv.remove(sv.length() - 1);
  const char *loi = url_loi(sv.c_str());
  if (!s.length() || loi) {
    portal.send(400, "text/plain; charset=utf-8", s.length() ? String("Dia chi server: ") + loi : String("Thiếu tên WiFi"));
    return;
  }
  // Trang này mở cho ai biết mật khẩu WiFi cài đặt: đổi nơi nhận khung hình mà giữ key cũ thì camera sẽ tự gửi key thật sang
  // đó. Server http:// là một IP trong mạng, không kiểm được chứng chỉ: đổi WiFi là IP đó thành máy khác.
  if (key.length() && !k.length() && (sv != server || (s != ssid && sv.startsWith("http://")))) {
    portal.send(400, "text/plain; charset=utf-8", "Đổi địa chỉ server, hoặc đổi WiFi khi server là http://, thì phải dán lại device key");
    return;
  }
  prefs.putString("ssid", s);
  prefs.putString("pass", portal.arg("pass"));
  prefs.putString("server", sv);
  if (k.length()) prefs.putString("key", k);
  portal.send(200, "text/html; charset=utf-8",
              "<meta charset=utf-8><h2>Đã lưu. Camera khởi động lại và vào WiFi \"" + esc(s) + "\".</h2>");
  delay(500);
  ESP.restart();
}

void startPortal() {
  String matKhau = apPassword();
  WiFi.softAP(apName().c_str(), matKhau.c_str());
  dns.start(53, "*", WiFi.softAPIP());  // mọi tên miền -> trang cài đặt: điện thoại tự bật "đăng nhập mạng WiFi"
  portal.on("/", handleForm);
  portal.on("/save", HTTP_POST, handleSave);
  portal.onNotFound([] {
    portal.sendHeader("Location", "http://" + WiFi.softAPIP().toString() + "/");
    portal.send(302, "text/plain", "");
  });
  portal.begin();
  portalOn = true;
  Serial.printf("Trang cai dat: noi WiFi \"%s\" (mat khau: %s) roi mo http://%s\n", apName().c_str(), matKhau.c_str(),
                WiFi.softAPIP().toString().c_str());
}

void stopPortal() {
  portal.stop();
  dns.stop();
  WiFi.softAPdisconnect(true);  // tắt AP, giữ STA
  portalOn = false;
  Serial.println("Da tat trang cai dat (rut dien cam lai de mo lai)");
}

// ---------------------------------------------------------------- gửi khung lên server

void sendFrame() {
  uint32_t t0 = millis();
  camera_fb_t *fb = esp_camera_fb_get();
  if (!fb) {
    Serial.println("Khong lay duoc khung hinh");
    nextFrameAt = t0 + IDLE_MS;
    return;
  }
  int code = http.POST(fb->buf, fb->len);
  esp_camera_fb_return(fb);
  String body = code > 0 ? http.getString() : String();
  // Go trả {"status":"none|confirming|confirmed","streak":n,"label":"pho","confidence":0.72,"scan_id":123}
  // -1 = không tới được server (sai địa chỉ, server tắt); 401 = device key sai hoặc đã "Tạo lại key" trên web admin
  Serial.printf("%d %s\n", code, body.c_str());
  if (code == 401) Serial.println("-> rut dien cam lai, noi WiFi PBL4-CAM-xxxx, dan device key moi");
  // ponytail: 2 tốc độ theo trạng thái AI trả về; tiết kiệm hơn nữa thì so khung với khung trước rồi mới gửi
  bool busy = body.indexOf("\"confirming\"") >= 0;
  nextFrameAt = t0 + (busy ? BUSY_MS : IDLE_MS);
}

void setup() {
  Serial.begin(115200);
  Serial.println();
  pinMode(STATUS_LED, OUTPUT);

  prefs.begin("cam");
  if (!prefs.isKey("ssid") && *WIFI_SSID) {  // lần nạp đầu khi dev: lấy từ secrets.h, khỏi vào trang cài đặt
    prefs.putString("ssid", WIFI_SSID);
    prefs.putString("pass", WIFI_PASSWORD);
    prefs.putString("server", SERVER_URL);
    prefs.putString("key", DEVICE_KEY);
  }
  ssid = prefs.getString("ssid");
  pass = prefs.getString("pass");
  server = prefs.getString("server");
  key = prefs.getString("key");

  camOk = initCamera();
  if (!camOk) Serial.println("Camera hong: chi mo trang cai dat, khong gui khung hinh");

  WiFi.mode(WIFI_AP_STA);
  WiFi.setSleep(false);
  WiFi.setAutoReconnect(true);
  startPortal();
  if (ssid.length()) {
    WiFi.begin(ssid.c_str(), pass.c_str());
    Serial.printf("Dang vao WiFi \"%s\"...\n", ssid.c_str());
  } else {
    Serial.println("Chua cau hinh: vao trang cai dat");
  }
  Serial.printf("Server: %s | device key: %s\n", server.length() ? server.c_str() : "(chua co)", key.length() ? "da co" : "CHUA CO");

  if (const char *loi = url_loi(server.c_str())) {  // cấu hình cũ: không gửi device key qua http ra Internet
    if (server.length()) Serial.printf("Dia chi server khong dung duoc: %s\n", loi);
    server = "";
  }
  if (server.startsWith("https://")) {
    tls.useBuiltinCACertBundle();  // kiểm chứng chỉ máy chủ; chứng chỉ sai thì không nối, không lùi về http
    tls.setHandshakeTimeout(8);
    http.begin(tls, server + "/api/v1/devices/frames");
  } else {
    http.begin(tcp, server + "/api/v1/devices/frames");
  }
  http.addHeader("Content-Type", "image/jpeg");  // header giữ nguyên cho mọi khung tới khi gọi begin()/end()
  http.addHeader("X-Device-Key", key);
  http.setConnectTimeout(3000);
  http.setTimeout(8000);  // AI bận thì chờ thêm
}

void loop() {
  if (portalOn) {
    dns.processNextRequest();
    portal.handleClient();
    if (millis() > PORTAL_MS && WiFi.isConnected()) stopPortal();
  }
  if (!WiFi.isConnected()) {
    digitalWrite(STATUS_LED, (millis() / 400) % 2);  // nhấp nháy
    if (ssid.length() && millis() - lastWifiRetry > WIFI_RETRY_MS) {  // router bật sau camera: tự thử lại
      lastWifiRetry = millis();
      WiFi.begin(ssid.c_str(), pass.c_str());
    }
    delay(10);
    return;
  }
  digitalWrite(STATUS_LED, HIGH);  // tắt
  if (!camOk || !server.length() || millis() < nextFrameAt) {
    delay(5);
    return;
  }
  sendFrame();
}
