// Dữ liệu mẫu cho /training/?demo=1: giả backend ngay trong trình duyệt, đúng dạng JSON ở docs/huong-dan-noi-endpoint-retrain.txt.
// Chỉ để xem giao diện khi chưa có API thật; tải lại trang là mất hết.
import { dishCode } from '../shared/dish-code.js'

const now = Date.now()
const ago = (min) => new Date(now - min * 60_000).toISOString()

const foods = [
  { food_id: 1, name: 'Phở', label: 'pho' },
  { food_id: 2, name: 'Bún bò Huế', label: 'bun_bo_hue' },
  { food_id: 31, name: 'Bún chả', label: 'bun_cha' },
  { food_id: 32, name: 'Bánh căn', label: 'banh_can_moi' },
]
// tên món cho trang Báo cáo; báo cáo mẫu (demo-report.json) là số thật của một lượt train thử ngày 29/12/2026
const reportFoods =
  'Bánh bèo|Bánh bột lọc|Bánh căn|Bánh canh|Bánh chưng|Bánh cuốn|Bánh đúc|Bánh giò|Bánh khọt|Bánh mì|Bánh pía|Bánh tét|Bánh tráng nướng|Bánh xèo|Bún bò Huế|Bún đậu mắm tôm|Bún mắm|Bún riêu|Bún thịt nướng|Cá kho tộ|Canh chua|Cao lầu|Cháo lòng|Cơm tấm|Gỏi cuốn|Hủ tiếu|Mì Quảng|Nem chua|Phở|Xôi xéo|Tàu hũ|Bánh bao|Đồ điện tử'
    .split('|')
    .map((name) => ({ name, label: dishCode(name) }))
const sticker = { 1: 'pho', 2: 'bun_bo_hue', 31: 'bun_thit_nuong', 32: 'banh_can' }
const sha = () => Math.random().toString(16).slice(2).padEnd(12, '0')
const makeSamples = (n, groups) => Array.from({ length: n }, (_, i) => ({ sha1: sha(), group: `g${i % groups}`, created_at: ago(i) }))
const samples = { 1: [], 2: [], 31: makeSamples(46, 5), 32: makeSamples(12, 1) }

const models = {
  current: 4, // v5 vừa train xong, chờ admin đọc báo cáo
  versions: [
    { version: 5, created_at: ago(12), source: 'system', job_id: 5, base_top1: 0.8604, foods: [{ food_id: 33, label: 'tau_hu', name: 'Tàu hũ', top1: 0.75, test_images: 20 }, { food_id: 34, label: 'banh_bao', name: 'Bánh bao', top1: 0.7, test_images: 20 }] },
    { version: 4, created_at: ago(60 * 26), source: 'system', job_id: 4, base_top1: 0.8648, foods: [{ food_id: 33, label: 'tau_hu', name: 'Tàu hũ', top1: 0.9, test_images: 20 }] },
    { version: 1, created_at: ago(60 * 24 * 9), source: 'factory', job_id: null, base_top1: 0.8728, foods: [] },
  ],
  base_labels: ['bun_bo_hue', 'pho'], // món gốc (food_id 1, 2): trang chỉ cho thêm ảnh món mới
}
const jobs = [
  { job_id: 5, mode: 'head', status: 'Done', created_at: ago(13), finished_at: ago(12), version: 5, error: null, skipped: [], metrics: { base_top1_before: 0.8648, base_top1: 0.8604, foods: [{ food_id: 33, name: 'Tàu hũ', top1: 0.75 }, { food_id: 34, name: 'Bánh bao', top1: 0.7 }] } },
  { job_id: 4, mode: 'head', status: 'Done', created_at: ago(60 * 26), finished_at: ago(60 * 26 - 1), version: 4, error: null, skipped: [], metrics: { base_top1_before: 0.8728, base_top1: 0.8648, foods: [{ food_id: 33, name: 'Tàu hũ', top1: 0.9 }] } },
  { job_id: 3, mode: 'head', status: 'Failed', created_at: ago(60 * 30), finished_at: ago(60 * 30 - 1), version: null, error: 'Không có món nào đủ ảnh để train (Bún chả: có 18 ảnh (cần ≥ 100)).', skipped: [], metrics: null },
]
// lượt toàn bộ ảnh thật mất khoảng 2 giờ; bản mẫu đổi câu mỗi 5 giây
const FULL_STEPS = ['Đang gửi model đang dùng và 58 ảnh đã thu lên Kaggle', 'Đang xếp hàng chờ GPU của Kaggle, có khi mất cả giờ', 'Đang train trên Kaggle: xong vòng 4/10, 30 món gốc đúng 87.9%', 'Đã tải về, máy chủ đang kiểm lại model mới']
const candidates = Array.from({ length: 17 }, (_, i) => {
  const f = foods[i % 3]
  return { scan_id: 400 - i, image_url: `/san/food_${sticker[f.food_id]}.webp`, food_id: f.food_id, food_name: f.name, food_label: f.label, source: i % 2 ? 'Phone' : 'ESP32', confirmed_at: ago(i * 7) }
})
// ảnh khách góp: báo sai món (có món AI đoán), màn Chưa rõ, lời kêu gọi
const photos = [
  { photo_id: 9, scan_id: 402, food_id: null, food_name: '', name: 'Bún chả', image_url: '/san/food_bun_thit_nuong.webp', predicted: 'Bún bò Huế', confidence: 0.78, created_at: ago(4) },
  { photo_id: 8, scan_id: null, food_id: null, food_name: '', name: '', image_url: '/san/food_banh_khot.webp', predicted: '', confidence: null, created_at: ago(31) },
  { photo_id: 7, scan_id: null, food_id: 32, food_name: 'Bánh căn', name: '', image_url: '/san/food_banh_can.webp', predicted: '', confidence: null, created_at: ago(52) },
  { photo_id: 5, scan_id: 398, food_id: null, food_name: '', name: 'pho', image_url: '/san/food_pho.webp', predicted: 'Bún bò Huế', confidence: 0.81, created_at: ago(90) },
]
let calls = [{ food_id: 32, food_name: 'Bánh căn', label: 'banh_can_moi', image_url: '', target: 100, received: 12, approved: 5, mine: 0, created_at: ago(60 * 20) }]
let collecting = null

const summary = (id) => {
  const s = samples[id] ?? []
  const count = s.length
  const groups = new Set(s.map((x) => x.group)).size
  // ready / reason như AI (bản mẫu chỉ xét số ảnh, số nhóm)
  const reason = [count < 30 && `có ${count} ảnh (cần ≥ 30)`, groups < 3 && `có ${groups} nhóm ảnh (cần ≥ 3)`].filter(Boolean).join('; ') || null
  return { count, groups, ready: !reason, reason }
}
/** Báo cáo mẫu là số thật của v5, bản khác dùng lại số đó. Mô hình gốc chưa thêm món và không có bản trước để so.
 *  Bản vừa train xong ở trang Huấn luyện AI không còn trong danh sách (trang này nạp lại dữ liệu mẫu từ đầu): coi như học từ bản đang dùng */
async function sampleReport(version) {
  const { default: sample } = await import('./demo-report.json')
  const at = models.versions.findIndex((v) => v.version === version)
  const isNew = version > models.versions[0].version
  if (at < 0 && !isNew) throw fail(404, 'model version not found')
  const { source, job_id, created_at } = models.versions[at] ?? { source: 'system', job_id: version, created_at: ago(0) }
  const report = { ...sample, version, source, job_id, created_at, mode: { kaggle: 'full', system: 'head' }[source] ?? null, parent: isNew ? models.current : (models.versions[at + 1]?.version ?? null) }
  if (report.parent) return report
  const original = sample.classes.filter((c) => c.kind === 'base')
  const known = new Set(original.map((c) => c.label))
  const classes = original.map((c) => ({ ...c, right_before: null, fixed: null, broken: null, mistaken_for: c.mistaken_for.filter((m) => known.has(m.label)) }))
  const images = (set) => classes.reduce((sum, c) => sum + c.images[set], 0)
  const base = { ...sample.sets.find((s) => s.id === 'base'), before: null }
  return {
    ...report,
    classes,
    images: { train: images('train'), val: images('val'), test: images('test') },
    model: { ...sample.model, classes: classes.length, head_params: classes.length * 2049 }, // 2.048 đặc trưng + 1 hệ số tự do mỗi món
    sets: [{ ...base, id: 'all' }, base],
    confusion: sample.confusion.filter(([i, j]) => i < classes.length && j < classes.length),
    changes: null,
    not_dish: null,
    threshold_before: null,
    training: { params: {}, seconds: null, epochs: null, best_epoch: null, machine: null, history: [] },
  }
}
const wait = (ms = 250) => new Promise((ok) => setTimeout(ok, ms))
const fail = (status, error) => Object.assign(new Error(error), { status, code: error })

export async function demoApi(path, { method = 'GET', body, query } = {}) {
  await wait()
  let m
  if (path === '/foods') return query?.include_not_dish ? { items: reportFoods, total: reportFoods.length } : foods
  if (path === '/admin/devices') return { items: [{ device_id: 3, name: 'Kiosk phòng bảo vệ' }, { device_id: 5, name: 'Kiosk căng tin' }], total: 2 }
  if (path === '/admin/models') return structuredClone(models)
  if ((m = path.match(/^\/admin\/models\/(\d+)\/report$/))) return sampleReport(Number(m[1]))
  if ((m = path.match(/^\/admin\/models\/(\d+)\/activate$/))) {
    models.current = Number(m[1])
    return { current: models.current }
  }
  if (path === '/admin/training-jobs' && method === 'POST') {
    if (jobs.some((j) => j.status === 'Running')) throw fail(409, 'Đang có một lượt train chạy.')
    const full = body?.mode === 'full'
    const job = { job_id: jobs[0].job_id + 1, mode: full ? 'full' : 'head', status: 'Running', created_at: new Date().toISOString(), finished_at: null, version: null, error: null, progress: null, kaggle_url: null, skipped: [], metrics: null }
    jobs.unshift(job)
    if (full)
      FULL_STEPS.forEach((progress, i) =>
        setTimeout(() => job.status === 'Running' && Object.assign(job, { progress, kaggle_url: i ? 'https://www.kaggle.com/code/ten-tai-khoan/san-train-toan-bo' : null }), i * 5000),
      )
    setTimeout(() => {
      if (job.status !== 'Running') return // đã dừng
      const v = models.versions[0].version + 1
      const ready = foods.filter((f) => f.food_id > 30 && summary(f.food_id).count >= 30 && summary(f.food_id).groups >= 3)
      const learned = ready.map((f) => ({ food_id: f.food_id, label: f.label, name: f.name, top1: 0.82 + Math.random() * 0.1, test_images: 20 }))
      Object.assign(job, {
        status: 'Done',
        finished_at: new Date().toISOString(),
        version: v,
        progress: null,
        skipped: foods.filter((f) => f.food_id > 30 && !ready.includes(f)).map((f) => ({ food_id: f.food_id, label: f.label, name: f.name, ...summary(f.food_id), images: summary(f.food_id).count })),
        metrics: { base_top1_before: 0.8648, base_top1: full ? 0.884 : 0.868, foods: learned },
      })
      models.versions.unshift({ version: v, created_at: job.finished_at, source: full ? 'kaggle' : 'system', job_id: job.job_id, base_top1: job.metrics.base_top1, foods: learned })
    }, full ? 20000 : 6000)
    return structuredClone(job)
  }
  if ((m = path.match(/^\/admin\/training-jobs\/(\d+)\/cancel$/))) {
    const job = jobs.find((j) => j.job_id === Number(m[1]))
    if (job.status === 'Running') Object.assign(job, { status: 'Failed', progress: null, finished_at: new Date().toISOString(), error: 'Đã dừng lượt này, model đang dùng không đổi.' })
    return structuredClone(job)
  }
  if (path === '/admin/training-jobs') return structuredClone(jobs)
  if ((m = path.match(/^\/admin\/foods\/(\d+)\/training-samples$/))) {
    const id = Number(m[1])
    samples[id] ??= []
    if (method === 'POST') {
      const files = body.getAll('image')
      const dup = Math.floor(files.length / 10)
      const group = query?.group
      for (let i = dup; i < files.length; i++) samples[id].unshift({ sha1: sha(), group: group ?? sha(), created_at: new Date().toISOString() })
      return { added: files.length - dup, duplicate: dup, near_duplicate: 0, ...summary(id) }
    }
    return { food_id: id, ...summary(id), min_images: 30, min_groups: 3, samples: samples[id] }
  }
  if ((m = path.match(/^\/admin\/foods\/(\d+)\/training-samples\/(\w+)$/))) {
    samples[m[1]] = samples[m[1]].filter((x) => x.sha1 !== m[2])
    return undefined
  }
  if ((m = path.match(/^\/admin\/devices\/(\d+)\/collect$/))) {
    if (method === 'POST') collecting = { device_id: Number(m[1]), food_id: body.food_id, started: Date.now(), seconds: Math.min(body.seconds, 8) }
    const c = collecting
    const elapsed = (Date.now() - c.started) / 1000
    const saved = Math.min(Math.floor(elapsed * 3), c.seconds * 3)
    const active = elapsed < c.seconds
    if (!active && !c.done) {
      c.done = true
      for (let i = 0; i < saved; i++) (samples[c.food_id] ??= []).unshift({ sha1: sha(), group: `kiosk-${c.started}`, created_at: new Date().toISOString() })
    }
    return { device_id: c.device_id, food_id: c.food_id, until: new Date(c.started + c.seconds * 1000).toISOString(), saved, active }
  }
  if (path === '/admin/training-candidates') {
    const size = query?.size ?? 12
    const page = query?.page ?? 1
    return { items: candidates.slice((page - 1) * size, page * size), total: candidates.length }
  }
  if ((m = path.match(/^\/admin\/training-candidates\/(\d+)$/))) {
    const i = candidates.findIndex((c) => c.scan_id === Number(m[1]))
    if (i < 0) throw fail(409, 'scan already reviewed')
    const [c] = candidates.splice(i, 1)
    if (body.approve) samples[c.food_id].unshift({ sha1: sha(), group: `scan-${c.scan_id}`, created_at: new Date().toISOString() })
    return { scan_id: c.scan_id, training_status: body.approve ? 'approved' : 'rejected' }
  }
  if (path === '/admin/training-photos') {
    const size = query?.size ?? 12
    const page = query?.page ?? 1
    return { items: photos.slice((page - 1) * size, page * size), total: photos.length }
  }
  if ((m = path.match(/^\/admin\/training-photos\/(\d+)$/))) {
    const i = photos.findIndex((p) => p.photo_id === Number(m[1]))
    if (i < 0) throw fail(409, 'photo already reviewed')
    const [p] = photos.splice(i, 1)
    const call = calls.find((c) => c.food_id === (body.food_id ?? p.food_id))
    if (body.approve) {
      ;(samples[body.food_id] ??= []).unshift({ sha1: sha(), group: `scan-gop-${p.photo_id}`, created_at: new Date().toISOString() })
      if (call) call.approved++
    } else if (call) call.received--
    return { photo_id: p.photo_id, training_status: body.approve ? 'approved' : 'rejected' }
  }
  if (path === '/admin/photo-calls') return structuredClone(calls)
  if ((m = path.match(/^\/admin\/photo-calls\/(\d+)$/))) {
    const f = foods.find((x) => x.food_id === Number(m[1]))
    const call = calls.find((c) => c.food_id === f.food_id)
    if (method === 'DELETE') calls = calls.filter((c) => c !== call)
    else if (call) call.target = body.target
    else calls.unshift({ food_id: f.food_id, food_name: f.name, label: f.label, image_url: '', target: body.target, received: 0, approved: 0, mine: 0, created_at: new Date().toISOString() })
    return method === 'DELETE' ? undefined : { food_id: f.food_id, target: body.target }
  }
  throw fail(404, '404 page not found')
}

/** Ảnh nhỏ mẫu: sticker món của app */
export async function demoBlob(path) {
  const id = path.match(/^\/admin\/foods\/(\d+)\//)?.[1]
  return (await fetch(`/san/food_${sticker[id] ?? 'pho'}.webp`)).blob()
}
