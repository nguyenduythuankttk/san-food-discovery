import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { added, compare, confused, digitsFor, duration, headline, learnParams, moved, notes, num, oftenMistaken, percent, pValue, ranking, seen, share100 } from './report-data.js'

// số thật của một lượt "Huấn luyện lại" ngày 29/12/2026: v5 từ v4, thêm món Bánh bao, thêm ảnh Tàu hũ
const report = JSON.parse(readFileSync(new URL('./demo-report.json', import.meta.url), 'utf8'))
const name = (label) => ({ tau_hu: 'Tàu hũ', banh_bao: 'Bánh bao', banh_duc: 'Bánh đúc' })[label] ?? label
// model gốc: không có bản trước để so, chưa thêm món nào
const first = {
  ...report,
  version: 1,
  parent: null,
  changes: null,
  not_dish: null,
  threshold_before: null,
  sets: report.sets.filter((s) => ['all', 'base'].includes(s.id)).map((s) => ({ ...s, before: null })),
  classes: report.classes.filter((c) => c.kind === 'base').map((c) => ({ ...c, right_before: null, fixed: null, broken: null })),
}

test('số viết kiểu Việt', () => {
  assert.equal(num(2635), '2.635')
  assert.equal(num(0.0140371, 4), '0,0140')
  assert.equal(percent(0.858824), '85,9%')
  assert.equal(num(null), '-')
  assert.equal(percent(null), '-')
  assert.equal(pValue(0.010622), '0,0106')
  assert.equal(pValue(0.00001), '< 0,0001')
  assert.equal(duration(0.4), '1 giây')
  assert.equal(duration(2.58), '3 giây')
  assert.equal(duration(2580), '43 phút')
  assert.equal(duration(7190), '2 giờ')
  assert.equal(duration(7860), '2 giờ 11 phút')
  assert.equal(duration(null), null)
})

test('chia 100 phần thì cộng lại phải đủ 100', () => {
  assert.deepEqual(share100([1944, 564, 87]), [75, 22, 3])
  assert.deepEqual(share100([1, 1, 1]), [34, 33, 33])
  assert.deepEqual(share100([5, 0, 0]), [100, 0, 0])
  assert.deepEqual(share100([0, 0, 0]), [0, 0, 0])
})

test('câu mở đầu và phần khách thấy', () => {
  assert.deepEqual(headline(report), { right: 86, n: 2635, top1: 0.858824 })
  assert.deepEqual(seen(report), {
    rows: [
      { version: 5, shares: [75, 22, 3], outcome: { n: 2595, right: 1944, unsure: 564, wrong: 87 } },
      { version: 4, shares: [75, 21, 4], outcome: { n: 2595, right: 1955, unsure: 533, wrong: 107 } },
    ],
    rightWhenNamed: 96,
  })
  assert.equal(seen(first).rows.length, 1)
  const silent = structuredClone(first)
  silent.sets[0].now.outcome = { n: 10, right: 0, unsure: 10, wrong: 0 }
  assert.equal(seen(silent).rightWhenNamed, null, 'chưa nói tên lần nào thì không có tỉ lệ đúng')
})

test('so với bản trước: nói thẳng hơn hay kém, rồi tới số', () => {
  assert.deepEqual(compare(report), {
    lead: 'Trên các món v4 đã biết, v5 đúng ít hơn v4.',
    detail:
      'Cùng 2.595 ảnh: 5 ảnh v4 sai mà v5 đúng, 18 ảnh v4 đúng mà v5 sai. Tính ra cứ 1.000 ảnh thì v5 đúng ít hơn khoảng 5 ảnh. Chênh như vậy khó là do may rủi.',
  })
  const other = (changes) => compare({ ...report, changes: { n: 2595, ...changes } })
  const better = other({ fixed: 40, broken: 10, p: 0.00002 })
  assert.equal(better.lead, 'Trên các món v4 đã biết, v5 đúng nhiều hơn v4.')
  // hơn trên ảnh cùng nguồn với ảnh dạy chưa chắc hơn ngoài thực tế: v6 ngày 29/12 hơn v4 ở đây mà không hơn trên 3.249 ảnh lấy nơi khác
  assert.match(better.detail, /đúng nhiều hơn khoảng 12 ảnh\. Chênh như vậy khó là do may rủi\. Nhưng đây là ảnh cùng nguồn với ảnh dạy, ảnh khách chụp có thể cho kết quả khác\.$/)
  const unclear = other({ fixed: 6, broken: 14, p: 0.115 })
  assert.equal(unclear.lead, 'Trên các món v4 đã biết, chưa thấy v5 hơn hay kém v4 rõ rệt.')
  assert.match(unclear.detail, /đúng ít hơn khoảng 3 ảnh\. Chênh ít như vậy có thể chỉ là may rủi\.$/)
  const even = other({ fixed: 9, broken: 9, p: 1 })
  assert.equal(even.lead, unclear.lead)
  assert.match(even.detail, /9 ảnh v4 sai mà v5 đúng, 9 ảnh v4 đúng mà v5 sai\. Cộng lại thì gần như bằng nhau\.$/)
  assert.equal(other({ fixed: 0, broken: 0, p: 1 }).lead, 'Trên các món v4 đã biết, v5 đoán y như v4.')
  assert.equal(compare(first), null)
})

test('món đã thêm', () => {
  assert.deepEqual(
    added(report).map((c) => [c.label, c.kind, c.n, c.right, c.right_before, c.named]),
    [['banh_bao', 'new', 40, 30, null, 10], ['tau_hu', 'kept', 40, 31, 36, 7]],
  )
  assert.deepEqual(added(first), [])
})

test('chỉ nói "hay nhầm" khi nhầm từ 2 ảnh', () => {
  const dish = (label) => report.classes.find((c) => c.label === label)
  assert.equal(oftenMistaken(dish('banh_bao'), name), 'Bánh đúc (3 ảnh), banh_gio (2), banh_pia (2)')
  assert.equal(oftenMistaken(dish('tau_hu'), name), 'Bánh bao (5 ảnh)')
  assert.equal(oftenMistaken(dish('bun_dau_mam_tom'), name), '')
})

test('món giỏi, món yếu, món đổi nhiều', () => {
  const { best, worst } = ranking(report)
  assert.equal(best.length, 5)
  assert.equal(worst[0].label, 'banh_duc')
  assert(best.every((c) => c.recall > worst.at(-1).recall))
  assert(![...best, ...worst].some((c) => c.not_dish), 'nhóm không phải món ăn không xếp hạng')
  const few = ranking({ classes: report.classes.slice(0, 3) })
  assert.deepEqual([few.best.length, few.worst.length], [1, 1], 'ít món thì không món nào nằm ở cả hai bên')
  assert.deepEqual(ranking({ classes: [] }), { best: [], worst: [] })
  const { up, down } = moved(report)
  assert.deepEqual(down.slice(0, 2).map((c) => [c.label, c.delta]), [['tau_hu', -5], ['banh_tet', -3]])
  assert.deepEqual(up.map((c) => [c.label, c.delta]), [['banh_duc', 2]])
  assert.deepEqual(moved(first), { up: [], down: [] })
})

test('cặp hay nhầm: nhiều ảnh trước, không tính ảnh đoán đúng', () => {
  const list = confused(report)
  assert.equal(list.length, report.confusion.filter(([i, j]) => i !== j).length)
  assert.deepEqual([list[0].actual.label, list[0].guess.label, list[0].n], ['bun_bo_hue', 'pho', 11])
  assert(list.every((p, i) => !i || list[i - 1].n >= p.n))
})

test('trục biểu đồ: vạch gần nhau thì thêm số lẻ để không in trùng', () => {
  assert.deepEqual([20, 1, 0.5, 0.2, 0.05].map(digitsFor), [0, 0, 1, 1, 2])
  assert.equal(digitsFor(0.01 * 100), 0)
  assert.equal(digitsFor(0.002 * 100), 1)
})

test('tham số học: tên đọc được, bỏ tham số trống, tham số lạ vẫn hiện', () => {
  assert.deepEqual(learnParams({ mode: 'head', optimizer: 'Adam', augment: true, lr: 0.001, l2: 0.0001, max_iter: 300, early_stop: 20, init: 'mean' }), [
    ['Thuật toán học', 'Adam'],
    ['Learning rate', '0,001'],
    ['L2', '0,0001'],
    ['Số vòng tối đa', '300'],
    ['Dừng sớm', 'khi 20 vòng liền không tăng'],
    ['Ảnh tăng cường', 'có'],
    ['Món mới bắt đầu từ', 'trung bình đặc trưng ảnh của món'],
  ])
  const full = { mode: 'full', kaggle: 'https://www.kaggle.com/code/a/b', epoch: 10, batch: 32, lr: 3e-5, lr_dau: 3e-5, wd: 1e-4, nhan_mem: 0.1, seed: 42, han_giay: 10800, toi_da_moi_mon: null, anh_do_bn: 3200 }
  assert.deepEqual(learnParams(full), [
    ['Learning rate', '0,00003'],
    ['Learning rate lớp cuối', '0,00003'],
    ['Weight decay', '0,0001'],
    ['Label smoothing', '0,1'],
    ['Batch', '32'],
    ['Số vòng tối đa', '10'],
    ['Giới hạn thời gian', '3 giờ'],
    ['Ảnh đo lại BatchNorm', '3.200'],
    ['Seed', '42'],
  ])
  assert.deepEqual(learnParams({ balance: 'lặp lại ảnh', augment: 'lật ngang', seed: 1 }), [['Ảnh tăng cường', 'lật ngang'], ['Cân bằng món', 'lặp lại ảnh'], ['Seed', '1']])
  assert.deepEqual(learnParams({ mode: 'head', momentum: 0.9 }), [['momentum', '0,9']])
  assert.deepEqual(learnParams({}), [])
})

test('điều cần để ý chỉ hiện khi có', () => {
  const text = notes(report, name).join('\n')
  assert.match(text, /Khách quét Bánh bao, Tàu hũ sẽ hay thấy “Chưa rõ”: AI chỉ đủ chắc để nói đúng tên 10 trong 40 ảnh Bánh bao, 7 trong 40 ảnh Tàu hũ\./)
  assert.match(text, /Với ảnh cùng kiểu ảnh đã dạy, Bánh bao đúng từ 60 đến 86, Tàu hũ đúng từ 62 đến 88 trong 100 ảnh\. Ảnh khác kiểu, ví dụ chụp sát hay món đã bẻ đôi, có thể đúng ít hơn nhiều\./)
  assert.match(text, /Ảnh kiểm tra lấy cùng nguồn với ảnh dạy nên điểm ở đây thường đẹp hơn ngoài thực tế\. Muốn chắc thì quét thử vài chục ảnh tự chụp/)
  assert.doesNotMatch(text, /không còn nhận ra|Mức chắc|không phải món ăn/)
  const changed = { ...report, dropped: ['banh_duc'], threshold: 0.6, not_dish: null, classes: report.classes.filter((c) => !c.not_dish) }
  const more = notes(changed, name).join('\n')
  assert.match(more, /v5 không còn nhận ra Bánh đúc\./)
  assert.match(more, /Mức chắc tối thiểu để AI nói tên món đổi từ 75% thành 60%\./)
  assert.match(more, /chưa học nhóm ảnh không phải món ăn/)
  assert.equal(notes(first, name).some((t) => /Khách quét|đổi từ/.test(t)), false)
  // món mà AI hay chắc chắn nói sai: khách thấy tên món khác, không phải "Chưa rõ"
  const wrong = { ...report, classes: report.classes.map((c) => (c.label === 'tau_hu' ? { ...c, unsure: 9, wrong_sure: 24 } : c)) }
  const both = notes(wrong, name).join('\n')
  assert.match(both, /Khách quét Bánh bao sẽ hay thấy “Chưa rõ”: AI chỉ đủ chắc để nói đúng tên 10 trong 40 ảnh Bánh bao\./)
  assert.match(both, /Khách quét Tàu hũ sẽ hay thấy tên món khác: AI chỉ đủ chắc để nói đúng tên 7 trong 40 ảnh Tàu hũ\./)
})
