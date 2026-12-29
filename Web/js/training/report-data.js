// Đổi báo cáo của AI (GET /admin/models/<v>/report, lập ở AI/ai-service/bao_cao.py) thành số và câu cho người không rành kỹ thuật.
// Kiểm bằng số thật của một lượt train: npm test (report-data.test.js)

const formats = {}
/** Số kiểu Việt: 2.635 và 85,9. Không có số thì "-" */
export const num = (v, digits = 0) =>
  v == null ? '-' : (formats[digits] ??= new Intl.NumberFormat('vi-VN', { minimumFractionDigits: digits, maximumFractionDigits: digits })).format(v)
export const percent = (v, digits = 1) => (v == null ? '-' : `${num(v * 100, digits)}%`)
export const pValue = (p) => (p < 0.0001 ? '< 0,0001' : num(p, 4))

export function duration(seconds) {
  if (seconds == null) return null
  if (seconds < 90) return `${num(Math.max(1, Math.round(seconds)))} giây`
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes} phút`
  return `${Math.floor(minutes / 60)} giờ${minutes % 60 ? ` ${minutes % 60} phút` : ''}`
}

/** Số chữ số lẻ cần có để hai vạch trục cách nhau `step` không in ra cùng một chữ */
export const digitsFor = (step) => Math.max(0, Math.ceil(-Math.log10(step) - 1e-6))

// Tham số học AI ghi lại (AI/ai-service: params ở train_flow.py, KAGGLE_TRAIN ở config.py) -> tên đọc được, theo thứ tự hiện
const PARAMS = {
  optimizer: ['Thuật toán học'],
  lr: ['Learning rate'],
  lr_dau: ['Learning rate lớp cuối'],
  l2: ['L2'],
  wd: ['Weight decay'],
  nhan_mem: ['Label smoothing'],
  batch: ['Batch'],
  epoch: ['Số vòng tối đa'],
  max_iter: ['Số vòng tối đa'],
  early_stop: ['Dừng sớm', (v) => `khi ${v} vòng liền không tăng`],
  han_giay: ['Giới hạn thời gian', duration],
  augment: ['Ảnh tăng cường'],
  balance: ['Cân bằng món'],
  init: ['Món mới bắt đầu từ', (v) => ({ mean: 'trung bình đặc trưng ảnh của món', zero: 'số 0' })[v] ?? v],
  toi_da_moi_mon: ['Số ảnh tối đa mỗi món'],
  anh_do_bn: ['Ảnh đo lại BatchNorm'],
  seed: ['Seed'],
}
const paramText = (v) => (typeof v === 'boolean' ? (v ? 'có' : 'không') : Number.isInteger(v) ? num(v) : typeof v === 'number' ? String(v).replace('.', ',') : String(v))

/** [[tên, giá trị]]: bỏ tham số không đặt, tham số chưa có tên ở trên thì giữ nguyên tên và xếp cuối */
export function learnParams(params) {
  const order = Object.keys(PARAMS)
  const at = (key) => (order.includes(key) ? order.indexOf(key) : order.length)
  return Object.entries(params)
    .filter(([key, v]) => v != null && !['mode', 'kaggle'].includes(key))
    .sort(([a], [b]) => at(a) - at(b))
    .map(([key, v]) => {
      const [label = key, show = paramText] = PARAMS[key] ?? []
      return [label, show(v)]
    })
}

/** Chia theo 100 phần, cộng lại đủ 100 (làm tròn từng số riêng có thể ra 99 hoặc 101) */
export function share100(counts) {
  const total = counts.reduce((a, b) => a + b, 0)
  if (!total) return counts.map(() => 0)
  const exact = counts.map((n) => (n / total) * 100)
  const out = exact.map(Math.floor)
  const byRest = exact.map((v, i) => [v - out[i], i]).sort((a, b) => b[0] - a[0])
  for (let k = 0, left = 100 - out.reduce((a, b) => a + b, 0); k < left; k++) out[byRest[k][1]]++
  return out
}

const setOf = (report, id) => report.sets.find((s) => s.id === id)

export function headline(report) {
  const { n, now } = setOf(report, 'all')
  return { right: Math.round(now.top1 * 100), n, top1: now.top1 }
}

/** Khách quét 100 ảnh món ăn thì thấy đúng tên / "Chưa rõ" / sai tên; bản này rồi tới bản trước */
export function seen(report) {
  const { now, before } = setOf(report, 'all')
  const row = (version, { outcome }) => ({ version, shares: share100([outcome.right, outcome.unsure, outcome.wrong]), outcome })
  const { right, wrong } = now.outcome
  return {
    rows: [row(report.version, now), ...(before ? [row(report.parent, before)] : [])],
    rightWhenNamed: right + wrong ? Math.round((right / (right + wrong)) * 100) : null,
  }
}

/** So với bản trước trên ảnh của các món cả hai bản đều biết: lead nói hơn hay kém, detail nói số. Model gốc không có bản trước: null */
export function compare(report) {
  const c = report.changes
  if (!c) return null
  const [now, old] = [`v${report.version}`, `v${report.parent}`]
  const on = `Trên các món ${old} đã biết, `
  if (!c.fixed && !c.broken) return { lead: `${on}${now} đoán y như ${old}.`, detail: `Cùng ${num(c.n)} ảnh, hai bản đúng và sai giống hệt nhau.` }
  const counts = `Cùng ${num(c.n)} ảnh: ${num(c.fixed)} ảnh ${old} sai mà ${now} đúng, ${num(c.broken)} ảnh ${old} đúng mà ${now} sai.`
  const per1000 = Math.round(((c.fixed - c.broken) / c.n) * 1000)
  const unclear = `${on}chưa thấy ${now} hơn hay kém ${old} rõ rệt.`
  if (!per1000) return { lead: unclear, detail: `${counts} Cộng lại thì gần như bằng nhau.` }
  const word = per1000 > 0 ? 'đúng nhiều hơn' : 'đúng ít hơn'
  const real = c.p < 0.05
  return {
    lead: real ? `${on}${now} ${word} ${old}.` : unclear,
    detail: `${counts} Tính ra cứ 1.000 ảnh thì ${now} ${word} khoảng ${Math.abs(per1000)} ảnh. ${real ? 'Chênh như vậy khó là do may rủi.' : 'Chênh ít như vậy có thể chỉ là may rủi.'}${
      real && per1000 > 0 ? ' Nhưng đây là ảnh cùng nguồn với ảnh dạy, ảnh khách chụp có thể cho kết quả khác.' : ''
    }`,
  }
}

/** Món ngoài 30 món gốc, món vừa thêm đứng trước. named: số ảnh AI đủ chắc và nói đúng tên */
export const added = (report) =>
  report.classes
    .filter((c) => c.kind !== 'base' && !c.not_dish)
    .map((c) => ({ ...c, named: c.n - c.unsure - c.wrong_sure }))
    .sort((a, b) => (a.kind === 'kept') - (b.kind === 'kept'))

/** "Bánh đúc (3 ảnh), Bánh giò (2)"; nhầm có 1 ảnh thì chưa gọi là hay nhầm */
export const oftenMistaken = (c, name) =>
  c.mistaken_for
    .filter((m) => m.n > 1)
    .map((m, i) => `${name(m.label)} (${m.n}${i ? '' : ' ảnh'})`)
    .join(', ')

const MIN_RANKED = 20 // ít ảnh kiểm tra hơn thì không xếp hạng: đúng sai 1 ảnh đã nhảy hơn 5 điểm

export function ranking(report, k = 5) {
  const list = report.classes.filter((c) => !c.not_dish && c.n >= MIN_RANKED).sort((a, b) => b.recall - a.recall || b.n - a.n)
  const size = Math.min(k, Math.floor(list.length / 2))
  return { best: list.slice(0, size), worst: list.slice(list.length - size).reverse() }
}

/** Món đúng thêm / sai thêm nhiều ảnh nhất so với bản trước */
export function moved(report, k = 5) {
  const list = report.classes.filter((c) => !c.not_dish && c.right_before != null).map((c) => ({ ...c, delta: c.right - c.right_before }))
  return {
    up: list.filter((c) => c.delta > 0).sort((a, b) => b.delta - a.delta).slice(0, k),
    down: list.filter((c) => c.delta < 0).sort((a, b) => a.delta - b.delta).slice(0, k),
  }
}

/** Mọi cặp nhầm, nhiều ảnh trước. share: phần ảnh của món đó bị nhầm sang món kia */
export const confused = (report) =>
  report.confusion
    .filter(([i, j]) => i !== j)
    .map(([i, j, n]) => ({ actual: report.classes[i], guess: report.classes[j], n, share: n / report.classes[i].n }))
    .sort((a, b) => b.n - a.n || b.share - a.share)

/** Điều admin nên biết trước khi dùng bản này; name(mã món) trả tên hiển thị */
export function notes(report, name) {
  const out = []
  const dishes = added(report).filter((c) => c.n)
  if (report.dropped.length) out.push(`v${report.version} không còn nhận ra ${report.dropped.map(name).join(', ')}.`)
  const quiet = dishes.filter((c) => c.named < c.n / 2)
  for (const [list, see] of [
    [quiet.filter((c) => c.unsure >= c.wrong_sure), '“Chưa rõ”'],
    [quiet.filter((c) => c.unsure < c.wrong_sure), 'tên món khác'],
  ])
    if (list.length)
      out.push(
        `Khách quét ${list.map((c) => name(c.label)).join(', ')} sẽ hay thấy ${see}: AI chỉ đủ chắc để nói đúng tên ${list
          .map((c) => `${c.named} trong ${c.n} ảnh ${name(c.label)}`)
          .join(', ')}.`,
      )
  const few = dishes.filter((c) => c.n < 100)
  if (few.length)
    out.push(
      `Món đã thêm mới kiểm trên ít ảnh nên con số còn dao động. Với ảnh cùng kiểu ảnh đã dạy, ${few
        .map((c) => `${name(c.label)} đúng từ ${Math.round(c.ci[0] * 100)} đến ${Math.round(c.ci[1] * 100)}`)
        .join(', ')} trong 100 ảnh. Ảnh khác kiểu, ví dụ chụp sát hay món đã bẻ đôi, có thể đúng ít hơn nhiều.`,
    )
  if (report.threshold_before != null && report.threshold_before !== report.threshold)
    out.push(`Mức chắc tối thiểu để AI nói tên món đổi từ ${percent(report.threshold_before, 0)} thành ${percent(report.threshold, 0)}.`)
  if (!report.classes.some((c) => c.not_dish)) out.push('Bản này chưa học nhóm ảnh không phải món ăn, nên ảnh đồ vật vẫn có thể bị gọi thành tên món.')
  out.push('Ảnh kiểm tra lấy cùng nguồn với ảnh dạy nên điểm ở đây thường đẹp hơn ngoài thực tế. Muốn chắc thì quét thử vài chục ảnh tự chụp bằng điện thoại hay kiosk.')
  return out
}
