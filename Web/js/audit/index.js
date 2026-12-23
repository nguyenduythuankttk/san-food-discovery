// Nhật ký thao tác quản trị (GET /admin/audit-logs), chỉ superadmin; server ghi trong Server/internal/audit
import { api } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { badge, emptyState, formatDateTime, h, loadingBlock, pagination, render, showError } from '../shared/ui.js'

initAdmin('audit')

const SIZE = 50
const list = document.getElementById('list')
const actor = document.getElementById('actor')
let page = 1

const result = (status) =>
  status < 400 ? badge('Thành công', 'success') : status < 500 ? badge(`Bị từ chối (${status})`, 'warning') : badge(`Lỗi (${status})`, 'danger')

async function load() {
  render(list, loadingBlock('Đang tải nhật ký…'))
  let data
  try {
    data = await api('/admin/audit-logs', { query: { actor_id: actor.value || undefined, page, size: SIZE } })
  } catch (err) {
    return showError(list, err, load)
  }
  if (!data.items.length) return render(list, emptyState({ art: 'search', title: 'Chưa có thao tác nào', description: 'Thao tác của tài khoản quản trị sẽ hiện ở đây.' }))
  render(
    list,
    h`<div class="overflow-x-auto">
      <table class="w-full text-left text-sm [&_td:first-child]:pl-6 [&_td:last-child]:pr-6 [&_th:first-child]:pl-6 [&_th:last-child]:pr-6">
        <thead class="border-b border-line text-[13px] whitespace-nowrap text-muted">
          <tr>${['Lúc', 'Người thực hiện', 'Thao tác', 'Kết quả', 'Địa chỉ IP'].map((t) => h`<th scope="col" class="px-4 py-3 font-medium">${t}</th>`)}</tr>
        </thead>
        <tbody class="divide-y divide-line">${data.items.map(
          (x) => h`<tr>
            <td class="px-4 py-3 whitespace-nowrap text-muted tabular"><time datetime="${x.created_at}">${formatDateTime(x.created_at)}</time></td>
            <td class="px-4 py-3 text-fg"><span class="block max-w-44 truncate" title="${x.username}">${x.username || 'Tài khoản đã xoá'}</span><span class="block font-mono text-xs text-muted" title="Mã tài khoản ${x.actor_id}">${x.actor_id.slice(0, 8)}</span></td>
            <td class="min-w-60 px-4 py-3 font-mono text-xs wrap-anywhere text-fg">${x.method} ${x.path.replace(/^\/api\/v1/, '')}${x.detail && h`<span class="mt-0.5 block font-sans text-muted">${x.detail}</span>`}</td>
            <td class="px-4 py-3">${result(x.status)}</td>
            <td class="px-4 py-3 font-mono text-xs whitespace-nowrap text-muted">${x.ip}</td>
          </tr>`,
        )}</tbody>
      </table>
    </div>
    <div class="border-t border-line px-5 py-4 sm:px-6" data-pages></div>`,
  )
  pagination(list.querySelector('[data-pages]'), { page, pageSize: SIZE, total: data.total, onChange: (p) => ((page = p), load()) })
}

actor.addEventListener('change', () => ((page = 1), load()))
// không tải được danh sách quản trị viên thì vẫn xem được nhật ký, chỉ thiếu bộ lọc
api('/admin/admins').then((admins) => actor.append(...admins.map((a) => new Option(a.username, a.user_id))), () => {})
load()
