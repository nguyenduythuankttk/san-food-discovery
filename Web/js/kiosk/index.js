// Màn kiosk lớn (N7): chiếu lên TV / máy chiếu cho hội đồng, chạy song song với máy quét thật.
// Đăng nhập web admin -> chọn máy quét -> hỏi GET /devices/:id/latest mỗi 1 giây (admin xem được mọi máy).
//   idle: Mochi ngủ · scanning: Mochi nghĩ + chấm đếm khung + đồng hồ · confirmed: ảnh khung chốt, tên 3 thứ tiếng,
//   mô tả, thành phần, dị ứng, chay, miền, độ tin cậy + top-3, 3 quán gợi ý (N8, toạ độ của máy quét), mã QR tải app
//   · not_recognized: Mochi không chắc. Lỗi mạng 3 lần liền: "Mất kết nối", vẫn hỏi tiếp và tự nối lại.
// Chữ cố định 3 tiếng: dòng kiosk_web_<key> trong i18n/ui.tsv (platform web). Bảng TEXT là bản tiếng Việt dự phòng, phải khớp cột vi
// của ui.tsv (text.test.js kiểm).
import QRCode from 'qrcode'
import { ChevronLeft, ChevronRight } from 'lucide'
import { icon } from '../shared/ui.js'
import { adminClaims, api } from '../shared/api.js'
import vi from '../shared/i18n/vi.json'
import en from '../shared/i18n/en.json'
import ja from '../shared/i18n/ja.json'
import { mochi } from './mochi.js'

if (!adminClaims()) {
  location.replace(`/login.html?next=${encodeURIComponent(location.pathname + location.search)}`)
  throw new Error('Chưa đăng nhập')
}

const POLL_MS = 1000
const LANGS = [
  ['vi', 'VI'],
  ['en', 'EN'],
  ['ja', '日本語'],
]
const TABLES = { vi, en, ja }
const TEXT = {
  pick_device: 'Chọn máy quét để chiếu',
  no_devices: 'Chưa có máy quét nào. Thêm máy ở trang Thiết bị ESP.',
  idle: 'Đặt món lên khay và bấm QUÉT',
  scanning: 'Đang nhận diện… giữ món ở giữa khay',
  seconds_left: 'Còn {n} giây',
  frames: 'Khung khớp liên tiếp: {n} / {total}',
  unknown_title: 'Chưa rõ món',
  unknown_body: 'Đặt lại món giữa khay rồi quét lại',
  offline: 'Mất kết nối',
  offline_body: 'Đang thử nối lại máy chủ…',
  confidence: 'Độ tin cậy',
  top3: 'AI đoán',
  ingredients: 'Thành phần',
  allergens: 'Dị ứng',
  no_allergens: 'Chưa ghi nhận chất gây dị ứng',
  stores: 'Quán có món này',
  no_stores: 'Chưa có quán nào bán món này',
  open: 'Đang mở',
  closed: 'Đã đóng',
  get_app: 'Tải app SAN',
  region_bac: 'Miền Bắc',
  region_trung: 'Miền Trung',
  region_nam: 'Miền Nam',
  veg_yes: 'Món chay',
  veg_no: 'Không chay',
  veg_depends: 'Chay tuỳ cách nấu',
  reason_near_and_top_rated: 'Gần, điểm cao',
  reason_top_rated: 'Điểm cao',
  reason_nearest: 'Gần đây', // server gán cho mọi quán trong bán kính gần, không chỉ quán gần nhất
  reason_popular: 'Phổ biến',
}
// biểu tượng dị ứng: hình thành phần của app (chép nguyên vào Web/public/san); mã chưa có hình dùng dấu cảnh báo
const ALLERGEN_ICON = { peanut: 'ing_dau_phong', shellfish: 'ing_tom', fish: 'ing_ca', egg: 'ing_trung', fish_sauce: 'ing_nuoc_mam', soy: 'ing_dau_phu' }
const APP_URL = (import.meta.env.VITE_APP_DOWNLOAD_URL ?? '').trim() // link tải app cho mã QR; trống thì không hiện

const esc = (v) => String(v ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])
const read = (k) => {
  try {
    return localStorage.getItem(k)
  } catch {
    return null
  }
}
const save = (k, v) => {
  try {
    localStorage.setItem(k, v)
  } catch {
    // trình duyệt chặn lưu: chỉ mất lựa chọn khi tải lại
  }
}

let lang = TABLES[read('pbl4.kiosk.lang')] ? read('pbl4.kiosk.lang') : 'vi'
const t = (key, args = {}, l = lang) => (TABLES[l]?.[`kiosk_web_${key}`] ?? TEXT[key]).replace(/\{(\w+)\}/g, (m, k) => args[k] ?? m)

const mainEl = document.getElementById('main')
const titleEl = document.getElementById('title')
const overlayEl = document.getElementById('overlay')

let device = null // máy đang chiếu (GET /admin/devices)
let latest = null // phản hồi latest gần nhất
let detail = null // nội dung lượt chốt: { scanId, food, top, stores, qr }
let failures = 0
let celebrateUntil = 0 // Mochi vui ~1,2 giây trước khi hiện kết quả

// ---------------- ngôn ngữ ----------------
function drawLangs() {
  document.documentElement.lang = lang // chữ Hán vẽ bằng phông Nhật thay vì phông Trung
  const el = document.getElementById('langs')
  el.innerHTML = LANGS.map(([code, label]) => `<button type="button" class="kiosk-lang" data-lang="${code}" aria-pressed="${code === lang}">${label}</button>`).join('')
  el.querySelectorAll('[data-lang]').forEach((b) =>
    b.addEventListener('click', () => {
      lang = b.dataset.lang
      save('pbl4.kiosk.lang', lang)
      drawLangs()
      document.querySelectorAll('[data-t]').forEach((e) => (e.textContent = t(e.dataset.t))) // màn chọn máy; các màn sau draw() vẽ lại
      draw()
    }),
  )
}

// ---------------- chọn máy quét ----------------
async function pickDevice(page = 1) {
  let total = 0
  const wanted = Number(new URLSearchParams(location.search).get('device') || read('pbl4.kiosk.device'))
  let items = []
  try {
    if (page === 1 && wanted) {
      try {
        device = await api(`/devices/${wanted}`)
        if (device.enabled !== false) return start()
      } catch (err) { if (err.status !== 404) throw err }
    }
    const result = await api('/admin/devices', { query: { page, size: 30 } })
    items = result.items
    total = result.total
  } catch {
    return setTimeout(() => pickDevice(page), 3000) // mất mạng lúc mở trang: thử lại
  }
  device = items.find((d) => d.device_id === wanted) ?? null
  if (device && device.enabled !== false) return start()
  titleEl.dataset.t = 'pick_device'
  titleEl.textContent = t('pick_device')
  mainEl.innerHTML = `<section class="col-span-2 max-h-full overflow-y-auto self-start rounded-[3vh] border-[0.5vh] border-ink bg-paper p-[4vh]">
    <h1 id="pick" class="font-hand text-[6vh] leading-none" data-t="pick_device">${esc(t('pick_device'))}</h1>
    ${items.length
      ? `<ul class="mt-[3vh] grid grid-cols-2 gap-[2vh]">${items
          .map((d) => `<li><button type="button" data-device="${d.device_id}" ${d.enabled === false ? 'disabled' : ''} class="w-full rounded-[2vh] border-[0.4vh] border-ink bg-turmeric px-[3vh] py-[2vh] text-left text-[3vh] font-bold">${esc(d.name)}</button></li>`)
          .join('')}</ul>`
      : `<p class="mt-[3vh] text-[3vh]" data-t="no_devices">${esc(t('no_devices'))}</p>`}
    <nav class="mt-[3vh] flex gap-[3vh]" aria-labelledby="pick">
      <button type="button" data-prev ${page <= 1 ? 'disabled' : ''} class="text-[4vh] disabled:opacity-30" aria-label="Previous">${icon(ChevronLeft)}</button>
      <span class="text-[3vh]">${page} / ${Math.max(1, Math.ceil(total / 30))}</span>
      <button type="button" data-next ${page * 30 >= total ? 'disabled' : ''} class="text-[4vh] disabled:opacity-30" aria-label="Next">${icon(ChevronRight)}</button>
    </nav>
  </section>`
  mainEl.querySelector('[data-prev]').addEventListener('click', () => pickDevice(page - 1))
  mainEl.querySelector('[data-next]').addEventListener('click', () => pickDevice(page + 1))
  mainEl.querySelectorAll('[data-device]').forEach((b) =>
    b.addEventListener('click', () => {
      device = items.find((d) => d.device_id === Number(b.dataset.device))
      save('pbl4.kiosk.device', device.device_id)
      history.replaceState(null, '', `?device=${device.device_id}`)
      start()
    }),
  )
}

function start() {
  delete titleEl.dataset.t
  titleEl.textContent = device.name
  mainEl.innerHTML = '<div id="left" class="flex min-h-0 items-center justify-center"></div><div id="right" class="min-h-0"></div>'
  poll()
}

// Chỉ thay phần đã đổi: vẽ lại Mochi mỗi giây sẽ làm hoạt ảnh (chớp mắt, đảo mắt) bắt đầu lại liên tục
const shown = { left: '', right: '' }
function put(id, key, html) {
  if (shown[id] === key) return
  shown[id] = key
  document.getElementById(id).innerHTML = html
}
const putMochi = (expr, label) => put('left', `mochi:${expr}`, mochi(expr, label))
const putRight = (html) => put('right', html, html)

// ---------------- hỏi trạng thái ----------------
async function poll() {
  try {
    latest = await api(`/devices/${device.device_id}/latest`)
    failures = 0
    overlay(false)
    if (latest.status === 'confirmed' && latest.scan?.recognized && detail?.scanId !== latest.scan.scan_id) {
      detail = { scanId: latest.scan.scan_id }
      celebrateUntil = Date.now() + 1200
      loadDetail(latest.scan)
    }
    draw()
  } catch {
    if (++failures >= 3) overlay(true)
  }
  setTimeout(poll, POLL_MS)
}

/** Nội dung lượt chốt: món (?lang=all: mô tả, thành phần 3 tiếng), tên top-3, 3 quán gợi ý quanh máy quét */
async function loadDetail(scan) {
  const id = scan.scan_id
  const foodId = scan.food?.food_id ?? scan.results?.[0]?.food_id
  const top = (scan.results ?? []).slice(0, 3)
  const foods = await Promise.all(top.map((r) => api(`/foods/${r.food_id}`, { query: { lang: 'all' }, auth: false }).catch(() => null)))
  const near = device.latitude != null ? { lat: device.latitude, lng: device.longitude } : {}
  const stores = await api(`/foods/${foodId}/recommend-stores`, { query: { ...near, limit: 3 }, auth: false }).catch(() => ({ items: [] }))
  const qr = APP_URL ? await QRCode.toDataURL(APP_URL, { width: 400, margin: 1, color: { dark: '#141a1b', light: '#f3eee0' } }) : ''
  if (detail?.scanId !== id) return // đã sang lượt khác
  detail = { scanId: id, food: foods[top.findIndex((r) => r.food_id === foodId)] ?? foods[0], top: top.map((r, i) => ({ ...r, food: foods[i] })), stores: stores.items ?? [], qr }
  draw()
}

function overlay(on) {
  overlayEl.innerHTML = on
    ? `<div class="fixed inset-0 z-50 grid place-items-center bg-ink/70 p-[6vh]" role="alert">
        <div class="grid w-[70vw] grid-cols-[1fr_1.3fr] items-center gap-[4vh] rounded-[4vh] border-[0.6vh] border-ink bg-paper p-[5vh]">
          ${mochi('loi', t('offline'))}
          <div><p class="font-hand text-[9vh] leading-none text-brick">${esc(t('offline'))}</p><p class="mt-[2vh] text-[3.4vh]">${esc(t('offline_body'))}</p></div>
        </div></div>`
    : ''
}

// ---------------- vẽ theo trạng thái ----------------
const nameIn = (food, l) => food?.names?.[l] ?? food?.names?.vi ?? food?.name ?? ''

function draw() {
  if (!device || !latest) return
  const s = latest.status
  if (s === 'scanning') return drawScanning()
  if (s === 'confirmed' && latest.scan?.recognized) return Date.now() < celebrateUntil || !detail?.food ? drawCelebrate() : drawResult()
  if (s === 'not_recognized' || s === 'confirmed') return drawSimple('khong', t('unknown_title'), t('unknown_body'))
  drawIdle()
}

function drawIdle() {
  // câu chờ xoay vòng 3 tiếng
  const [l] = LANGS[Math.floor(Date.now() / 4000) % LANGS.length]
  drawSimple('ngu', t('idle', {}, l), '', l)
}

function drawSimple(expr, title, body, l = lang) {
  putMochi(expr, title)
  putRight(`<section class="flex h-full flex-col justify-center">
      <p class="font-hand text-[9vh] leading-[1.05] text-balance" lang="${l}">${esc(title)}</p>
      ${body ? `<p class="mt-[3vh] text-[3.6vh] leading-snug text-pretty">${esc(body)}</p>` : ''}
    </section>`)
}

function drawScanning() {
  const total = latest.confirm_frames || 5
  const streak = Math.min(latest.streak ?? 0, total)
  const left = Math.max(0, Math.ceil((latest.timeout_s ?? 10) - (Date.now() - Date.parse(latest.started_at)) / 1000))
  putMochi('nghi', t('scanning'))
  putRight(`<section class="flex h-full flex-col justify-center gap-[4vh]">
      <p class="font-hand text-[8vh] leading-[1.05] text-balance">${esc(t('scanning'))}</p>
      <div class="flex gap-[2vh]" role="img" aria-label="${esc(t('frames', { n: streak, total }))}">
        ${Array.from({ length: total }, (_, i) => `<span class="dot" ${i < streak ? 'data-on' : ''}></span>`).join('')}
      </div>
      <p class="text-[3.4vh] tabular-nums">${esc(t('frames', { n: streak, total }))} · <strong>${esc(t('seconds_left', { n: left }))}</strong></p>
    </section>`)
}

function drawCelebrate() {
  const scan = latest.scan
  putMochi('vui', nameIn(scan.food, lang))
  putRight(`<section class="flex h-full flex-col justify-center">
      <p class="font-hand text-[11vh] leading-none">${esc(nameIn(scan.food, lang))}</p>
    </section>`)
}

function drawResult() {
  const scan = latest.scan
  const food = detail.food
  const others = LANGS.filter(([l]) => l !== lang && nameIn(food, l) !== nameIn(food, lang))
  const desc = food.descriptions?.[lang] ?? food.descriptions?.vi ?? food.description ?? ''
  const ingredients = food.ingredients?.[lang]?.length ? food.ingredients[lang] : (food.ingredients?.vi ?? [])
  const top1 = scan.results?.[0]?.confidence ?? 0
  const chip = (text, cls = 'bg-paper') => `<span class="inline-flex items-center gap-[0.8vh] rounded-full border-[0.3vh] border-ink px-[1.6vh] py-[0.4vh] ${cls}">${text}</span>`
  const allergen = (code) =>
    chip(`<img src="/san/${ALLERGEN_ICON[code] ?? 'ic_warning'}.webp" alt="" class="h-[3.2vh] w-[3.2vh] object-contain">${esc(TABLES[lang][`allergen_${code}`] ?? code)}`, 'bg-sun')
  put('left', `photo:${scan.scan_id}:${lang}:${detail.top.length}`, `
    <section class="flex h-full min-h-0 w-full flex-col items-center gap-[2vh]">
      <span class="stamp photo h-[52vh]"><img src="${esc(scan.image_url)}" alt="" class="stamp-art"><img src="/san/frame_stamp_v.webp" alt="" class="stamp-frame"></span>
      <div class="w-full rounded-[2vh] border-[0.4vh] border-ink bg-paper p-[2vh]">
        <div class="flex items-baseline justify-between text-[2.6vh]"><span>${esc(t('confidence'))}</span><strong class="text-[3.4vh] tabular-nums">${Math.round(top1 * 100)}%</strong></div>
        <div class="mt-[1vh] h-[2vh] overflow-hidden rounded-full border-[0.3vh] border-ink"><div class="h-full bg-brick" style="width:${Math.round(top1 * 100)}%"></div></div>
        <p class="mt-[1.2vh] truncate text-[2.2vh]">${esc(t('top3'))}: ${detail.top.map((r) => `${esc(nameIn(r.food, lang) || r.food_name)} ${Math.round(r.confidence * 100)}%`).join(' · ')}</p>
      </div>
    </section>`)
  putRight(`
    <section class="flex h-full min-h-0 flex-col gap-[2vh] overflow-hidden">
      <div>
        <p class="font-hand text-[10vh] leading-[0.95]" lang="${lang}">${esc(nameIn(food, lang))}</p>
        ${others.length ? `<p class="mt-[1vh] text-[3vh] text-ink/80">${others.map(([l]) => `<span lang="${l}">${esc(nameIn(food, l))}</span>`).join(' · ')}</p>` : ''}
      </div>
      ${desc ? `<p class="line-clamp-3 text-[2.7vh] leading-snug">${esc(desc)}</p>` : ''}
      <div class="flex flex-wrap gap-[1vh] text-[2.4vh]">
        ${food.region ? chip(esc(t(`region_${food.region}`)), 'bg-turmeric') : ''}
        ${food.vegetarian ? chip(esc(t(`veg_${food.vegetarian}`)), food.vegetarian === 'yes' ? 'bg-moss text-paper' : 'bg-paper') : ''}
        ${ingredients.length ? chip(`<strong>${esc(t('ingredients'))}:</strong> ${esc(ingredients.slice(0, 6).join(', '))}`) : ''}
      </div>
      <div class="flex flex-wrap items-center gap-[1vh] text-[2.4vh]">
        <strong>${esc(t('allergens'))}:</strong>
        ${food.allergens?.length ? food.allergens.map(allergen).join('') : esc(t('no_allergens'))}
      </div>
      <div class="mt-auto grid grid-cols-[1fr_auto] gap-[2vh]">
        <div class="min-w-0 rounded-[2vh] border-[0.4vh] border-ink bg-paper p-[1.6vh]">
          <p class="text-[2.4vh] font-bold">${esc(t('stores'))}</p>
          ${detail.stores.length
            ? `<ol class="mt-[0.8vh] space-y-[0.6vh] text-[2.3vh]">${detail.stores
                .map(
                  (st) => `<li class="flex items-baseline gap-[1vh]"><span class="truncate font-semibold">${esc(st.name)}</span>
                    <span class="shrink-0 text-ink/75">${st.distance_m != null ? `${st.distance_m < 1000 ? `${st.distance_m} m` : `${(st.distance_m / 1000).toFixed(1)} km`} · ` : ''}${esc(st.open_now ? t('open') : t('closed'))} · ${esc(t(`reason_${st.reason}`))}</span></li>`,
                )
                .join('')}</ol>`
            : `<p class="mt-[0.8vh] text-[2.3vh]">${esc(t('no_stores'))}</p>`}
        </div>
        ${detail.qr ? `<figure class="flex flex-col items-center rounded-[2vh] border-[0.4vh] border-ink bg-paper p-[1vh]"><img src="${detail.qr}" alt="" class="h-[13vh] w-[13vh]"><figcaption class="text-[2vh] font-bold">${esc(t('get_app'))}</figcaption></figure>` : ''}
      </div>
    </section>`)
}

drawLangs()
pickDevice()
// đồng hồ đếm ngược và câu chờ xoay vòng chạy theo giây kể cả khi chưa có phản hồi mới
setInterval(() => latest && (latest.status === 'scanning' || latest.status === 'idle' || Date.now() < celebrateUntil + 300) && draw(), 1000)
