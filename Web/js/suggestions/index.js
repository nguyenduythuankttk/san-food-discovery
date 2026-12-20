// Món người dùng đề xuất (app Mobile, POST /food-suggestions). Server gom đề xuất trùng tên bỏ dấu ("Bún chả" = "bun cha")
// thành 1 hàng, mỗi người tính 1 lần (GET /admin/food-suggestions). "Thêm món" mở form thêm món điền sẵn
// (POST /admin/foods như thường), tạo xong thì xoá nhóm. Không train lại AI ở đây.
import { Plus, Users, X } from 'lucide'
import { api } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { badge, btn, confirmDialog, emptyState, formatDateTime, h, icon, loadingBlock, openModal, render, showError, thumb, toast } from '../shared/ui.js'
import { reviewAuthor } from '../shared/widgets.js'

initAdmin('suggestions')

const list = document.getElementById('list')
const distinct = (xs) => [...new Set(xs.filter(Boolean))]

async function load() {
  if (!list.children.length) render(list, loadingBlock('Đang tải món đề xuất…'))
  let groups
  try {
    groups = await api('/admin/food-suggestions')
  } catch (err) {
    return showError(list, err, load)
  }
  render('#count', groups.length || '')
  if (!groups.length) {
    return render(list, emptyState({ art: 'bowl', title: 'Chưa có món đề xuất' }))
  }
  render(
    list,
    h`<div class="relative overflow-x-auto">
      <table class="w-full min-w-[50rem] text-left text-sm [&_td:first-child]:pl-6 [&_td:last-child]:pr-6 [&_th:first-child]:pl-6 [&_th:last-child]:pr-6">
        <thead class="border-b border-line text-[13px] whitespace-nowrap text-muted">
          <tr>
            <th scope="col" class="px-4 py-3 font-medium">#</th>
            <th scope="col" class="px-4 py-3 font-medium">Món</th>
            <th scope="col" class="px-4 py-3 font-medium">Cách gõ khác</th>
            <th scope="col" class="px-4 py-3 font-medium">Số người</th>
            <th scope="col" class="px-4 py-3 font-medium">Mô tả</th>
            <th scope="col" class="px-4 py-3 font-medium">Ảnh</th>
            <th scope="col" class="px-4 py-3 font-medium">Gần nhất</th>
            <th scope="col" class="px-4 py-3"><span class="sr-only">Thao tác</span></th>
          </tr>
        </thead>
        <tbody class="stagger divide-y divide-line">${groups.map((g, i) => {
          const names = distinct(g.items.map((s) => s.name)).filter((n) => n !== g.name)
          const desc = g.items.find((s) => s.description)?.description
          const images = g.items.flatMap((s) => s.images)
          return h`<tr class="align-top transition-colors duration-200 hover:bg-subtle/45">
            <td class="px-4 py-3 text-muted tabular">${i + 1}</td>
            <td class="max-w-56 px-4 py-3">
              <p class="font-display text-base font-bold text-fg">${g.name}</p>
              <p class="mt-0.5 font-mono text-xs text-muted">${g.key}</p>
            </td>
            <td class="max-w-48 min-w-28 px-4 py-3 text-muted">${names.length ? names.join(', ') : '—'}</td>
            <td class="px-4 py-3 whitespace-nowrap">
              <button type="button" class="${btn('ghost', 'sm', '-ml-2')}" data-people="${i}" aria-label="Xem ${g.count} đề xuất">${icon(Users)}${badge(g.count, g.count >= 3 ? 'primary' : 'neutral')}</button>
            </td>
            <td class="max-w-72 min-w-40 px-4 py-3">${desc ? h`<p class="line-clamp-3 text-muted">${desc}</p>` : h`<span class="text-muted">—</span>`}</td>
            <td class="px-4 py-3">${
              images.length
                ? h`<ul class="flex gap-1.5">${images.slice(0, 3).map(
                    (url, j) => h`<li><a href="${url}" target="_blank" rel="noreferrer noopener" class="block rounded-tile">${thumb(url, `${g.name} – ảnh ${j + 1}`, 'size-12 rounded-tile ring-1 ring-edge')}</a></li>`,
                  )}${images.length > 3 && h`<li class="grid size-12 place-items-center rounded-tile bg-subtle text-xs text-muted">+${images.length - 3}</li>`}</ul>`
                : h`<span class="text-muted">—</span>`
            }</td>
            <td class="px-4 py-3 whitespace-nowrap text-muted"><time datetime="${g.last_at}">${formatDateTime(g.last_at)}</time></td>
            <td class="px-4 py-3">
              <div class="flex flex-col items-stretch gap-1.5">
                <button type="button" class="${btn('danger-ghost', 'sm')}" data-dismiss="${i}">${icon(X)}Bỏ qua</button>
                <a href="/foods/new.html?suggestion=${encodeURIComponent(g.key)}" class="${btn('primary', 'sm')}">${icon(Plus)}Thêm món</a>
              </div>
            </td>
          </tr>`
        })}</tbody>
      </table>
    </div>`,
  )
  list.querySelectorAll('[data-people]').forEach((b) => b.addEventListener('click', () => showRequests(groups[Number(b.dataset.people)])))
  list.querySelectorAll('[data-dismiss]').forEach((b) => {
    const g = groups[Number(b.dataset.dismiss)]
    b.addEventListener('click', () =>
      confirmDialog({
        title: 'Bỏ qua đề xuất này?',
        confirmLabel: 'Bỏ qua',
        body: `${g.count} đề xuất “${g.name}” sẽ bị xoá và không thành món.`,
        onConfirm: async () => {
          await api(`/admin/food-suggestions/${encodeURIComponent(g.key)}`, { method: 'DELETE' })
          toast(`Đã bỏ qua “${g.name}”`)
          load()
        },
      }),
    )
  })
}

/** Từng đề xuất trong 1 hàng: ai gửi, tên đã gõ, mô tả, ảnh */
function showRequests(g) {
  const m = openModal({
    title: g.name,
    description: `${g.count} người đề xuất món này`,
    body: h`<ul class="divide-y divide-line pb-3">${g.items.map(
      (s, i) => h`<li class="space-y-1.5 py-3 first:pt-0">
        <div class="flex flex-wrap items-center justify-between gap-2 text-sm"><span data-author="${i}"></span><time class="text-xs text-muted" datetime="${s.created_at}">${formatDateTime(s.created_at)}</time></div>
        <p class="text-sm text-fg">Gõ: “${s.name}”</p>
        ${s.description && h`<p class="text-sm whitespace-pre-line text-muted">${s.description}</p>`}
        ${s.images.length > 0 && h`<ul class="flex flex-wrap gap-2">${s.images.map(
          (url, j) => h`<li><a href="${url}" target="_blank" rel="noreferrer noopener" class="block rounded-tile">${thumb(url, `Ảnh ${j + 1}`, 'size-20 rounded-tile ring-1 ring-edge')}</a></li>`,
        )}</ul>`}
      </li>`,
    )}</ul>`,
  })
  m.body.querySelectorAll('[data-author]').forEach((el) => el.replaceWith(reviewAuthor(g.items[Number(el.dataset.author)].user_id)))
}

load()
