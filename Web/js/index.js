import { ChevronRight, Cpu, EyeOff, KeyRound, Lightbulb, MapPinPlus, Soup, Store, TrendingDown, UtensilsCrossed } from 'lucide'
import { adminClaims, api, errorMessage } from './shared/api.js'
import { checkHealth, initAdmin } from './shared/layout.js'
import { badge, formatTime, h, icon, parsePositiveInt, render, showFieldErrors } from './shared/ui.js'

const { me } = initAdmin('home')

const today = new Intl.DateTimeFormat('vi-VN', { weekday: 'long', day: 'numeric', month: 'long' })
const greeting = (hour) => (hour < 11 ? 'Chào buổi sáng' : hour < 14 ? 'Chào buổi trưa' : hour < 18 ? 'Chào buổi chiều' : 'Chào buổi tối')

render('#today', today.format(new Date()).replace(/^./, (c) => c.toUpperCase()))
me.then((p) => render('#greeting', h`${greeting(new Date().getHours())}, <span class="wrap-anywhere text-primary">${p.username}</span>`)).catch(() => {})

// ---------- máy chủ ----------
const recheck = document.getElementById('server-recheck')
async function loadServer() {
  recheck.disabled = true
  recheck.textContent = 'Đang kiểm tra…'
  try {
    const r = await checkHealth()
    const up = r.status === 'ok'
    render('#server-value', h`<span class="flex items-center gap-2.5"><span class="size-2.5 rounded-full ${up ? 'bg-success' : 'bg-danger'}" aria-hidden="true"></span><span class="${up ? '' : 'text-danger'}">${up ? 'Ổn định' : 'Mất kết nối'}</span></span>`)
    render('#server-sub', `${r.latencyMs} ms · ${formatTime(r.at)}`)
  } catch (err) {
    render('#server-value', h`<span class="flex items-center gap-2.5"><span class="size-2.5 rounded-full bg-danger" aria-hidden="true"></span><span class="text-danger">Mất kết nối</span></span>`)
    render('#server-sub', h`${errorMessage(err)}`)
  }
  recheck.disabled = false
  recheck.textContent = 'Kiểm tra lại'
}
recheck.addEventListener('click', loadServer)
loadServer()

// ---------- phiên đăng nhập ----------
function drawSession() {
  const exp = adminClaims()?.exp * 1000
  const minutesLeft = exp ? Math.max(0, Math.round((exp - Date.now()) / 60_000)) : null
  render('#session-value', minutesLeft === null ? '—' : minutesLeft > 0 ? `${minutesLeft} phút` : 'Chờ gia hạn')
  render('#session-sub', 'Tự gia hạn khi cần')
}
drawSession()
setInterval(drawSession, 30_000)

// ---------- số quán / món: chỉ cần total nên lấy trang 1 với size 1 ----------
for (const [path, key, unit] of [['/stores', 'stores', 'quán'], ['/foods', 'foods', 'món']]) {
  api(path, { query: { page: 1, size: 1 }, auth: false }).then(
    (r) => render(`#${key}-value`, `${r.total} ${unit}`),
    (err) => {
      render(`#${key}-value`, '—')
      render(`#${key}-sub`, h`<span class="text-danger">${errorMessage(err)}</span>`)
    },
  )
}

// 1 dòng bấm được: biểu tượng, tiêu đề + mô tả, [phần bên phải], mũi tên
const row = (a, side = '') => h`<li><a href="${a.href}" class="group flex items-center gap-2.5 rounded-tile px-3 py-2.5 sm:gap-4 transition-colors duration-200 hover:bg-subtle/70">
  <span class="grid size-9 shrink-0 place-items-center rounded-full bg-primary-soft text-primary transition-transform duration-200 ease-soft group-hover:scale-105 motion-reduce:transform-none">${icon(a.icon, 'size-5')}</span>
  <span class="min-w-0 flex-1"><span class="block font-display text-base font-bold text-fg">${a.title}</span><span class="block text-[13px] leading-relaxed text-muted" data-text>${a.text}</span></span>
  ${side}
  ${icon(ChevronRight, 'size-4 shrink-0 text-muted transition-transform duration-200 ease-soft group-hover:translate-x-0.5 motion-reduce:transform-none')}
</a></li>`

// ---------- việc cần xử lý: đếm bằng các API admin có sẵn, bấm vào mở trang xử lý ----------
const ONLINE_MS = 90_000 // như trang Trạng thái: máy gửi heartbeat 60 giây / lần
const TODO = [
  // yêu cầu nhận quán / quán đề xuất: duyệt hay từ chối đều xoá khỏi danh sách, nên còn trong danh sách là đang chờ
  { href: '/stores/#claims', icon: KeyRound, title: 'Yêu cầu nhận quán',
    count: () => api('/admin/store-claims').then((r) => r.length) },
  { href: '/stores/#suggestions', icon: MapPinPlus, title: 'Quán đề xuất',
    count: () => api('/admin/store-suggestions').then((r) => r.length) },
  { href: '/suggestions/', icon: Lightbulb, title: 'Món đề xuất',
    count: () => api('/admin/food-suggestions').then((r) => r.length) },
  { href: '/stores/?low=1', icon: TrendingDown, title: 'Quán điểm thấp', text: 'Từ 10 đánh giá, dưới 3.5 điểm: ẩn hay giữ lại',
    count: () => api('/admin/stores', { query: { low_rated: true, page: 1, size: 1 } }).then((r) => r.total) },
  { href: '/stores/?hidden=1', icon: EyeOff, title: 'Quán bị ẩn',
    count: () => api('/admin/stores', { query: { hidden: true, page: 1, size: 1 } }).then((r) => r.total) },
  // ponytail: 1 trang tối đa 30 máy (giới hạn của API), như trang Trạng thái; nhiều máy hơn thì thêm phân trang
  { href: '/status/', icon: Cpu, title: 'Máy quét mất kết nối', text: 'Không có tín hiệu trong 90 giây',
    count: () => api('/admin/devices', { query: { size: 30 } }).then(
      (r) => r.items.filter((d) => !d.last_seen_at || Date.now() - new Date(d.last_seen_at).getTime() >= ONLINE_MS).length) },
]
render('#todo', TODO.map((t, i) => row(t, h`<span class="shrink-0" data-count="${i}"><span class="skeleton block h-6 w-10"></span></span>`)))
TODO.forEach((t, i) => {
  const slot = document.querySelector(`[data-count="${i}"]`)
  t.count().then(
    (n) =>
      render(slot, h`<span class="grid h-9 min-w-9 place-items-center rounded-full px-2.5 font-display text-lg font-extrabold tabular ${n ? 'border-2 border-ink bg-turmeric text-ink' : 'bg-subtle text-muted'}">${String(n)}</span>`),
    (err) => {
      render(slot, badge('Lỗi', 'danger'))
      render(slot.closest('a').querySelector('[data-text]'), h`<span class="text-danger">${errorMessage(err)}</span>`)
    },
  )
})

// ---------- việc thường làm ----------
const ACTIONS = [
  { href: '/foods/new.html', icon: Soup, title: 'Thêm món ăn' },
  { href: '/stores/new.html', icon: Store, title: 'Thêm quán ăn' },
  { href: '/stores/', icon: UtensilsCrossed, title: 'Sửa menu của quán' },
]
render('#actions', ACTIONS.map((a) => row(a)))

// ---------- mở nhanh theo ID ----------
document.querySelectorAll('form[data-quick]').forEach((form) => {
  form.addEventListener('submit', (e) => {
    e.preventDefault()
    const id = parsePositiveInt(form.elements.id.value)
    if (showFieldErrors(form, { id: id ? null : 'Nhập ID là số nguyên dương' })) location.href = `${form.dataset.quick}?id=${id}`
  })
  form.addEventListener('input', () => showFieldErrors(form, {}))
})
