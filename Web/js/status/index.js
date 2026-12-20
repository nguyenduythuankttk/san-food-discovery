// Trạng thái hệ thống (N6-W7): mỗi 5 giây đọc /health (MySQL, MongoDB, AI), danh sách máy quét kèm lượt quét gần nhất
// của từng máy (online = last_seen dưới 90 giây: firmware kiosk gửi heartbeat 60 giây / lần) và lượt quét gần nhất
// của mọi máy (GET /admin/scans?size=1).
import { api, errorMessage } from '../shared/api.js'
import { checkHealth, initAdmin } from '../shared/layout.js'
import { emptyState, formatDateTime, formatTime, h, render, sanArt } from '../shared/ui.js'

initAdmin('status')

const EVERY_MS = 5_000
const ONLINE_MS = 90_000 // heartbeat 60 giây / lần, chừa 1 lần trễ mạng
const SERVICES = [
  ['mysql', 'MySQL'],
  ['mongo', 'MongoDB'],
  ['ai', 'AI nhận diện'],
]
const el = (id) => document.getElementById(id)

const light = (ok, label) => h`
  <div class="flex items-center gap-4 rounded-tile border-2 border-ink p-4 ${ok ? 'bg-moss text-paper' : 'bg-brick text-paper'}">
    <span class="relative grid size-11 shrink-0 place-items-center rounded-full border-2 border-paper bg-paper/15" aria-hidden="true">
      <span class="size-4 rounded-full ${ok ? 'bg-sun' : 'bg-paper'} ${ok ? '' : 'animate-pulse'}"></span>
    </span>
    <div class="min-w-0">
      <p class="font-display text-lg leading-tight font-bold">${label}</p>
      <p class="text-sm opacity-90">${ok ? 'Đang chạy' : 'Mất kết nối'}</p>
    </div>
  </div>`

async function services() {
  let health = null
  let apiError = null
  try {
    health = await checkHealth()
  } catch (err) {
    // MySQL / MongoDB hỏng: server trả 503 kèm trạng thái từng phần; không tới được server: không có gì
    if (err.body && typeof err.body === 'object' && 'mysql' in err.body) health = err.body
    else apiError = err
  }
  render(
    el('services'),
    apiError
      ? h`<div class="flex flex-col items-center text-center" role="alert">${sanArt('plug')}
          <h2 class="mt-4 text-2xl text-fg">Không tới được máy chủ Go</h2>
          <p class="mt-2 max-w-md text-sm text-muted">${errorMessage(apiError)}</p></div>`
      : h`<div class="grid gap-3 md:grid-cols-3">${SERVICES.map(([key, label]) => light(health[key] === 'ok', label))}</div>
        <p class="mt-4 text-xs text-muted tabular">Máy chủ Go: ${health.status === 'ok' ? 'đang chạy' : 'lỗi'}${health.latencyMs != null ? ` · ${health.latencyMs} ms` : ''} · phiên bản ${health.version ?? '?'}</p>`,
  )
}

const ago = (ms) =>
  ms < 60_000 ? `${Math.max(0, Math.round(ms / 1000))} giây trước`
  : ms < 3_600_000 ? `${Math.round(ms / 60_000)} phút trước`
  : ms < 86_400_000 ? `${Math.round(ms / 3_600_000)} giờ trước`
  : `${Math.round(ms / 86_400_000)} ngày trước`

async function devices() {
  let list
  try {
    // ponytail: 1 trang tối đa 30 máy (giới hạn của API); nhiều hơn thì thêm phân trang
    list = await api('/admin/devices', { query: { size: 30 } })
  } catch (err) {
    return render(el('devices'), h`<h2 class="text-[1.375rem] text-fg">Máy quét</h2><p class="mt-3 text-sm text-danger">${errorMessage(err)}</p>`)
  }
  const items = list.items
  // ponytail: 1 request / máy mỗi 5 giây (vài máy khi demo); nhiều máy thì thêm trường lượt quét cuối vào /admin/devices
  const lastScans = await Promise.all(
    items.map((d) => api('/admin/scans', { query: { size: 1, device_id: d.device_id } }).then((r) => r.items[0], () => null)),
  )
  const now = Date.now()
  const age = (d) => (d.last_seen_at ? now - new Date(d.last_seen_at).getTime() : Infinity)
  const online = items.filter((d) => age(d) < ONLINE_MS).length
  render(
    el('devices'),
    h`<div class="flex items-baseline justify-between gap-3">
        <h2 class="text-[1.375rem] text-fg">Máy quét</h2>
        <p class="font-display text-xl tabular ${online ? 'text-moss' : 'text-brick'}">${online}/${items.length} trực tuyến</p>
      </div>
      ${items.length
        ? h`<ul class="mt-4 divide-y divide-line">${items.map((d, i) => {
            const on = age(d) < ONLINE_MS
            return h`<li class="flex items-start gap-3 py-2.5">
              <span class="mt-1.5 size-2.5 shrink-0 rounded-full ${on ? 'bg-moss' : 'bg-brick'}" aria-hidden="true"></span>
              <span class="min-w-0 flex-1">
                <span class="block wrap-anywhere font-medium text-fg">${d.name} <span class="text-xs font-normal text-muted">#${d.device_id} · ${on ? 'Trực tuyến' : 'Ngoại tuyến'}</span></span>
                <span class="block text-xs text-muted tabular">Quét gần nhất: ${scanLine(lastScans[i])}</span>
              </span>
              <span class="shrink-0 text-xs text-muted tabular">${d.last_seen_at ? ago(age(d)) : 'Chưa kết nối'}</span>
            </li>`
          })}</ul>`
        : emptyState({ art: 'plate', title: 'Chưa có máy quét', description: 'Thêm máy ở trang Thiết bị ESP.', cls: 'py-6' })}`,
  )
}

const topResult = (scan) => scan.results?.find((r) => r.rank === 1)
const scanName = (scan) => (scan.recognized ? (scan.food?.names?.vi ?? topResult(scan)?.food_name ?? 'Chưa rõ món') : 'Chưa rõ món')
const scanLine = (scan) =>
  scan ? `${scanName(scan)} · ${Math.round((topResult(scan)?.confidence ?? 0) * 100)}% · ${ago(Date.now() - new Date(scan.created_at).getTime())}` : 'chưa có'

async function latest() {
  let scan
  try {
    scan = (await api('/admin/scans', { query: { size: 1 } })).items[0]
  } catch (err) {
    return render(el('latest'), h`<h2 class="text-[1.375rem] text-fg">Lượt quét gần nhất</h2><p class="mt-3 text-sm text-danger">${errorMessage(err)}</p>`)
  }
  if (!scan) return render(el('latest'), h`<h2 class="text-[1.375rem] text-fg">Lượt quét gần nhất</h2>${emptyState({ art: 'bowl', title: 'Chưa có lượt quét', cls: 'py-6' })}`)
  const top = topResult(scan)
  render(
    el('latest'),
    h`<h2 class="text-[1.375rem] text-fg">Lượt quét gần nhất</h2>
      <div class="mt-4 flex items-start gap-4">
        <div class="size-24 shrink-0 overflow-hidden rounded-tile border-2 border-ink bg-indigo">${scan.image_url && h`<img src="${scan.image_url}" alt="Khung ảnh của lượt quét" class="size-full object-cover">`}</div>
        <div class="min-w-0">
          <p class="font-hand text-3xl leading-tight text-fg">${scanName(scan)}</p>
          <p class="mt-1 text-sm text-muted tabular">${formatDateTime(scan.created_at)} · ${ago(Date.now() - new Date(scan.created_at).getTime())}</p>
          <p class="mt-1 text-sm text-fg tabular">Độ tin cậy ${top ? Math.round(top.confidence * 100) : 0}% · nguồn ${scan.source}${scan.device_id ? ` · máy #${scan.device_id}` : ''}</p>
        </div>
      </div>`,
  )
}

async function tick() {
  await Promise.allSettled([services(), devices(), latest()])
  render(el('checked'), `Kiểm tra lúc ${formatTime(new Date())} · tự làm mới mỗi ${EVERY_MS / 1000} giây`)
}

tick()
setInterval(() => document.visibilityState === 'visible' && tick(), EVERY_MS)
