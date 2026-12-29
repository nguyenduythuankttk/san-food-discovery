// Gọi backend Go (Server/) và AI service, kiểu dữ liệu khớp DTO trong Server/internal/*/dto.go

// GitHub Pages không gửi được header chống nhúng khung (nginx thì có): bị nhúng thì xoá trang, khỏi bị lừa bấm (clickjacking)
if (window.top !== window.self) {
  document.documentElement.remove()
  throw new Error('Trang quản trị không chạy trong khung của trang khác')
}

const trimUrl = (v, fallback) => (v ?? '').trim().replace(/\/+$/, '') || fallback

/** Gốc server (không kèm /api/v1), dùng cho /health */
export const API_ORIGIN = trimUrl(import.meta.env.VITE_API_URL, 'http://localhost:8080')
const API_BASE = `${API_ORIGIN}/api/v1`
/** AI service đang đọc camera (AI/ai-service/demo_web.py): /video và /api/result */
export const AI_ORIGIN = trimUrl(import.meta.env.VITE_AI_URL, 'http://localhost:8002')

if (import.meta.env.DEV && !import.meta.env.VITE_API_URL) {
  console.warn(`[env] Chưa đặt VITE_API_URL, dùng mặc định ${API_ORIGIN}`)
}

// ================= lỗi =================

/** Lỗi trả về từ API, message đã dịch sang tiếng Việt để hiển thị thẳng cho người dùng */
class ApiError extends Error {
  constructor(status, message, code = '') {
    super(message)
    this.name = 'ApiError'
    this.status = status
    /** Nguyên văn lỗi backend gửi về (field "error"), hoặc mã nội bộ của frontend */
    this.code = code
  }
}

// Lỗi backend trả về dạng {"error": "<chuỗi tiếng Anh>"}; khoá viết thường
const KNOWN_ERRORS = {
  'invalid email or password': 'Email hoặc mật khẩu không đúng.',
  'invalid or expired refresh token': 'Phiên đăng nhập đã hết hạn, vui lòng đăng nhập lại.',
  'invalid or expired token': 'Phiên đăng nhập không hợp lệ hoặc đã hết hạn.',
  'missing authorization header': 'Bạn chưa đăng nhập.',
  'invalid token subject': 'Phiên đăng nhập không hợp lệ.',
  unauthorized: 'Bạn chưa đăng nhập.',
  forbidden: 'Bạn không có quyền thực hiện thao tác này.',
  'email already in use': 'Email đã được sử dụng.',
  'phone already in use': 'Số điện thoại đã được sử dụng.',
  'email or phone already in use': 'Email hoặc số điện thoại đã được sử dụng.',
  'duplicated key not allowed': 'Dữ liệu bị trùng (email hoặc số điện thoại đã được sử dụng).',
  'password must be at most 72 bytes': 'Mật khẩu quá dài (tối đa 72 byte).',
  'password must be at least 8 characters': 'Mật khẩu tối thiểu 8 ký tự.',
  'admin password must be at least 12 characters': 'Mật khẩu quản trị tối thiểu 12 ký tự.',
  'password too common': 'Mật khẩu này quá phổ biến, dễ bị đoán. Hãy chọn mật khẩu khác.',
  // xác thực 2 lớp (Server/internal/auth/totp.go)
  'totp required': 'Nhập mã trong ứng dụng xác thực để đăng nhập.',
  'invalid totp code': 'Mã xác thực không đúng hoặc đã dùng rồi. Đợi mã mới rồi thử lại.',
  'totp already enabled': 'Tài khoản đã bật xác thực 2 lớp.',
  'totp not set up': 'Tài khoản chưa bật xác thực 2 lớp.',
  'totp setup required': 'Tài khoản quản trị phải bật xác thực 2 lớp trong Hồ sơ trước.',
  'wrong password': 'Mật khẩu không đúng.',
  'origin not allowed': 'Địa chỉ trang quản trị này chưa được khai trong ADMIN_WEB_URL của máy chủ.',
  'invalid or expired otp': 'Mã xác thực sai hoặc đã hết hạn.',
  'otp requested too recently': 'Vừa gửi mã rồi, đợi 1 phút rồi gửi lại.',
  'user not found': 'Không tìm thấy tài khoản.',
  'food not found': 'Không tìm thấy món ăn.',
  'training already running': 'AI đang huấn luyện. Hãy chờ hoàn tất.',
  'ai service unavailable': 'Dịch vụ AI không phản hồi.',
  'model version not found': 'Không tìm thấy phiên bản mô hình.',
  'model report not available': 'Chưa lập được báo cáo của phiên bản này.',
  'model not split: run ai/tools/tach_model.py': 'Dịch vụ AI chưa có model hai khúc để huấn luyện.',
  'training job not found': 'Không tìm thấy lượt huấn luyện.',
  'sample not found': 'Không tìm thấy ảnh huấn luyện.',
  'image required': 'Vui lòng chọn ít nhất một ảnh.',
  'too many images (max 20)': 'Mỗi lần chỉ gửi được tối đa 20 ảnh.',
  'too many images (max 30)': 'Quán đã đủ 30 ảnh. Hãy xoá bớt ảnh cũ rồi thêm lại.',
  'request too large (max 8mb)': 'Tổng dung lượng ảnh mỗi lần gửi tối đa 8 MiB.',
  'invalid source': 'Nguồn ảnh huấn luyện không hợp lệ.',
  'provide either food_name or food_id': 'Vui lòng nhập tên món ăn.',
  'multiple foods have this name': 'Có nhiều món cùng tên. Hãy đổi tên để phân biệt trong danh mục Món ăn rồi thử lại.',
  'food is not sold in this size': 'Món ăn không có kích cỡ này. Hãy chọn kích cỡ khác.',
  'image not found': 'Không tìm thấy ảnh.',
  'label already exists': 'Nhãn đã được dùng. Hãy chọn nhãn khác.',
  'label must contain latin letters or digits': 'Nhãn phải có chữ cái hoặc chữ số không dấu (a–z, 0–9).',
  'store not found': 'Không tìm thấy quán.',
  'device disabled': 'Thiết bị đang bị tạm khóa. Liên hệ quản trị viên để mở lại.',
  'device not found': 'Không tìm thấy thiết bị ESP.',
  'only the device owner can do this': 'Chỉ tài khoản đã đăng ký thiết bị mới làm được thao tác này.',
  'device name must contain 1 to 100 characters': 'Tên thiết bị phải có từ 1 đến 100 ký tự.',
  'provide both latitude (-90 to 90) and longitude (-180 to 180)': 'Nhập đủ vĩ độ từ -90 đến 90 và kinh độ từ -180 đến 180.',
  'place_id already exists': 'Place ID đã được dùng cho một quán khác.',
  'menu item already exists': 'Món này (cùng size) đã có trong menu của quán.',
  'you have already reviewed this item': 'Bạn đã đánh giá mục này rồi. Hãy bấm “Sửa đánh giá” ở bài cũ của bạn.',
  'menu item not found': 'Không tìm thấy món trong menu.',
  'store or food not found': 'Không tìm thấy quán hoặc món ăn (có thể vừa bị xoá).',
  'price must be greater than 0': 'Giá phải lớn hơn 0.',
  'size must be s, m or l': 'Size phải là S, M hoặc L.',
  'unknown size': 'Kích cỡ không tồn tại. Vui lòng tải lại danh sách kích cỡ.',
  'cannot delete the last image of a food': 'Món ăn phải có ít nhất một ảnh.',
  'review not found': 'Không tìm thấy đánh giá hoặc bạn không có quyền sửa đánh giá này.',
  'favorite not found': 'Món hoặc quán chưa có trong danh sách yêu thích.',
  'provide score, comment or image_urls': 'Nhập điểm, nội dung hoặc ảnh cần thay đổi.',
  'images must be uploaded via /uploads': 'Ảnh phải được tải lên từ máy, không dùng link ngoài.',
  'suggestion not found': 'Đề nghị này đã được duyệt hoặc từ chối.',
  // chủ quán nhận quán có sẵn (Server/internal/store/claim.go)
  'claim not found': 'Yêu cầu này đã được duyệt hoặc từ chối.',
  // duyệt ảnh scan làm ảnh huấn luyện (Server/internal/training/candidates.go)
  'scan not found': 'Ảnh scan này không còn chờ duyệt.',
  'scan already reviewed': 'Ảnh này đã được duyệt hoặc bỏ.',
  'cannot read scan image': 'Không đọc được ảnh từ nơi lưu.',
  'no valid image': 'AI không đọc được ảnh này.',
  // ảnh khách góp để dạy AI (Server/internal/training/photos.go)
  'food_id required': 'Chọn món cho ảnh này trước khi nhận.',
  'photo not found': 'Không còn ảnh này, có thể người gửi vừa xoá tài khoản.',
  'photo already reviewed': 'Ảnh này đã được duyệt hoặc bỏ.',
  'store already has an owner': 'Quán này đã có chủ. Từ chối yêu cầu này.',
  'you already have a store': 'Người gửi đã có quán khác. Từ chối yêu cầu này.',
  'food already exists': 'Món này đã có trong danh mục.',
  'name must contain letters or digits': 'Tên món phải có chữ hoặc số.',
  'internal server error': 'Máy chủ gặp lỗi, vui lòng thử lại sau.',
  // N2 đa ngôn ngữ (HOP-DONG-DA-NGON-NGU mục 4.3)
  'unsupported language': 'Ngôn ngữ không hỗ trợ (chỉ có vi, en, ja).',
  'invalid allergen code': 'Mã dị ứng không hợp lệ.',
  'translation name required': 'Bản dịch phải có tên món.',
  'food has no image': 'Món mới chưa có ảnh: hãy thêm ảnh ở trang chi tiết món.',
  'too many requests': 'Bạn thao tác quá nhanh, thử lại sau ít phút.', // = ui.tsv error_too_many_requests
  'malformed request': 'Dữ liệu gửi lên bị lỗi.', // = ui.tsv error_malformed_request
  'translation unavailable': 'Chưa dịch được lúc này, thử lại sau.', // C6-3, = ui.tsv error_translation_unavailable
  // N9 thống kê
  'from must not be after to': 'Ngày bắt đầu phải trước hoặc bằng ngày kết thúc.',
  'date range too long (max 2 years)': 'Chọn khoảng ngày tối đa 2 năm.',
  'only jpeg, png, webp are allowed': 'Chỉ nhận ảnh JPEG, PNG hoặc WebP.',
  'cannot read image': 'Không đọc được ảnh hoặc ảnh lớn hơn 5MB.',
  'image too large (max 25 megapixels)': 'Ảnh quá lớn (tối đa 25 triệu điểm ảnh). Hãy thu nhỏ rồi tải lại.',
  'upload failed': 'Tải ảnh lên thất bại, vui lòng thử lại.',
  'image upload is not configured': 'Máy chủ chưa cấu hình nơi lưu ảnh (Cloudflare R2).',
}

// Tên field trong struct Go -> nhãn hiển thị
const FIELD_LABELS = {
  Name: 'Tên', Label: 'Label', SearchKey: 'Từ khoá tìm kiếm', Description: 'Mô tả', ImageURLs: 'Ảnh', Images: 'Ảnh',
  URL: 'URL ảnh', URLs: 'Danh sách ảnh', PlaceID: 'Place ID', Address: 'Địa chỉ', Phone: 'Số điện thoại',
  Latitude: 'Vĩ độ', Longitude: 'Kinh độ', OpenTime: 'Giờ mở cửa', CloseTime: 'Giờ đóng cửa', Email: 'Email',
  Password: 'Mật khẩu', Username: 'Tên người dùng', AvatarURL: 'Ảnh đại diện', FoodID: 'Mã món', FoodName: 'Tên món',
  Size: 'Size', Sizes: 'Kích cỡ', Score: 'Điểm đánh giá', Comment: 'Nội dung đánh giá', Keyword: 'Từ khoá',
  Price: 'Giá', RefreshToken: 'Refresh token', Code: 'Mã xác thực',
}

const TAG_MESSAGES = {
  required: 'là bắt buộc',
  email: 'không phải email hợp lệ',
  url: 'không phải URL hợp lệ',
  max: 'vượt quá độ dài cho phép',
  min: 'quá ngắn',
  latitude: 'phải nằm trong khoảng -90 đến 90',
  longitude: 'phải nằm trong khoảng -180 đến 180',
  e164: 'phải theo định dạng quốc tế, ví dụ +84901234567',
  oneof: 'không nằm trong các giá trị cho phép',
}

const VALIDATION_RE = /Key: '[^']*?\.?([A-Za-z]+)(?:\[\d+\])?' Error:Field validation for '[^']+' failed on the '([^']+)' tag/g

function translateValidation(raw) {
  const parts = []
  for (const m of raw.matchAll(VALIDATION_RE)) {
    const text = `${FIELD_LABELS[m[1]] ?? m[1]} ${TAG_MESSAGES[m[2]] ?? `không hợp lệ (${m[2]})`}`
    if (!parts.includes(text)) parts.push(text)
  }
  return parts.length ? `Dữ liệu không hợp lệ: ${parts.join('; ')}.` : null
}

function defaultMessage(status) {
  if (status === 0) return 'Không kết nối được máy chủ. Kiểm tra mạng hoặc địa chỉ backend.'
  if (status === 400) return 'Dữ liệu gửi lên không hợp lệ.'
  if (status === 401) return 'Phiên đăng nhập không hợp lệ hoặc đã hết hạn.'
  if (status === 403) return 'Bạn không có quyền thực hiện thao tác này.'
  if (status === 404) return 'Không tìm thấy dữ liệu hoặc chức năng chưa được backend hỗ trợ.'
  if (status === 409) return 'Dữ liệu bị trùng với bản ghi đã có.'
  if (status >= 500) return 'Máy chủ gặp lỗi, vui lòng thử lại sau.'
  return `Yêu cầu thất bại (mã ${status}).`
}

function translateError(status, raw) {
  const text = raw.trim()
  const known = KNOWN_ERRORS[text.toLowerCase()]
  if (known) return known
  const validation = translateValidation(text)
  if (validation) return validation
  if (/gio khong hop le/i.test(text)) return 'Giờ không hợp lệ, dùng định dạng HH:MM (00:00 – 23:59).'
  if (status === 400 && /^invalid [a-z_]+$/i.test(text)) return 'ID trên đường dẫn không hợp lệ.'
  if (status === 400 && /json|unmarshal|cannot|decimal|EOF/i.test(text)) return 'Dữ liệu gửi lên sai định dạng.'
  if (/duplicate/i.test(text)) return 'Dữ liệu bị trùng với bản ghi đã có.'
  return defaultMessage(status)
}

function toApiError(res, body) {
  const { status } = res
  const raw = typeof body?.error === 'string' ? body.error : typeof body === 'string' ? body : ''
  const wait = status === 429 && Number(res.headers.get('Retry-After'))
  const err = new ApiError(status, translateError(status, raw), raw)
  if (wait) err.message = `Bạn thao tác quá nhanh. Thử lại sau ${wait < 60 ? `${wait} giây` : `${Math.ceil(wait / 60)} phút`}.`
  err.body = body // trường đi kèm lỗi, vd /health 503 vẫn có trạng thái từng phần; nhập món sai: {index, label}
  return err
}

/** Lấy thông điệp hiển thị được từ một lỗi bất kỳ */
export function errorMessage(err, fallback = 'Đã có lỗi xảy ra, vui lòng thử lại.') {
  return err instanceof Error && err.message ? err.message : fallback
}

export const isApiError = (err, status) => err instanceof ApiError && (status === undefined || err.status === status)

// ================= phiên đăng nhập =================

/**
 * Đọc payload của JWT (không kiểm tra chữ ký: việc đó do backend làm).
 * Frontend chỉ dùng để biết role, user id và thời điểm hết hạn.
 */
export function decodeJwt(token) {
  try {
    const b64 = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const bytes = Uint8Array.from(atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4)), (c) => c.charCodeAt(0))
    return JSON.parse(new TextDecoder().decode(bytes))
  } catch {
    return null
  }
}

/** Token hết hạn hoặc sắp hết hạn trong 15 giây tới */
const isTokenExpired = (token) => (decodeJwt(token)?.exp ?? 0) * 1000 <= Date.now() + 15_000
// superadmin có mọi quyền của admin, thêm trang Quản trị viên (khớp middleware.IsAdminRole ở server)
const isAdminToken = (token) => ['admin', 'superadmin'].includes(decodeJwt(token)?.role)

/*
 * Refresh token nằm trong cookie HttpOnly do server đặt (login gửi cookie_session), JavaScript không đọc được.
 * localStorage chỉ giữ access token (sống 15 phút) để tải lại trang và các tab dùng chung.
 */
const SESSION_KEY = 'pbl4.admin.session'
/** Lý do phiên vừa kết thúc, để trang đăng nhập hiển thị thông báo: expired | forbidden */
export const END_REASON_KEY = 'pbl4.admin.endReason'

export function readSession() {
  try {
    const s = JSON.parse(localStorage.getItem(SESSION_KEY))
    return typeof s?.accessToken === 'string' ? s : null
  } catch {
    return null
  }
}

const writeSession = (s) => localStorage.setItem(SESSION_KEY, JSON.stringify(s))
export const clearSession = () => localStorage.removeItem(SESSION_KEY)

// phiên cất kiểu cũ (trước 12/2026) còn refresh token trong localStorage: thu hồi rồi đăng nhập lại để chuyển sang cookie
const legacyRefresh = readSession()?.refreshToken
if (legacyRefresh) {
  clearSession()
  void revokeSession({ refresh_token: legacyRefresh })
}

/** Phiên hợp lệ của admin, hoặc null (vd token còn sót lại sau khi bị hạ quyền) */
export function adminClaims() {
  const s = readSession()
  return s && isAdminToken(s.accessToken) ? decodeJwt(s.accessToken) : null
}

/** Kết thúc phiên do lỗi xác thực: về trang đăng nhập kèm lý do */
function endSession(reason) {
  clearSession()
  sessionStorage.setItem(END_REASON_KEY, reason)
  location.replace(`/login.html?next=${encodeURIComponent(location.pathname + location.search + location.hash)}`)
}

const sessionExpiredError = () => new ApiError(401, 'Phiên đăng nhập đã hết hạn, vui lòng đăng nhập lại.', 'session_expired')

// ================= gọi API =================

function buildUrl(path, query, root) {
  const url = new URL((root ? API_ORIGIN : API_BASE) + path)
  for (const [k, v] of Object.entries(query ?? {})) {
    if (v !== undefined && v !== null && v !== '') url.searchParams.set(k, String(v))
  }
  return url
}

async function send(url, method, body, token) {
  // trang quản trị luôn đọc / sửa bản tiếng Việt của món: không để trình duyệt tự gửi tiếng của máy (N2 chọn tiếng theo header)
  // ngrok-skip-browser-warning: backend sau ngrok gói free, thiếu header này ngrok trả trang cảnh báo HTML thay cho JSON
  const headers = { Accept: 'application/json', 'Accept-Language': 'vi', 'ngrok-skip-browser-warning': '1' }
  // FormData: để trình duyệt tự đặt Content-Type kèm boundary
  const form = body instanceof FormData
  if (body !== undefined && !form) headers['Content-Type'] = 'application/json'
  if (token) headers.Authorization = `Bearer ${token}`
  try {
    return await fetch(url, {
      method,
      headers,
      body: body === undefined || form ? body : JSON.stringify(body),
      // cookie phiên chỉ dùng cho /auth; keepalive: đăng xuất vẫn gửi xong khi trang đang chuyển đi
      credentials: url.pathname.startsWith('/api/v1/auth/') ? 'include' : 'same-origin',
      keepalive: url.pathname === '/api/v1/auth/logout',
    })
  } catch {
    // fetch chỉ ném lỗi khi không tới được server (mất mạng, sai địa chỉ, bị CORS chặn)
    throw new ApiError(0, 'Không kết nối được máy chủ. Kiểm tra mạng hoặc địa chỉ backend (VITE_API_URL).', 'network_error')
  }
}

async function parseBody(res) {
  const text = res.status === 204 ? '' : await res.text()
  if (!text) return undefined
  try {
    return JSON.parse(text)
  } catch {
    return text
  }
}

/** Thu hồi refresh token trong cookie, lỗi thì bỏ qua (dùng khi đăng xuất / tài khoản mất quyền) */
async function revokeSession(body) {
  try {
    await send(buildUrl('/auth/logout'), 'POST', body)
  } catch {
    // không chặn việc đăng xuất ở phía trình duyệt
  }
}

async function performRefresh(staleAccessToken) {
  const current = readSession()
  if (!current) {
    endSession('expired')
    throw sessionExpiredError()
  }
  // Tab khác (hoặc request khác) đã gia hạn xong trong lúc chờ
  if (current.accessToken !== staleAccessToken && !isTokenExpired(current.accessToken)) return current

  const res = await send(buildUrl('/auth/refresh'), 'POST')
  const data = await parseBody(res)
  if (!res.ok) {
    if (res.status === 400 || res.status === 401) {
      // refresh token xoay vòng: nếu tab khác vừa đổi token thì dùng token mới thay vì đăng xuất
      const latest = readSession()
      if (latest && latest.accessToken !== current.accessToken) return latest
      endSession('expired')
      throw sessionExpiredError()
    }
    throw toApiError(res, data)
  }

  const next = { accessToken: data.access_token }
  // role được đọc lại từ DB mỗi lần refresh: tài khoản bị hạ quyền thì kết thúc phiên
  if (!isAdminToken(next.accessToken)) {
    void revokeSession()
    endSession('forbidden')
    throw new ApiError(403, 'Tài khoản không còn quyền quản trị.', 'not_admin')
  }
  writeSession(next)
  return next
}

let inflightRefresh = null

/**
 * Gia hạn access token bằng refresh token. Chỉ chạy 1 lần dù nhiều request cùng gặp 401,
 * và dùng Web Locks để các tab không cùng lúc dùng 1 refresh token (backend chỉ cho dùng 1 lần).
 */
function refreshSession(staleAccessToken) {
  if (!inflightRefresh) {
    const run = () => performRefresh(staleAccessToken)
    inflightRefresh = (navigator.locks ? navigator.locks.request('pbl4-admin-refresh', run) : run()).finally(() => {
      inflightRefresh = null
    })
  }
  return inflightRefresh
}

async function getAccessToken() {
  const s = readSession()
  if (!s) throw new ApiError(401, 'Bạn chưa đăng nhập.', 'no_session')
  // Gia hạn trước khi gửi để tránh 1 lượt 401 không cần thiết
  return isTokenExpired(s.accessToken) ? (await refreshSession(s.accessToken)).accessToken : s.accessToken
}

/**
 * options: method, body, query, auth (mặc định true: gửi access token, tự gia hạn),
 * root (đường dẫn tính từ gốc server thay vì /api/v1)
 */
export async function api(path, { method = 'GET', body, query, auth = true, root = false } = {}) {
  const url = buildUrl(path, query, root)
  let token = auth ? await getAccessToken() : undefined
  let res = await send(url, method, body, token)

  if (res.status === 401 && token) {
    token = (await refreshSession(token)).accessToken
    res = await send(url, method, body, token)
    if (res.status === 401) {
      endSession('expired')
      throw sessionExpiredError()
    }
  }

  const data = await parseBody(res)
  if (res.ok) return data
  const err = toApiError(res, data)
  // máy chủ bắt buộc 2 lớp mà tài khoản chưa bật: chỉ trang Hồ sơ dùng được
  if (err.code === 'totp setup required' && !location.pathname.startsWith('/profile')) location.replace('/profile/#totp')
  throw err
}

/** Tải file (vd zip xuất dữ liệu) bằng phiên admin, trả Blob; lỗi -> ApiError như api() */
export async function apiBlob(path, { query } = {}) {
  const res = await send(buildUrl(path, query, false), 'GET', undefined, await getAccessToken())
  if (!res.ok) throw toApiError(res, await parseBody(res))
  return res.blob()
}

/** Đăng nhập: chỉ giữ phiên nếu là tài khoản admin. code: mã xác thực 2 lớp, khi server trả "totp required" */
export async function login(email, password, code) {
  const res = await api('/auth/login', { method: 'POST', body: { email, password, code, cookie_session: true }, auth: false })
  if (!isAdminToken(res.access_token)) {
    // không giữ phiên của tài khoản thường: thu hồi luôn refresh token vừa cấp
    await revokeSession()
    throw new ApiError(403, 'Tài khoản này không có quyền quản trị.', 'not_admin')
  }
  writeSession({ accessToken: res.access_token })
}

export async function logout() {
  clearSession()
  await revokeSession()
}

/** Thu hồi mọi phiên của tài khoản, kể cả máy khác */
export async function logoutAll() {
  await api('/auth/logout-all', { method: 'POST' })
  clearSession()
}

// ================= ảnh =================

// khớp Server/internal/upload: JPEG/PNG/WebP, tối đa 5MB mỗi ảnh
export const IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp']

/** Kiểm tra file trước khi gửi, trả thông báo lỗi hoặc null */
export function imageFilesError(files, max) {
  if (files.length > max) return `Chọn tối đa ${max} ảnh mỗi lần.`
  if (files.some((f) => !IMAGE_TYPES.includes(f.type))) return 'Chỉ nhận ảnh JPEG, PNG hoặc WebP.'
  if (files.some((f) => f.size > 5 << 20)) return 'Mỗi ảnh tối đa 5MB.'
  return null
}

/** Multipart field "image": server tự tải lên Cloudflare R2 rồi lưu link */
export function imageForm(files) {
  const form = new FormData()
  for (const file of files) form.append('image', file)
  return form
}

// POST /uploads: server tải lên R2, trả link để gửi vào image_urls khi tạo món / quán / đánh giá
export const uploadImage = async (file) => (await api('/uploads', { method: 'POST', body: imageForm([file]) })).url

// ================= AI service (demo_web.py) =================

export const LIVE_VIDEO_URL = `${AI_ORIGIN}/video`

/** status: waiting (chưa có hình) · lost (mất tín hiệu) · none (dưới ngưỡng) · confirming (đang đếm) · confirmed (đã chốt) */
export async function getLiveResult() {
  let res
  try {
    res = await fetch(`${AI_ORIGIN}/api/result`, { cache: 'no-store' })
  } catch {
    throw new ApiError(0, `Kiểm tra dịch vụ camera tại ${AI_ORIGIN}.`, 'network_error')
  }
  if (!res.ok) throw new ApiError(res.status, `AI service trả lỗi ${res.status}`)
  return res.json()
}
