// Báo cáo của 1 phiên bản mô hình: /training/report.html?v=5 (thêm &demo=1 để xem bằng dữ liệu mẫu).
// Trên là phần dễ hiểu cho người không rành kỹ thuật (report-data.js đổi số thành câu), nút "Thông số kỹ thuật cụ thể" mở phần
// đầy đủ (report-tech.js). Số do AI lập: AI/ai-service/bao_cao.py, dạng JSON ở docs/huong-dan-noi-endpoint-retrain.txt mục 1.
import { ChevronDown } from 'lucide'
import { api as realApi, isApiError } from '../shared/api.js'
import { dishCode } from '../shared/dish-code.js'
import { initAdmin } from '../shared/layout.js'
import { alertBox, badge, btn, emptyState, foodStamp, formatDateTime, h, icon, loadingBlock, parsePositiveInt, render, showError } from '../shared/ui.js'
import { pageHeader } from '../shared/widgets.js'
import { demoApi } from './demo.js'
import { added, compare, duration, headline, moved, notes, num, oftenMistaken, percent, ranking, seen } from './report-data.js'
import { drawTech } from './report-tech.js'
import { MODEL_SOURCE, allFoods, confirmActivate } from './shared.js'

initAdmin('training')

const params = new URLSearchParams(location.search)
const DEMO = params.has('demo')
const api = DEMO ? demoApi : realApi
const version = parsePositiveInt(params.get('v'))
const out = document.getElementById('report')
const TRAINING = `/training/${DEMO ? '?demo=1' : ''}`
const back = { href: TRAINING, label: 'Huấn luyện AI' }
const toTraining = h`<a href="${TRAINING}" class="${btn('primary')}">Về trang Huấn luyện AI</a>`

if (DEMO) render('#demo-note', alertBox('Đang xem bằng dữ liệu mẫu trong trình duyệt, không gọi server.', 'info', 'Chế độ xem thử'))

const block = (title, body) => h`<section class="grid gap-x-10 gap-y-4 px-5 py-7 sm:px-8 sm:py-9 lg:grid-cols-[14rem_minmax(0,1fr)]">
  <h2 class="text-[1.625rem] leading-tight text-balance text-fg">${title}</h2>
  <div class="min-w-0 space-y-4 text-[15px] leading-relaxed text-pretty text-fg">${body}</div>
</section>`

/** Thanh phần đã đúng của 1 món (0–1); số luôn ghi bằng chữ ở cạnh */
const bar = (share) =>
  h`<span class="block h-2.5 overflow-hidden rounded-r-[4px] bg-subtle" aria-hidden="true"><span class="block h-full rounded-r-[4px] bg-moss" style="width:${share * 100}%"></span></span>`

// ================= phần dễ hiểu =================

const opening = (r) => {
  const { right, n, top1 } = headline(r)
  const than = compare(r)
  return block(
    'AI đoán đúng bao nhiêu?',
    h`<p class="flex flex-wrap items-baseline gap-x-3"><strong class="font-display text-[5rem] leading-none font-black tracking-[-0.03em] sm:text-[6.5rem]">${right}</strong><span class="text-xl font-semibold">trên 100 ảnh</span></p>
      <p>v${r.version} thử trên ${num(n)} ảnh để riêng, không dùng để dạy AI, và đoán đúng ${percent(top1)}.</p>
      ${than ? h`<p><strong class="block text-base">${than.lead}</strong>${than.detail}</p>` : h`<p>Đây là mô hình gốc nên không có bản trước để so.</p>`}`,
  )
}

const SEEN = [
  ['bg-moss', 'đúng tên món'],
  ['bg-turmeric', '“Chưa rõ”'],
  ['bg-brick', 'sai tên món'],
]
const guests = (r) => {
  const { rows, rightWhenNamed } = seen(r)
  return block(
    'Khách quét thì thấy gì?',
    h`<p>Cứ 100 ảnh món ăn thì khách thấy:</p>
      ${rows.map(
        (row, i) => h`<div>
          <p class="mb-1.5 font-semibold">v${row.version} ${i ? '(bản trước)' : '(bản này)'}</p>
          <div class="flex h-7 gap-0.5" aria-hidden="true">${row.shares.map((s, k) => s > 0 && h`<span class="min-w-1 first:rounded-l-[4px] last:rounded-r-[4px] ${SEEN[k][0]}" style="flex:${s}"></span>`)}</div>
          <ul class="mt-2 flex flex-wrap gap-x-6 gap-y-1">${row.shares.map(
            (s, k) => h`<li class="flex items-center gap-2"><span class="size-3 shrink-0 rounded-[3px] ${SEEN[k][0]}" aria-hidden="true"></span><span><strong class="tabular">${s}</strong> ${SEEN[k][1]}</span></li>`,
          )}</ul>
        </div>`,
      )}
      <p>AI chỉ nói tên món khi chắc từ ${percent(r.threshold, 0)} trở lên. Chưa đủ chắc thì hiện “Chưa rõ”.${
        rightWhenNamed != null && ` Khi đã nói tên món, cứ 100 lần thì đúng khoảng ${rightWhenNamed} lần.`
      }</p>`,
  )
}

const dishes = (r, name) => {
  const list = added(r)
  return (
    list.length > 0 &&
    block(
      'Món đã thêm học được chưa?',
      h`<ul class="grid gap-x-10 gap-y-7 md:grid-cols-2">${list.map(
        (c) => h`<li class="min-w-0">
          <p class="flex flex-wrap items-center gap-x-3 gap-y-1"><strong class="font-display text-xl break-words">${name(c.label)}</strong>${c.kind === 'new' ? badge('Mới học', 'warning') : badge('Đã học từ trước')}</p>
          ${
            c.n
              ? h`<p class="mt-1">Đoán đúng <strong>${c.right} trên ${c.n}</strong> ảnh kiểm tra${c.right_before != null && ` (bản trước đúng ${c.right_before})`}.</p>
                <div class="mt-2">${bar(c.recall)}</div>
                <p class="mt-2 text-sm text-muted">Đủ chắc để nói đúng tên ${c.named} ảnh.${oftenMistaken(c, name) && ` Hay nhầm sang ${oftenMistaken(c, name)}.`} Học từ ${num(c.images.train)} ảnh.</p>`
              : h`<p class="mt-1 text-sm text-muted">Chưa có ảnh kiểm tra. Học từ ${num(c.images.train)} ảnh.</p>`
          }
        </li>`,
      )}</ul>`,
    )
  )
}

const rankList = (title, list, name, mistakes) => h`<div class="min-w-0">
  <h3 class="mb-3 font-sans font-semibold">${title}</h3>
  <ul class="space-y-3">${list.map(
    (c) => h`<li class="grid grid-cols-[2.5rem_minmax(0,1fr)] items-center gap-x-3">
      ${foodStamp(c.label, '', 'w-9') ?? h`<span></span>`}
      <div class="min-w-0">
        <p class="flex items-baseline justify-between gap-3"><span class="min-w-0 break-words">${name(c.label)}</span><strong class="shrink-0 tabular">${percent(c.recall, 0)}</strong></p>
        <div class="mt-1">${bar(c.recall)}</div>
        <p class="mt-1 text-sm text-muted">Đúng ${c.right}/${c.n} ảnh${mistakes && oftenMistaken(c, name) && `, hay nhầm sang ${oftenMistaken({ mistaken_for: c.mistaken_for.slice(0, 1) }, name)}`}</p>
      </div>
    </li>`,
  )}</ul></div>`

const ranks = (r, name) => {
  const { best, worst } = ranking(r)
  const { up, down } = moved(r)
  const moves = (list) => list.map((c) => `${name(c.label)} (${c.right_before} thành ${c.right} trên ${c.n} ảnh)`).join(', ')
  return (
    best.length > 0 &&
    block(
      'Món nào giỏi, món nào hay nhầm?',
      h`<div class="grid gap-x-10 gap-y-8 md:grid-cols-2">${rankList('Đúng nhiều nhất', best, name)}${rankList('Hay nhầm nhất', worst, name, true)}</div>
        ${
          up.length + down.length > 0 &&
          h`<div class="border-t border-line pt-4">
            <h3 class="font-sans font-semibold">Đổi nhiều nhất so với v${r.parent}</h3>
            ${up.length > 0 && h`<p class="mt-1">Đúng nhiều hơn: ${moves(up)}.</p>`}
            ${down.length > 0 && h`<p class="mt-1">Đúng ít hơn: ${moves(down)}.</p>`}
          </div>`
        }`,
    )
  )
}

const objects = (r, name) => {
  const d = r.not_dish
  if (!d) return null
  const groups = r.classes.filter((c) => c.not_dish).map((c) => name(c.label)).join(', ')
  return block(
    'Đưa ảnh không phải món ăn thì sao?',
    h`<p>Thử ${d.n} ảnh không phải món ăn (${groups}): ${
      d.named ? h`AI gọi nhầm <strong>${d.named} ảnh</strong> thành tên món, ${d.n - d.named} ảnh còn lại hiện “Chưa rõ”.` : h`<strong>không ảnh nào</strong> bị gọi nhầm thành tên món.`
    }${d.named_before != null && ` Bản trước gọi nhầm ${d.named_before} ảnh.`}</p>`,
  )
}

const LEARN = { head: 'Huấn luyện lại', full: 'Huấn luyện toàn bộ ảnh' } // tên 2 nút ở trang Huấn luyện AI
const how = (r) => LEARN[r.mode] ?? MODEL_SOURCE[r.source] ?? '-'

const origin = (r) => {
  const objectsKnown = r.classes.filter((c) => c.not_dish).length
  const facts = [
    ['Ảnh để học', num(r.images.train)],
    ['Ảnh để kiểm tra', num(r.images.val + r.images.test)],
    ['Nhận ra', `${r.classes.length - objectsKnown} món${objectsKnown ? ` và ${objectsKnown} nhóm không phải món ăn` : ''}`],
    ['Cách học', how(r)],
    ['Thời gian học', duration(r.training.seconds)],
    ['Học xong lúc', formatDateTime(r.created_at)],
  ].filter(([, v]) => v)
  return block(
    'AI học từ đâu?',
    h`<dl class="grid grid-cols-2 gap-x-8 gap-y-5 sm:grid-cols-3">${facts.map(([k, v]) => h`<div class="min-w-0"><dt class="text-sm text-muted">${k}</dt><dd class="mt-0.5 font-semibold break-words">${v}</dd></div>`)}</dl>`,
  )
}

// ================= trang =================

function draw(report, models, foods) {
  const names = new Map(foods.map((f) => [dishCode(f.label), f.name]))
  const name = (label) => names.get(label) ?? label
  let current = models.current
  document.title = `Báo cáo v${report.version} · SAN Admin`
  render(
    out,
    h`${pageHeader({
      back,
      title: `Báo cáo v${report.version}`,
      meta: h`<span data-state></span><span class="text-sm text-muted">${how(report)}${report.job_id && `, lượt #${report.job_id}`}${report.parent && `, học tiếp từ v${report.parent}`}</span>`,
    })}
    <article class="card divide-y divide-line">
      ${opening(report)}
      ${guests(report)}
      ${dishes(report, name)}
      ${ranks(report, name)}
      ${objects(report, name)}
      ${block('Cần để ý gì?', h`<ul class="list-disc space-y-2 pl-5">${notes(report, name).map((t) => h`<li>${t}</li>`)}</ul>`)}
      ${origin(report)}
      <div class="flex flex-wrap items-center gap-3 px-5 py-6 sm:px-8">
        <span data-use class="contents"></span>
        <button type="button" class="${btn('secondary', 'md', 'h-auto min-h-11 py-2 font-extrabold whitespace-normal')}" aria-expanded="false" aria-controls="tech" data-tech>Thông số kỹ thuật cụ thể${icon(ChevronDown, 'transition-transform duration-200 motion-reduce:transition-none')}</button>
      </div>
    </article>
    <section id="tech" class="mt-8 scroll-mt-20" aria-label="Thông số kỹ thuật" hidden></section>`,
  )

  const drawUse = () => {
    const used = current === report.version
    render('[data-state]', used ? badge('Đang dùng', 'primary') : badge('Đang không dùng'))
    render('[data-use]', used ? '' : h`<button type="button" class="${btn('primary')}">Dùng bản này</button>`)
    document.querySelector('[data-use] button')?.addEventListener('click', () =>
      confirmActivate(api, report.version, current, () => {
        current = report.version
        drawUse()
      }),
    )
  }
  drawUse()

  const button = out.querySelector('[data-tech]')
  const tech = out.querySelector('#tech')
  button.addEventListener('click', () => {
    const open = tech.hidden
    tech.hidden = !open
    button.setAttribute('aria-expanded', open)
    button.querySelector('svg').classList.toggle('rotate-180', open)
    if (!open) return
    if (!tech.children.length) drawTech(tech, report, name) // biểu đồ cần khung đã hiện mới biết bề rộng
    tech.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
  })
}

const missing = (title, description) => render(out, h`${pageHeader({ back, title: 'Báo cáo huấn luyện' })}<section class="card">${emptyState({ art: 'search', title, description, action: toTraining })}</section>`)

async function load() {
  if (!version) return missing('Chưa chọn phiên bản', 'Mở báo cáo từ bảng Phiên bản mô hình ở trang Huấn luyện AI.')
  render(out, h`${pageHeader({ back, title: `Báo cáo v${version}` })}<section class="card">${loadingBlock('Đang lập báo cáo…')}</section>`)
  try {
    const [report, models, foods] = await Promise.all([
      api(`/admin/models/${version}/report`),
      api('/admin/models'),
      allFoods(api).catch(() => []), // không có tên món thì hiện mã món
    ])
    draw(report, models, foods)
  } catch (err) {
    if (isApiError(err, 404)) {
      if (/^model version not found$/i.test(err.code)) return missing(`Không có v${version}`, 'Phiên bản này không còn trong kho của AI.')
      if (/^model report not available$/i.test(err.code)) return missing(`Chưa lập được báo cáo của v${version}`, 'Kho của AI thiếu ảnh kiểm tra hoặc số liệu đã lưu của phiên bản này.')
      // "404 page not found": Go bản cũ; "not found": Go đã mới nhưng dịch vụ AI còn bản cũ
      if (/page not found|^not found$/i.test(err.code)) return missing('Máy chủ chưa có báo cáo', 'Cập nhật máy chủ Go và dịch vụ AI lên bản mới rồi mở lại trang này.')
    }
    showError(out.querySelector('.card'), err, load)
  }
}

load()
addEventListener('pageshow', (e) => e.persisted && load()) // trang trình duyệt đã nhớ: phiên bản đang dùng có thể đã đổi
