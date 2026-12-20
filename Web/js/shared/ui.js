// Mảnh giao diện dùng chung: trả chuỗi HTML (class Tailwind) hoặc gắn vào phần tử có sẵn
import { ChevronLeft, ChevronRight, CircleCheck, ImageOff, Info, LoaderCircle, OctagonAlert, RotateCw, Star, TriangleAlert, Upload, X } from 'lucide'
import { IMAGE_TYPES, errorMessage, imageFilesError, uploadImage } from './api.js'

// ================= HTML an toàn =================

const ESC = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
const escape = (v) => String(v).replace(/[&<>"']/g, (c) => ESC[c])

class Raw {
  constructor(s) {
    this.s = s
  }
  toString() {
    return this.s
  }
}
/** Đánh dấu chuỗi HTML đã an toàn, h`` không escape lại */
export const raw = (s) => new Raw(s)

const part = (v) => (v == null || v === false ? '' : v instanceof Raw ? v.s : Array.isArray(v) ? v.map(part).join('') : escape(v))

/** Template HTML: giá trị chèn vào được escape (dữ liệu từ API), mảng được nối lại, null/false bỏ qua */
export const h = (strings, ...values) => raw(strings.reduce((out, s, i) => out + s + (i < values.length ? part(values[i]) : ''), ''))

/** Đặt nội dung HTML cho phần tử (theo selector hoặc phần tử) */
export function render(target, html) {
  const el = typeof target === 'string' ? document.querySelector(target) : target
  // mảng (vd danh sách .map(h``)) nối liền, String(mảng) sẽ chèn dấu phẩy giữa các phần tử
  el.innerHTML = Array.isArray(html) ? html.join('') : String(html)
  return el
}

/** Biểu tượng lucide dạng SVG nội tuyến */
export function icon(node, cls = 'size-4') {
  const children = node.map(([tag, attrs]) => `<${tag} ${Object.entries(attrs).map(([k, v]) => `${k}="${v}"`).join(' ')}/>`).join('')
  return raw(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="shrink-0 ${cls}" aria-hidden="true">${children}</svg>`,
  )
}

// ================= định dạng =================

const vnd = new Intl.NumberFormat('vi-VN', { style: 'currency', currency: 'VND', maximumFractionDigits: 2 })
const time = new Intl.DateTimeFormat('vi-VN', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
const dateTime = new Intl.DateTimeFormat('vi-VN', { dateStyle: 'short', timeStyle: 'short' })

/** Giá từ backend là chuỗi decimal, vd "45000" */
export const formatPrice = (p) => (Number.isFinite(Number(p)) ? vnd.format(Number(p)) : String(p))
export const formatTime = (d) => time.format(d)
export function formatDateTime(d) {
  const date = new Date(d)
  return Number.isNaN(date.getTime()) ? '' : dateTime.format(date)
}

/** "HH:MM" -> số phút trong ngày */
const clockToMinutes = (v) => {
  const [hh, mm] = v.split(':').map(Number)
  return hh * 60 + mm
}
/** Quán mở qua đêm khi giờ đóng cửa sớm hơn giờ mở cửa (logic giống backend) */
export const isOvernight = (open, close) => clockToMinutes(close) < clockToMinutes(open)

export const mapsUrl = (lat, lng) => `https://www.google.com/maps/search/?api=1&query=${lat},${lng}`

// ================= kiểm tra dữ liệu (khớp binding go-playground/validator ở backend) =================

/** e164: dấu + và tối đa 15 chữ số */
export const E164_RE = /^\+[1-9]\d{1,14}$/
export const CLOCK_RE = /^([01]\d|2[0-3]):[0-5]\d$/
export const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
/** Chữ để lọc không dấu, đ = d (như collation MySQL ở server): "Bánh giò" -> "banh gio" */
export const fold = (s) => String(s ?? '').toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd')
const DECIMAL_RE = /^-?\d+(\.\d+)?$/

/** Số nguyên dương (ID trên đường dẫn) */
export function parsePositiveInt(value) {
  if (!value || !/^\d+$/.test(value.trim())) return null
  const n = Number(value.trim())
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

/** Toạ độ dạng chuỗi trong khoảng ±limit, trả thông báo lỗi hoặc null */
export function coordinateError(value, label, limit) {
  if (!value.trim()) return `Nhập ${label.toLowerCase()}`
  return DECIMAL_RE.test(value.trim()) && Math.abs(Number(value)) <= limit ? null : `${label} phải là số từ -${limit} đến ${limit}`
}

export const normalizePrice = (v) => v.trim().replace(',', '.')

/** Giá: decimal(10,2) ở DB -> tối đa 8 chữ số phần nguyên, 2 chữ số thập phân, > 0 */
export function priceError(value) {
  const v = normalizePrice(value)
  if (!v) return 'Nhập giá bán'
  if (!/^\d+(\.\d{1,2})?$/.test(v)) return 'Giá phải là số, tối đa 2 chữ số thập phân'
  if (Number(v) <= 0) return 'Giá phải lớn hơn 0'
  if (Number(v) >= 100_000_000) return 'Giá phải nhỏ hơn 100.000.000'
  return null
}

// ================= nút, badge =================

/** Class cho nút hoặc link trông như nút (style.css: .btn) */
export const btn = (variant = 'secondary', size = 'md', extra = '') => `btn btn-${variant} ${size === 'md' ? '' : `btn-${size}`} ${extra}`

const SPINNER = icon(LoaderCircle, 'size-4 animate-spin')

/** Nút đang gửi dữ liệu: khoá lại, thay biểu tượng bằng vòng quay */
export function setBusy(button, busy) {
  if (!button) return
  button.disabled = busy
  button.toggleAttribute('aria-busy', busy)
  if (busy) {
    button.dataset.icon = button.querySelector('svg')?.outerHTML ?? ''
    button.querySelector('svg')?.remove()
    button.insertAdjacentHTML('afterbegin', String(SPINNER))
  } else if (button.dataset.icon !== undefined) {
    button.querySelector('svg')?.remove()
    button.insertAdjacentHTML('afterbegin', button.dataset.icon)
    delete button.dataset.icon
  }
}

const TONES = {
  neutral: 'bg-subtle text-muted',
  primary: 'bg-primary-soft text-primary-soft-fg',
  success: 'bg-success-soft text-success',
  danger: 'bg-danger-soft text-danger',
  warning: 'bg-warning-soft text-warning',
  info: 'bg-info-soft text-info',
}

export const badge = (content, tone = 'neutral', extra = '') =>
  h`<span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs leading-5 font-medium whitespace-nowrap ${TONES[tone]} ${extra}">${content}</span>`

const ALERT_ICONS = { info: Info, warning: TriangleAlert, danger: OctagonAlert, success: CircleCheck }

export const alertBox = (body, tone = 'info', title = '') => h`
  <div class="flex gap-3 rounded-tile px-4 py-3.5 text-sm leading-relaxed ${TONES[tone]}" role="${tone === 'danger' ? 'alert' : 'status'}">
    ${icon(ALERT_ICONS[tone], 'mt-0.5 size-4')}
    <div class="min-w-0 flex-1">
      ${title && h`<p class="font-semibold">${title}</p>`}
      ${body && h`<div class="text-fg/80 ${title ? 'mt-0.5' : ''}">${body}</div>`}
    </div>
  </div>`

const DEFAULT_AVATAR = '/san/illus_avatar_default.webp'

/** Ảnh đại diện tròn; chưa có ảnh hoặc link hỏng thì tranh mặc định của app (illus_avatar_default), không dùng chữ cái như app */
export const avatar = (url, cls = 'size-8 ring-1 ring-ink') =>
  h`<img src="${url || DEFAULT_AVATAR}" alt="" class="shrink-0 rounded-full bg-paper object-cover ${cls}" referrerpolicy="no-referrer" data-avatar>`

/** Ảnh từ URL ngoài, có ô thay thế khi URL hỏng hoặc chưa có ảnh */
export function thumb(src, alt, cls = '') {
  return h`<div class="relative overflow-hidden bg-subtle ${cls}">${
    src
      ? h`<img src="${src}" alt="${alt}" loading="lazy" decoding="async" referrerpolicy="no-referrer" class="size-full object-cover" data-thumb>`
      : brokenThumb('Chưa có ảnh')
  }</div>`
}

const brokenThumb = (label) =>
  h`<div class="grid size-full place-items-center text-muted" title="${label}">${icon(ImageOff, 'size-1/3 max-h-6 max-w-6')}<span class="sr-only">${label}</span></div>`

// ảnh hỏng: thay bằng ô thay thế / chữ viết tắt (sự kiện error không nổi bọt nên bắt ở pha capture)
document.addEventListener(
  'error',
  (e) => {
    const img = e.target
    if (!(img instanceof HTMLImageElement)) return
    if (img.hasAttribute('data-thumb')) img.outerHTML = String(brokenThumb('Không tải được ảnh'))
    else if (img.hasAttribute('data-avatar') && !img.src.endsWith(DEFAULT_AVATAR)) img.src = DEFAULT_AVATAR
  },
  true,
)

// ================= hình của app (Web/public/san, chép nguyên từ Mobile/app-v2/src/main/res/drawable-nodpi) =================

// 30 món của model AI: sticker food_<label>.webp
const FOOD_STICKERS = new Set(
  'banh_beo banh_bot_loc banh_can banh_canh banh_chung banh_cuon banh_duc banh_gio banh_khot banh_mi banh_pia banh_tet banh_trang_nuong banh_xeo bun_bo_hue bun_dau_mam_tom bun_mam bun_rieu bun_thit_nuong ca_kho_to canh_chua cao_lau chao_long com_tam goi_cuon hu_tieu mi_quang nem_chua pho xoi_xeo'.split(' '),
)

/** Sticker món trong khung tem (style.css .stamp); món ngoài 30 lớp (không có sticker) trả null để nơi gọi dùng ảnh chụp */
export const foodStamp = (label, alt, cls = 'w-12') =>
  FOOD_STICKERS.has(label)
    ? h`<span class="stamp ${cls}"><img src="/san/food_${label}.webp" alt="${alt}" class="stamp-art" loading="lazy" decoding="async"><img src="/san/frame_stamp_v.webp" alt="" class="stamp-frame"></span>`
    : null

// minh hoạ trạng thái: không tìm thấy, danh sách trống, chưa có quán, mất kết nối server / AI
const ART = {
  search: ['illus_search_none', 'w-28'],
  bowl: ['bowl_empty', 'w-32'],
  plate: ['plate_empty', 'w-36'],
  stall: ['illus_street_stall', 'w-40'],
  store: ['illus_stamp_store', 'w-28'],
  plug: ['illus_plug_unplugged', 'w-44'],
}
export const sanArt = (name, cls = ART[name][1]) => h`<img src="/san/${ART[name][0]}.webp" alt="" class="h-auto ${cls}" decoding="async">`

// ================= trạng thái tải / trống / lỗi =================

export const loadingBlock = (label = 'Đang tải dữ liệu…', cls = 'py-16') => h`
  <div class="flex flex-col items-center justify-center gap-3 text-sm text-muted ${cls}" role="status">
    ${icon(LoaderCircle, 'size-6 animate-spin')}<span>${label}</span>
  </div>`

/** art: tên hình trong ART (search: không tìm thấy, bowl / plate: danh sách trống, stall: chưa có quán) */
export const emptyState = ({ art = 'plate', title, description = '', action = '', cls = '' }) => h`
  <div class="flex flex-col items-center px-6 py-12 text-center ${cls}">
    ${sanArt(art, `mb-4 ${ART[art][1]}`)}
    <h3 class="text-2xl text-fg">${title}</h3>
    ${description && h`<p class="mt-2 max-w-md text-sm leading-relaxed text-muted">${description}</p>`}
    ${action && h`<div class="mt-5 flex flex-wrap justify-center gap-2">${action}</div>`}
  </div>`

/** Hiện lỗi vào phần tử, kèm nút Thử lại gọi lại hàm tải. Không kết nối được (status 0) hoặc server lỗi (5xx): hình phích cắm rời */
export function showError(el, err, retry, title = 'Không tải được dữ liệu') {
  const unplugged = err?.status === 0 || err?.status >= 500
  render(
    el,
    h`<div class="flex flex-col items-center px-6 py-12 text-center" role="alert">
      ${unplugged ? sanArt('plug', `mb-4 ${ART.plug[1]}`) : icon(OctagonAlert, 'mb-4 size-8 text-danger')}
      <h3 class="text-2xl text-fg">${title}</h3>
      <p class="mt-2 max-w-md text-sm leading-relaxed text-muted">${errorMessage(err)}</p>
      ${retry && h`<button type="button" class="${btn()} mt-5" data-retry>${icon(RotateCw)}Thử lại</button>`}
    </div>`,
  )
  el.querySelector('[data-retry]')?.addEventListener('click', retry)
}

// ================= phân trang =================

/** Danh sách số trang rút gọn: 1 … 4 5 6 … 12 */
function pageWindow(page, count) {
  if (count <= 7) return Array.from({ length: count }, (_, i) => i + 1)
  const sorted = [...new Set([1, count, page - 1, page, page + 1])].filter((p) => p >= 1 && p <= count).sort((a, b) => a - b)
  return sorted.flatMap((p, i) => (i > 0 && p - sorted[i - 1] > 1 ? ['gap', p] : [p]))
}

/** Gắn thanh phân trang vào el; onChange(page) khi bấm */
export function pagination(el, { page, pageSize, total, onChange }) {
  const pageCount = Math.max(1, Math.ceil(total / pageSize))
  if (!total) return render(el, '')
  const pageBtn = (p) =>
    h`<button type="button" class="${btn(p === page ? 'primary' : 'ghost', 'icon-sm', 'tabular')}" data-page="${p}" aria-label="Trang ${p}" ${raw(p === page ? 'aria-current="page"' : '')}>${p}</button>`
  render(
    el,
    h`<nav class="flex flex-col items-center justify-between gap-3 sm:flex-row" aria-label="Phân trang">
      <p class="text-sm text-muted tabular">Hiển thị <span class="font-medium text-fg">${(page - 1) * pageSize + 1}</span>–<span class="font-medium text-fg">${Math.min(page * pageSize, total)}</span> trên <span class="font-medium text-fg">${total}</span></p>
      ${pageCount > 1 && h`<div class="flex max-w-full flex-wrap items-center justify-center gap-1">
        <button type="button" class="${btn('ghost', 'icon-sm')}" data-page="${page - 1}" ${raw(page <= 1 ? 'disabled' : '')} aria-label="Trang trước">${icon(ChevronLeft)}</button>
        ${pageWindow(page, pageCount).map((p) => (p === 'gap' ? h`<span class="px-1 text-sm text-muted" aria-hidden="true">…</span>` : pageBtn(p)))}
        <button type="button" class="${btn('ghost', 'icon-sm')}" data-page="${page + 1}" ${raw(page >= pageCount ? 'disabled' : '')} aria-label="Trang sau">${icon(ChevronRight)}</button>
      </div>`}
    </nav>`,
  )
  el.querySelectorAll('[data-page]').forEach((b) => b.addEventListener('click', () => onChange(Number(b.dataset.page))))
}

/**
 * Danh sách phân trang có ô tìm (gõ xong 350ms thì tìm); q và page nằm trên URL nên quay lại vẫn giữ đúng chỗ.
 * fetch({ q, page }) trả { items, total }; draw(data, q) vẽ vào list, chỗ phân trang là [data-pages].
 * filters() cung cấp bộ lọc bổ sung trên URL. Gọi applyFilters() để tìm từ trang đầu khi đổi bộ lọc.
 */
export function searchableList({ list, search, status, unit, pageSize, loadingLabel, fetch, draw, filters }) {
  const params = new URLSearchParams(location.search)
  const state = { q: (params.get('q') ?? '').trim(), page: parsePositiveInt(params.get('page')) ?? 1 }
  search.value = state.q
  const syncUrl = () => {
    const next = new URLSearchParams(filters?.())
    if (state.q) next.set('q', state.q)
    if (state.page > 1) next.set('page', state.page)
    history.replaceState(null, '', next.size ? `?${next}` : location.pathname)
  }
  const go = (patch) => (Object.assign(state, patch), syncUrl(), load())

  let timer
  search.addEventListener('input', () => {
    clearTimeout(timer)
    // từ khoá mới thì về trang 1
    timer = setTimeout(() => search.value.trim() !== state.q && go({ q: search.value.trim(), page: 1 }), 350)
  })

  let seq = 0
  async function load() {
    const mine = ++seq // kết quả của lần tìm cũ về sau thì bỏ qua
    if (list.children.length) list.classList.add('opacity-60')
    else render(list, loadingBlock(loadingLabel))
    render(status, icon(LoaderCircle, 'size-4 animate-spin'))
    let data
    try {
      data = await fetch(state)
    } catch (err) {
      if (mine === seq) showError(list, err, load)
    }
    if (mine !== seq) return
    list.classList.remove('opacity-60')
    render(status, data ? `${data.total} ${unit}` : '')
    if (!data) return
    render('#count', data.total)
    // xoá dòng cuối của trang cuối: lùi về trang trước
    const pageCount = Math.max(1, Math.ceil(data.total / pageSize))
    if (state.page > pageCount) return go({ page: pageCount })
    draw(data, state.q)
    const pages = list.querySelector('[data-pages]')
    if (pages) pagination(pages, { page: state.page, pageSize, total: data.total, onChange: (page) => go({ page }) })
  }

  load()
  return { load, applyFilters: () => go({ q: search.value.trim(), page: 1 }), clear: () => ((search.value = ''), go({ q: '', page: 1 })) }
}

// ================= thông báo nổi =================

let toastHost
/** tone: success | danger | info; action: { label, href } */
export function toast(message, tone = 'success', action) {
  toastHost ??= document.body.appendChild(
    Object.assign(document.createElement('div'), {
      className: 'pointer-events-none fixed top-4 right-4 z-[100] flex w-[min(24rem,calc(100%-2rem))] flex-col gap-2',
    }),
  )
  const el = document.createElement('div')
  el.setAttribute('role', tone === 'danger' ? 'alert' : 'status')
  // màu nhạt của tone là màu trong suốt: lót nền giấy để thông báo nổi không lẫn vào nội dung bên dưới
  el.className = 'pointer-events-auto animate-toast-in overflow-hidden rounded-tile border-2 border-ink bg-paper shadow-float'
  render(
    el,
    h`<div class="flex items-start gap-3 px-4 py-3 text-sm font-medium ${TONES[tone]}">${icon(ALERT_ICONS[tone], 'mt-0.5 size-4')}<p class="min-w-0 flex-1">${message}</p>
      ${action && h`<a href="${action.href}" class="${btn('secondary', 'sm', 'h-7 px-3')}">${action.label}</a>`}
      <button type="button" class="-mr-1 rounded-full p-1 opacity-70 hover:opacity-100" aria-label="Đóng thông báo">${icon(X, 'size-3.5')}</button></div>`,
  )
  el.querySelector('button').addEventListener('click', () => el.remove())
  toastHost.appendChild(el)
  setTimeout(() => el.remove(), 4000)
}

// ================= hộp thoại =================

/**
 * Mở hộp thoại <dialog> gốc (tự khoá focus, Esc để đóng).
 * body / footer là HTML; trả về { dialog, body, close, lock(on) } — lock khi đang gửi dữ liệu để không đóng được.
 * Lỗi trong hộp thoại nên hiển thị ngay bên trong.
 */
export function openModal({ title, description = '', body = '', footer = '', size = 'md', onClose }) {
  const dialog = document.createElement('dialog')
  dialog.className = `modal ${size === 'sm' ? 'max-w-md' : ''}`
  render(
    dialog,
    h`<div class="flex max-h-[calc(100dvh-2rem)] flex-col">
      <div class="flex items-start justify-between gap-4 px-6 pt-6 pb-4">
        <div class="min-w-0">
          <h2 class="text-xl leading-snug font-bold text-fg" data-title>${title}</h2>
          <p class="mt-1.5 text-sm leading-relaxed text-muted empty:hidden" data-description>${description}</p>
        </div>
        <button type="button" class="${btn('ghost', 'icon-sm')}" data-close aria-label="Đóng">${icon(X)}</button>
      </div>
      <div class="min-h-0 flex-1 overflow-y-auto px-6 pb-3" data-body>${body}</div>
      <div class="flex flex-col-reverse gap-2.5 px-6 pt-4 pb-6 empty:hidden sm:flex-row sm:justify-end" data-footer>${footer}</div>
    </div>`,
  )
  let locked = false
  const close = () => {
    dialog.close()
    dialog.remove()
    onClose?.()
  }
  dialog.addEventListener('cancel', (e) => {
    e.preventDefault()
    if (!locked) close()
  })
  dialog.addEventListener('click', (e) => {
    if (!locked && (e.target === dialog || e.target.closest('[data-close]'))) close()
  })
  document.body.appendChild(dialog)
  dialog.showModal()
  return {
    dialog,
    body: dialog.querySelector('[data-body]'),
    footer: dialog.querySelector('[data-footer]'),
    close,
    lock(on) {
      locked = on
      dialog.querySelectorAll('[data-close]').forEach((b) => (b.disabled = on))
    },
  }
}

/** Hộp thoại xác nhận; onConfirm (async) lỗi thì hiện lỗi bên trong, xong thì tự đóng */
export function confirmDialog({ title, body = '', confirmLabel = 'Xác nhận', onConfirm }) {
  const m = openModal({
    title,
    size: 'sm',
    body: h`<div class="space-y-3 pb-2 text-sm text-muted">${body}<div data-dialog-error></div></div>`,
    footer: h`<button type="button" class="${btn()}" data-close>Huỷ</button>
      <button type="button" class="${btn('danger')}" data-confirm>${confirmLabel}</button>`,
  })
  const ok = m.dialog.querySelector('[data-confirm]')
  ok.addEventListener('click', async () => {
    m.lock(true)
    setBusy(ok, true)
    render(m.dialog.querySelector('[data-dialog-error]'), '')
    try {
      await onConfirm()
      m.close()
    } catch (err) {
      render(m.dialog.querySelector('[data-dialog-error]'), alertBox(errorMessage(err), 'danger'))
      m.lock(false)
      setBusy(ok, false)
    }
  })
  return m
}

// ================= biểu mẫu =================

/** Nhãn + ô nhập + chỗ hiện lỗi (data-error="name", xem showFieldErrors) + gợi ý */
export const field = (id, name, label, required, input, hint = '') => h`
  <div class="flex min-w-0 flex-col gap-1.5">
    <label for="${id}" class="label">${label}${required && h`<span class="ml-0.5 text-danger" aria-hidden="true">*</span>`}</label>
    ${input}
    <p class="field-error" data-error="${name}" role="alert"></p>
    ${hint && h`<p class="hint">${hint}</p>`}
  </div>`

// sửa ô nào thì xoá lỗi của ô đó
document.addEventListener('input', ({ target }) => {
  if (!target.name || !target.form) return
  target.form.querySelector(`[data-error="${target.name}"]`)?.replaceChildren()
  target.removeAttribute('aria-invalid')
})

/**
 * Hiện lỗi theo tên ô: errors = { name: 'thông báo' }. Ô nhập có name, chỗ hiện lỗi có data-error="name".
 * Trả về true khi không có lỗi; focus ô lỗi đầu tiên.
 */
export function showFieldErrors(form, errors) {
  form.querySelectorAll('[data-error]').forEach((el) => (el.textContent = errors[el.dataset.error] ?? ''))
  form.querySelectorAll('[name]').forEach((el) => (errors[el.name] ? el.setAttribute('aria-invalid', 'true') : el.removeAttribute('aria-invalid')))
  const first = Object.keys(errors).find((k) => errors[k])
  if (first) form.querySelector(`[name="${first}"]`)?.focus()
  return !first
}

/** Giá trị các ô có name trong form, chuỗi đã trim (checkbox -> boolean) */
export function formValues(form) {
  const out = {}
  for (const el of form.elements) {
    if (!el.name || el.type === 'file') continue
    out[el.name] = el.type === 'checkbox' ? el.checked : el.value.trim()
  }
  return out
}

/** Bật nút submit chỉ khi form đã thay đổi so với lúc đầu (thay cho isDirty) */
export function trackDirty(form, button, extra = () => '') {
  const snapshot = () => JSON.stringify([formValues(form), extra()])
  let initial = snapshot()
  const update = () => (button.disabled = snapshot() === initial)
  form.addEventListener('input', update)
  form.addEventListener('change', update)
  update()
  /** rebase: giá trị hiện tại thành mốc mới (sau khi lưu xong) */
  return { update, rebase: () => ((initial = snapshot()), update()) }
}

/** Xin vị trí hiện tại của trình duyệt, trả { latitude, longitude } dạng chuỗi 6 chữ số thập phân */
export function currentPosition() {
  return new Promise((resolve, reject) => {
    if (!navigator.geolocation) return reject(new Error('Trình duyệt không hỗ trợ lấy vị trí. Hãy nhập toạ độ thủ công.'))
    navigator.geolocation.getCurrentPosition(
      ({ coords }) => resolve({ latitude: coords.latitude.toFixed(6), longitude: coords.longitude.toFixed(6) }),
      (err) =>
        reject(
          new Error(
            err.code === err.PERMISSION_DENIED
              ? 'Bạn chưa cho phép truy cập vị trí. Hãy cấp quyền hoặc nhập toạ độ thủ công.'
              : 'Không lấy được vị trí hiện tại. Hãy thử lại hoặc nhập toạ độ thủ công.',
          ),
        ),
      { enableHighAccuracy: true, timeout: 10_000 },
    )
  })
}

/**
 * Ô nhập nhiều từ khoá: Enter hoặc dấu phẩy để thêm, Backspace ở ô trống để xoá từ cuối.
 * Trả về { value } (mảng hiện tại). onChange gọi mỗi lần đổi.
 */
export function tagInput(container, { id, value = [], placeholder = '', onChange }) {
  let tags = [...value]
  container.className = 'flex min-h-11 w-full flex-wrap items-center gap-1.5 rounded-tile border border-line-strong/70 bg-surface px-2 py-2 transition-[border-color,box-shadow] duration-200 ease-soft hover:border-line-strong focus-within:border-ring focus-within:ring-4 focus-within:ring-ring/15'
  const input = Object.assign(document.createElement('input'), {
    id,
    className: 'h-7 min-w-32 flex-1 bg-transparent px-1 text-sm text-fg outline-none placeholder:text-muted/70',
  })
  const draw = () => {
    container.querySelectorAll('[data-tag]').forEach((t) => t.remove())
    for (const tag of tags) {
      const span = document.createElement('span')
      span.dataset.tag = ''
      span.className = 'inline-flex max-w-full items-center gap-1 rounded-full bg-primary-soft py-1 pr-1.5 pl-2.5 text-xs font-medium text-primary-soft-fg'
      render(span, h`<span class="truncate">${tag}</span><button type="button" class="rounded-full p-0.5 hover:bg-primary/15" aria-label="Xoá từ khoá ${tag}">${icon(X, 'size-3')}</button>`)
      span.querySelector('button').addEventListener('click', () => set(tags.filter((t) => t !== tag)))
      container.insertBefore(span, input)
    }
    input.placeholder = tags.length ? '' : placeholder
  }
  const set = (next) => {
    tags = next
    draw()
    onChange?.(tags)
  }
  const add = (text) => {
    const seen = new Set(tags.map((t) => t.toLowerCase()))
    const next = [...tags]
    for (const t of text.split(',').map((s) => s.trim().slice(0, 255)).filter(Boolean)) {
      if (next.length >= 255 || seen.has(t.toLowerCase())) continue
      seen.add(t.toLowerCase())
      next.push(t)
    }
    input.value = ''
    if (next.length !== tags.length) set(next)
  }
  input.addEventListener('keydown', (e) => {
    if ((e.key === 'Enter' || e.key === ',') && !e.isComposing) {
      e.preventDefault()
      add(input.value)
    } else if (e.key === 'Backspace' && !input.value && tags.length) set(tags.slice(0, -1))
  })
  input.addEventListener('input', () => input.value.includes(',') && add(input.value))
  input.addEventListener('blur', () => input.value.trim() && add(input.value))
  input.addEventListener('paste', (e) => {
    const text = e.clipboardData.getData('text')
    if (/[,\n]/.test(text)) {
      e.preventDefault()
      add(text.replace(/\n/g, ','))
    }
  })
  container.replaceChildren(input)
  draw()
  return {
    get value() {
      return tags
    },
    input,
  }
}

export const COVER_BADGE = h`<span class="absolute top-2 left-2 inline-flex items-center gap-1 rounded-full bg-ink/70 px-2 py-0.5 text-[11px] font-medium text-paper backdrop-blur-sm">${icon(Star, 'size-3')} Ảnh bìa</span>`

/**
 * Chọn ảnh từ máy: tải ngay lên server (POST /uploads → R2), giữ lại link để gửi vào image_urls.
 * Ảnh đầu tiên là ảnh bìa (backend đặt is_cover cho phần tử đầu) khi cover = true.
 * ponytail: ảnh đã tải mà form bị huỷ sẽ nằm lại trên R2; cần dọn thì thêm job xoá file không gắn DB
 */
export function imageUploader(container, { id, value = [], max = 10, cover = true, onChange }) {
  let urls = [...value]
  let uploading = false
  const draw = () => {
    const full = urls.length >= max
    render(
      container,
      h`<div class="space-y-3">
        <input id="${id}" type="file" accept="${IMAGE_TYPES.join(',')}" multiple hidden>
        <button type="button" class="${btn()}" data-pick ${raw(full ? 'disabled' : '')}>${icon(Upload)}${full ? `Đã đủ ${max} ảnh` : 'Tải ảnh lên'}</button>
        <p class="text-xs font-medium text-danger empty:hidden" role="alert" data-upload-error></p>
        ${urls.length > 0 && h`<ul class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">${urls.map(
          (url, i) => h`<li class="relative overflow-hidden rounded-tile bg-surface shadow-raised ring-1 ring-edge">
            ${thumb(url, `Ảnh ${i + 1}`, 'aspect-[4/3]')}
            ${cover && i === 0 && COVER_BADGE}
            <button type="button" data-remove="${i}" class="absolute top-2 right-2 grid size-8 place-items-center rounded-full bg-ink/70 text-paper backdrop-blur-sm hover:bg-ink/90" aria-label="Bỏ ảnh ${i + 1}">${icon(X)}</button>
          </li>`,
        )}</ul>`}
      </div>`,
    )
    const file = container.querySelector('input[type=file]')
    const pick = container.querySelector('[data-pick]')
    pick.addEventListener('click', () => file.click())
    file.addEventListener('change', async () => {
      const files = [...file.files]
      file.value = '' // chọn lại cùng file vẫn kích hoạt change
      const errorEl = container.querySelector('[data-upload-error]')
      const invalid = imageFilesError(files, max - urls.length)
      errorEl.textContent = invalid ?? ''
      if (invalid || !files.length) return
      uploading = true
      setBusy(pick, true)
      let failed = null
      try {
        // tuần tự để giữ đúng thứ tự đã chọn (ảnh đầu là ảnh bìa)
        for (const f of files) urls.push(await uploadImage(f))
      } catch (err) {
        failed = errorMessage(err)
      }
      uploading = false
      draw()
      container.querySelector('[data-upload-error]').textContent = failed ?? ''
      onChange?.(urls)
    })
    container.querySelectorAll('[data-remove]').forEach((b) =>
      b.addEventListener('click', () => {
        urls.splice(Number(b.dataset.remove), 1)
        draw()
        onChange?.(urls)
      }),
    )
  }
  draw()
  return {
    get value() {
      return urls
    },
    get uploading() {
      return uploading
    },
  }
}
