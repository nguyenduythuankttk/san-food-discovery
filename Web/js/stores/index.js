import { Check, Eye, ExternalLink, MapPin, Pencil, Phone, Plus, Trash2, UserRound, UtensilsCrossed, X } from 'lucide'
import { api, errorMessage } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { openBadge, openingHours, rating } from './form.js'
import { badge, btn, confirmDialog, emptyState, field, formatDateTime, h, icon, loadingBlock, mapsUrl, render, searchableList, setBusy, showError, thumb, toast } from '../shared/ui.js'
import { reviewAuthor } from '../shared/widgets.js'

initAdmin('stores')

const PAGE_SIZE = 10 // backend cho tối đa 30
const list = document.getElementById('list')
const onlyHidden = document.getElementById('only-hidden')
onlyHidden.checked = new URLSearchParams(location.search).has('hidden') // mở từ ô "Quán đang bị ẩn" ở Tổng quan

const stores = searchableList({
  list,
  search: document.getElementById('search'),
  status: document.getElementById('status'),
  unit: 'quán',
  pageSize: PAGE_SIZE,
  loadingLabel: 'Đang tải danh sách quán…',
  filters: () => onlyHidden.checked ? { hidden: '1' } : {},
  // /admin/stores: có cả quán bị ẩn (điểm thấp) và người chủ; danh sách công khai /stores không có quán ẩn
  fetch: ({ q, page }) => api('/admin/stores', { query: { q, page, size: PAGE_SIZE, hidden: onlyHidden.checked || undefined } }),
  draw,
})

onlyHidden.addEventListener('change', stores.applyFilters)

// tool quét: ẩn quán ≥ 10 đánh giá và < 3.5 điểm (server tự chạy hằng tuần)
document.getElementById('scan-low').addEventListener('click', async (e) => {
  const b = e.currentTarget
  setBusy(b, true)
  try {
    const { hidden } = await api('/admin/stores/hide-low-rated', { method: 'POST' })
    toast(hidden ? `Đã ẩn ${hidden} quán điểm thấp` : 'Không có quán nào cần ẩn', hidden ? 'success' : 'info')
    stores.load()
  } catch (err) {
    toast(errorMessage(err), 'danger')
  } finally {
    setBusy(b, false)
  }
})

const unhideStore = async (s, b) => {
  setBusy(b, true)
  try {
    await api(`/admin/stores/${s.store_id}/unhide`, { method: 'POST' })
    toast(`Đã mở lại quán “${s.name}” (miễn quét 30 ngày)`)
    stores.load()
  } catch (err) {
    toast(errorMessage(err), 'danger')
    setBusy(b, false)
  }
}

/** Người chủ (chủ quán tự tạo / nhận quán) + nhãn bị ẩn, dưới địa chỉ */
const ownerLine = (s) =>
  (s.owner || s.hidden_at) &&
  h`<span class="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted">${s.owner && h`<span class="inline-flex items-center gap-1" title="${s.owner.email}">${icon(UserRound, 'size-3.5')}Chủ quán: ${s.owner.username}</span>`}${s.hidden_at && badge(`Đang ẩn từ ${formatDateTime(s.hidden_at)}`, 'danger')}</span>`

const deleteStore = (s) =>
  confirmDialog({
    title: 'Xoá quán?',
    confirmLabel: 'Xoá quán',
    body: h`<p>Quán <strong class="text-fg">“${s.name}”</strong> và toàn bộ ảnh của quán sẽ bị xoá vĩnh viễn. Menu của quán cũng bị xoá theo.</p>`,
    onConfirm: async () => {
      await api(`/admin/stores/${s.store_id}`, { method: 'DELETE' })
      toast(`Đã xoá quán “${s.name}”`)
      stores.load()
    },
  })

function draw(data, q) {
  if (!data.items.length) {
    render(
      list,
      q
        ? emptyState({ art: 'search', title: 'Không có quán phù hợp', description: `Không tìm thấy quán nào có tên hoặc địa chỉ chứa “${q}”.`, action: h`<button type="button" class="${btn()}" data-clear>Xoá từ khoá</button>` })
        : onlyHidden.checked
          ? emptyState({ art: 'search', title: 'Không có quán nào đang bị ẩn', description: 'Quán có từ 10 đánh giá và dưới 3.5 điểm sẽ bị ẩn sau lần quét.' })
          : emptyState({ art: 'stall', title: 'Chưa có quán nào', description: 'Thêm quán đầu tiên để bắt đầu xây dựng menu.', action: h`<a href="/stores/new.html" class="${btn('primary')}">${icon(Plus)}Thêm quán</a>` }),
    )
    list.querySelector('[data-clear]')?.addEventListener('click', stores.clear)
    return
  }

  render(
    list,
    h`<div class="hidden overflow-x-auto md:block">
      <table class="w-full text-left text-sm [&_td:first-child]:pl-6 [&_td:last-child]:pr-6 [&_th:first-child]:pl-6 [&_th:last-child]:pr-6">
        <thead class="border-b border-line text-[13px] whitespace-nowrap text-muted">
          <tr>
            <th scope="col" class="px-4 py-3 font-medium">Quán</th>
            <th scope="col" class="px-4 py-3 font-medium">Giờ mở cửa</th>
            <th scope="col" class="px-4 py-3 font-medium">Đánh giá</th>
            <th scope="col" class="px-4 py-3"><span class="sr-only">Thao tác</span></th>
          </tr>
        </thead>
        <tbody class="stagger divide-y divide-line">${data.items.map(
          (s, i) => h`<tr class="transition-colors duration-200 hover:bg-subtle/45">
            <!-- w-full max-w-0: cột tên chiếm phần còn lại, tên dài bị cắt thay vì kéo giãn bảng -->
            <td class="w-full max-w-0 min-w-44 px-4 py-3">
              <a href="/stores/detail.html?id=${s.store_id}" class="flex items-center gap-3">
                ${thumb(s.images?.[0], s.name, 'size-14 shrink-0 rounded-2xl')}
                <span class="min-w-0">
                  <span class="flex items-center gap-2"><span class="truncate font-display text-base font-bold text-fg hover:underline">${s.name}</span><span class="text-xs text-muted tabular">#${s.store_id}</span></span>
                  <span class="mt-0.5 line-clamp-1 text-xs text-muted">${s.address}</span>
                  ${ownerLine(s)}
                </span>
              </a>
            </td>
            <td class="px-4 py-3 whitespace-nowrap"><div class="flex flex-col items-start gap-1">${openingHours(s)}${openBadge(s)}</div></td>
            <td class="px-4 py-3 whitespace-nowrap">${rating(s)}</td>
            <td class="px-4 py-3">
              <div class="flex justify-end gap-1">
                ${s.hidden_at && h`<button type="button" class="${btn('secondary', 'sm')}" data-unhide="${i}">${icon(Eye)}Mở lại</button>`}
                <a href="/stores/menu.html?id=${s.store_id}" class="${btn('secondary', 'sm')}">${icon(UtensilsCrossed)}Menu</a>
                <a href="/stores/detail.html?id=${s.store_id}&edit=1" class="${btn('ghost', 'icon-sm')}" aria-label="Sửa ${s.name}" title="Sửa">${icon(Pencil)}</a>
                <button type="button" class="${btn('danger-ghost', 'icon-sm')}" data-delete="${i}" aria-label="Xoá ${s.name}" title="Xoá quán">${icon(Trash2)}</button>
              </div>
            </td>
          </tr>`,
        )}</tbody>
      </table>
    </div>

    <ul class="stagger divide-y divide-line md:hidden">${data.items.map(
      (s, i) => h`<li class="p-4">
        <div class="flex gap-3">
          ${thumb(s.images?.[0], s.name, 'size-16 shrink-0 rounded-2xl')}
          <div class="min-w-0 flex-1">
            <a href="/stores/detail.html?id=${s.store_id}" class="line-clamp-2 font-display text-base font-bold text-fg">${s.name}</a>
            <p class="mt-1 flex items-start gap-1 text-xs text-muted">${icon(MapPin, 'mt-px size-3.5')}<span class="line-clamp-2">${s.address}</span></p>
            ${ownerLine(s)}
            <div class="mt-2 flex flex-wrap items-center gap-2 text-xs">${openingHours(s)}${openBadge(s)}</div>
          </div>
        </div>
        <div class="mt-3 flex flex-wrap gap-2">
          ${s.hidden_at && h`<button type="button" class="${btn('secondary', 'sm')}" data-unhide="${i}">Mở lại</button>`}
          <a href="/stores/menu.html?id=${s.store_id}" class="${btn('primary', 'sm')}">Menu</a>
          <a href="/stores/detail.html?id=${s.store_id}" class="${btn('secondary', 'sm')}">Chi tiết</a>
          <button type="button" class="${btn('danger-ghost', 'sm')}" data-delete="${i}">Xoá</button>
        </div>
      </li>`,
    )}</ul>

    <div class="border-t border-line px-5 py-4 sm:px-6" data-pages></div>`,
  )
  list.querySelectorAll('[data-delete]').forEach((b) => b.addEventListener('click', () => deleteStore(data.items[Number(b.dataset.delete)])))
  list.querySelectorAll('[data-unhide]').forEach((b) => b.addEventListener('click', () => unhideStore(data.items[Number(b.dataset.unhide)], b)))
}

// ================= yêu cầu nhận quán của chủ quán (app Mobile): duyệt thì người gửi thành chủ quán =================

const claimsEl = document.getElementById('claims')

async function loadClaims() {
  const header = (count) => h`<div class="px-5 pt-5 sm:px-6 sm:pt-6">
      <h2 class="text-[1.375rem] leading-tight text-fg">Yêu cầu nhận quán${count}</h2>
      ${count && h`<p class="mt-1 text-sm leading-relaxed text-muted">Duyệt để cấp quyền quản lý quán và menu cho người gửi.</p>`}
    </div>`
  render(claimsEl, h`${header('')}<div class="p-5 sm:p-6">${loadingBlock('Đang tải yêu cầu…', 'py-6')}</div>`)
  let items
  try {
    items = await api('/admin/store-claims')
  } catch (err) {
    return showError(claimsEl, err, loadClaims)
  }
  if (!items.length) return render(claimsEl, h`<h2 class="px-5 py-4 text-lg text-muted sm:px-6">Yêu cầu nhận quán (0)</h2>`)
  render(
    claimsEl,
    h`${header(` (${items.length})`)}<div class="p-5 sm:p-6"><ul class="divide-y divide-line">${items.map(
        (c, i) => h`<li class="flex flex-col gap-4 py-4 first:pt-0 last:pb-0 lg:flex-row lg:items-start lg:justify-between">
          <div class="min-w-0 space-y-2">
            <p class="font-display text-base font-bold text-fg"><a href="/stores/detail.html?id=${c.store_id}" class="hover:underline">${c.store_name}</a> <span class="text-xs font-normal text-muted tabular">#${c.store_id}</span></p>
            <p class="flex items-start gap-1.5 text-sm text-muted">${icon(MapPin, 'mt-0.5 size-4')}<span>${c.store_address}</span></p>
            <p class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-fg">
              <span class="inline-flex flex-wrap items-center gap-1.5 wrap-anywhere">${icon(UserRound)}${c.username} <span class="text-muted">${c.email}</span></span>
              <span class="inline-flex items-center gap-1.5">${icon(Phone)}${c.phone}</span>
            </p>
            ${c.note && h`<p class="text-sm leading-relaxed whitespace-pre-line text-fg">${c.note}</p>`}
            ${c.images?.length > 0 && h`<ul class="flex flex-wrap gap-2">${c.images.map(
              (url, j) => h`<li><a href="${url}" target="_blank" rel="noreferrer noopener" class="block rounded-tile">${thumb(url, `Ảnh xác minh ${j + 1}`, 'size-20 rounded-tile ring-1 ring-edge')}</a></li>`,
            )}</ul>`}
            <p class="text-xs text-muted"><time datetime="${c.created_at}">${formatDateTime(c.created_at)}</time></p>
          </div>
          <div class="flex shrink-0 flex-wrap gap-2">
            <button type="button" class="${btn('danger-ghost')}" data-reject="${i}">${icon(X)}Từ chối</button>
            <button type="button" class="${btn('primary')}" data-approve="${i}">${icon(Check)}Duyệt</button>
          </div>
        </li>`,
      )}</ul></div>`,
  )
  const buttons = claimsEl.querySelectorAll('[data-approve], [data-reject]')
  claimsEl.querySelectorAll('[data-approve]').forEach((b) =>
    b.addEventListener('click', async () => {
      const c = items[Number(b.dataset.approve)]
      buttons.forEach((x) => (x.disabled = true))
      setBusy(b, true)
      try {
        await api(`/admin/store-claims/${c.claim_id}/approve`, { method: 'POST' })
        toast(`${c.username} đã thành chủ quán “${c.store_name}”`)
        loadClaims()
        stores.load()
      } catch (err) {
        toast(errorMessage(err), 'danger')
        setBusy(b, false)
        buttons.forEach((x) => (x.disabled = false))
      }
    }),
  )
  claimsEl.querySelectorAll('[data-reject]').forEach((b) => {
    const c = items[Number(b.dataset.reject)]
    b.addEventListener('click', () => {
      // yêu cầu bị từ chối vẫn giữ lại: chủ quán thấy lý do trong app rồi gửi lại được
      const m = confirmDialog({
        title: 'Từ chối yêu cầu này?',
        confirmLabel: 'Từ chối',
        body: h`<p>Yêu cầu nhận quán “${c.store_name}” của ${c.username} sẽ bị từ chối. Chủ quán thấy lý do trong app và gửi lại được.</p>
          ${field('reject-reason', 'reason', 'Lý do từ chối', false, h`<textarea id="reject-reason" name="reason" rows="3" maxlength="300" placeholder="Vd: ảnh biển hiệu mờ, không đọc được tên quán" class="input"></textarea>`, 'Không bắt buộc, tối đa 300 ký tự.')}`,
        onConfirm: async () => {
          await api(`/admin/store-claims/${c.claim_id}/reject`, { method: 'POST', body: { reason: m.body.querySelector('textarea').value.trim() } })
          toast('Đã từ chối yêu cầu')
          loadClaims()
        },
      })
    })
  })
}

// ================= quán đề xuất từ người dùng (app Mobile): duyệt thì thành quán thật, từ chối thì xoá =================

const sugEl = document.getElementById('suggestions')

async function loadSuggestions() {
  const header = (count) => h`<div class="px-5 pt-5 sm:px-6 sm:pt-6">
      <h2 class="text-[1.375rem] leading-tight text-fg">Quán đề xuất${count}</h2>
      ${count && h`<p class="mt-1 text-sm leading-relaxed text-muted">Quán sẽ hiện trên ứng dụng sau khi duyệt.</p>`}
    </div>`
  render(sugEl, h`${header('')}<div class="p-5 sm:p-6">${loadingBlock('Đang tải quán đề xuất…', 'py-6')}</div>`)
  let items
  try {
    items = await api('/admin/store-suggestions')
  } catch (err) {
    return showError(sugEl, err, loadSuggestions)
  }
  if (!items.length) return render(sugEl, h`<h2 class="px-5 py-4 text-lg text-muted sm:px-6">Quán đề xuất (0)</h2>`)
  render(
    sugEl,
    h`${header(` (${items.length})`)}<div class="p-5 sm:p-6"><ul class="divide-y divide-line">${items.map(
        (s, i) => h`<li class="flex flex-col gap-4 py-4 first:pt-0 last:pb-0 lg:flex-row lg:items-start lg:justify-between">
          <div class="min-w-0 space-y-2">
            <p class="font-display text-base font-bold text-fg">${s.name}</p>
            <p class="flex items-start gap-1.5 text-sm text-muted">${icon(MapPin, 'mt-0.5 size-4')}<span>${s.address} · <a href="${mapsUrl(s.latitude, s.longitude)}" target="_blank" rel="noreferrer noopener" class="inline-flex items-center gap-1 text-primary hover:underline">Xem bản đồ ${icon(ExternalLink, 'size-3.5')}</a></span></p>
            <p class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted">${openingHours(s)}${s.phone && h`<span class="inline-flex items-center gap-1.5">${icon(Phone)}${s.phone}</span>`}</p>
            ${s.images.length > 0 && h`<ul class="flex flex-wrap gap-2">${s.images.map(
              (url, j) => h`<li><a href="${url}" target="_blank" rel="noreferrer noopener" class="block rounded-tile">${thumb(url, `${s.name} – ảnh ${j + 1}`, 'size-20 rounded-tile ring-1 ring-edge')}</a></li>`,
            )}</ul>`}
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted"><span data-author="${i}"></span><time datetime="${s.created_at}">${formatDateTime(s.created_at)}</time></div>
          </div>
          <div class="flex shrink-0 flex-wrap gap-2">
            <button type="button" class="${btn('danger-ghost')}" data-reject="${i}">${icon(X)}Từ chối</button>
            <button type="button" class="${btn('primary')}" data-approve="${i}">${icon(Check)}Duyệt</button>
          </div>
        </li>`,
      )}</ul></div>`,
  )
  sugEl.querySelectorAll('[data-author]').forEach((el) => el.replaceWith(reviewAuthor(items[Number(el.dataset.author)].user_id)))
  const buttons = sugEl.querySelectorAll('[data-approve], [data-reject]')
  sugEl.querySelectorAll('[data-approve]').forEach((b) =>
    b.addEventListener('click', async () => {
      buttons.forEach((x) => (x.disabled = true))
      setBusy(b, true)
      try {
        const store = await api(`/admin/store-suggestions/${items[Number(b.dataset.approve)].suggestion_id}/approve`, { method: 'POST' })
        toast(`Đã thêm quán “${store.name}”`, 'success', { label: 'Xem quán', href: `/stores/detail.html?id=${store.store_id}` })
        loadSuggestions()
        stores.load()
      } catch (err) {
        toast(errorMessage(err), 'danger')
        setBusy(b, false)
        buttons.forEach((x) => (x.disabled = false))
      }
    }),
  )
  sugEl.querySelectorAll('[data-reject]').forEach((b) => {
    const s = items[Number(b.dataset.reject)]
    b.addEventListener('click', () =>
      confirmDialog({
        title: 'Từ chối đề nghị này?',
        confirmLabel: 'Từ chối',
        body: `Đề nghị “${s.name}” sẽ bị xoá và không thành quán.`,
        onConfirm: async () => {
          await api(`/admin/store-suggestions/${s.suggestion_id}`, { method: 'DELETE' })
          toast('Đã từ chối đề nghị')
          loadSuggestions()
        },
      }),
    )
  })
}

// mở /stores/#claims hoặc #suggestions (Tổng quan): 2 khối tải xong thì vị trí mới đúng, cuộn lại 1 lần
Promise.all([loadClaims(), loadSuggestions()]).then(() => document.getElementById(location.hash.slice(1))?.scrollIntoView())
