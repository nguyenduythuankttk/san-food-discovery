// Trang Huấn luyện AI: thu ảnh, kêu gọi góp ảnh, duyệt ảnh quét và ảnh khách góp, huấn luyện lại (nhanh: lớp cuối; toàn bộ ảnh: trên Kaggle), chọn phiên bản mô hình.
// Chỉ chế độ mẫu hỗ trợ thu ảnh trực tiếp từ kiosk.
// Hợp đồng JSON + cách nối: docs/huong-dan-noi-endpoint-retrain.txt. Xem thử với dữ liệu mẫu: /training/?demo=1
import { Camera, Check, CirclePlay, CircleStop, ExternalLink, Film, FolderOpen, ImagePlus, Images, Plus, RotateCcw, Trash2, X } from 'lucide'
import { api as realApi, apiBlob as realBlob, errorMessage, isApiError } from '../shared/api.js'
import { notDishField } from '../foods/form.js'
import { dishCode } from '../shared/dish-code.js'
import { initAdmin } from '../shared/layout.js'
import { alertBox, badge, btn, confirmDialog, emptyState, field, formatDateTime, h, icon, imageUploader, loadingBlock, render, setBusy, showError, showFieldErrors, thumb, toast } from '../shared/ui.js'
import { demoApi, demoBlob } from './demo.js'
import { guessDish } from './photos.js'
import { describePick, dirOf, droppedPicks } from './pick.js'
import { MODEL_SOURCE, allFoods, confirmActivate } from './shared.js'

initAdmin('training')

const DEMO = new URLSearchParams(location.search).has('demo')
const api = DEMO ? demoApi : realApi
const apiBlob = DEMO ? demoBlob : realBlob
const DOC = 'docs/huong-dan-noi-endpoint-retrain.txt'

// số khớp kế hoạch (docs/ke-hoach-them-mon-train-lai-ai.md mục 3.2, 4.2): cạnh ngắn 320px JPEG q90, gửi 20 ảnh / lần, video 3 khung/giây tối đa 90 khung
const SHORT_SIDE = 320
const QUALITY = 0.9
const BATCH = 20
const VIDEO_FPS = 3
const VIDEO_MAX_FRAMES = 90
const VIDEO_WAIT = 8000 // ms chờ video mở / tua tới 1 khung: video hỏng, cắt cụt có thể không bao giờ báo xong
const GRID_STEP = 40
// Go chưa có POST/GET /admin/devices/:id/collect: khối "Thu trên kiosk" chỉ hiện với dữ liệu mẫu (nối xong thì bỏ)
const COLLECT = DEMO

if (DEMO)
  render('#demo-note', alertBox(h`Đang xem bằng dữ liệu mẫu trong trình duyệt, không gọi server. <a href="/training/" class="font-semibold underline">Tắt dữ liệu mẫu</a>`, 'info', 'Chế độ xem thử'))

// ================= chung =================

const section = (el, title, description, body, actions = '') =>
  render(
    el,
    h`<div class="flex flex-col gap-3 px-5 pt-5 sm:flex-row sm:items-start sm:justify-between sm:px-6 sm:pt-6">
      <div class="min-w-0">
        <h2 class="text-[1.375rem] leading-tight text-fg">${title}</h2>
        ${description && h`<p class="mt-1 max-w-3xl text-sm leading-relaxed text-muted">${description}</p>`}
      </div>
      ${actions && h`<div class="flex shrink-0 flex-wrap items-center gap-2">${actions}</div>`}
    </div>
    <div class="p-5 sm:p-6" data-body>${body}</div>`,
  )

/** 404 mặc định của Gin ("404 page not found") = backend chưa có route này */
const notWired = (err) => isApiError(err, 404) && /page not found/i.test(err.code)

function failed(el, err, endpoint, retry) {
  if (!notWired(err)) return showError(el, err, retry)
  render(
    el,
    alertBox(
      h`Backend chưa có <code class="font-mono">${endpoint}</code>. Cách nối xem <code class="font-mono">${DOC}</code>. Muốn xem giao diện trước: <a href="?demo=1" class="font-semibold underline">mở bằng dữ liệu mẫu</a>.`,
      'warning',
      'Chưa nối backend',
    ),
  )
}

const reportLink = (v, cls, label = 'Xem báo cáo') => h`<a href="/training/report.html?v=${v}${DEMO && '&demo=1'}" class="${cls}" aria-label="${label} v${v}">${label}</a>`
const MODE = { head: 'Lớp cuối', full: 'Toàn bộ ảnh' }
const percent = (v) => (v == null ? '—' : `${(v * 100).toFixed(1)}%`)
/** Điểm trước và sau lượt train; lượt cũ có thể không ghi điểm trước */
const change = (before, after) => (before == null ? percent(after) : `${percent(before)} → ${percent(after)}`)
/** Trang của lượt trên Kaggle: nơi duy nhất dừng hẳn được lượt đã giao */
const kaggleLink = (url, cls) =>
  /^https:\/\/([\w-]+\.)?kaggle\.com\//.test(url ?? '') && h`<a href="${url}" target="_blank" rel="noreferrer noopener" class="${cls}" aria-label="Trang Kaggle (tab mới)">Trang Kaggle ${icon(ExternalLink, 'size-3.5')}</a>`

// ================= model đang dùng + 2 nút huấn luyện =================

const trainEl = document.getElementById('train')
const STATUS = {
  Pending: ['Đang chờ', 'neutral'],
  Running: ['Đang huấn luyện', 'info'],
  Done: ['Xong', 'success'],
  Failed: ['Không hoàn tất', 'danger'],
}
const statusBadge = (s) => badge(STATUS[s]?.[0] ?? s, STATUS[s]?.[1] ?? 'neutral')

let models = null
let jobs = null
let pollTimer = 0
let watching = false // đã thấy lượt Pending/Running mà chưa thấy nó xong (giữ qua các lần hỏi bị lỗi)

async function loadModels() {
  try {
    models = await api('/admin/models')
  } catch (err) {
    models = { error: err }
  }
  drawTrain()
  drawVersions()
  return models.base_labels
}

async function loadJobs() {
  clearTimeout(pollTimer)
  const before = JSON.stringify(jobs)
  try {
    jobs = await api('/admin/training-jobs')
  } catch (err) {
    jobs = { error: err }
  }
  // lượt toàn bộ ảnh chạy cả giờ: không có gì đổi thì không vẽ lại, người dùng bàn phím không bị mất chỗ đang đứng
  if (jobs.error || JSON.stringify(jobs) !== before) {
    drawTrain()
    drawJobs()
  }
  // lượt đang chạy: hỏi lại mỗi 3 giây, kể cả khi 1 lần hỏi lỗi (AI / Go chập chờn); vừa xong (Done / Failed) thì tải lại model
  if (jobs.error ? watching : running()) {
    watching = true
    clearTimeout(pollTimer) // 2 lần tải chồng nhau (vd bấm Thử lại lúc đang hỏi) vẫn chỉ còn 1 hẹn giờ
    pollTimer = setTimeout(loadJobs, 3000)
  } else if (watching) {
    watching = false
    loadModels()
  }
}

const reloadAll = () => {
  loadJobs()
  loadModels()
}

const running = () => (Array.isArray(jobs) ? jobs.find((j) => j.status === 'Pending' || j.status === 'Running') : null)

/** Bắt đầu 1 lượt; lỗi thì ném ra cho nơi gọi hiện */
async function startJob(mode) {
  try {
    const job = await api('/admin/training-jobs', { method: 'POST', body: { mode } })
    toast(`Đã bắt đầu lượt huấn luyện #${job.job_id}`)
    watching = true // lần hỏi ngay sau đó có lỗi thì vẫn hỏi tiếp
  } finally {
    loadJobs() // cả khi lỗi, vd 409 (đã có lượt chạy ở tab khác), 503: bảng lượt train vẫn khớp server
  }
}

const confirmFull = () =>
  confirmDialog({
    title: 'Huấn luyện toàn bộ ảnh?',
    confirmLabel: 'Bắt đầu huấn luyện',
    body: h`<ul class="list-disc space-y-2 pl-4 leading-relaxed">
      <li>AI học lại từ ảnh của 30 món gốc và ảnh trong mục Ảnh huấn luyện. Mất khoảng 2 giờ, tuỳ Kaggle bắt xếp hàng lâu hay nhanh.</li>
      <li>Ảnh huấn luyện được gửi lên tài khoản Kaggle đã đăng nhập trên máy chủ AI, ở chế độ riêng tư. Ảnh khách quét không được gửi.</li>
      <li>Kaggle chỉ cho chính chủ tài khoản dùng, vào việc phi thương mại. Không phải chủ tài khoản thì nhờ người đó bấm.</li>
      <li>Trong lúc chạy, AI vẫn nhận diện bình thường. Chưa đổi phiên bản hay chạy lượt khác được.</li>
    </ul>`,
    onConfirm: () => startJob('full'),
  })

const confirmStop = (id) =>
  confirmDialog({
    title: `Dừng lượt #${id}?`,
    confirmLabel: 'Dừng lượt này',
    body: 'Mô hình đang dùng không đổi. Phần đã giao cho Kaggle vẫn chạy tới khi xong. Muốn dừng hẳn thì bấm dừng cả trên trang Kaggle của lượt này.',
    onConfirm: async () => {
      const job = await api(`/admin/training-jobs/${id}/cancel`, { method: 'POST' })
      toast({ Failed: `Đã dừng lượt #${id}`, Done: `Lượt #${id} vừa xong nên không dừng nữa` }[job.status] ?? 'Đã gửi yêu cầu dừng, chờ vài giây')
      loadJobs()
    },
  })

const startButtons = () => h`<div class="grid gap-5 sm:grid-cols-2">
  <div class="space-y-2">
    <button type="button" class="${btn('primary')}" data-train="head">${icon(CirclePlay)}Huấn luyện lại</button>
    <p class="text-sm leading-relaxed text-muted">Khoảng 30 giây. Dạy các món mới đã đủ ảnh, chỉ sửa lớp cuối.</p>
  </div>
  <div class="space-y-2">
    <button type="button" class="${btn()}" data-train="full">${icon(Images)}Huấn luyện toàn bộ ảnh</button>
    <p class="text-sm leading-relaxed text-muted">Khoảng 2 giờ, chạy trên Kaggle. Học lại từ mọi ảnh, kể cả 30 món gốc.</p>
  </div>
</div>`

const runningBox = (job) => {
  const full = job.mode === 'full'
  return h`<div class="flex flex-col gap-4 rounded-tile bg-subtle p-4 sm:flex-row sm:items-start sm:justify-between">
    <div class="min-w-0 text-sm leading-relaxed">
      <p class="font-semibold text-fg">Đang huấn luyện lượt #${job.job_id} (${full ? 'toàn bộ ảnh' : 'lớp cuối'})</p>
      <p class="mt-1 text-fg" role="status">${job.progress ?? job.error ?? (full ? 'Đang chuẩn bị ảnh để gửi lên Kaggle' : 'Khoảng 30 giây.')}</p>
      ${full && h`<p class="mt-1 text-muted">Bắt đầu ${formatDateTime(job.created_at)}. Có thể đóng trang này, lượt vẫn chạy.</p>`}
    </div>
    ${full && h`<div class="flex shrink-0 flex-wrap items-center gap-2">${kaggleLink(job.kaggle_url, btn())}<button type="button" class="${btn('danger-ghost')}" data-stop>${icon(CircleStop)}Dừng lượt này</button></div>`}
  </div>`
}

function drawTrain() {
  // vẽ lại thay hết nút: giữ chỗ người dùng bàn phím đang đứng. Có thể có 2 link (báo cáo, Kaggle) nên link thì tìm theo địa chỉ
  const focused = trainEl.contains(document.activeElement) && document.activeElement
  const body = (() => {
    if (!models) return loadingBlock('Đang tải mô hình…', 'py-8')
    if (models.error) return h`<div data-error></div>`
    const cur = models.versions.find((v) => v.version === models.current)
    const newest = models.versions[0]
    const job = running()
    return h`<div class="space-y-5">
      ${
        newest?.version > models.current &&
        h`<div class="flex flex-col gap-3 rounded-tile bg-warning-soft p-4 sm:flex-row sm:items-center sm:justify-between">
          <p class="min-w-0 text-sm leading-relaxed text-fg"><strong>v${newest.version} mới hơn bản đang dùng.</strong> Đọc báo cáo rồi chọn có đổi sang bản này không.</p>
          ${reportLink(newest.version, btn('primary'))}
        </div>`
      }
      <dl class="grid grid-cols-2 gap-4 sm:grid-cols-4">
        <div><dt class="text-xs text-muted">Phiên bản</dt><dd class="font-display text-3xl font-black text-fg tabular">v${models.current}</dd></div>
        <div><dt class="text-xs text-muted">Nguồn</dt><dd class="mt-1.5 text-sm font-semibold text-fg">${MODEL_SOURCE[cur?.source] ?? '—'}</dd></div>
        <div><dt class="text-xs text-muted">Top-1 trên 30 món gốc</dt><dd class="mt-1.5 text-sm font-semibold text-fg tabular">${percent(cur?.base_top1)}</dd></div>
        <div><dt class="text-xs text-muted">Món mới đã học</dt><dd class="mt-1.5 text-sm font-semibold text-fg tabular">${cur?.foods.length ?? 0}</dd></div>
      </dl>
      <div class="border-t border-line pt-5">${job ? runningBox(job) : startButtons()}</div>
    </div>`
  })()
  section(trainEl, 'Mô hình đang dùng', 'Học xong, AI vẫn dùng bản này tới khi bạn chọn bản khác.', body)
  if (models?.error) failed(trainEl.querySelector('[data-error]'), models.error, 'GET /admin/models', loadModels)
  trainEl.querySelector('[data-train="head"]')?.addEventListener('click', async (e) => {
    const b = e.currentTarget
    setBusy(b, true)
    try {
      await startJob('head')
    } catch (err) {
      toast(notWired(err) ? `Backend chưa có POST /admin/training-jobs (xem ${DOC})` : errorMessage(err), 'danger')
      setBusy(b, false)
    }
  })
  trainEl.querySelector('[data-train="full"]')?.addEventListener('click', confirmFull)
  trainEl.querySelector('[data-stop]')?.addEventListener('click', () => confirmStop(running().job_id))
  if (focused) [...trainEl.querySelectorAll(focused.localName)].find((el) => el.href === focused.href)?.focus({ preventScroll: true })
}

// ================= lượt train =================

const jobsEl = document.getElementById('jobs')

function jobResult(j) {
  if (j.status === 'Pending' && j.error) return h`<p class="text-warning">${j.error}</p>`
  if (j.status === 'Failed') return h`<p class="text-danger">${j.error ?? 'Không rõ lý do'}</p>`
  if (j.status !== 'Done') return h`<p class="text-muted">${j.progress ?? '—'}</p>`
  const added = j.metrics?.added_base
  return h`<p class="text-fg">Ra <strong>v${j.version}</strong> · 30 món gốc ${change(j.metrics?.base_top1_before, j.metrics?.base_top1)}</p>
    ${added && h`<p class="mt-0.5 text-xs text-muted">Ảnh thêm của món gốc ${change(added.top1_before, added.top1)} (${added.images} ảnh kiểm tra)</p>`}
    ${j.metrics?.foods?.length > 0 && h`<p class="mt-0.5 text-xs text-muted">${j.metrics.foods.map((f) => `${f.name} ${percent(f.top1)}`).join(' · ')}</p>`}
    ${reportLink(j.version, 'mr-4 inline-flex min-h-9 items-center text-sm font-semibold text-primary hover:underline')}`
}

function drawJobs() {
  if (!jobs) return section(jobsEl, 'Lịch sử huấn luyện', '', loadingBlock('Đang tải…', 'py-8'))
  if (jobs.error) {
    section(jobsEl, 'Lịch sử huấn luyện', '', '')
    return failed(jobsEl.querySelector('[data-body]'), jobs.error, 'GET /admin/training-jobs', reloadAll)
  }
  section(
    jobsEl,
    'Lịch sử huấn luyện',
    '20 lượt gần nhất.',
    !jobs.length
      ? h`<p class="text-sm text-muted">Chưa có lượt huấn luyện.</p>`
      : h`<div class="-mx-5 overflow-x-auto sm:-mx-6"><table class="w-full min-w-[40rem] text-left text-sm [&_td:first-child]:pl-6 [&_td:last-child]:pr-6 [&_th:first-child]:pl-6 [&_th:last-child]:pr-6">
          <thead class="border-y border-line text-[13px] whitespace-nowrap text-muted"><tr>
            <th scope="col" class="px-4 py-3 font-medium">Lượt</th><th scope="col" class="px-4 py-3 font-medium">Bắt đầu</th>
            <th scope="col" class="px-4 py-3 font-medium">Trạng thái</th><th scope="col" class="px-4 py-3 font-medium">Kết quả</th>
          </tr></thead>
          <tbody class="divide-y divide-line">${jobs.map(
            (j) => h`<tr class="align-top">
              <td class="px-4 py-3 whitespace-nowrap"><p class="font-semibold text-fg tabular">#${j.job_id}</p><p class="mt-0.5 text-xs text-muted">${MODE[j.mode]}</p></td>
              <td class="px-4 py-3 whitespace-nowrap text-muted">${formatDateTime(j.created_at)}</td>
              <td class="px-4 py-3 whitespace-nowrap">${statusBadge(j.status)}</td>
              <td class="px-4 py-3">${jobResult(j)}${kaggleLink(j.kaggle_url, 'mt-0.5 inline-flex items-center gap-1 text-xs text-primary hover:underline')}${j.skipped?.map((s) => h`<p class="mt-0.5 text-xs text-muted">Bỏ qua: ${s.name} (${s.images} ảnh / ${s.groups} nhóm${s.reason ? ` — ${s.reason}` : ''})</p>`)}</td>
            </tr>`,
          )}</tbody></table></div>`,
  )
}

// ================= version model =================

const versionsEl = document.getElementById('versions')

function drawVersions() {
  if (!models) return section(versionsEl, 'Phiên bản mô hình', '', loadingBlock('Đang tải…', 'py-8'))
  if (models.error) {
    section(versionsEl, 'Phiên bản mô hình', '', '')
    return failed(versionsEl.querySelector('[data-body]'), models.error, 'GET /admin/models', loadModels)
  }
  section(
    versionsEl,
    'Phiên bản mô hình',
    'Đổi sang bản nào cũng được, kể cả quay lại bản cũ.',
    h`<div class="relative -mx-5 overflow-x-auto sm:-mx-6"><table class="w-full min-w-[44rem] text-left text-sm [&_td:first-child]:pl-6 [&_td:last-child]:pr-6 [&_th:first-child]:pl-6 [&_th:last-child]:pr-6">
      <thead class="border-y border-line text-[13px] whitespace-nowrap text-muted"><tr>
        <th scope="col" class="px-4 py-3 font-medium">Phiên bản</th><th scope="col" class="px-4 py-3 font-medium">Tạo lúc</th>
        <th scope="col" class="px-4 py-3 font-medium">30 món gốc</th><th scope="col" class="px-4 py-3 font-medium">Món mới (top-1 trên ảnh kiểm tra)</th>
        <th scope="col" class="px-4 py-3"><span class="sr-only">Thao tác</span></th>
      </tr></thead>
      <tbody class="divide-y divide-line">${models.versions.map(
        (v, i) => h`<tr class="align-top">
          <td class="px-4 py-3 whitespace-nowrap"><span class="font-semibold text-fg tabular">v${v.version}</span> <span class="text-xs text-muted">${MODEL_SOURCE[v.source] ?? '—'}</span></td>
          <td class="px-4 py-3 whitespace-nowrap text-muted">${formatDateTime(v.created_at)}</td>
          <td class="px-4 py-3 whitespace-nowrap tabular">${percent(v.base_top1)}</td>
          <td class="px-4 py-3">${v.foods.length ? v.foods.map((f) => h`<span class="mr-1 mb-1 inline-block">${badge(`${f.name} ${percent(f.top1)}`)}</span>`) : h`<span class="text-muted">—</span>`}</td>
          <td class="px-4 py-3 text-right whitespace-nowrap">
            ${reportLink(v.version, btn('ghost', 'sm'), 'Báo cáo')}
            ${v.version === models.current ? badge('Đang dùng', 'primary') : h`<button type="button" class="${btn('secondary', 'sm')}" data-activate="${i}">${icon(RotateCcw)}Dùng bản này</button>`}
          </td>
        </tr>`,
      )}</tbody></table></div>`,
  )
  versionsEl
    .querySelectorAll('[data-activate]')
    .forEach((b) => b.addEventListener('click', () => confirmActivate(api, models.versions[Number(b.dataset.activate)].version, models.current, loadModels)))
}

// ================= ảnh huấn luyện của 1 món =================

const samplesEl = document.getElementById('samples')
let foods = []
let devices = []
// mã 30 món gốc của model nhà máy (GET /admin/models -> base_labels): "Huấn luyện lại" không học thêm các món này nên ô chọn món chỉ có
// món mới. Ảnh thêm cho món gốc (chỉ lượt toàn bộ ảnh học được) đưa vào kho bằng AI/tools/them_anh.py.
// null = backend cũ chưa trả danh sách -> hiện mọi món như trước
let baseCodes = null
const isBase = (f) => baseCodes?.has(dishCode(f.label)) ?? false
const pickable = () => foods.filter((f) => !isBase(f))
let foodId = Number(new URLSearchParams(location.search).get('food')) || 0
let samples = null
let samplesReq = 0 // chỉ nhận kết quả của lần tải ảnh mới nhất (đổi món giữa chừng thì bỏ kết quả của món cũ)
let shown = GRID_STEP
const thumbUrls = new Map() // sha1 -> object URL (ảnh cần token nên không gắn thẳng vào <img src>)

async function initSamples() {
  section(samplesEl, 'Ảnh huấn luyện', '', loadingBlock('Đang tải danh sách món…', 'py-8'))
  try {
    let base
    ;[foods, devices, base] = await Promise.all([
      DEMO ? demoApi('/foods') : allFoods(realApi),
      COLLECT ? api('/admin/devices', { query: { page: 1, size: 30 } }).then((r) => r.items, () => []) : [],
      initialLabels,
    ])
    baseCodes = base?.length ? new Set(base) : null
  } catch (err) {
    return showError(samplesEl.querySelector('[data-body]'), err, initSamples)
  }
  if (!pickable().some((f) => f.food_id === foodId)) foodId = pickable()[0]?.food_id ?? 0
  drawSamplesShell()
  loadSamples()
  loadCalls()
  loadPhotos()
}

const rulesBox = () =>
  h`<details class="rounded-tile bg-subtle p-4 text-sm">
    <summary class="cursor-pointer font-semibold text-fg">Định dạng và cách chia nhóm ảnh</summary>
    <dl class="mt-3 grid gap-4 md:grid-cols-3">
      ${RULES.map(([k, items]) => h`<div><dt class="font-semibold text-fg">${k}</dt><dd class="mt-1"><ul class="list-disc space-y-1 pl-4 leading-relaxed text-muted">${items.map((x) => h`<li>${x}</li>`)}</ul></dd></div>`)}
    </dl>
  </details>`

// 1 lần chọn nhiều ảnh mà chỉ thành 1 nhóm: hỏi lại trước khi gửi. 27/11: 372 ảnh gà nướng chọn 1 lần thành 1 nhóm,
// lượt train bỏ qua món vì cần >= 5 nhóm mà trang không báo gì lúc chọn.
const MOT_NHOM_NHIEU = 20

/** Trả Promise<true> khi được gửi: lựa chọn có >= 2 nhóm hoặc ít ảnh thì gửi luôn, còn lại hỏi admin */
function xacNhanNhom(kind, files) {
  if (kind === 'video') return Promise.resolve(true)
  const images = files.filter((f) => f.type.startsWith('image/'))
  const groups = kind === 'folder' ? new Set(images.map(dirOf)).size : 1
  if (groups > 1 || images.length < MOT_NHOM_NHIEU) return Promise.resolve(true)
  return new Promise((ok) => {
    let yes = false
    const m = confirmDialog({
      title: `${images.length} ảnh này sẽ là 1 nhóm`,
      body: h`<p>Chỉ gửi chung ảnh cùng đợt chụp. Nếu có nhiều nguồn, bấm <strong>Huỷ</strong>, tách mỗi nguồn vào một thư mục rồi chọn thư mục cha.</p>`,
      confirmLabel: 'Vẫn gửi (1 nhóm)',
      onConfirm: () => {
        yes = true
      },
    })
    m.dialog.addEventListener('close', () => ok(yes))
  })
}

const dropHtml = () =>
  h`<div class="rounded-tile border-2 border-dashed border-line p-4 text-center text-sm text-muted transition-colors" data-drop>
    Thả ảnh, thư mục hoặc video vào đây.
  </div>`

/** Gắn ô kéo thả: thả xong gọi onPicks([{ kind, files }]) */
function dropZone(el, onPicks) {
  const on = (v) => el.classList.toggle('border-primary', v)
  el.addEventListener('dragover', (e) => {
    e.preventDefault()
    on(true)
  })
  el.addEventListener('dragleave', () => on(false))
  el.addEventListener('drop', async (e) => {
    e.preventDefault()
    on(false)
    const entries = [...e.dataTransfer.items].map((it) => it.webkitGetAsEntry?.()).filter(Boolean) // phải lấy trước await
    try {
      const picks = await droppedPicks(entries)
      if (picks.length) onPicks(picks)
      else toast('Không có ảnh hoặc video nào trong mục vừa thả.', 'danger')
    } catch (err) {
      toast(errorMessage(err), 'danger')
    }
  })
}

const RULES = [
  ['Ảnh', ['JPG, PNG hoặc WebP. Chuyển HEIC sang JPG trước khi tải.', 'Chọn ảnh cùng đợt chụp trong một lần để tạo một nhóm.']],
  ['Thư mục', ['Mỗi thư mục, kể cả thư mục con, là một nhóm.', 'Chọn thư mục cha hoặc thả nhiều thư mục cùng lúc.']],
  ['Video', ['Mỗi video H.264 là một nhóm. Quay quanh món 10–30 giây.', 'Hệ thống lấy 3 ảnh/giây, tối đa 90 ảnh.']],
]

function drawSamplesShell() {
  section(
    samplesEl,
    'Ảnh huấn luyện',
    baseCodes ? `Đã ẩn ${baseCodes.size} món gốc. Hệ thống tự loại ảnh trùng và gần trùng.` : 'Hệ thống tự loại ảnh trùng và gần trùng.',
    h`<div class="space-y-5">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-end">
        ${
          pickable().length
            ? h`<div class="flex min-w-0 flex-col gap-1.5 sm:w-80">
                <label for="sample-food" class="label">Món</label>
                <select id="sample-food" class="input">${pickable().map((f) => h`<option value="${f.food_id}" ${f.food_id === foodId ? h`selected` : ''}>${f.name} (${f.label}${f.not_dish ? ', không phải món' : ''})</option>`)}</select>
              </div>`
            : h`<p class="text-sm text-muted sm:self-center">Tạo món mới để thêm ảnh.</p>`
        }
        ${!DEMO && h`<button type="button" class="${btn(pickable().length ? 'secondary' : 'primary')}" data-new-food>${icon(Plus)}Món mới</button>`}
      </div>
      <div data-new-food-form class="empty:hidden"></div>
      ${
        pickable().length > 0 &&
        h`<div class="space-y-4 rounded-tile border border-line p-4 sm:p-5" data-add-panel>
          <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
            <p class="font-semibold text-fg">Thêm ảnh cho <span data-food-name>${pickable().find((f) => f.food_id === foodId)?.name ?? ''}</span></p>
            <div class="flex flex-wrap gap-2">
              <input type="file" accept="image/*" multiple hidden data-pick-images>
              <input type="file" accept="image/*" multiple webkitdirectory hidden data-pick-folder>
              <input type="file" accept="video/*" multiple hidden data-pick-video>
              <button type="button" class="${btn()}" data-open="images">${icon(ImagePlus)}Chọn ảnh</button>
              <button type="button" class="${btn()}" data-open="folder">${icon(FolderOpen)}Chọn thư mục</button>
              <button type="button" class="${btn()}" data-open="video">${icon(Film)}Chọn video</button>
            </div>
          </div>
          ${dropHtml()}
          ${rulesBox()}
          <div data-progress class="empty:hidden" role="status" aria-live="polite"></div>
        </div>`
      }
      <div data-call class="empty:hidden"></div>
      ${
        COLLECT &&
        h`<div class="rounded-tile border border-line p-4">
        <p class="text-sm font-semibold text-fg">Thu trên kiosk</p>
        <p class="mt-0.5 text-xs text-muted">Bấm Thu rồi bấm "Quét" trên kiosk và xoay đĩa. Ảnh đúng camera, ánh sáng của kiosk thật nên nhận tốt nhất.</p>
        ${
          devices.length
            ? h`<div class="mt-3 flex flex-col gap-2 sm:flex-row sm:items-center">
                <select class="input sm:w-64" aria-label="Kiosk" data-device>${devices.map((d) => h`<option value="${d.device_id}">${d.name}</option>`)}</select>
                <select class="input sm:w-32" aria-label="Thời gian thu" data-seconds><option value="30">30 giây</option><option value="60">60 giây</option></select>
                <button type="button" class="${btn('secondary')}" data-collect>${icon(Camera)}Thu</button>
                <p class="text-sm text-muted" data-collect-status role="status"></p>
              </div>`
            : h`<p class="mt-2 text-sm text-muted">Chưa có kiosk nào. Thêm ở trang <a href="/devices/" class="text-primary hover:underline">Thiết bị ESP</a>.</p>`
        }
      </div>`
      }
      <div data-grid></div>
    </div>`,
  )
  drawCall()
  samplesEl.querySelector('[data-new-food]')?.addEventListener('click', openNewFood)
  samplesEl.querySelector('#sample-food')?.addEventListener('change', (e) => {
    foodId = Number(e.target.value)
    samplesEl.querySelector('[data-food-name]').textContent = foods.find((f) => f.food_id === foodId)?.name ?? ''
    const q = new URLSearchParams(location.search)
    q.set('food', foodId)
    history.replaceState(null, '', `?${q}`)
    shown = GRID_STEP
    drawCall()
    loadSamples()
  })
  for (const kind of ['images', 'folder', 'video']) {
    const input = samplesEl.querySelector(`[data-pick-${kind}]`)
    if (!input) break // chưa có món mới: chưa có khối thêm ảnh
    samplesEl.querySelector(`[data-open="${kind}"]`).addEventListener('click', () => input.click())
    input.addEventListener('change', async () => {
      const files = [...input.files]
      input.value = ''
      if (files.length && (await xacNhanNhom(kind, files))) addFiles(kind, files)
    })
  }
  const drop = samplesEl.querySelector('[data-add-panel] [data-drop]')
  if (drop)
    dropZone(drop, async (picks) => {
      for (const q of picks) if (await xacNhanNhom(q.kind, q.files)) await addFiles(q.kind, q.files)
    })
  samplesEl.querySelector('[data-collect]')?.addEventListener('click', collect)
}

// ---- kêu gọi góp ảnh cho món đang chọn: người dùng app thấy trong màn chuông (GET /photo-calls) tới khi đủ số ảnh ----

let calls = null // null = chưa tải được, hoặc Go chưa có API này: không hiện ô kêu gọi

async function loadCalls() {
  try {
    calls = await api('/admin/photo-calls')
  } catch (err) {
    calls = null
    if (!notWired(err)) toast(`Chưa tải được lời kêu gọi góp ảnh. ${errorMessage(err)}`, 'danger')
  }
  drawCall()
}

function drawCall() {
  const el = samplesEl.querySelector('[data-call]')
  if (!el) return
  const food = foods.find((f) => f.food_id === foodId)
  if (!calls || !food || food.not_dish) return render(el, '')
  const call = calls.find((c) => c.food_id === foodId)
  render(
    el,
    h`<form class="flex flex-col gap-3 rounded-tile border border-line p-4 sm:p-5 lg:flex-row lg:items-end lg:justify-between" novalidate>
      <div class="min-w-0">
        <p class="font-semibold text-fg">Kêu gọi góp ảnh</p>
        <p class="mt-1 text-sm text-muted">${
          !call
            ? 'Người dùng app thấy lời nhờ trong màn chuông tới khi đủ số ảnh.'
            : call.received < call.target
              ? `Khách đã gửi ${call.received}/${call.target} ảnh, ${call.approved} ảnh được nhận.`
              : `Đã đủ ${call.received}/${call.target} ảnh, ${call.approved} ảnh được nhận. App không còn hiện lời nhờ này.`
        }</p>
      </div>
      <div class="flex flex-wrap items-end gap-2">
        <div class="flex flex-col gap-1.5">
          <label for="call-target" class="label">Số ảnh cần</label>
          <input id="call-target" type="number" inputmode="numeric" min="1" max="1000" value="${call?.target ?? 100}" class="input sm:w-28">
        </div>
        <button type="submit" class="${btn()}">${call ? 'Lưu số ảnh' : 'Mở lời kêu gọi'}</button>
        ${call && h`<button type="button" class="${btn('danger-ghost')}" data-close-call>Đóng</button>`}
      </div>
    </form>`,
  )
  const id = foodId
  const send = async (button, options, done) => {
    setBusy(button, true)
    try {
      await api(`/admin/photo-calls/${id}`, options)
      toast(done)
      await loadCalls()
    } catch (err) {
      toast(errorMessage(err), 'danger')
      setBusy(button, false)
    }
  }
  el.querySelector('form').addEventListener('submit', (e) => {
    e.preventDefault()
    const input = el.querySelector('#call-target')
    const target = Number(input.value)
    if (!Number.isInteger(target) || target < 1 || target > 1000) {
      toast('Số ảnh cần phải từ 1 đến 1000.', 'danger')
      return input.focus()
    }
    send(e.submitter, { method: 'PUT', body: { target } }, call ? 'Đã lưu số ảnh cần' : `Đã nhờ người dùng góp ảnh “${food.name}”`)
  })
  el.querySelector('[data-close-call]')?.addEventListener('click', (e) => send(e.currentTarget, { method: 'DELETE' }, 'Đã đóng lời kêu gọi. Ảnh đã gửi vẫn chờ duyệt.'))
}

// ---- tạo món mới ngay tại trang: tên tiếng Việt + nhãn chuẩn (giống AI to_dish_code) + kích cỡ + ảnh đại diện ----
// Các trường khác (mô tả, bản dịch, dị ứng…) bổ sung sau ở trang Món ăn. Khớp binding CreateRequest (Server/internal/food/dto.go).

let sizes = null

async function openNewFood() {
  const el = samplesEl.querySelector('[data-new-food-form]')
  if (el.childElementCount) return el.querySelector('input')?.focus()
  render(
    el,
    h`<form novalidate class="space-y-4 rounded-tile border border-line p-4 sm:p-5">
      <p class="font-semibold text-fg">Tạo món mới để dạy AI</p>
      <div data-form-error></div>
      <div class="grid gap-4 md:grid-cols-2">
        ${field('new-food-name', 'name', 'Tên món (tiếng Việt)', true, h`<input id="new-food-name" name="name" maxlength="255" placeholder="Tàu hũ nước đường" autocomplete="off" class="input">`)}
        ${field('new-food-label', 'label', 'Nhãn', true, h`<input id="new-food-label" name="label" maxlength="255" placeholder="tau_hu_nuoc_duong" spellcheck="false" autocomplete="off" class="input font-mono">`, 'Tự điền từ tên món, viết thường, không dấu, nối bằng dấu _.')}
      </div>
      <p class="text-sm empty:hidden" data-label-note role="status"></p>
      ${notDishField('new-food-not-dish')}
      <fieldset class="space-y-2">
        <legend class="label">Kích cỡ <span class="text-danger">*</span></legend>
        <div data-sizes>${loadingBlock('Đang tải kích cỡ…', 'py-4')}</div>
        <p class="field-error" data-error="sizes" role="alert"></p>
      </fieldset>
      ${field('new-food-images', 'images', 'Ảnh đại diện', true, h`<div data-images></div>`, 'Một ảnh bìa, không dùng để huấn luyện.')}
      <fieldset class="space-y-3 border-t border-line pt-4">
        <legend class="label">Ảnh dạy AI</legend>
        <p class="hint">Ảnh sẽ tải lên sau khi tạo món. Có thể thêm sau.</p>
        <div class="flex flex-wrap gap-2">
          <input type="file" accept="image/*" multiple hidden data-q-images>
          <input type="file" accept="image/*" multiple webkitdirectory hidden data-q-folder>
          <input type="file" accept="video/*" multiple hidden data-q-video>
          <button type="button" class="${btn()}" data-q-open="images">${icon(ImagePlus)}Chọn ảnh</button>
          <button type="button" class="${btn()}" data-q-open="folder">${icon(FolderOpen)}Chọn thư mục</button>
          <button type="button" class="${btn()}" data-q-open="video">${icon(Film)}Chọn video</button>
        </div>
        ${dropHtml()}
        <ul class="space-y-1 text-sm empty:hidden" data-queue></ul>
        ${rulesBox()}
      </fieldset>
      <div class="flex flex-col-reverse gap-2 border-t border-line pt-4 sm:flex-row sm:justify-end">
        <button type="button" class="${btn()}" data-cancel>Huỷ</button>
        <button type="submit" class="${btn('primary')}">${icon(Plus)}Tạo món</button>
      </div>
    </form>`,
  )
  const form = el.querySelector('form')
  const nameEl = form.elements.name
  const labelEl = form.elements.label
  const note = form.querySelector('[data-label-note]')
  let labelTouched = false
  // nhãn trùng (theo mã chuẩn) với món đã có, kể cả 30 món gốc: báo ngay khi gõ, server cũng trả 409
  const check = () => {
    const code = dishCode(labelEl.value)
    const same = code ? foods.find((f) => dishCode(f.label) === code) : null
    render(
      note,
      !code
        ? ''
        : same
          ? h`<span class="text-danger">Nhãn <code class="font-mono">${code}</code> đã có: món #${same.food_id} ${same.name}${isBase(same) ? ' (món gốc của model)' : ''}. Đặt nhãn khác${isBase(same) ? '' : ' hoặc chọn món đó trong danh sách'}.</span>`
          : h`<span class="text-muted">Nhãn sẽ lưu: <code class="font-mono text-fg">${code}</code></span>`,
    )
    return { code, same }
  }
  nameEl.addEventListener('input', () => {
    if (!labelTouched) labelEl.value = dishCode(nameEl.value)
    check()
  })
  labelEl.addEventListener('input', () => {
    labelTouched = labelEl.value !== ''
    check()
  })
  labelEl.addEventListener('blur', () => {
    labelEl.value = dishCode(labelEl.value) || labelEl.value
    check()
  })
  form.querySelector('[data-cancel]').addEventListener('click', () => render(el, ''))
  // ảnh dạy AI chọn trước khi có món: giữ lại, tạo món xong thì gửi lần lượt (mỗi lựa chọn đi theo quy tắc nhóm của addFiles)
  const queue = []
  const queueEl = form.querySelector('[data-queue]')
  const drawQueue = () => {
    render(
      queueEl,
      queue.map(
        (q, i) => h`<li class="flex items-center gap-2"><span aria-hidden="true">-</span><span class="text-fg">${describePick(q.kind, q.files)}</span><button type="button" class="text-xs text-muted underline hover:text-danger" data-unqueue="${i}">Bỏ</button></li>`,
      ),
    )
    queueEl.querySelectorAll('[data-unqueue]').forEach((b) =>
      b.addEventListener('click', () => {
        queue.splice(Number(b.dataset.unqueue), 1)
        drawQueue()
      }),
    )
  }
  for (const kind of ['images', 'folder', 'video']) {
    const input = form.querySelector(`[data-q-${kind}]`)
    form.querySelector(`[data-q-open="${kind}"]`).addEventListener('click', () => input.click())
    input.addEventListener('change', async () => {
      const files = [...input.files]
      input.value = ''
      if (files.length && (await xacNhanNhom(kind, files))) queue.push({ kind, files })
      drawQueue()
    })
  }
  dropZone(form.querySelector('[data-drop]'), async (picks) => {
    for (const q of picks) if (await xacNhanNhom(q.kind, q.files)) queue.push(q)
    drawQueue()
  })
  const images = imageUploader(form.querySelector('[data-images]'), { id: 'new-food-images', max: 3 })
  nameEl.focus()
  const sizesEl = form.querySelector('[data-sizes]')
  try {
    sizes ??= await api('/sizes', { auth: false })
    const preset = sizes.some((x) => x.code === 'M') ? 'M' : sizes[0]?.code
    render(
      sizesEl,
      h`<div class="flex flex-wrap gap-3">${sizes.map(
        (x) => h`<label class="flex min-h-11 cursor-pointer items-center gap-2 rounded-tile border border-line px-4 py-2"><input type="checkbox" data-size value="${x.code}" ${x.code === preset ? h`checked` : ''}><span>${x.code} – ${x.name}</span></label>`,
      )}</div>`,
    )
  } catch (err) {
    render(sizesEl, alertBox(errorMessage(err), 'danger'))
  }

  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    const name = nameEl.value.trim()
    const { code, same } = check()
    const chosen = [...form.querySelectorAll('[data-size]:checked')].map((c) => c.value)
    const notDish = form.elements.not_dish.checked ? { not_dish: true } : {}
    const ok = showFieldErrors(form, {
      name: !name ? 'Nhập tên món' : null,
      label: !code ? 'Nhãn phải có chữ cái hoặc chữ số không dấu (a–z, 0–9)' : same ? 'Nhãn này đã có' : null,
      sizes: !chosen.length ? 'Chọn ít nhất 1 kích cỡ' : null,
      images: !images.value.length ? 'Thêm 1 ảnh đại diện cho món' : null,
    })
    if (!ok || images.uploading) return
    const submit = form.querySelector('[type=submit]')
    setBusy(submit, true)
    render(form.querySelector('[data-form-error]'), '')
    try {
      const food = await api('/admin/foods', {
        method: 'POST',
        body: { name, label: code, search_key: [...new Set([name.toLowerCase(), code.replace(/_/g, ' ')])], image_urls: images.value, sizes: chosen, ...notDish },
      })
      foods.push({ food_id: food.food_id, name: food.name ?? name, label: food.label ?? code, ...notDish })
      foodId = food.food_id
      const q = new URLSearchParams(location.search)
      q.set('food', foodId)
      history.replaceState(null, '', `?${q}`)
      toast(queue.length ? `Đã tạo món “${name}”. Đang gửi ảnh dạy AI…` : `Đã tạo món “${name}”. Giờ thêm ảnh dạy AI cho món này.`)
      shown = GRID_STEP
      drawSamplesShell()
      drawPhotos()
      loadSamples()
      for (const q of queue) await addFiles(q.kind, q.files)
    } catch (err) {
      if (isApiError(err, 409)) showFieldErrors(form, { label: err.message })
      else render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
      setBusy(submit, false)
    }
  })
}

async function loadSamples() {
  const grid = samplesEl.querySelector('[data-grid]')
  const req = ++samplesReq
  if (!foodId) return render(grid, emptyState({ art: 'bowl', title: 'Chưa có món mới', description: 'Bấm Món mới để tạo món, rồi thêm ảnh cho món đó.' }))
  render(grid, loadingBlock('Đang tải ảnh…', 'py-8'))
  let r
  try {
    r = await api(`/admin/foods/${foodId}/training-samples`)
  } catch (err) {
    if (req === samplesReq) failed(grid, err, 'GET /admin/foods/:id/training-samples', loadSamples)
    return
  }
  if (req !== samplesReq) return
  samples = r
  drawGrid()
}

function drawGrid() {
  const grid = samplesEl.querySelector('[data-grid]')
  const s = samples
  // ready / reason do AI tính bằng đúng phép kiểm của lượt train (cả tập val / test / train); AI cũ không có thì xét số ảnh, số nhóm
  const ready = s.ready ?? (s.count >= s.min_images && s.groups >= s.min_groups)
  render(
    grid,
    h`<div class="flex flex-wrap items-center gap-2 text-sm">
      <span class="font-semibold text-fg tabular">${s.count} ảnh · ${s.groups} nhóm</span>
      ${ready ? badge('Sẵn sàng huấn luyện', 'success') : badge('Chưa đủ dữ liệu', 'warning')}
      ${!ready && s.reason && h`<span class="text-muted">${s.reason}</span>`}
    </div>
    <p class="mt-1 text-xs text-muted">Cần ít nhất ${s.min_images} ảnh từ ${s.min_groups} nhóm khác nhau và đủ ảnh kiểm tra.</p>
    ${
      !s.samples.length
        ? h`<p class="mt-3 text-sm text-muted">Món này chưa có ảnh huấn luyện.</p>`
        : h`<ul class="mt-4 grid grid-cols-4 gap-2 sm:grid-cols-6 lg:grid-cols-10">${s.samples.slice(0, shown).map(
            (x, i) => h`<li class="group relative overflow-hidden rounded-tile ring-1 ring-edge">
              <div class="aspect-square bg-subtle" data-thumb="${i}"></div>
              <button type="button" class="absolute top-1 right-1 grid size-7 place-items-center rounded-full bg-ink/70 text-paper opacity-100 hover:bg-ink/90 sm:opacity-0 sm:group-hover:opacity-100 sm:focus:opacity-100" data-remove="${i}" aria-label="Xoá ảnh ${i + 1}">${icon(X, 'size-3.5')}</button>
            </li>`,
          )}</ul>
          ${s.samples.length > shown && h`<button type="button" class="${btn('secondary', 'sm', 'mt-3')}" data-more>Hiện thêm (${s.samples.length - shown} ảnh)</button>`}`
    }`,
  )
  grid.querySelector('[data-more]')?.addEventListener('click', () => {
    shown += GRID_STEP
    drawGrid()
  })
  grid.querySelectorAll('[data-remove]').forEach((b) =>
    b.addEventListener('click', async () => {
      const x = s.samples[Number(b.dataset.remove)]
      setBusy(b, true)
      try {
        await api(`/admin/foods/${foodId}/training-samples/${x.sha1}`, { method: 'DELETE' })
        loadSamples()
      } catch (err) {
        toast(errorMessage(err), 'danger')
        setBusy(b, false)
      }
    }),
  )
  fillThumbs(grid, s)
}

/** Ảnh nhỏ tải lần lượt bằng phiên admin (GET .../training-samples/:sha1.jpg). s: kết quả đã vẽ lưới, dừng khi đã có kết quả khác */
async function fillThumbs(grid, s) {
  const id = foodId
  for (const el of grid.querySelectorAll('[data-thumb]')) {
    if (s !== samples || !el.isConnected) return
    const x = s.samples[Number(el.dataset.thumb)]
    if (!thumbUrls.has(x.sha1)) {
      try {
        thumbUrls.set(x.sha1, URL.createObjectURL(await apiBlob(`/admin/foods/${id}/training-samples/${x.sha1}.jpg`)))
      } catch {
        continue
      }
    }
    if (s !== samples || !el.isConnected) return
    render(el, thumb(thumbUrls.get(x.sha1), `Ảnh huấn luyện, nhóm ${x.group}`, 'size-full'))
  }
}

// ---- thu nhỏ ảnh / tách khung video trong trình duyệt ----

function shrink(source, w, h) {
  const k = Math.min(1, SHORT_SIDE / Math.min(w, h))
  const canvas = document.createElement('canvas')
  canvas.width = Math.round(w * k)
  canvas.height = Math.round(h * k)
  canvas.getContext('2d').drawImage(source, 0, 0, canvas.width, canvas.height)
  return new Promise((ok, fail) => canvas.toBlob((b) => (b ? ok(b) : fail(new Error('Không nén được ảnh'))), 'image/jpeg', QUALITY))
}

async function shrinkImage(file) {
  const bmp = await createImageBitmap(file, { imageOrientation: 'from-image' })
  try {
    return await shrink(bmp, bmp.width, bmp.height)
  } finally {
    bmp.close()
  }
}

/** Đợi sự kiện `name` của video; video báo lỗi hoặc quá VIDEO_WAIT thì ném Error(message) */
function videoEvent(video, name, message) {
  const stop = new AbortController()
  let timer
  return new Promise((ok, fail) => {
    const bad = () => fail(new Error(message))
    video.addEventListener(name, ok, { signal: stop.signal })
    video.addEventListener('error', bad, { signal: stop.signal })
    timer = setTimeout(bad, VIDEO_WAIT)
  }).finally(() => {
    clearTimeout(timer)
    stop.abort()
  })
}

/** Khung đều nhau trên cả video: 3 khung/giây, tối đa 90 khung */
async function videoFrames(file, onFrame) {
  const video = document.createElement('video')
  video.muted = true
  video.preload = 'auto'
  video.src = URL.createObjectURL(file)
  try {
    await videoEvent(video, 'loadeddata', `Trình duyệt không đọc được “${file.name}”. Video iPhone (HEVC) hãy quay ở chế độ Tương thích nhất (H.264).`)
    if (!Number.isFinite(video.duration) || !video.videoWidth) throw new Error(`Không đọc được độ dài video “${file.name}”.`)
    const n = Math.max(1, Math.min(VIDEO_MAX_FRAMES, Math.floor(video.duration * VIDEO_FPS)))
    const out = []
    for (let i = 0; i < n; i++) {
      video.currentTime = ((i + 0.5) * video.duration) / n
      await videoEvent(video, 'seeked', `Video “${file.name}” bị hỏng hoặc thiếu đoạn: không đọc được khung ${i + 1}/${n}. Hãy xuất lại video rồi chọn lại.`)
      out.push(await shrink(video, video.videoWidth, video.videoHeight))
      onFrame(i + 1, n)
    }
    return out
  } finally {
    URL.revokeObjectURL(video.src)
  }
}

const progressEl = () => samplesEl.querySelector('[data-progress]')
const showProgress = (text, done = 0, total = 0) =>
  render(
    progressEl(),
    h`<div class="rounded-tile bg-subtle p-3 text-sm text-fg">
      <p>${text}</p>
      ${total > 0 && h`<progress class="mt-2 h-2 w-full accent-[var(--color-moss)]" max="${total}" value="${done}"></progress>`}
    </div>`,
  )

let busy = false

/** Giờ máy dạng 20261127-013512: tên nhóm cho 1 lần chọn ảnh */
const stamp = () => {
  const d = new Date()
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`
}

async function addFiles(kind, files) {
  if (busy) return toast('Đang gửi ảnh, đợi lượt trước xong.', 'danger')
  busy = true
  const id = foodId
  const food = foods.find((f) => f.food_id === id)
  const buttons = samplesEl.querySelectorAll('[data-open], #sample-food')
  buttons.forEach((b) => (b.disabled = true))
  const sum = { added: 0, duplicate: 0, near_duplicate: 0, failed: 0 }
  try {
    // mỗi phần = 1 nhóm: 1 lần chọn ảnh, 1 thư mục (kể cả thư mục con) hoặc 1 video. Ảnh cùng đợt chụp phải chung 1 nhóm,
    // không thì ảnh gần giống nhau rơi cả vào train lẫn test (điểm test cao giả) và luật "≥ 5 nhóm" qua mà không có 5 bối cảnh
    const parts = []
    if (kind === 'video') {
      for (const [vi, f] of files.entries()) {
        const blobs = await videoFrames(f, (i, n) => showProgress(`Đang tách khung video ${vi + 1}/${files.length}: ${i}/${n}`, i, n))
        // group cố định theo file (tên + dung lượng + lúc sửa): gửi lại đúng video này (vd sau khi lỗi giữa chừng) vẫn là 1 nhóm,
        // khung đã lưu thì AI báo trùng
        parts.push({ blobs, group: `video-${f.lastModified}-${f.size}-${dishCode(f.name).slice(0, 40)}` })
      }
    } else {
      const images = files.filter((f) => f.type.startsWith('image/'))
      if (!images.length) throw new Error('Không có file ảnh nào trong lựa chọn.')
      const byGroup = new Map()
      const pick = `anh-${stamp()}`
      for (const f of images) {
        // thư mục: tên nhóm cố định theo đường dẫn thư mục chứa ảnh, gửi lại cùng thư mục vẫn vào đúng nhóm cũ
        const g = kind === 'folder' ? `thu-muc-${dishCode(dirOf(f)).slice(0, 60) || 'goc'}` : pick
        if (!byGroup.has(g)) byGroup.set(g, [])
        byGroup.get(g).push(f)
      }
      let done = 0
      for (const [group, list] of byGroup) {
        const blobs = []
        for (const f of list) {
          done++
          showProgress(`Đang thu nhỏ ảnh ${done}/${images.length}`, done, images.length)
          try {
            blobs.push(await shrinkImage(f))
          } catch {
            sum.failed++ // vd HEIC: Chrome không giải mã được
          }
        }
        parts.push({ blobs, group })
      }
    }
    const total = parts.reduce((n, p) => n + p.blobs.length, 0)
    let sent = 0
    for (const p of parts) {
      for (let i = 0; i < p.blobs.length; i += BATCH) {
        const form = new FormData()
        p.blobs.slice(i, i + BATCH).forEach((b, j) => form.append('image', b, `${i + j}.jpg`))
        const r = await api(`/admin/foods/${id}/training-samples`, { method: 'POST', body: form, query: { group: p.group } })
        sum.failed += r.invalid ?? 0
        sum.added += r.added
        sum.duplicate += r.duplicate
        sum.near_duplicate += r.near_duplicate
        sent += Math.min(BATCH, p.blobs.length - i)
        showProgress(`Đang gửi ${sent}/${total} · thêm ${sum.added} · trùng ${sum.duplicate + sum.near_duplicate}`, sent, total)
      }
    }
    showProgress(
      `Xong cho “${food?.name}” (${parts.length} nhóm): thêm ${sum.added} ảnh, bỏ ${sum.duplicate} trùng, ${sum.near_duplicate} gần trùng${sum.failed ? `, ${sum.failed} không đọc được` : ''}.`,
    )
  } catch (err) {
    // các đợt gửi trước lỗi đã được lưu: báo số ảnh đó, gửi lại cùng file thì phần đã lưu thành "trùng"
    const saved = sum.added ? `Đã lưu ${sum.added} ảnh trước khi lỗi, chọn lại đúng các file đó để gửi tiếp. ` : ''
    render(progressEl(), alertBox(saved + (notWired(err) ? `Backend chưa có POST /admin/foods/:id/training-samples (xem ${DOC}).` : errorMessage(err)), 'danger'))
  } finally {
    buttons.forEach((b) => (b.disabled = false))
    busy = false
  }
  if (id === foodId) loadSamples() // cả khi lỗi giữa chừng: các đợt đã lưu hiện ngay trên lưới
}

// ---- thu trên kiosk ----

async function collect() {
  const b = samplesEl.querySelector('[data-collect]')
  const status = samplesEl.querySelector('[data-collect-status]')
  const deviceId = samplesEl.querySelector('[data-device]').value
  const id = foodId
  setBusy(b, true)
  try {
    let st = await api(`/admin/devices/${deviceId}/collect`, { method: 'POST', body: { food_id: id, seconds: Number(samplesEl.querySelector('[data-seconds]').value) } })
    while (st.active) {
      const left = Math.max(0, Math.round((new Date(st.until) - Date.now()) / 1000))
      render(status, `Đang thu: ${st.saved} khung · còn ${left} giây. Bấm "Quét" trên kiosk.`)
      await new Promise((ok) => setTimeout(ok, 1000))
      st = await api(`/admin/devices/${deviceId}/collect`)
    }
    render(status, `Đã thu ${st.saved} khung.`)
    if (id === foodId) loadSamples()
  } catch (err) {
    render(status, notWired(err) ? 'Backend chưa có /admin/devices/:id/collect.' : errorMessage(err))
  }
  setBusy(b, false)
}

// ================= duyệt ảnh từ scan người dùng đã xác nhận =================

const candEl = document.getElementById('candidates')
const CAND_SIZE = 12
let cand = { items: [], total: 0 }
const judging = new Set() // scan_id đang gửi Nhận/Bỏ: khoá cả hai nút, kể cả khi danh sách vẽ lại giữa chừng

/** Tải thêm một trang của danh sách chờ duyệt; key: tên trường mã của ảnh */
async function nextPage(path, list, key) {
  // ảnh đã Nhận/Bỏ rời khỏi danh sách của server: tính trang theo số ảnh còn hiện (không bỏ sót), lọc ảnh trùng
  // ảnh mới chen lên đầu đẩy ảnh cũ xuống: trang toàn ảnh trùng thì sang trang sau, hết danh sách thì lấy lại trang 1
  const seen = new Set(list.items.map((x) => x[key]))
  let page = Math.floor(list.items.length / CAND_SIZE) + 1
  for (;;) {
    const r = await api(path, { query: { page, size: CAND_SIZE } })
    const fresh = r.items.filter((x) => !seen.has(x[key]))
    if (fresh.length || page === 1) return { items: [...list.items, ...fresh], total: r.total }
    page = r.items.length < CAND_SIZE ? 1 : page + 1
  }
}

async function loadCandidates(more = false) {
  if (!more) {
    cand = { items: [], total: 0 }
    section(candEl, 'Duyệt ảnh quét', '', loadingBlock('Đang tải ảnh quét…', 'py-8'))
  }
  try {
    cand = await nextPage('/admin/training-candidates', cand, 'scan_id')
  } catch (err) {
    if (!DEMO && notWired(err)) return (candEl.hidden = true) // Go chưa có API này: ẩn cả thẻ thay vì khung vàng (?demo=1 vẫn hiện)
    return failed(candEl.querySelector('[data-body]'), err, 'GET /admin/training-candidates', () => loadCandidates())
  }
  drawCandidates()
}

function drawCandidates() {
  section(
    candEl,
    `Duyệt ảnh quét${cand.total ? ` (${cand.total})` : ''}`,
    'Chỉ nhận ảnh rõ và đúng món để huấn luyện.',
    !cand.items.length
      ? h`<p class="text-sm text-muted">Không còn ảnh chờ duyệt.</p>`
      : h`<ul class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">${cand.items.map(
          (c, i) => h`<li class="overflow-hidden rounded-tile ring-1 ring-edge">
            ${thumb(c.image_url, `Scan #${c.scan_id}: ${c.food_name}`, 'aspect-[4/3]')}
            <div class="space-y-2 p-3">
              <div><p class="truncate font-display font-bold text-fg">${c.food_name}</p><p class="text-xs text-muted">#${c.scan_id} · ${c.source} · ${formatDateTime(c.confirmed_at)}</p></div>
              <div class="flex flex-wrap gap-2">
                <button type="button" class="${btn('danger-ghost', 'sm', 'flex-1')}" data-judge="${i}" data-approve="0" ${judging.has(c.scan_id) && 'disabled'}>${icon(Trash2)}Bỏ</button>
                <button type="button" class="${btn('primary', 'sm', 'flex-1')}" data-judge="${i}" data-approve="1" ${judging.has(c.scan_id) && 'disabled'}>${icon(Check)}Nhận</button>
              </div>
            </div>
          </li>`,
        )}</ul>
        ${cand.items.length < cand.total && h`<button type="button" class="${btn('secondary', 'sm', 'mt-4')}" data-more>Tải thêm</button>`}`,
  )
  candEl.querySelector('[data-more]')?.addEventListener('click', (e) => {
    setBusy(e.currentTarget, true)
    loadCandidates(true)
  })
  candEl.querySelectorAll('[data-judge]').forEach((b) =>
    b.addEventListener('click', async () => {
      const c = cand.items[Number(b.dataset.judge)]
      const approve = b.dataset.approve === '1'
      judging.add(c.scan_id)
      b.parentElement.querySelectorAll('button').forEach((x) => (x.disabled = true))
      setBusy(b, true)
      let keep = false
      try {
        await api(`/admin/training-candidates/${c.scan_id}`, { method: 'POST', body: { approve } })
        if (approve && c.food_id === foodId) loadSamples()
      } catch (err) {
        toast(errorMessage(err), 'danger')
        keep = !isApiError(err, 404) && !isApiError(err, 409) // 404/409: ảnh đã được duyệt/bỏ ở nơi khác, cũng rời danh sách
      }
      judging.delete(c.scan_id)
      if (!keep) {
        cand.items = cand.items.filter((x) => x !== c)
        cand.total--
      }
      drawCandidates()
    }),
  )
}

// ================= ảnh khách góp: báo "Không có trong này", màn Chưa rõ, lời kêu gọi góp ảnh =================

const photosEl = document.getElementById('photos')
let photos = { items: [], total: 0 }
const judgingPhotos = new Set()

/** Gọi sau khi có danh sách món (initSamples): thẻ này cần ô chọn món */
async function loadPhotos(more = false) {
  photosEl.hidden = false
  if (!more) {
    photos = { items: [], total: 0 }
    section(photosEl, 'Ảnh khách góp', '', loadingBlock('Đang tải ảnh khách góp…', 'py-8'))
  }
  try {
    photos = await nextPage('/admin/training-photos', photos, 'photo_id')
  } catch (err) {
    if (!DEMO && notWired(err)) return (photosEl.hidden = true)
    return failed(photosEl.querySelector('[data-body]'), err, 'GET /admin/training-photos', () => loadPhotos())
  }
  drawPhotos()
}

const photoCard = (p, i) => {
  const said = p.food_name || p.name
  const busy = judgingPhotos.has(p.photo_id)
  return h`<li class="flex flex-col overflow-hidden rounded-tile ring-1 ring-edge">
    <a href="${p.image_url}" target="_blank" rel="noreferrer noopener" aria-label="Xem ảnh góp #${p.photo_id} cỡ lớn (tab mới)">${thumb(p.image_url, said ? `Khách ghi: ${said}` : 'Khách không ghi tên món', 'aspect-[4/3]')}</a>
    <div class="flex flex-1 flex-col gap-3 p-3">
      <div>
        <p class="font-display font-bold break-words text-fg">${said || 'Khách không ghi tên món'}</p>
        <p class="text-xs text-muted">${p.predicted ? `AI đoán ${p.predicted} ${percent(p.confidence)} · ` : ''}${formatDateTime(p.created_at)}</p>
      </div>
      <div class="mt-auto flex flex-col gap-1.5">
        <label for="photo-dish-${p.photo_id}" class="label">Nhận vào món</label>
        <select id="photo-dish-${p.photo_id}" class="input" data-dish="${i}" ${busy && 'disabled'}>
          <option value="0">Chọn món</option>
          ${foods.map((f) => h`<option value="${f.food_id}" ${f.food_id === p.dish && 'selected'}>${f.name}${f.not_dish ? ' (không phải món)' : ''}</option>`)}
        </select>
        <p class="text-xs text-muted" data-base-note ${!foods.some((f) => f.food_id === p.dish && isBase(f)) && 'hidden'}>Món gốc: ảnh được cất lại, nhưng AI chưa học ảnh khách của món này.</p>
      </div>
      <div class="flex flex-wrap gap-2">
        <button type="button" class="${btn('danger-ghost', 'sm', 'flex-1')}" data-photo="${i}" data-approve="0" ${busy && 'disabled'}>${icon(Trash2)}Bỏ</button>
        <button type="button" class="${btn('primary', 'sm', 'flex-1')}" data-photo="${i}" data-approve="1" ${busy && 'disabled'}>${icon(Check)}Nhận</button>
      </div>
    </div>
  </li>`
}

function drawPhotos() {
  for (const p of photos.items) p.dish ||= guessDish(p, foods) // món đang chọn trong ô; admin đổi thì giữ qua các lần vẽ lại
  section(
    photosEl,
    `Ảnh khách góp${photos.total ? ` (${photos.total})` : ''}`,
    'Người dùng app gửi khi máy nhận sai hoặc chưa rõ món. Kiểm lại món rồi mới nhận; ảnh mờ hoặc có mặt người thì bỏ.',
    !photos.items.length
      ? h`<p class="text-sm text-muted">Không có ảnh chờ duyệt.</p>`
      : h`<ul class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">${photos.items.map(photoCard)}</ul>
        ${photos.items.length < photos.total && h`<button type="button" class="${btn('secondary', 'sm', 'mt-4')}" data-more>Tải thêm</button>`}`,
  )
  photosEl.querySelector('[data-more]')?.addEventListener('click', (e) => {
    setBusy(e.currentTarget, true)
    loadPhotos(true)
  })
  photosEl.querySelectorAll('[data-dish]').forEach((el) =>
    el.addEventListener('change', () => {
      const p = photos.items[Number(el.dataset.dish)]
      p.dish = Number(el.value)
      el.parentElement.querySelector('[data-base-note]').hidden = !foods.some((f) => f.food_id === p.dish && isBase(f))
    }),
  )
  photosEl.querySelectorAll('[data-photo]').forEach((b) => b.addEventListener('click', () => judgePhoto(photos.items[Number(b.dataset.photo)], b)))
}

async function judgePhoto(p, b) {
  const approve = b.dataset.approve === '1'
  const card = b.closest('li')
  if (approve && !p.dish) {
    toast('Chọn món cho ảnh này trước khi nhận.', 'danger')
    return card.querySelector('select').focus()
  }
  judgingPhotos.add(p.photo_id)
  card.querySelectorAll('button, select').forEach((x) => (x.disabled = true))
  setBusy(b, true)
  let keep = false
  try {
    await api(`/admin/training-photos/${p.photo_id}`, { method: 'POST', body: approve ? { approve, food_id: p.dish } : { approve } })
    if (approve && p.dish === foodId) loadSamples()
    loadCalls() // số ảnh của lời kêu gọi đổi theo
  } catch (err) {
    toast(errorMessage(err), 'danger')
    keep = !isApiError(err, 409) && !/^photo not found$/i.test(err.code) // đã duyệt ở nơi khác, hoặc người gửi vừa xoá tài khoản: cũng rời danh sách
  }
  judgingPhotos.delete(p.photo_id)
  if (!keep) {
    photos.items = photos.items.filter((x) => x !== p)
    photos.total--
  }
  drawPhotos()
}

drawTrain()
drawJobs()
drawVersions()
const initialLabels = loadModels()
loadJobs()
initSamples()
loadCandidates()
// bấm Quay lại từ trang Báo cáo: trình duyệt có thể đưa ra trang cũ đã nhớ, lúc đó phiên bản đang dùng có thể đã đổi
addEventListener('pageshow', (e) => e.persisted && reloadAll())
