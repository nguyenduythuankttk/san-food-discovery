import { Camera, CameraOff, CircleCheck, LoaderCircle, RotateCw } from 'lucide'
import { AI_ORIGIN, LIVE_VIDEO_URL, api, getLiveResult } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { alertBox, badge, btn, emptyState, formatDateTime, h, icon, loadingBlock, render, setBusy, showError, thumb } from '../shared/ui.js'

initAdmin('live')

const STATUS = {
  waiting: { label: 'Đang chờ hình từ camera', tone: 'neutral' },
  lost: { label: 'Mất tín hiệu camera', tone: 'danger' },
  none: { label: 'Chưa nhận diện được', tone: 'neutral' },
  confirming: { label: 'Đang xác nhận', tone: 'warning' },
  confirmed: { label: 'Đã chốt món', tone: 'success' },
}

const percent = (v) => `${(v * 100).toFixed(1)}%`
// số đặt cạnh ngưỡng: dưới ngưỡng thì không bao giờ hiện bằng ngưỡng (59.96% không thành "60.0% (ngưỡng 60.0%)")
const percentVs = (v, t) => (v >= t ? percent(v) : `${Math.min(Math.floor(v * 1000), Math.round(t * 1000) - 1) / 10}%`.replace(/^(-?\d+)%$/, '$1.0%'))

/** Thanh độ tin cậy, vạch dọc là ngưỡng (dưới ngưỡng = không nhận diện được) */
const confidenceBar = (value, threshold) => h`
  <div class="relative h-2.5 overflow-hidden rounded-full bg-subtle">
    <div class="h-full rounded-full transition-[width] duration-300 ${value >= threshold ? 'bg-brick' : 'bg-brick/45'}" style="width: ${Math.min(100, value * 100)}%"></div>
    <div class="absolute inset-y-0 w-0.5 bg-fg/60" style="left: ${threshold * 100}%" aria-hidden="true"></div>
  </div>`

// ================= video =================

const video = document.getElementById('video')
let videoState = null // 'up' | 'down' | 'failed'

function drawVideo(state, liveStatus) {
  if (state !== videoState) {
    videoState = state
    if (state === 'up') {
      // AI service bật lại thì gắn img mới để trình duyệt mở lại luồng video
      render(
        video,
        h`<img src="${LIVE_VIDEO_URL}" alt="Video trực tiếp từ camera" class="size-full object-contain">
          <!-- model chỉ nhìn ô vuông giữa khung (resize 256 rồi cắt 224): 224/256 = 87,5% cạnh ngắn -->
          <div class="pointer-events-none absolute top-1/2 left-1/2 aspect-square h-[87.5%] -translate-1/2 rounded-lg border-2 border-dashed border-paper/75" aria-hidden="true"></div>
          <p class="absolute inset-x-0 bottom-0 bg-indigo/88 px-4 py-2 text-center text-sm text-paper empty:hidden" data-overlay></p>`,
      )
      video.querySelector('img').addEventListener('error', () => drawVideo('failed'))
    } else {
      render(
        video,
        h`<div class="grid size-full place-items-center px-6 text-center text-sm text-paper/85"><div class="flex flex-col items-center gap-3">
          ${icon(CameraOff, 'size-8')}<p>Không mở được video.</p>
          ${state === 'failed' && h`<button type="button" class="${btn('secondary', 'sm')}" data-retry>${icon(RotateCw)}Thử lại</button>`}
        </div></div>`,
      )
      video.querySelector('[data-retry]')?.addEventListener('click', () => drawVideo('up'))
    }
  }
  const overlay = video.querySelector('[data-overlay]')
  if (overlay) overlay.textContent = liveStatus === 'waiting' || liveStatus === 'lost' ? STATUS[liveStatus].label : ''
}

// ================= trạng thái nhận diện =================

const statusEl = document.getElementById('status')
const promptEl = document.getElementById('camera-prompt')
const camera = document.getElementById('camera')
const isLocal = (host) => ['localhost', '127.0.0.1', '[::1]'].includes(host)
// Trên trang công khai, localhost là máy của người xem. Chỉ gọi camera cục bộ khi họ chọn kết nối.
const localDemo = isLocal(new URL(AI_ORIGIN, location.origin).hostname) && !isLocal(location.hostname)

function offerLocalCamera(failed = false) {
  camera.hidden = true
  promptEl.classList.remove('hidden')
  render(promptEl, h`<div class="flex flex-wrap items-center justify-between gap-4">
    <div class="min-w-0">
      <h2 class="text-[1.375rem] text-fg">${failed ? 'Chưa kết nối được camera' : 'Camera trên máy này'}</h2>
      <p class="mt-1 text-sm wrap-anywhere text-muted">Để xem trực tiếp, chạy <code>demo_web.py</code> trên máy này (${AI_ORIGIN}).</p>
    </div>
    <button type="button" class="${btn('secondary')}" data-connect>${icon(Camera)}${failed ? 'Thử lại' : 'Kết nối camera'}</button>
  </div>`)
  promptEl.querySelector('[data-connect]').addEventListener('click', (event) => {
    setBusy(event.currentTarget, true)
    pollLive()
  })
}

function drawStatus(d) {
  const { label, tone } = STATUS[d.status]
  const shown = d.status === 'confirmed' ? d.confirmed : d.status === 'confirming' ? d.current : null
  const streak = Math.min(d.streak, d.confirm_frames)
  render(
    statusEl,
    h`<div class="space-y-5 p-5 sm:p-6">
      <div class="flex items-center justify-between gap-3">${badge(label, tone)}${d.infer_ms != null && h`<span class="text-xs text-muted tabular">${d.infer_ms} ms/lần đoán</span>`}</div>
      <div>
        <p class="font-display text-[2rem] leading-tight font-extrabold text-fg">${shown ? shown.name : 'Không phải món ăn / chưa rõ'}</p>
        ${d.current && h`<div class="mt-3 space-y-1.5">
          <div class="flex justify-between text-xs text-muted"><span>Độ tin cậy khung hiện tại</span><span class="tabular">${percentVs(d.current.confidence, d.threshold)} (ngưỡng ${percent(d.threshold)})</span></div>
          ${confidenceBar(d.current.confidence, d.threshold)}
        </div>`}
        <div class="mt-3 flex items-center gap-1.5" aria-label="Xác nhận ${streak}/${d.confirm_frames} lần">
          ${Array.from({ length: d.confirm_frames }, (_, i) => h`<span class="size-2.5 rounded-full ${i < d.streak ? 'bg-turmeric ring-1 ring-ink' : 'ring-1 ring-ink/40'}"></span>`)}
          <span class="ml-1 text-xs text-muted tabular">${streak}/${d.confirm_frames}</span>
        </div>
      </div>
      <div>
        <h3 class="mb-2 text-sm font-semibold text-fg">Top 3 khung hiện tại</h3>
        <ul class="space-y-2">${d.top3.map(
          (dish) => h`<li class="space-y-1"><div class="flex justify-between text-sm"><span>${dish.name}</span><span class="text-muted tabular">${percent(dish.confidence)}</span></div>${confidenceBar(dish.confidence, d.threshold)}</li>`,
        )}</ul>
      </div>
      ${d.confirmed && h`<p class="flex items-center gap-2 rounded-tile bg-success-soft px-3 py-2 text-sm text-success">${icon(CircleCheck)}Chốt ${d.confirmed.name} (${percent(d.confirmed.confidence)}) lúc ${d.confirmed.time}</p>`}
    </div>`,
  )
}

async function pollLive() {
  try {
    const live = await getLiveResult()
    promptEl.classList.add('hidden')
    camera.hidden = false
    drawVideo(videoState === 'failed' ? 'failed' : 'up', live.status)
    drawStatus(live)
    render('#report-warning', live.report_to_go === false ? alertBox('Thiếu khoá thiết bị. Kết quả mới chưa được lưu.', 'warning') : '')
    setTimeout(pollLive, 500)
  } catch (err) {
    render('#report-warning', '')
    if (localDemo) {
      videoState = null
      render(video, '')
      return offerLocalCamera(true)
    }
    drawVideo('down')
    showError(statusEl, err, () => {
      clearTimeout(liveTimer)
      connect()
    }, 'Chưa kết nối được camera')
    // AI service tắt thì hỏi thưa lại, đỡ spam lỗi
    liveTimer = setTimeout(pollLive, 3000)
  }
}
let liveTimer
function connect() {
  render(statusEl, loadingBlock('Đang kết nối camera…'))
  pollLive()
}
if (localDemo) offerLocalCamera()
else connect()

// ================= kết quả đã lưu =================

const scansEl = document.getElementById('scans')
render(scansEl, loadingBlock('Đang tải kết quả…'))

const scanRow = (scan) => {
  // không có hạng 1: nhãn chưa có trong danh mục, hoặc nhóm không phải món ăn (server đã bỏ ra). Hạng 2 không phải là kết quả
  const top = scan.results.find((r) => r.rank === 1)
  const rest = scan.results.filter((r) => r !== top)
  return h`<li class="flex gap-4 p-4 sm:px-6">
    ${thumb(scan.image_url, 'Ảnh lúc chốt món', 'aspect-[4/3] w-28 shrink-0 rounded-tile sm:w-36')}
    <div class="min-w-0 flex-1">
      ${top
        ? h`<p class="text-base font-bold text-fg"><a href="/foods/detail.html?id=${top.food_id}" class="hover:underline">${top.food_name}</a><span class="ml-2 text-sm font-medium text-primary tabular">${percent(top.confidence)}</span></p>`
        : scan.catalog_mismatch
          ? h`<p class="text-sm font-medium text-warning">Không khớp món nào trong danh mục (kiểm tra label món)</p>`
          : h`<p class="text-base font-bold text-fg">Chưa rõ</p>`}
      ${rest.length > 0 && h`<p class="mt-1 text-xs text-muted">Khả năng khác: ${rest.slice(0, 2).map((r) => `${r.food_name} ${percent(r.confidence)}`).join(' · ')}</p>`}
      <div class="mt-2 flex flex-wrap items-center gap-2 text-xs text-muted">
        ${badge(({ ESP32: 'Camera', Phone: 'Điện thoại', Upload: 'Tải lên' })[scan.source] ?? scan.source, scan.source === 'ESP32' ? 'info' : 'neutral')}
        ${scan.device_id != null && h`<span>Thiết bị #${scan.device_id}</span>`}
        <span>${formatDateTime(scan.created_at)}</span>
      </div>
    </div>
  </li>`
}

let lastScans = ''
async function pollScans() {
  render('#scans-spinner', icon(LoaderCircle, 'size-4 animate-spin text-muted'))
  try {
    // /admin/scans: mọi máy, cả lượt quét kiosk không gắn người dùng (/scans chỉ có lượt của admin đang đăng nhập)
    const data = await api('/admin/scans', { query: { page: 1, size: 8 } })
    // chỉ vẽ lại khi có thay đổi để ảnh không nháy mỗi 3 giây
    const key = JSON.stringify(data.items)
    if (key !== lastScans) {
      lastScans = key
      render(
        scansEl,
        data.items.length
          ? h`<ul class="mt-2 divide-y divide-line">${data.items.map(scanRow)}</ul>`
          : emptyState({ art: 'bowl', title: 'Chưa có lượt quét' }),
      )
    }
  } catch (err) {
    lastScans = ''
    showError(scansEl, err, pollScans)
  }
  render('#scans-spinner', '')
}
pollScans()
setInterval(pollScans, 3000)
