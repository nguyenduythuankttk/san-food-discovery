// Phần "Thông số kỹ thuật cụ thể" của báo cáo (report.js): mọi số đo, biểu đồ (Chart.js) kèm bảng số, cách tính và giới hạn.
// Dạng JSON của report: docs/huong-dan-noi-endpoint-retrain.txt mục 1.
import { BarController, BarElement, CategoryScale, Chart, LineController, LineElement, LinearScale, PointElement, Tooltip } from 'chart.js'
import { formatDateTime, h, render } from '../shared/ui.js'
import { confused, digitsFor, duration, learnParams, num, pValue, percent } from './report-data.js'
import { MODEL_SOURCE } from './shared.js'

Chart.register(BarController, BarElement, CategoryScale, LineController, LineElement, LinearScale, PointElement, Tooltip)
Chart.defaults.font.family = "'Roboto Condensed', ui-sans-serif, system-ui, sans-serif"
Chart.defaults.color = '#141a1b'

const INK = '#141a1b'
const MOSS = '#3f6150'
const MOSS_LIGHT = 'rgba(63, 97, 80, 0.38)'
const TURMERIC = '#dc9c2b'
const PAPER = '#f3eee0'
const GRID = 'rgba(20, 26, 27, 0.10)'

const card = (title, desc, body) => h`<section class="card min-w-0 px-5 py-6 sm:px-6">
  <h3 class="text-[1.375rem] leading-tight text-fg">${title}</h3>
  ${desc && h`<p class="mt-1 max-w-3xl text-sm leading-relaxed text-muted">${desc}</p>`}
  <div class="mt-4 min-w-0">${body}</div>
</section>`

/** Bảng số: cột đầu là tên hàng, các cột sau canh phải */
const table = (head, rows, caption, cls = '') => h`<div class="overflow-x-auto" tabindex="0" role="region" aria-label="${caption}"><table class="w-full text-sm tabular ${cls}">
  <thead><tr>${head.map((c, i) => h`<th scope="col" class="border-b border-line-strong py-2 pr-4 align-bottom font-semibold ${i ? 'text-right' : 'sticky left-0 bg-surface text-left'}">${c}</th>`)}</tr></thead>
  <tbody>${rows.map((r) => h`<tr>${r.map((c, i) => (i ? h`<td class="border-b border-line py-2 pr-4 text-right align-top whitespace-nowrap">${c}</td>` : h`<th scope="row" class="sticky left-0 border-b border-line bg-surface py-2 pr-4 text-left align-top font-medium">${c}</th>`))}</tr>`)}</tbody></table></div>`

const SHAPES = { line: 'w-5 border-t-[3px]', dash: 'w-5 border-t-[3px] border-dashed', bar: 'rounded-[3px] border-[6px]' }
const chartBox = (key, label, legend, tableHtml) => h`
  ${legend && h`<ul class="mb-2 flex flex-wrap gap-x-5 gap-y-1 text-sm">${legend.map(([color, text, shape]) => h`<li class="flex items-center gap-2"><span class="${SHAPES[shape ?? 'line']}" style="border-color:${color}" aria-hidden="true"></span>${text}</li>`)}</ul>`}
  <div class="relative h-64"><canvas data-chart="${key}" role="img" aria-label="${label}"></canvas></div>
  <details class="mt-3 text-sm"><summary class="cursor-pointer py-2 text-muted">Xem bảng số</summary>${tableHtml}</details>`

// ================= cấu hình lượt train =================

const setup = (r) => {
  const { training: t, model: m, original_test: o } = r
  const rows = [
    ['Phiên bản', `v${r.version}${r.parent ? `, học tiếp từ v${r.parent}` : ''}`],
    ['Nguồn', `${MODEL_SOURCE[r.source] ?? r.source}${r.job_id ? `, lượt #${r.job_id}` : ''}`],
    ['Tạo lúc', formatDateTime(r.created_at)],
    ['Phần được học', { head: 'Chỉ lớp cuối, trên đặc trưng đã trích sẵn', full: 'Toàn bộ mạng' }[r.mode]],
    ['Mạng', `${m.name ?? '-'}${m.params_m ? `, ${num(m.params_m, 2)} triệu tham số` : ''}`],
    ['Ảnh đưa vào mạng', m.input && `${m.input} × ${m.input} điểm ảnh, 3 kênh màu`],
    ['Lớp cuối', `${num(m.head_params)} tham số, ${m.classes} lớp`],
    ['Tệp phần thân mạng', `${num(m.size_mb, 1)} MB, mã ${m.backbone}`],
    ['Ảnh học / kiểm tra / để dành', `${num(r.images.train)} / ${num(r.images.val)} / ${num(r.images.test)}`],
    ['Số vòng học', t.epochs != null && `${t.epochs}${t.best_epoch != null ? `, lấy vòng ${t.best_epoch}` : ''}`],
    ['Thời gian học', t.seconds != null && (t.seconds < 90 ? `${num(t.seconds, 2)} giây` : duration(t.seconds))],
    ['Máy học', t.machine],
    ['Nhận 1 ảnh', r.ms_per_image != null && `${num(r.ms_per_image, 1)} ms, máy chủ AI đo lúc mở báo cáo`],
    ['Ngưỡng nói tên món', `${percent(r.threshold, 0)}${r.threshold_before != null ? ` (v${r.parent}: ${percent(r.threshold_before, 0)})` : ''}`],
    ...learnParams(t.params),
    ['Model gốc trên tập test 30VNFoods', o && `top-1 ${percent(o.top1, 2)}, top-5 ${percent(o.top5, 2)}`],
    ['Bộ ảnh gốc', o?.data],
  ].filter(([, v]) => v)
  return h`<dl class="grid gap-x-10 text-sm sm:grid-cols-2">${rows.map(([k, v]) => h`<div class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-4 border-b border-line py-2"><dt class="text-muted">${k}</dt><dd class="min-w-0 font-medium break-words">${v}</dd></div>`)}</dl>`
}

// ================= số đo theo bộ ảnh =================

const SETS = {
  all: 'Tất cả ảnh kiểm tra',
  known: 'Món cả hai bản biết',
  base: '30 món gốc (val)',
  base_extra: 'Ảnh thêm của món gốc',
  added_val: 'Món đã thêm (val)',
  added_test: 'Món đã thêm (để dành)',
}
const outcomeRate = (key) => (s) => (s.outcome.n ? percent(s.outcome[key] / s.outcome.n) : '-')
const METRICS = [
  ['Số ảnh đúng', (s) => num(s.right)],
  ['Top-1 (accuracy)', (s) => percent(s.top1, 2)],
  ['Khoảng 95% của top-1', (s) => `${num(s.ci[0] * 100, 1)} đến ${percent(s.ci[1])}`],
  ['Top-5', (s) => percent(s.top5, 2)],
  ['Precision (macro)', (s) => num(s.precision, 4)],
  ['Recall (macro)', (s) => num(s.recall, 4)],
  ['F1 (macro)', (s) => num(s.f1, 4)],
  ['F1 (theo số ảnh)', (s) => num(s.f1_weighted, 4)],
  ['Log loss', (s) => num(s.log_loss, 4)],
  ['ECE', (s) => num(s.ece, 4)],
  ['Độ chắc trung bình', (s) => num(s.confidence, 4)],
  ['Giữ lại ở ngưỡng', (s) => percent(s.coverage, 2)],
  ['Đúng trong phần giữ lại', (s) => percent(s.acc_kept, 2)],
  ['Ảnh món ăn: đúng tên', outcomeRate('right')],
  ['Ảnh món ăn: “Chưa rõ”', outcomeRate('unsure')],
  ['Ảnh món ăn: sai tên', outcomeRate('wrong')],
]
const metrics = (r) =>
  table(
    ['Số đo', ...r.sets.map((s) => h`${SETS[s.id] ?? s.id}<span class="block font-normal text-muted">${num(s.n)} ảnh</span>`)],
    METRICS.map(([label, value]) => [label, ...r.sets.map((s) => h`<strong class="font-semibold">${value(s.now)}</strong>${s.before && h`<span class="block text-xs text-muted">v${r.parent}: ${value(s.before)}</span>`}`)]),
    'Số đo theo bộ ảnh',
    'min-w-[44rem]',
  )

const mcnemar = (r) => {
  const c = r.changes
  return table(
    ['Trên cùng ảnh', 'Số ảnh'],
    [
      ['Ảnh của các món cả hai bản đều biết', num(c.n)],
      [`v${r.parent} sai, v${r.version} đúng`, num(c.fixed)],
      [`v${r.parent} đúng, v${r.version} sai`, num(c.broken)],
      ['p (McNemar chính xác, hai phía)', pValue(c.p)],
    ],
    'So hai phiên bản trên cùng ảnh',
    'max-w-xl',
  )
}

// ================= từng món =================

const COLS = [
  ['name', 'Món', (c) => c.name],
  ['n', 'Ảnh kiểm tra', (c) => num(c.n)],
  ['right', 'Đúng', (c) => num(c.right)],
  ['recall', 'Recall', (c) => percent(c.recall)],
  ['ci', 'Khoảng 95%', (c) => (c.ci ? `${num(c.ci[0] * 100)} đến ${percent(c.ci[1], 0)}` : '-')],
  ['precision', 'Precision', (c) => percent(c.precision)],
  ['f1', 'F1', (c) => num(c.f1, 3)],
  ['predicted', 'AI đoán món này', (c) => num(c.predicted)],
  ['confidence', 'Độ chắc TB', (c) => num(c.confidence, 3)],
  ['unsure', 'Chưa rõ', (c) => num(c.unsure)],
  ['wrong_sure', 'Sai mà vẫn chắc', (c) => num(c.wrong_sure)],
  ['right_before', 'Bản trước đúng', (c) => num(c.right_before)],
  ['fixed', 'Sai thành đúng', (c) => num(c.fixed)],
  ['broken', 'Đúng thành sai', (c) => num(c.broken)],
  ['train', 'Ảnh học', (c) => num(c.train)],
]
const KIND = { new: 'mới học', kept: 'đã thêm' }

/** Bấm tiêu đề cột để sắp xếp, bấm lại đổi chiều; ô trống luôn xuống cuối */
function classTable(el, list, key = 'recall', desc = false, focus = false) {
  const value = (c) => (key === 'ci' ? c.ci?.[0] : c[key])
  const sorted = [...list].sort((a, b) => {
    const [x, y] = [value(a), value(b)]
    return (x == null) - (y == null) || (key === 'name' ? a.name.localeCompare(b.name, 'vi') : x - y) * (desc ? -1 : 1) || b.n - a.n
  })
  const left = el.querySelector('[role=region]')?.scrollLeft ?? 0
  render(
    el,
    h`<div class="relative -mx-5 overflow-x-auto px-5 sm:-mx-6 sm:px-6" tabindex="0" role="region" aria-label="Số đo từng món"><table class="w-full min-w-[74rem] text-sm tabular">
      <thead><tr>${COLS.map(([k, label]) => h`<th scope="col" aria-sort="${k === key ? (desc ? 'descending' : 'ascending') : 'none'}" class="border-b border-line-strong align-bottom font-semibold ${k === 'name' ? 'sticky left-0 z-10 bg-surface pr-4 text-left' : 'pl-4 text-right'}">
        <button type="button" data-sort="${k}" class="min-h-11 hover:text-primary ${k === 'name' ? 'text-left' : 'text-right'} ${k === key ? 'text-fg underline underline-offset-4' : 'text-muted'}">${label}${k === key && (desc ? '\u00a0↓' : '\u00a0↑')}</button></th>`)}</tr></thead>
      <tbody>${sorted.map(
        (c) => h`<tr>${COLS.map(([k, , show]) =>
          k === 'name'
            ? h`<th scope="row" class="sticky left-0 z-10 max-w-40 border-b border-line bg-surface py-2 pr-4 text-left font-semibold break-words">${c.name}${(c.not_dish || KIND[c.kind]) && h`<span class="block text-xs font-normal text-muted">${c.not_dish ? 'không phải món ăn' : KIND[c.kind]}</span>`}</th>`
            : h`<td class="border-b border-line py-2 pl-4 text-right whitespace-nowrap">${show(c)}</td>`,
        )}</tr>`,
      )}</tbody></table></div>`,
  )
  el.querySelector('[role=region]').scrollLeft = left
  el.querySelectorAll('[data-sort]').forEach((b) =>
    b.addEventListener('click', () => classTable(el, list, b.dataset.sort, b.dataset.sort === key ? !desc : b.dataset.sort !== 'name', true)),
  )
  if (focus) el.querySelector(`[data-sort="${key}"]`).focus({ preventScroll: true })
}

// ================= ma trận nhầm lẫn =================

const FULL_SHADE = 0.15 // ô nhầm từ 15% số ảnh của món là tô đậm nhất
const matrixHint = 'Rê chuột hoặc chạm vào một ô để đọc.'

function matrix(list, confusion) {
  const cells = new Map(confusion.map(([i, j, n]) => [`${i} ${j}`, n]))
  return h`<p class="flex flex-wrap items-center gap-x-5 gap-y-1 text-sm">
      <span class="flex items-center gap-2"><span class="size-3.5 rounded-[3px] bg-moss/65" aria-hidden="true"></span>Đoán đúng</span>
      <span class="flex items-center gap-2"><span class="size-3.5 rounded-[3px] bg-brick/65" aria-hidden="true"></span>Đoán nhầm, đậm nhất từ ${percent(FULL_SHADE, 0)} số ảnh của món</span>
    </p>
    <p class="mt-2 min-h-6 text-sm font-semibold" role="status" data-read>${matrixHint}</p>
    <div class="relative -mx-5 overflow-x-auto px-5 sm:-mx-6 sm:px-6" tabindex="0" role="region" aria-label="Ma trận nhầm lẫn"><table class="border-separate border-spacing-px text-center text-[11px] leading-none tabular" data-matrix>
      <caption class="sr-only">Hàng là món thật, cột là món AI đoán, ô là số ảnh</caption>
      <thead><tr><th scope="col" class="sticky left-0 z-10 bg-surface pr-3 text-left text-xs font-semibold">Món thật</th>${list.map((c, j) => h`<th scope="col" class="h-6 min-w-5.25 font-medium text-muted" title="${c.name}">${j + 1}<span class="sr-only"> ${c.name}</span></th>`)}</tr></thead>
      <tbody>${list.map(
        (c, i) => h`<tr><th scope="row" class="sticky left-0 z-10 max-w-36 truncate bg-surface pr-3 text-left text-xs font-medium"><span class="inline-block w-5 text-right text-muted">${i + 1}</span> ${c.name}</th>${list.map((_, j) => {
          const n = cells.get(`${i} ${j}`)
          if (!n) return h`<td class="h-6 min-w-5.25 bg-subtle"></td>`
          const share = n / c.n
          const shade = i === j ? share * 0.65 : Math.min(share / FULL_SHADE, 1) * 0.5 + 0.15
          return h`<td class="h-6 min-w-5.25 text-ink" data-at="${i} ${j}" style="background:rgb(${i === j ? '63 97 80' : '160 59 49'} / ${shade.toFixed(2)})">${n}</td>`
        })}</tr>`,
      )}</tbody></table></div>`
}

function wireMatrix(el, list) {
  const read = el.querySelector('[data-read]')
  const show = (e) => {
    const at = e.target.closest('[data-at]')?.dataset.at
    if (!at) return
    const [i, j] = at.split(' ').map(Number)
    const n = Number(e.target.closest('[data-at]').textContent)
    const what = i === j ? 'đoán đúng' : `đoán nhầm thành ${list[j].name}`
    read.textContent = `${list[i].name}: ${what} ${n} trên ${list[i].n} ảnh (${percent(n / list[i].n)})`
  }
  for (const type of ['pointerover', 'click']) el.querySelector('[data-matrix]').addEventListener(type, show)
}

// ================= biểu đồ =================

/** Đường dọc nét đứt có ghi chữ, vd ngưỡng đang dùng */
const marker = (x, text) => ({
  id: 'marker',
  afterDatasetsDraw({ ctx, chartArea: a, scales }) {
    const at = scales.x.getPixelForValue(x)
    const right = at < (a.left + a.right) / 2
    ctx.save()
    ctx.strokeStyle = INK
    ctx.lineWidth = 1.5
    ctx.setLineDash([5, 4])
    ctx.beginPath()
    ctx.moveTo(at, a.top)
    ctx.lineTo(at, a.bottom)
    ctx.stroke()
    ctx.fillStyle = INK
    ctx.font = "600 12px 'Roboto Condensed', sans-serif"
    ctx.textAlign = right ? 'left' : 'right'
    ctx.fillText(text, at + (right ? 6 : -6), a.bottom - 8)
    ctx.restore()
  },
})

const line = (label, data, color, over = {}) => ({ type: 'line', label, data, borderColor: color, backgroundColor: color, borderWidth: 2, pointRadius: 0, pointHoverRadius: 5, pointHoverBorderColor: PAPER, pointHoverBorderWidth: 2, tension: 0, ...over })
const step = (ticks) => (ticks.length > 1 ? ticks[1].value - ticks[0].value : 1)
const pctAxis = (over = {}) => ({ ticks: { callback: (v, _i, ticks) => percent(v, digitsFor(step(ticks) * 100)) }, grid: { color: GRID }, border: { display: false }, ...over })

function chart(el, key, { datasets, labels, x, y, plugins = [], format, title }) {
  return new Chart(el.querySelector(`[data-chart="${key}"]`), {
    type: 'line',
    data: { labels, datasets },
    plugins,
    options: {
      maintainAspectRatio: false,
      animation: false,
      interaction: { mode: 'index', intersect: false },
      plugins: { legend: { display: false }, tooltip: { callbacks: { title: (c) => title(c[0]), label: (c) => `${c.dataset.label}: ${format(c.parsed.y)}` } } },
      scales: { x, y },
    },
  })
}

const FEW = 20 // ít ảnh hơn thì phần đúng thật chưa đáng tin: vẽ nhạt
const binLabel = (b) => `${num(b.from * 100)} đến ${percent(b.to, 0)}`

/** Có loss từng vòng thì mới vẽ được đường học; bản học trước khi có báo cáo chỉ còn điểm lúc đầu và lúc dừng */
const hasCurve = (rounds) => rounds.filter(([, loss]) => loss != null).length > 1

function drawCharts(el, r) {
  const t = r.thresholds
  chart(el, 'threshold', {
    datasets: [
      line('Giữ lại', t.map((p) => ({ x: p.t, y: p.coverage })), TURMERIC),
      line('Đúng trong phần giữ lại', t.map((p) => ({ x: p.t, y: p.acc_kept })), MOSS),
    ],
    x: { type: 'linear', min: t[0].t, max: t.at(-1).t, ticks: { stepSize: 0.1, callback: (v) => percent(v, 0) }, grid: { display: false }, title: { display: true, text: 'Ngưỡng' } },
    y: pctAxis({ min: 0, max: 1 }),
    plugins: [marker(r.threshold, `đang dùng ${percent(r.threshold, 0)}`)],
    title: (c) => `Ngưỡng ${percent(c.parsed.x, 0)}`,
    format: (v) => percent(v),
  })
  const bins = r.calibration
  chart(el, 'calibration', {
    labels: bins.map((b) => `${num(b.from * 100)}–${num(b.to * 100)}`),
    datasets: [
      line('AI tự tin', bins.map((b) => b.confidence), INK, { borderDash: [5, 4], pointRadius: 3 }),
      { type: 'bar', label: 'Đúng thật', data: bins.map((b) => b.accuracy), backgroundColor: bins.map((b) => (b.n < FEW ? MOSS_LIGHT : MOSS)), borderRadius: 4, borderSkipped: 'start', maxBarThickness: 24 },
    ],
    x: { grid: { display: false }, ticks: { maxRotation: 0, font: { size: 11 } }, title: { display: true, text: 'Độ chắc của món AI đoán (%)' } },
    y: pctAxis({ min: 0, max: 1 }),
    title: (c) => `Độ chắc ${binLabel(bins[c.dataIndex])}, ${num(bins[c.dataIndex].n)} ảnh`,
    format: (v) => percent(v),
  })
  const { history: rounds, best_epoch: best } = r.training
  if (!hasCurve(rounds)) return
  const epochs = { type: 'linear', min: rounds[0][0], max: rounds.at(-1)[0], ticks: { precision: 0 }, grid: { display: false }, title: { display: true, text: 'Vòng học' } }
  const taken = best == null ? [] : [marker(best, `lấy vòng ${best}`)]
  const title = (c) => `Vòng ${c.parsed.x}`
  chart(el, 'loss', { datasets: [line('Loss', rounds.map(([v, loss]) => ({ x: v, y: loss })), MOSS)], x: epochs, y: { grid: { color: GRID }, border: { display: false }, ticks: { callback: (v, _i, ticks) => num(v, Math.max(2, digitsFor(step(ticks)))) } }, plugins: taken, title, format: (v) => num(v, 4) })
  chart(el, 'accuracy', {
    datasets: [line('Top-1', rounds.map(([v, , top1]) => ({ x: v, y: top1 })), MOSS), line('Top-1 cân bằng', rounds.map(([v, , , balanced]) => ({ x: v, y: balanced })), TURMERIC)],
    x: epochs,
    y: pctAxis(),
    plugins: taken,
    title,
    format: (v) => percent(v, 2),
  })
}

// ================= cách tính, giới hạn =================

const TERMS = [
  ['Top-1, top-5', 'Phần ảnh mà món đúng đứng đầu, hoặc nằm trong 5 món AI chấm cao nhất.'],
  ['Khoảng 95%', 'Khoảng Wilson của top-1, tính từ số ảnh đúng trên tổng số ảnh. Càng ít ảnh thì khoảng càng rộng.'],
  ['Precision', 'Trong các ảnh AI đoán là món đó, phần đúng thật.'],
  ['Recall', 'Trong các ảnh thật của món đó, phần AI đoán ra.'],
  ['F1', 'Trung bình điều hoà của precision và recall. Macro: trung bình cộng của các món có ảnh trong bộ. Theo số ảnh: món nhiều ảnh tính nặng hơn.'],
  ['Log loss', 'Trung bình của −ln(xác suất AI cho món đúng), thấp là tốt. Bộ ảnh có món mà bản trước chưa học thì bản trước không có số này.'],
  ['Độ chắc', 'Xác suất của món AI chấm cao nhất, tính bằng softmax trên mọi lớp.'],
  ['ECE', 'Chia ảnh thành 10 khoảng theo độ chắc, lấy trung bình theo số ảnh của khoảng cách giữa độ chắc và phần đúng thật. 0 là khớp hoàn toàn.'],
  ['Giữ lại', 'Phần ảnh có độ chắc từ ngưỡng trở lên, tức là AI dám nói tên món.'],
  ['Đúng tên, “Chưa rõ”, sai tên', 'Kết quả khách thấy sau khi áp ngưỡng, chỉ tính ảnh món ăn.'],
  ['McNemar', 'Kiểm định trên số ảnh đổi từ sai thành đúng và từ đúng thành sai. p dưới 0,05: mức chênh khó là do may rủi.'],
]
const limits = (r) =>
  [
    'Ảnh kiểm tra (val) còn được dùng để chọn vòng dừng và chọn ngưỡng, nên điểm trên bộ này có thể cao hơn thực tế một chút.',
    'Ảnh kiểm tra cùng nguồn với ảnh học, nên hơn trên bộ này, kể cả khi p nhỏ, chưa chắc hơn trên ảnh lấy nơi khác. Muốn kết luận thì chấm thêm trên một bộ ảnh ngoài.',
    r.sets.some((s) => s.id === 'added_test') && 'Ảnh để dành của món đã thêm chưa dùng vào việc gì trước báo cáo này, nên sát thực tế hơn. Bộ này còn ít ảnh.',
    r.original_test && 'Điểm trên tập test 30VNFoods là của model gốc, đo một lần lúc mới train. Ảnh của tập đó không có trên máy chủ nên không chấm lại được cho phiên bản này.',
    r.sets.some((s) => s.id === 'added_test') && 'Trang Huấn luyện AI chấm món đã thêm chỉ trên ảnh kiểm tra (val). Báo cáo tính cả ảnh để dành, nên hai số có thể khác nhau.',
    r.mode === 'full' && r.parent && `Điểm của v${r.parent} ở đây tính từ đặc trưng đã lưu trên máy chủ. Điểm trước lượt train trong Lịch sử huấn luyện do Kaggle chấm lại, nên có thể lệch vài phần nghìn.`,
    'Mọi số ở đây đo trên ảnh có sẵn, chưa đo bằng điện thoại hay camera kiosk ngoài quán.',
    r.ms_per_image != null && 'Thời gian nhận 1 ảnh đổi theo máy chủ AI đang rảnh hay bận.',
  ].filter(Boolean)

// ================= ghép lại =================

export function drawTech(el, r, name) {
  const list = r.classes.map((c) => ({ ...c, name: name(c.label), train: c.images.train }))
  const pairs = confused(r)
  const rule = r.threshold_rule
  const rounds = r.training.history
  render(
    el,
    h`<h2 class="text-[1.75rem] leading-tight text-fg">Thông số kỹ thuật</h2>
    <div class="mt-4 space-y-6">
      ${card('Cấu hình', '', setup(r))}
      ${card('Số đo theo bộ ảnh', r.parent && `Số đậm là v${r.version}, dòng nhỏ bên dưới là v${r.parent} trên cùng ảnh. Món v${r.parent} chưa học thì tính là v${r.parent} đoán sai.`, metrics(r))}
      ${r.changes && card(`So v${r.version} với v${r.parent}`, 'Chỉ tính các món cả hai bản đều biết.', mcnemar(r))}
      ${card('Từng món', 'Bấm tên cột để sắp xếp.', h`<div data-classes></div>`)}
      ${card(
        'Ma trận nhầm lẫn',
        'Hàng là món thật, cột là món AI đoán (số cột trùng số thứ tự ở đầu hàng). Số trong ô là số ảnh.',
        h`${matrix(list, r.confusion)}
          ${
            pairs.length > 0 &&
            h`<details class="mt-4 text-sm"><summary class="cursor-pointer py-2 text-muted">Xem ${pairs.length} cặp nhầm, nhiều ảnh trước</summary><div class="max-h-96 overflow-y-auto">${table(
              ['Món thật', 'AI đoán', 'Số ảnh', 'Trên số ảnh của món'],
              pairs.map((p) => [name(p.actual.label), name(p.guess.label), num(p.n), percent(p.share)]),
              'Các cặp món bị nhầm',
            )}</div></details>`
          }`,
      )}
      <div class="grid gap-6 xl:grid-cols-2">
        ${card(
          'Ngưỡng nói tên món',
          `Hệ thống lấy ngưỡng nhỏ nhất mà phần giữ lại đúng từ ${percent(rule.target)} trở lên, trong khoảng ${percent(rule.min, 0)} đến ${percent(rule.max, 0)}. Tính trên ảnh val.`,
          chartBox(
            'threshold',
            'Phần ảnh giữ lại và phần đúng trong đó theo ngưỡng',
            [[TURMERIC, 'Giữ lại'], [MOSS, 'Đúng trong phần giữ lại']],
            table(['Ngưỡng', 'Giữ lại', 'Đúng trong phần giữ lại', 'Số ảnh giữ lại'], r.thresholds.map((p) => [percent(p.t, 0), percent(p.coverage), percent(p.acc_kept), num(p.kept)]), 'Bảng ngưỡng'),
          ),
        )}
        ${card(
          'AI tự tin có đúng mức không',
          `Cột thấp hơn đường đứt: AI tự tin hơn thực tế. Cột cao hơn: AI đúng nhiều hơn mức nó tự chấm. Cột nhạt: dưới ${FEW} ảnh. Tính trên mọi ảnh kiểm tra.`,
          chartBox(
            'calibration',
            'Phần đúng thật so với độ chắc trung bình, theo 10 khoảng độ chắc',
            [[MOSS, 'Đúng thật', 'bar'], [INK, 'AI tự tin', 'dash']],
            table(['Độ chắc', 'Số ảnh', 'AI tự tin', 'Đúng thật'], r.calibration.map((b) => [binLabel(b), num(b.n), percent(b.confidence), percent(b.accuracy)]), 'Độ chắc theo khoảng'),
          ),
        )}
        ${
          hasCurve(rounds)
            ? h`${card('Loss qua từng vòng học', 'Đo trên ảnh học, thấp là tốt.', chartBox('loss', 'Loss trên ảnh học qua từng vòng', null, roundTable(rounds)))}
          ${card('Độ đúng qua từng vòng học', 'Đo trên ảnh kiểm tra (val). Cân bằng: trung bình recall của các món.', chartBox('accuracy', 'Top-1 trên ảnh kiểm tra qua từng vòng', [[MOSS, 'Top-1'], [TURMERIC, 'Top-1 cân bằng']], roundTable(rounds)))}`
            : rounds.length > 0 && card('Độ đúng qua từng vòng học', 'Phiên bản này không lưu số đo từng vòng nên không vẽ được đường học. Chỉ còn điểm trên ảnh kiểm tra lúc bắt đầu và ở vòng được chọn.', roundTable(rounds))
        }
      </div>
      ${card('Cách tính', '', h`<dl class="grid gap-x-10 gap-y-4 text-sm leading-relaxed sm:grid-cols-2">${TERMS.map(([k, v]) => h`<div><dt class="font-semibold">${k}</dt><dd class="text-muted">${v}</dd></div>`)}</dl>`)}
      ${card('Giới hạn của số liệu', '', h`<ul class="max-w-3xl list-disc space-y-2 pl-5 text-sm leading-relaxed">${limits(r).map((t) => h`<li>${t}</li>`)}</ul>`)}
    </div>`,
  )
  classTable(el.querySelector('[data-classes]'), list)
  wireMatrix(el, list)
  drawCharts(el, r)
}

const roundTable = (rounds) => table(['Vòng', 'Loss', 'Top-1', 'Top-1 cân bằng'], rounds.map(([v, loss, top1, balanced]) => [v, num(loss, 4), percent(top1, 2), percent(balanced, 2)]), 'Số đo từng vòng học')
