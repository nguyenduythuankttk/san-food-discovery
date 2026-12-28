import { Pencil, Trash2 } from 'lucide'
import { api, errorMessage } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { badge, btn, confirmDialog, emptyState, foodStamp, h, icon, loadingBlock, pagination, parsePositiveInt, render, showError, thumb, toast } from '../shared/ui.js'
import { importButton } from './import.js'

initAdmin('foods')

const PAGE_SIZE = 10
const params = new URLSearchParams(location.search)
const q = params.get('q') ?? ''
let page = parsePositiveInt(params.get('page')) ?? 1

const form = document.getElementById('search-form')
const list = document.getElementById('list')
form.elements.q.value = q
document.getElementById('clear').hidden = !q
importButton(document.querySelector('[data-import]'), () => load())

// tìm kiếm: lưu từ khoá vào lịch sử của admin, rồi tải lại trang với ?q=
form.addEventListener('submit', async (e) => {
  e.preventDefault()
  const keyword = form.elements.q.value.trim()
  if (keyword) {
    try {
      await api('/users/me/search-history', { method: 'POST', body: { keyword } })
    } catch (err) {
      toast(`Đã tìm kiếm nhưng chưa lưu được lịch sử: ${errorMessage(err)}`, 'danger')
    }
  }
  const next = new URLSearchParams()
  if (keyword) next.set('q', keyword)
  location.href = next.size ? `?${next}` : location.pathname
})

const setPage = (p) => {
  page = p
  const next = new URLSearchParams(q ? { q } : {})
  if (p > 1) next.set('page', p)
  history.replaceState(null, '', `?${next}`)
  load()
}

async function load() {
  if (!list.children.length) render(list, loadingBlock('Đang tải danh sách món…'))
  else list.classList.add('opacity-60')
  let data
  try {
    // lang=all: luôn trả tên gốc tiếng Việt; include_not_dish: kèm nhóm không phải món ăn để còn sửa, xoá được
    data = await api('/foods', { query: { q, lang: 'all', include_not_dish: true, page, size: PAGE_SIZE }, auth: false })
  } catch (err) {
    list.classList.remove('opacity-60')
    return showError(list, err, load)
  }
  list.classList.remove('opacity-60')
  const pageCount = Math.max(1, Math.ceil(data.total / PAGE_SIZE))
  if (page > pageCount) return setPage(pageCount)
  render('#count', data.total)

  if (!data.items.length) {
    return render(
      list,
      emptyState({
        art: q ? 'search' : 'bowl',
        title: q ? 'Không có món phù hợp' : 'Chưa có món nào',
        description: q ? `Không tìm thấy món khớp với “${q}”.` : 'Thêm món đầu tiên để bắt đầu quản lý.',
        action: !q && h`<a href="/foods/new.html" class="${btn('primary')}">Thêm món</a>`,
      }),
    )
  }

  render(
    list,
    h`<ul class="stagger divide-y divide-line">${data.items.map(
      (f, i) => h`<li class="flex flex-wrap items-center gap-3 p-4 sm:px-6">
        ${foodStamp(f.label, f.name, 'w-14') ?? thumb(f.images?.[0], f.name, 'size-14 shrink-0 rounded-tile')}
        <div class="min-w-0 flex-1">
          <a href="/foods/detail.html?id=${f.food_id}" class="font-display text-base font-bold text-fg hover:underline">${f.name}</a>
          <p class="mt-0.5 text-xs break-words text-muted">#${f.food_id} · ${f.label}</p>
          <div class="mt-2 flex flex-wrap gap-1">${f.not_dish && badge('Không phải món', 'warning')}${(f.search_key ?? []).slice(0, 3).map((w) => badge(w))}</div>
        </div>
        <div class="flex w-full justify-end gap-2 sm:w-auto">
          <a href="/foods/detail.html?id=${f.food_id}" class="${btn('secondary', 'sm')}">Chi tiết</a>
          <a href="/foods/detail.html?id=${f.food_id}&edit=1" class="${btn('secondary', 'sm')}">${icon(Pencil)}Sửa</a>
          <button type="button" class="${btn('danger-ghost', 'sm')}" data-delete="${i}">${icon(Trash2)}Xoá</button>
        </div>
      </li>`,
    )}</ul>
    <div class="border-t border-line px-5 py-4 sm:px-6" data-pages></div>`,
  )
  pagination(list.querySelector('[data-pages]'), { page, pageSize: PAGE_SIZE, total: data.total, onChange: setPage })
  list.querySelectorAll('[data-delete]').forEach((b) => {
    const food = data.items[Number(b.dataset.delete)]
    b.addEventListener('click', () =>
      confirmDialog({
        title: 'Xoá món ăn?',
        confirmLabel: 'Xoá món',
        body: `Món “${food.name}”, các ảnh và các dòng menu của món sẽ bị xoá vĩnh viễn.`,
        onConfirm: async () => {
          await api(`/admin/foods/${food.food_id}`, { method: 'DELETE' })
          toast(`Đã xoá món “${food.name}”`)
          load()
        },
      }),
    )
  })
}

load()
