import { CircleCheck, LoaderCircle, MapPin, Pencil, Plus, Trash2 } from 'lucide'
import { api, errorMessage } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { openBadge, openingHours } from './form.js'
import {
  alertBox,
  badge,
  btn,
  confirmDialog,
  emptyState,
  field,
  fold,
  formatPrice,
  h,
  icon,
  loadingBlock,
  normalizePrice,
  openModal,
  pagination,
  parsePositiveInt,
  priceError,
  render,
  setBusy,
  showFieldErrors,
  toast,
} from '../shared/ui.js'
import { pageHeader, showDetailError } from '../shared/widgets.js'

initAdmin('stores')

const PAGE_SIZE = 15
const storeId = parsePositiveInt(new URLSearchParams(location.search).get('id'))
const body = document.getElementById('body')
const sameRow = (a, b) => a.food_id === b.food_id && a.size === b.size
// khoá chính của 1 dòng menu gồm (quán, món, size)
const itemPath = (m) => `/stores/${storeId}/menu/${m.food_id}/${encodeURIComponent(m.size)}`

let store = null
let items = null
let page = 1

function drawHeader() {
  const title = store?.name ?? `Quán #${storeId}`
  document.title = `Menu · ${title} · SAN Admin`
  render(
    '#header',
    pageHeader({
      back: store ? { href: `/stores/detail.html?id=${storeId}`, label: store.name } : { href: '/stores/', label: 'Quán ăn' },
      title: `Menu · ${title}`,
      meta: h`${badge(`Quán #${storeId}`, 'neutral', 'tabular')}${
        store && h`${openBadge(store)}<span class="inline-flex items-center gap-1 text-sm text-muted">${icon(MapPin, 'size-3.5')}${store.address}</span><span class="text-sm text-muted">${openingHours(store)}</span>`
      }`,
      actions: items && h`<button type="button" class="${btn('primary')}" data-create>${icon(Plus)}Thêm món vào menu</button>`,
    }),
  )
  document.querySelector('#header [data-create]')?.addEventListener('click', openCreate)
}

async function load() {
  const error = { noun: 'quán', id: storeId, listHref: '/stores/', retry: load }
  if (!storeId) {
    render('#header', pageHeader({ back: { href: '/stores/', label: 'Quán ăn' }, title: 'Menu quán' }))
    return showDetailError(body, error)
  }
  drawHeader()
  api(`/admin/stores/${storeId}`).then((s) => ((store = s), drawHeader()), () => {})
  try {
    items = await api(`/stores/${storeId}/menu`, { auth: false })
  } catch (err) {
    return showDetailError(body, { ...error, err })
  }
  drawHeader()
  body.replaceChildren(document.getElementById('menu-tpl').content.cloneNode(true))
  for (const id of ['search', 'size', 'status']) document.getElementById(id).addEventListener('input', () => ((page = 1), drawList()))
  const refresh = document.getElementById('refresh')
  refresh.addEventListener('click', async () => {
    setBusy(refresh, true)
    try {
      items = await api(`/stores/${storeId}/menu`, { auth: false })
      drawList()
    } catch (err) {
      toast(errorMessage(err), 'danger')
    }
    setBusy(refresh, false)
  })
  drawList()
}

const sizeBadge = (size) => h`<span class="inline-grid size-7 place-items-center rounded-full bg-subtle text-xs font-semibold text-fg">${size}</span>`

const availability = (m, i) => h`
  <label class="flex items-center gap-2.5">
    <input type="checkbox" class="switch" data-toggle="${i}" ${m.is_available ? h`checked` : ''} aria-label="${m.food_name} size ${m.size}: ${m.is_available ? 'đang bán' : 'ngừng bán'}">
    <span class="text-sm ${m.is_available ? 'text-success' : 'text-muted'}">${m.is_available ? 'Đang bán' : 'Ngừng bán'}</span>
  </label>`

function drawList() {
  const available = items.filter((m) => m.is_available).length
  render('#stat-foods', new Set(items.map((m) => m.food_id)).size)
  render('#stat-available', available)
  render('#stat-rows', `/ ${items.length} dòng`)
  const unavailable = document.getElementById('stat-unavailable')
  render(unavailable, items.length - available)
  unavailable.classList.toggle('text-warning', items.length - available > 0)
  unavailable.classList.toggle('text-fg', items.length - available === 0)

  // lựa chọn size lấy từ các size đang có trong menu
  const sizeSel = document.getElementById('size')
  const chosen = sizeSel.value
  render(sizeSel, h`<option value="all">Tất cả size</option>${[...new Set(items.map((m) => m.size))].sort().map((s) => h`<option value="${s}">Size ${s}</option>`)}`)
  sizeSel.value = [...sizeSel.options].some((o) => o.value === chosen) ? chosen : 'all'

  const q = fold(document.getElementById('search').value.trim())
  const size = sizeSel.value
  const status = document.getElementById('status').value
  const filtered = items.filter(
    (m) =>
      (!q || fold(m.food_name).includes(q) || String(m.food_id) === q) &&
      (size === 'all' || m.size === size) &&
      (status === 'all' || (status === 'available') === m.is_available),
  )
  const list = document.getElementById('list')

  if (!items.length) {
    render(list, emptyState({ art: 'plate', title: 'Menu đang trống', description: 'Thêm món (theo size và giá) để người dùng thấy được quán bán gì.', action: h`<button type="button" class="${btn('primary')}" data-create>${icon(Plus)}Thêm món vào menu</button>` }))
    return list.querySelector('[data-create]').addEventListener('click', openCreate)
  }
  if (!filtered.length) {
    render(list, emptyState({ art: 'search', title: 'Không có món phù hợp bộ lọc', action: h`<button type="button" class="${btn()}" data-clear>Xoá bộ lọc</button>` }))
    return list.querySelector('[data-clear]').addEventListener('click', () => {
      document.getElementById('search').value = ''
      sizeSel.value = 'all'
      document.getElementById('status').value = 'all'
      drawList()
    })
  }

  // lọc làm danh sách ngắn lại thì kéo về trang cuối còn dữ liệu
  page = Math.min(page, Math.max(1, Math.ceil(filtered.length / PAGE_SIZE)))
  const rows = filtered.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE)
  render(
    list,
    h`<div class="hidden overflow-x-auto md:block">
      <table class="w-full text-left text-sm [&_td:first-child]:pl-6 [&_td:last-child]:pr-6 [&_th:first-child]:pl-6 [&_th:last-child]:pr-6">
        <thead class="border-b border-line text-[13px] whitespace-nowrap text-muted">
          <tr>
            <th scope="col" class="px-4 py-3 font-medium">Món</th>
            <th scope="col" class="px-4 py-3 font-medium">Size</th>
            <th scope="col" class="px-4 py-3 text-right font-medium">Giá bán</th>
            <th scope="col" class="px-4 py-3 font-medium">Trạng thái</th>
            <th scope="col" class="px-4 py-3"><span class="sr-only">Thao tác</span></th>
          </tr>
        </thead>
        <tbody class="stagger divide-y divide-line">${rows.map(
          (m, i) => h`<tr class="transition-colors duration-200 hover:bg-subtle/45">
            <td class="px-4 py-3"><a href="/foods/detail.html?id=${m.food_id}" class="font-medium text-fg hover:underline">${m.food_name}</a><span class="ml-2 text-xs text-muted tabular">#${m.food_id}</span></td>
            <td class="px-4 py-3">${sizeBadge(m.size)}</td>
            <td class="px-4 py-3 text-right font-medium text-fg tabular">${formatPrice(m.price)}</td>
            <td class="px-4 py-3">${availability(m, i)}</td>
            <td class="px-4 py-3"><div class="flex justify-end gap-1">
              <button type="button" class="${btn('ghost', 'icon-sm')}" data-edit="${i}" aria-label="Sửa ${m.food_name} size ${m.size}" title="Sửa giá">${icon(Pencil)}</button>
              <button type="button" class="${btn('danger-ghost', 'icon-sm')}" data-delete="${i}" aria-label="Xoá ${m.food_name} size ${m.size}" title="Xoá khỏi menu">${icon(Trash2)}</button>
            </div></td>
          </tr>`,
        )}</tbody>
      </table>
    </div>
    <ul class="stagger divide-y divide-line md:hidden">${rows.map(
      (m, i) => h`<li class="p-4">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <a href="/foods/detail.html?id=${m.food_id}" class="block truncate font-medium text-fg">${m.food_name}</a>
            <div class="mt-1 flex items-center gap-2">${sizeBadge(m.size)}<span class="text-xs text-muted tabular">#${m.food_id}</span></div>
          </div>
          <p class="font-display text-lg font-bold text-fg tabular">${formatPrice(m.price)}</p>
        </div>
        <div class="mt-3 flex flex-wrap items-center justify-between gap-2">
          ${availability(m, i)}
          <div class="flex gap-1">
            <button type="button" class="${btn('secondary', 'sm')}" data-edit="${i}">${icon(Pencil)}Sửa</button>
            <button type="button" class="${btn('danger-ghost', 'sm')}" data-delete="${i}">${icon(Trash2)}Xoá</button>
          </div>
        </div>
      </li>`,
    )}</ul>
    <div class="border-t border-line px-5 py-4 sm:px-6" data-pages></div>`,
  )
  pagination(list.querySelector('[data-pages]'), { page, pageSize: PAGE_SIZE, total: filtered.length, onChange: (p) => ((page = p), drawList()) })
  list.querySelectorAll('[data-toggle]').forEach((c) => c.addEventListener('change', () => toggle(rows[Number(c.dataset.toggle)])))
  list.querySelectorAll('[data-edit]').forEach((b) => b.addEventListener('click', () => openEdit(rows[Number(b.dataset.edit)])))
  list.querySelectorAll('[data-delete]').forEach((b) => b.addEventListener('click', () => remove(rows[Number(b.dataset.delete)])))
}

const replaceRow = (updated) => (items = items.map((m) => (sameRow(m, updated) ? updated : m)))

/** Bật / tắt "Đang bán": đổi ngay trên giao diện, lỗi thì trả lại như cũ */
async function toggle(item) {
  const previous = items
  replaceRow({ ...item, is_available: !item.is_available })
  drawList()
  try {
    const updated = await api(`/admin${itemPath(item)}`, { method: 'PATCH', body: { is_available: !item.is_available } })
    replaceRow(updated)
    drawList()
    toast(updated.is_available ? `Đã mở bán “${updated.food_name}” (${updated.size})` : `Đã ngừng bán “${updated.food_name}” (${updated.size})`)
  } catch (err) {
    items = previous
    drawList()
    toast(errorMessage(err), 'danger')
  }
}

function remove(item) {
  confirmDialog({
    title: 'Xoá món khỏi menu?',
    confirmLabel: 'Xoá khỏi menu',
    body: h`<p><strong class="text-fg">“${item.food_name}”</strong> size ${item.size} (${formatPrice(item.price)}) sẽ bị xoá khỏi menu của quán. Món ăn vẫn còn trong hệ thống. Nếu chỉ tạm hết hàng, hãy tắt “Đang bán” thay vì xoá.</p>`,
    onConfirm: async () => {
      await api(`/admin${itemPath(item)}`, { method: 'DELETE' })
      items = items.filter((m) => !sameRow(m, item))
      drawList()
      toast(`Đã xoá “${item.food_name}” (size ${item.size}) khỏi menu`)
    },
  })
}

// ================= hộp thoại thêm / sửa =================

const priceField = (id) =>
  field(id, 'price', 'Giá bán (VNĐ)', true, h`<input id="${id}" name="price" inputmode="decimal" placeholder="45000" class="input tabular"><p class="text-xs text-muted tabular empty:hidden" data-price-preview></p>`)

const availableField = (hint) => h`
  <label class="flex items-center justify-between gap-4 rounded-tile bg-subtle/60 px-4 py-3.5">
    <span><span class="block text-sm font-medium text-fg">Đang bán</span>${hint && h`<span class="block text-xs text-muted">${hint}</span>`}</span>
    <input type="checkbox" name="is_available" class="switch" checked aria-label="Đang bán">
  </label>`

const formButtons = (label) => h`
  <div class="flex flex-col-reverse gap-2 pt-2 sm:flex-row sm:justify-end">
    <button type="button" class="${btn()}" data-close>Huỷ</button>
    <button type="submit" class="${btn('primary')}">${label}</button>
  </div>`

function wirePricePreview(form) {
  const update = () => {
    const n = Number(normalizePrice(form.elements.price.value))
    render(form.querySelector('[data-price-preview]'), form.elements.price.value.trim() && Number.isFinite(n) && n > 0 ? `= ${formatPrice(n)}` : '')
  }
  form.elements.price.addEventListener('input', update)
  update()
}

async function openEdit(item) {
  const m = openModal({ title: 'Sửa món trong menu', description: `${item.food_name} · size ${item.size}`, size: 'sm', body: loadingBlock('Đang tải dữ liệu mới nhất…', 'py-10') })
  // Lấy bản mới nhất của dòng menu trước khi sửa
  let fresh
  try {
    fresh = await api(itemPath(item), { auth: false })
  } catch (err) {
    return render(m.body, h`<div class="space-y-4 pb-4">${alertBox(errorMessage(err), 'danger')}<div class="flex justify-end"><button type="button" class="${btn()}" data-close>Đóng</button></div></div>`)
  }
  render(m.body, h`<form novalidate class="space-y-4 pb-3"><div data-form-error></div>${priceField('edit-price')}${availableField('')}${formButtons('Lưu thay đổi')}</form>`)
  const form = m.body.querySelector('form')
  const submit = form.querySelector('[type=submit]')
  form.elements.price.value = fresh.price
  form.elements.is_available.checked = fresh.is_available
  form.elements.price.focus()
  wirePricePreview(form)
  const dirty = () => (submit.disabled = form.elements.price.value === fresh.price && form.elements.is_available.checked === fresh.is_available)
  form.addEventListener('input', dirty)
  dirty()

  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    if (!showFieldErrors(form, { price: priceError(form.elements.price.value) })) return
    const input = {}
    const price = normalizePrice(form.elements.price.value)
    if (Number(price) !== Number(fresh.price)) input.price = price
    if (form.elements.is_available.checked !== fresh.is_available) input.is_available = form.elements.is_available.checked
    if (!Object.keys(input).length) return m.close()
    m.lock(true)
    setBusy(submit, true)
    try {
      const updated = await api(`/admin${itemPath(item)}`, { method: 'PATCH', body: input })
      replaceRow(updated)
      drawList()
      m.close()
      toast(`Đã cập nhật “${updated.food_name}” (size ${updated.size})`)
    } catch (err) {
      render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
      m.lock(false)
      setBusy(submit, false)
    }
  })
}

function openCreate() {
  const m = openModal({
    title: 'Thêm món vào menu',
    description: 'Mỗi món có thể bán nhiều size, mỗi size một giá.',
    body: h`<form novalidate class="space-y-4 pb-3">
      <div data-form-error></div>
      ${field('menu-food-name', 'food_name', 'Tên món ăn', true, h`<input id="menu-food-name" name="food_name" maxlength="255" list="menu-food-suggestions" autocomplete="off" placeholder="Ví dụ: Bún bò Huế" class="input">`, 'Nhập đầy đủ tên món đã có trong danh mục hoặc chọn từ gợi ý.')}
      <datalist id="menu-food-suggestions"></datalist>
      <div class="-mt-1 flex min-h-5 items-center gap-2 text-sm empty:hidden" aria-live="polite" data-match></div>
      <div class="grid gap-4 sm:grid-cols-2">
        ${field('menu-size', 'size', 'Size', true, h`<select id="menu-size" name="size" class="input"><option value="">Chọn kích cỡ</option></select>`)}
        ${priceField('menu-price')}
      </div>
      <div data-sizes-error></div>
      ${availableField('Tắt nếu món tạm hết, người dùng vẫn thấy món trong menu.')}
      ${formButtons('Thêm vào menu')}
    </form>`,
  })
  const form = m.body.querySelector('form')
  const nameInput = form.elements.food_name
  const sizeSel = form.elements.size
  nameInput.focus()
  wirePricePreview(form)

  let suggestions = []
  let matched // món khớp đúng tên (không phân biệt hoa thường), duy nhất
  let allSizes = []

  const drawSizes = () => {
    const codes = matched?.sizes ?? allSizes.map((s) => s.code)
    const name = (code) => allSizes.find((s) => s.code === code)?.name
    render(sizeSel, h`<option value="">Chọn kích cỡ</option>${codes.map((c) => h`<option value="${c}">${c}${name(c) ? ` – ${name(c)}` : ''}</option>`)}`)
    sizeSel.disabled = !codes.length
  }
  const fetchSizes = () =>
    api('/sizes', { auth: false }).then(
      (s) => {
        allSizes = s
        render(form.querySelector('[data-sizes-error]'), '')
        drawSizes()
      },
      () => {
        if (matched) return
        render(form.querySelector('[data-sizes-error]'), h`<div class="flex items-center gap-3 rounded-tile bg-danger-soft px-4 py-3 text-sm text-danger">Không tải được kích cỡ món ăn. <button type="button" class="${btn('secondary', 'sm')}" data-retry-sizes>Thử lại</button></div>`)
        form.querySelector('[data-retry-sizes]').addEventListener('click', fetchSizes)
      },
    )
  fetchSizes()
  drawSizes()

  const matchEl = form.querySelector('[data-match]')
  let timer
  let seq = 0
  const searchFoods = async () => {
    const name = nameInput.value.trim()
    const mine = ++seq
    try {
      suggestions = (await api('/foods', { query: { page: 1, size: 30, q: name }, auth: false })).items
    } catch {
      if (mine !== seq) return
      suggestions = []
      return render(matchEl, name && h`<span class="text-muted">Chưa tải được gợi ý. Bạn vẫn có thể nhập tên và thêm món.</span>`)
    }
    if (mine !== seq) return
    render(form.querySelector('datalist'), suggestions.map((f) => h`<option value="${f.name}">${f.label}</option>`))
    const hits = suggestions.filter((f) => f.name.trim().toLowerCase() === name.toLowerCase())
    matched = name && hits.length === 1 ? hits[0] : undefined
    drawSizes()
    render(
      matchEl,
      !name
        ? ''
        : matched
          ? h`${icon(CircleCheck, 'size-4 text-success')}<span class="font-medium text-fg">${matched.name}</span>${badge(matched.label, 'neutral', 'font-mono')}`
          : h`<span class="text-muted">Chọn tên đầy đủ từ gợi ý. Hệ thống sẽ kiểm tra lại khi thêm món.</span>`,
    )
  }
  nameInput.addEventListener('input', () => {
    sizeSel.value = ''
    matched = undefined
    showFieldErrors(form, {})
    render(form.querySelector('[data-form-error]'), '')
    render(matchEl, nameInput.value.trim() && h`${icon(LoaderCircle, 'size-4 animate-spin text-muted')}<span class="text-muted">Đang tìm món ăn…</span>`)
    clearTimeout(timer)
    timer = setTimeout(searchFoods, 350)
  })
  searchFoods()

  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    const foodName = nameInput.value.trim()
    const size = sizeSel.value
    const ok = showFieldErrors(form, {
      food_name: !foodName ? 'Nhập tên món ăn' : null,
      size: !size
        ? 'Chọn kích cỡ món'
        : matched && items.some((x) => x.food_id === matched.food_id && x.size === size)
          ? `Món này đã có size ${size} trong menu, hãy sửa giá thay vì thêm mới.`
          : null,
      price: priceError(form.elements.price.value),
    })
    if (!ok) return
    const submit = form.querySelector('[type=submit]')
    m.lock(true)
    setBusy(submit, true)
    try {
      const item = await api(`/admin/stores/${storeId}/menu`, {
        method: 'POST',
        body: { food_name: foodName, size, price: normalizePrice(form.elements.price.value), is_available: form.elements.is_available.checked },
      })
      items = await api(`/stores/${storeId}/menu`, { auth: false })
      drawHeader()
      drawList()
      m.close()
      toast(`Đã thêm “${item.food_name}” (size ${item.size}) vào menu`)
    } catch (err) {
      m.lock(false)
      setBusy(submit, false)
      const code = err.code ?? ''
      if (['food not found', 'multiple foods have this name', 'provide either food_name or food_id'].includes(code)) {
        showFieldErrors(form, { food_name: code === 'food not found' ? 'Không tìm thấy tên món này. Chọn tên trong gợi ý hoặc tạo món ở mục Món ăn trước.' : err.message })
      } else if (['menu item already exists', 'food is not sold in this size'].includes(code)) {
        showFieldErrors(form, { size: err.message })
      } else render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
    }
  })
}

load()
