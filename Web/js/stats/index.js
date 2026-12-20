// Thống kê (N9): GET /admin/stats/scans?from=&to= -> ô số + 3 biểu đồ (Chart.js) + bảng; nút tải zip dữ liệu phản hồi
// (GET /admin/feedback/export) để người dùng train lại model. Mỗi biểu đồ 1 chuỗi số, 1 màu SAN, có bảng số kèm theo.
import { BarController, BarElement, CategoryScale, Chart, LinearScale, Tooltip } from 'chart.js'
import { api, apiBlob, errorMessage } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { alertBox, emptyState, h, loadingBlock, render, setBusy, showError, toast } from '../shared/ui.js'

Chart.register(BarController, BarElement, CategoryScale, LinearScale, Tooltip)
Chart.defaults.font.family = "'Roboto Condensed', ui-sans-serif, system-ui, sans-serif"
Chart.defaults.color = '#141a1b'

initAdmin('stats')

const MOSS = '#3f6150'
const MOSS_LIGHT = 'rgba(63, 97, 80, 0.38)' // cùng hue, nhạt hơn: khoảng dưới ngưỡng ("Chưa rõ")
const GRID = 'rgba(20, 26, 27, 0.10)'
const form = document.getElementById('range')
const out = document.getElementById('stats')
const charts = []
const pct = (v) => `${Math.round(v * 1000) / 10}%`
const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const dmy = (s) => s.split('-').reverse().join('/') // "2026-11-25" -> "25/11/2026"

// khoảng ngày giữ trên URL; mặc định 30 ngày gần nhất
const params = new URLSearchParams(location.search)
const today = new Date()
form.elements.to.value = params.get('to') ?? iso(today)
form.elements.from.value = params.get('from') ?? iso(new Date(today.getFullYear(), today.getMonth(), today.getDate() - 29))
const range = () => ({ from: form.elements.from.value, to: form.elements.to.value })

function validateRange() {
  const { from, to } = range()
  form.elements.to.setCustomValidity(from && to && from > to ? 'Ngày kết thúc phải từ ngày bắt đầu trở đi.' : '')
}
form.addEventListener('input', validateRange)
validateRange()

form.addEventListener('submit', (e) => {
  e.preventDefault()
  validateRange()
  if (!form.reportValidity()) return
  history.replaceState(null, '', `?${new URLSearchParams(range())}`)
  load()
})

form.querySelector('[data-export]').addEventListener('click', async (e) => {
  validateRange()
  if (!form.reportValidity()) return
  const button = e.currentTarget
  setBusy(button, true)
  try {
    const blob = await apiBlob('/admin/feedback/export', { query: { ...range(), max_confidence: form.elements.max_confidence.value } })
    const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: `phan-hoi-ai_${range().from}_${range().to}.zip` })
    a.click()
    URL.revokeObjectURL(a.href)
    toast('Đã tải dữ liệu phản hồi')
  } catch (err) {
    toast(errorMessage(err), 'danger')
  }
  setBusy(button, false)
})

const tile = (label, value, sub = '') => h`
  <div class="card p-4 sm:p-5">
    <p class="text-sm text-muted">${label}</p>
    <p class="mt-1 font-display text-3xl font-bold tabular text-fg">${value}</p>
    ${sub && h`<p class="mt-1 text-xs text-muted">${sub}</p>`}
  </div>`

const section = (title, desc, key, more = 'Xem bảng số') => h`
  <section class="card p-5 sm:p-6">
    <h2 class="text-[1.375rem] leading-tight text-fg">${title}</h2>
    ${desc && h`<p class="mt-1 text-sm text-muted">${desc}</p>`}
    <div class="relative mt-4 h-64"><canvas data-chart="${key}" role="img" aria-label="${title}"></canvas></div>
    <details class="mt-3 text-sm"><summary class="cursor-pointer text-muted">${more}</summary><div data-table="${key}"></div></details>
  </section>`

const table = (rows, head) => h`<div class="overflow-x-auto"><table class="mt-2 w-full text-left tabular">
  <thead><tr>${head.map((c) => h`<th class="border-b border-line py-1.5 pr-4 font-semibold">${c}</th>`)}</tr></thead>
  <tbody>${rows.map((r) => h`<tr>${r.map((c) => h`<td class="border-b border-line py-1.5 pr-4">${c}</td>`)}</tr>`)}</tbody></table></div>`

// Lịch từng tháng trong khoảng (tuần bắt đầu thứ Hai): số ngày nhỏ góc trên trái, số lượt ở giữa ô; ngày ngoài khoảng để mờ
function calendar(byDay, from, to) {
  const count = new Map(byDay.map((d) => [d.date, d.count]))
  const months = []
  const [fy, fm] = from.split('-').map(Number)
  const [ty, tm] = to.split('-').map(Number)
  for (let d = new Date(fy, fm - 1, 1); d <= new Date(ty, tm - 1, 1); d.setMonth(d.getMonth() + 1)) {
    const y = d.getFullYear()
    const m = d.getMonth()
    const cells = [...Array((d.getDay() + 6) % 7).fill(0), ...Array.from({ length: new Date(y, m + 1, 0).getDate() }, (_, i) => i + 1)]
    while (cells.length % 7) cells.push(0)
    const cell = (n) => {
      if (!n) return h`<td class="h-14 border border-line"></td>`
      const c = count.get(iso(new Date(y, m, n)))
      return h`<td class="relative h-14 border border-line text-center ${c ? 'bg-primary-soft' : ''}">
        <span class="absolute left-1.5 top-1 text-[11px] leading-none ${c == null ? 'text-muted/50' : 'text-muted'}">${n}</span>
        ${c != null && h`<span class="inline-block pt-2.5 font-display text-lg ${c ? 'font-bold text-fg' : 'text-muted'}">${c}<span class="sr-only"> lượt</span></span>`}
      </td>`
    }
    months.push(h`<table class="w-full table-fixed border-collapse tabular">
      <caption class="mb-2 text-left font-display font-semibold text-fg">Tháng ${m + 1}/${y}</caption>
      <thead><tr>${['T2', 'T3', 'T4', 'T5', 'T6', 'T7', 'CN'].map((w) => h`<th class="pb-1 text-xs font-semibold text-muted">${w}</th>`)}</tr></thead>
      <tbody>${Array.from({ length: cells.length / 7 }, (_, i) => h`<tr>${cells.slice(i * 7, i * 7 + 7).map(cell)}</tr>`)}</tbody></table>`)
  }
  return h`<div class="mt-3 grid gap-6 md:grid-cols-2">${months}</div>`
}

// Bảng theo món: bấm tiêu đề cột để sắp xếp (bấm lại đổi chiều), ô trống (null) luôn xuống cuối
const FOOD_COLS = [
  ['name', 'Món'],
  ['scans', 'Lượt quét'],
  ['predicted', 'AI đoán'],
  ['mean_confidence', 'Độ tin cậy TB'],
  ['unsure', 'Chưa rõ'],
  ['confirmed', 'Đã xác nhận'],
  ['wrong', 'Báo sai'],
  ['wrong_rate', 'Tỉ lệ báo sai'],
  ['missed', 'AI đoán nhầm'],
]
function foodTable(el, foods, key = 'scans', desc = true, focus = false) {
  const dir = desc ? -1 : 1
  const sorted = [...foods].sort(
    (a, b) => (a[key] == null) - (b[key] == null) || (key === 'name' ? a.name.localeCompare(b.name, 'vi') : a[key] - b[key]) * dir || b.scans - a.scans,
  )
  const cell = (f, k) => (k === 'wrong_rate' ? (f.wrong_rate == null ? '—' : pct(f.wrong_rate)) : k === 'mean_confidence' ? (f.predicted ? f.mean_confidence.toFixed(2) : '—') : f[k])
  render(
    el,
    h`<div class="mt-4 overflow-x-auto"><table class="w-full min-w-[46rem] text-sm tabular">
      <thead><tr>${FOOD_COLS.map(([k, label]) => h`<th aria-sort="${k === key ? (desc ? 'descending' : 'ascending') : 'none'}" class="border-b border-line-strong py-2 pr-3 font-semibold ${k === 'name' ? 'text-left' : 'text-right'}">
        <button type="button" data-sort="${k}" class="cursor-pointer whitespace-nowrap hover:text-primary ${k === key ? 'text-fg' : 'text-muted'}">${label}${k === key ? (desc ? ' ↓' : ' ↑') : ''}</button></th>`)}</tr></thead>
      <tbody>${sorted.map((f) => h`<tr>${FOOD_COLS.map(([k]) => h`<td class="border-b border-line py-2 pr-3 ${k === 'name' ? 'text-left font-semibold text-fg' : 'text-right'}">${cell(f, k)}</td>`)}</tr>`)}</tbody></table></div>`,
  )
  el.querySelectorAll('[data-sort]').forEach((b) =>
    b.addEventListener('click', () => foodTable(el, foods, b.dataset.sort, b.dataset.sort === key ? !desc : b.dataset.sort !== 'name', true)),
  )
  if (focus) el.querySelector(`[data-sort="${key}"]`).focus()
}

function bar(key, labels, data, { colors = MOSS, horizontal = false, unit = 'lượt' } = {}) {
  const canvas = out.querySelector(`[data-chart="${key}"]`)
  charts.push(
    new Chart(canvas, {
      type: 'bar',
      data: { labels, datasets: [{ data, backgroundColor: colors, borderRadius: 4, borderSkipped: 'start', maxBarThickness: 36 }] },
      options: {
        indexAxis: horizontal ? 'y' : 'x',
        maintainAspectRatio: false,
        animation: false,
        plugins: { legend: { display: false }, tooltip: { callbacks: { label: (c) => `${c.formattedValue} ${unit}` } } },
        scales: {
          [horizontal ? 'x' : 'y']: { beginAtZero: true, ticks: { precision: 0 }, grid: { color: GRID }, border: { display: false } },
          [horizontal ? 'y' : 'x']: { grid: { display: false } },
        },
      },
    }),
  )
}

let loadId = 0
async function load() {
  const id = ++loadId
  charts.splice(0).forEach((c) => c.destroy())
  render(out, loadingBlock('Đang tính số liệu…'))
  let st
  try {
    st = await api('/admin/stats/scans', { query: range() })
  } catch (err) {
    if (id === loadId) showError(out, err, load)
    return
  }
  if (id !== loadId) return
  if (!st.total) return render(out, h`<section class="card">${emptyState({ art: 'bowl', title: 'Chưa có lượt quét nào', description: 'Chọn khoảng ngày khác.' })}</section>`)

  const sources = Object.entries(st.by_source).sort((a, b) => b[1] - a[1])
  render(
    out,
    h`<div class="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        ${tile('Tổng lượt quét', st.total, sources.map(([s, n]) => `${s} ${n}`).join(' · '))}
        ${tile('Nhận diện được', pct(st.recognized_rate), `${st.recognized} lượt · ${st.not_recognized} "Chưa rõ" (ngưỡng ${st.threshold})`)}
        ${st.catalog_mismatches > 0 ? alertBox(`${st.catalog_mismatches} lượt có nhãn AI chưa khớp danh mục. Kiểm tra cột Label của món và model đang dùng; các lượt thiếu hạng 1 được tính là “Chưa rõ”.`, 'warning') : ''}
        ${tile('Báo sai món', st.correction_rate == null ? '—' : pct(st.correction_rate), `${st.corrections.reduce((n, c) => n + c.count, 0)} / ${st.confirmed} lượt đã xác nhận`)}
        ${tile('Bấm Quét → chốt món', st.duration ? `${st.duration.median_s} s` : '—', st.duration ? `trung vị · trung bình ${st.duration.mean_s} s · ${st.duration.count} lượt` : 'chưa có lượt nào ghi lúc bấm Quét')}
      </div>
      <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <div class="min-w-0 lg:col-span-2">${section('Lượt quét theo ngày', `${dmy(st.from)} → ${dmy(st.to)}`, 'day', 'Xem lịch theo ngày')}</div>
        ${section('Độ tin cậy của món hạng 1', `Cột nhạt: dưới ngưỡng ${st.threshold}, app hiện "Chưa rõ"`, 'conf')}
        ${section('Top 10 món', 'Món đã xác nhận; chưa xác nhận thì món hạng 1 khi nhận diện được', 'top')}
      </div>
      <section class="card mt-6 p-5 sm:p-6">
        <h2 class="text-[1.375rem] leading-tight text-fg">Theo từng món</h2>
        <details class="mt-1 text-sm text-muted">
          <summary class="cursor-pointer">Cách đọc các chỉ số</summary>
          <p class="mt-2">“AI đoán” tính các lượt món đứng đầu. Lượt dưới ngưỡng ${st.threshold} được tính là “Chưa rõ”.
          Tỉ lệ báo sai là số lượt báo sai chia cho số lượt đã xác nhận khi AI đoán món này.
          “AI đoán nhầm” đếm lượt người dùng chọn món này khi AI đoán món khác.</p>
        </details>
        ${st.by_food.length ? h`<div data-foods></div>` : h`<p class="mt-3 text-sm text-muted">Chưa có món nào trong khoảng này.</p>`}
      </section>
      <section class="card mt-6 p-5 sm:p-6">
        <h2 class="text-[1.375rem] leading-tight text-fg">Cặp báo sai món</h2>
        ${st.corrections.length
          ? table(st.corrections.map((c) => [c.predicted.name, c.actual.name, c.count]), ['AI đoán', 'Người dùng chọn', 'Số lần'])
          : h`<p class="mt-3 text-sm text-muted">Chưa có lần báo sai nào trong khoảng này.</p>`}
      </section>`,
  )
  const confLabels = st.confidence_histogram.map((b) => `${b.from.toFixed(1)}–${b.to.toFixed(1)}`)
  bar('day', st.by_day.map((d) => d.date.slice(5).split('-').reverse().join('/')), st.by_day.map((d) => d.count))
  bar('conf', confLabels, st.confidence_histogram.map((b) => b.count), { colors: st.confidence_histogram.map((b) => (b.to <= st.threshold + 1e-9 ? MOSS_LIGHT : MOSS)) })
  bar('top', st.top_foods.map((f) => f.name), st.top_foods.map((f) => f.count), { horizontal: true })
  render(out.querySelector('[data-table="day"]'), calendar(st.by_day, st.from, st.to))
  render(out.querySelector('[data-table="conf"]'), table(st.confidence_histogram.map((b, i) => [confLabels[i], b.count]), ['Độ tin cậy', 'Lượt']))
  if (st.by_food.length) foodTable(out.querySelector('[data-foods]'), st.by_food)
  render(out.querySelector('[data-table="top"]'), table(st.top_foods.map((f) => [f.name, f.count]), ['Món', 'Lượt']))
}

load()
