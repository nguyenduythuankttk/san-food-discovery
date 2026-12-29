// Browser regression with deterministic HTTP fixtures; no real accounts or API writes.
// Chạy trên bản đã build (npm run build && npm run preview -- --port 8000): chính sách CSP chỉ có trong bản build.
import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import { mkdir, readFile } from 'node:fs/promises'
const base = process.env.PBL4_WEB_URL || 'http://127.0.0.1:8000'
const browser = await chromium.launch({ headless: true })
const context = await browser.newContext({ viewport: { width: 1280, height: 900 } })
context.setDefaultTimeout(8000)
const jwt = (seconds) => `e30.${Buffer.from(JSON.stringify({ sub: 'qa', role: 'superadmin', exp: Math.floor(Date.now() / 1000) + seconds })).toString('base64url')}.qa`
const token = jwt(3600)
const session = { accessToken: token }
const payload = '<img src=x onerror="window.__injected=1">'
let enabled = true
let healthCalls = 0
const sent = [] // "POST /auth/..." -> body, theo thứ tự
let totp = { enabled: false, recovery_codes_left: 0 }
const lowRated = { store_id: 7, name: 'Quán điểm thấp', address: 'Đà Nẵng', images: [], open_time: '07:00', close_time: '22:00', rating: 2.1, rating_count: 12, hidden: false }
let queue = [lowRated]
const stores = [
  { store_id: 1, name: 'Mì Quảng', address: 'Đà Nẵng' },
  { store_id: 2, name: 'Phở', address: 'Hà Nội' },
]
// lượt huấn luyện: kaggle_url không phải trang Kaggle thì trang không được làm thành link
const trainingJob = (over) => ({ job_id: 7, mode: 'full', status: 'Running', created_at: new Date().toISOString(), finished_at: null, version: null, error: null, progress: 'Kaggle đang train, xong vòng 3/10', kaggle_url: 'https://www.kaggle.com/code/qa/san-train-toan-bo', skipped: [], metrics: null, ...over })
let trainingJobs = [
  trainingJob({ job_id: 6, status: 'Failed', error: payload, progress: null, kaggle_url: 'javascript:window.__injected=1' }),
  trainingJob({ job_id: 5, status: 'Done', version: 2, progress: null, metrics: { base_top1: 0.891, base_top1_before: 0.873, foods: [], added_base: { images: 40, top1_before: 0.6, top1: 0.85 } } }),
]
// ảnh khách góp: chỉ có ở phần thử của nó, các trang khác thấy danh sách trống
let foods = []
let photoCalls = []
let photos = []
const photo = (over) => ({ photo_id: 11, scan_id: null, food_id: null, food_name: '', name: '', image_url: '/san/food_pho.webp', predicted: '', confidence: null, created_at: new Date().toISOString(), ...over })
const device = (id) => ({ device_id: id, name: id === 31 ? payload : `Scanner ${id}`, enabled: id === 31 ? enabled : true, latitude: 16, longitude: 108, role: 'admin', owner_id: 'qa', last_seen_at: null, created_at: new Date().toISOString() })
await context.addInitScript((session) => { if (!location.pathname.endsWith('/login.html')) localStorage.setItem('pbl4.admin.session', JSON.stringify(session)) }, session)
await context.route('**/*', async route => {
  const url = new URL(route.request().url())
  const path = url.pathname
  const method = route.request().method()
  if (path.startsWith('/api/v1/') && method === 'POST') sent.push([path.slice('/api/v1'.length), route.request().postDataJSON()])
  let status = 200
  let body
  if (path === '/health') {
    healthCalls++
    body = { status: 'ok' }
  }
  else if (path === '/api/v1/stores') body = { items: stores, total: stores.length }
  else if (path === '/api/v1/admin/stores/1/qr-token') body = { qr_content: 'san://store/1?t=qa' }
  else if (['/api/v1/admin/store-claims', '/api/v1/admin/store-suggestions', '/api/v1/admin/food-suggestions'].includes(path)) body = []
  else if (path === '/api/v1/admin/stats/scans') body = {
    total: 1, from: '2026-01-01', to: '2026-01-01', by_source: { Phone: 1 }, recognized_rate: 1,
    recognized: 1, not_recognized: 0, threshold: 0.6, corrections: [], confirmed: 1,
    by_day: [{ date: '2026-01-01', count: 1 }], confidence_histogram: [], top_foods: [], by_food: [],
  }
  else if (path === '/api/v1/admin/stores') body = url.searchParams.get('low_rated') ? { items: queue, total: queue.length } : { items: [], total: 0 }
  else if (path === '/api/v1/admin/stores/7/hide') { queue = []; body = { ...lowRated, hidden: true } }
  else if (path === '/api/v1/admin/audit-logs') body = { items: [
    { entry_id: 2, created_at: new Date().toISOString(), actor_id: 'qa', username: payload, role: 'superadmin', method: 'DELETE', path: '/api/v1/admin/stores/7', status: 403, ip: '203.0.113.9', detail: '' },
    { entry_id: 1, created_at: new Date().toISOString(), actor_id: 'qa', username: 'qa', role: 'superadmin', method: 'POST', path: '/api/v1/auth/login', status: 200, ip: '203.0.113.9', detail: '' },
  ], total: 2, page: 1, size: 50 }
  else if (path === '/api/v1/admin/admins') body = [
    { user_id: 'qa', username: 'qa', email: 'qa@example.test', role: 'superadmin', created_at: new Date().toISOString(), totp_enabled: true },
    { user_id: 'x', username: 'Admin khác', email: 'x@example.test', role: 'admin', created_at: new Date().toISOString(), totp_enabled: true },
  ]
  else if (path === '/api/v1/users/me/totp') body = totp
  else if (path === '/api/v1/users/me/totp/setup') body = { secret: 'JBSWY3DPEHPK3PXP', otpauth_url: 'otpauth://totp/SAN:qa@example.test?secret=JBSWY3DPEHPK3PXP&issuer=SAN' }
  else if (path === '/api/v1/users/me/totp/enable') { totp = { enabled: true, recovery_codes_left: 8 }; body = { recovery_codes: Array.from({ length: 8 }, (_, i) => `AAAA-BBBB-CCC${i}`) } }
  else if (path === '/api/v1/users/me') body = { username: payload, email: 'qa@example.test', role: 'admin', avatar_url: null }
  else if (path === '/api/v1/admin/devices') {
    const page = Number(url.searchParams.get('page') || 1)
    const size = Number(url.searchParams.get('size') || 10)
    body = { items: Array.from({ length: 31 }, (_, i) => device(i + 1)).slice((page - 1) * size, page * size), total: 31, page, size }
  } else if (path === '/api/v1/admin/devices/31' && route.request().method() === 'PATCH') {
    enabled = route.request().postDataJSON().enabled
    body = device(31)
  } else if (path === '/api/v1/devices/31') body = device(31)
  else if (path.endsWith('/latest')) body = { status: 'idle', scan: null }
  else if (path === '/api/v1/auth/login') {
    const ok = route.request().postDataJSON().code === '123456'
    status = ok ? 200 : 401
    body = ok ? { access_token: token } : { error: 'totp required' }
  } else if (path === '/api/v1/auth/refresh') body = { access_token: token }
  else if (path === '/api/v1/auth/logout' || path === '/api/v1/auth/logout-all') return route.fulfill({ status: 204 })
  else if (path === '/api/v1/admin/models') body = { current: 2, base_labels: ['pho'], versions: [
    { version: 2, created_at: new Date().toISOString(), source: 'kaggle', job_id: 5, base_top1: 0.891, foods: [] },
    { version: 1, created_at: new Date().toISOString(), source: 'factory', job_id: null, base_top1: 0.873, foods: [] },
  ] }
  else if (path === '/api/v1/admin/training-jobs') {
    if (method === 'POST') trainingJobs = [trainingJob({ mode: route.request().postDataJSON()?.mode ?? 'head' }), ...trainingJobs]
    body = method === 'POST' ? trainingJobs[0] : trainingJobs
  } else if (path === '/api/v1/admin/training-jobs/7/cancel') {
    Object.assign(trainingJobs[0], { status: 'Failed', error: 'Đã dừng lượt này', progress: null })
    body = trainingJobs[0]
  }
  else if (path === '/api/v1/foods') body = { items: foods, total: foods.length }
  else if (path === '/api/v1/admin/foods/31/training-samples') body = { food_id: 31, count: 0, groups: 0, ready: false, reason: null, min_images: 100, min_groups: 5, samples: [] }
  else if (path === '/api/v1/admin/training-photos') body = { items: photos, total: photos.length }
  else if (path.startsWith('/api/v1/admin/training-photos/')) { photos = photos.filter((p) => !path.endsWith(`/${p.photo_id}`)); body = {} }
  else if (path === '/api/v1/admin/photo-calls') body = photoCalls
  else if (path === '/api/v1/admin/photo-calls/31') {
    photoCalls = method === 'DELETE' ? [] : [{ food_id: 31, target: route.request().postDataJSON().target, received: 3, approved: 1 }]
    if (method === 'DELETE') return route.fulfill({ status: 204 })
    body = {}
  }
  else if (path.startsWith('/api/v1/')) body = { items: [], total: 0 }
  else if (url.origin === new URL(base).origin) return route.continue()
  else return route.abort()
  await route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
})
const page = await context.newPage()
const blocked = []
page.on('console', (m) => /Content Security Policy/i.test(m.text()) && blocked.push(m.text()))
const stored = () => page.evaluate(() => JSON.parse(localStorage.getItem('pbl4.admin.session')))
try {
  await page.goto(`${base}/profile/`)
  await page.locator('#card-name').filter({ hasText: payload }).waitFor()
  await page.locator('[data-server-status]').first().getByText('API đang chạy').waitFor()
  assert.equal(healthCalls, 1, 'desktop and mobile navigation share a single health check')
  assert.equal(await page.locator('#card-name img').count(), 0)
  assert.equal(await page.evaluate(() => window.__injected), undefined)
  // CSP (ASVS 3.4.3): mã chèn được vào trang cũng không chạy. Trang tự nó không vi phạm CSP nào (kiểm ở cuối).
  await page.evaluate(() => document.body.insertAdjacentHTML('beforeend', '<img src="data:," onerror="window.__injected=1">'))
  await page.waitForTimeout(200)
  assert.equal(await page.evaluate(() => window.__injected), undefined, 'CSP must block inline handlers')
  assert(blocked.length > 0, 'CSP is missing: run the smoke test on the built site')
  blocked.length = 0

  // xác thực 2 lớp: mật khẩu -> QR + mã -> mã dự phòng -> đăng nhập lại
  await page.locator('#totp').getByRole('button', { name: 'Bật xác thực 2 lớp' }).click()
  await page.locator('dialog input[name=password]').fill('Qa-password-12')
  await page.locator('dialog [data-confirm]').click()
  await page.locator('dialog img[alt^="Mã QR"]').waitFor()
  await page.locator('dialog').getByText('JBSWY3DPEHPK3PXP').waitFor()
  await page.locator('dialog input[name=code]').fill('123456')
  await page.locator('dialog [data-confirm]').click()
  await page.locator('dialog').getByText('AAAA-BBBB-CCC7').waitFor()
  assert.deepEqual(sent.find(([p]) => p === '/users/me/totp/setup')[1], { password: 'Qa-password-12' })
  assert.deepEqual(sent.find(([p]) => p === '/users/me/totp/enable')[1], { code: '123456' })
  await page.locator('dialog').getByRole('button', { name: 'Đăng nhập lại' }).click()
  await page.waitForURL('**/login.html*')

  // access token hết hạn: gia hạn bằng cookie, không gửi và không cất refresh token
  await page.goto(`${base}/admins/`)
  await page.evaluate((t) => localStorage.setItem('pbl4.admin.session', JSON.stringify({ accessToken: t })), jwt(-60))
  await page.locator('#list').getByText('Admin khác').waitFor()
  assert.equal(await page.locator('[data-reset-totp]').count(), 1, 'superadmin resets 2FA of other admins only')
  await page.evaluate(() => document.querySelector('#create').click())
  assert(await page.locator('dialog').getByText('Tối thiểu 12 ký tự').isVisible())
  await page.locator('dialog [data-close]').first().click()
  sent.length = 0
  await page.evaluate(async (t) => {
    localStorage.setItem('pbl4.admin.session', JSON.stringify({ accessToken: t }))
    document.querySelector('[data-reset-totp]').click()
  }, jwt(-60))
  await page.locator('dialog [data-confirm]').click()
  await page.locator('dialog').waitFor({ state: 'detached' })
  assert.deepEqual(sent.find(([p]) => p === '/auth/refresh'), ['/auth/refresh', null])
  assert.deepEqual(await stored(), { accessToken: token })

  await page.goto(`${base}/audit/`)
  await page.locator('#list').getByText('/admin/stores/7').first().waitFor()
  await page.locator('#list').getByText('203.0.113.9').first().waitFor()
  assert.equal(await page.evaluate(() => window.__injected), undefined)

  await page.goto(`${base}/stores/?low=1`)
  await page.getByText('Quán điểm thấp').first().waitFor()
  await page.getByRole('button', { name: 'Ẩn quán' }).first().click()
  await page.locator('dialog [data-confirm]').click()
  await page.getByText('Không có quán nào cần xem').waitFor()
  assert(sent.some(([p]) => p === '/admin/stores/7/hide'))

  await page.goto(`${base}/kiosk/`)
  await page.locator('[data-next]').waitFor()
  // Đổi tiếng: chữ trên màn chọn máy đổi ngay; thẻ html đổi theo để chữ Hán vẽ bằng phông Nhật, máy đọc màn hình đọc đúng giọng
  for (const [button, code, heading] of [['日本語', 'ja', '表示するスキャナーを選択'], ['EN', 'en', 'Choose a scanner to display']]) {
    await page.getByRole('button', { name: button, exact: true }).click()
    await page.getByRole('heading', { name: heading, exact: true }).waitFor()
    assert.equal(await page.locator('#title').innerText(), heading)
    assert.equal(await page.evaluate(() => document.documentElement.lang), code)
  }
  await page.locator('[data-next]').click()
  await page.locator('[data-device="31"]').click()
  await page.waitForURL('**/kiosk/?device=31')
  // Câu chờ xoay vòng 3 tiếng, mỗi câu ghi đúng tiếng của nó
  await page.locator('#right p[lang="ja"]').filter({ hasText: 'スキャン' }).waitFor({ timeout: 14000 })
  assert.equal(await page.evaluate(() => window.__injected), undefined)
  // Direct access to a device beyond the first 30 remains available.
  await page.reload()
  await page.locator('#left').waitFor()
  await page.goto(`${base}/devices/`)
  // Searchable list page 4 contains device 31.
  const fourth = page.locator('[data-pages]').getByRole('button', { name: 'Trang 4', exact: true })
  await fourth.click()
  await page.locator('h2').filter({ hasText: payload }).waitFor()
  await page.getByRole('button', { name: 'Tạm khóa', exact: true }).click()
  await page.getByRole('button', { name: 'Mở khóa', exact: true }).waitFor()
  assert.equal(enabled, false)
  await page.getByRole('button', { name: 'Mở khóa', exact: true }).click()
  await page.getByRole('button', { name: 'Tạm khóa', exact: true }).waitFor()
  await mkdir('outputs/browser-smoke', { recursive: true })
  await page.screenshot({ path: 'outputs/browser-smoke/devices-desktop.png', fullPage: true })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.screenshot({ path: 'outputs/browser-smoke/devices-mobile.png', fullPage: true })
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'horizontal overflow')
  await page.locator('[data-drawer-open]').click()
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.waitForFunction(() => document.body.style.overflow !== 'hidden')

  await page.goto(`${base}/stats/`)
  await page.locator('[data-chart="day"]').waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.waitForFunction(() => document.querySelector('[data-chart="day"]').clientWidth < innerWidth)
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'chart after resize')
  await page.locator('[name=from]').fill('2026-02-01')
  await page.locator('[name=to]').fill('2026-01-01')
  assert.equal(await page.locator('#range').evaluate((form) => form.checkValidity()), false)

  await page.goto(`${base}/stores/`)
  await page.locator('#only-hidden').check()
  await page.locator('#search').fill('Mì')
  await page.waitForURL((url) => url.searchParams.get('q') === 'Mì')
  await page.reload()
  assert(await page.locator('#only-hidden').isChecked(), 'hidden-store filter survives reload')
  await page.locator('#only-hidden').uncheck()
  assert.equal(new URL(page.url()).searchParams.has('hidden'), false)

  await page.goto(`${base}/stores/qr.html?ids=999`)
  const filter = page.locator('[data-filter]')
  await filter.pressSequentially('Mi Quang')
  assert.equal(await filter.inputValue(), 'Mi Quang')
  assert.equal(await page.locator('#stores li:visible').count(), 1)
  assert(await page.locator('[data-print]').isDisabled())
  await page.locator('[data-all]').click()
  await page.locator('#cards article img[alt^="Mã QR"]').waitFor()
  assert.equal(new URL(page.url()).searchParams.get('ids'), '1')
  assert(await page.locator('[data-print]').isEnabled())
  await page.locator('[data-none]').click()
  assert(await page.locator('[data-print]').isDisabled())

  // thêm món từ đề xuất: chọn chủ đề ngay trong form, món mới có mặt khi khách tìm quán dọc đường theo chủ đề
  await page.route('**/api/v1/admin/food-suggestions', (route) => route.fulfill({ json: [{ key: 'tau_hu', name: 'Tàu hũ', count: 1, items: [{ name: 'Tàu hũ', images: ['/san/food_pho.webp'] }] }] }))
  await page.route('**/api/v1/sizes', (route) => route.fulfill({ json: [{ code: 'M', name: 'Vừa' }] }))
  await page.goto(`${base}/foods/new.html?suggestion=tau_hu`)
  await page.locator('[data-size]').check()
  await page.getByLabel('Chủ đề').selectOption({ label: 'Ăn vặt' })
  await page.getByRole('button', { name: 'Tạo món' }).click()
  await page.waitForURL('**/foods/detail.html*')
  assert.equal(sent.find(([p]) => p === '/admin/foods')[1].topic, 'an_vat')
  await page.unrouteAll()

  await page.goto(`${base}/training/?demo=1`)
  await page.locator('[data-judge]').first().waitFor()
  assert.equal(await page.locator('#guide details').getAttribute('open'), null)
  for (const width of [320, 390, 640, 1024, 1280]) {
    await page.setViewportSize({ width, height: 844 })
    assert(await page.locator('[data-judge]').evaluateAll((buttons) => buttons.every((b) => {
      const card = b.closest('li').getBoundingClientRect()
      const rect = b.getBoundingClientRect()
      return rect.left >= card.left && rect.right <= card.right
    })), `training action clipped at ${width}px`)
  }

  // báo cáo mẫu của mô hình gốc: không có bản trước để so
  await page.goto(`${base}/training/report.html?v=1&demo=1`)
  await page.getByText('Đây là mô hình gốc nên không có bản trước để so.').waitFor()
  assert.doesNotMatch(await page.locator('#report').innerText(), /v0|lượt #|undefined|null|NaN/)
  // mọi số trong trang là của mô hình 30 món: không lẫn món thêm sau, số ảnh, số lớp của bản khác
  await page.getByRole('button', { name: 'Thông số kỹ thuật cụ thể' }).click()
  const original = await page.locator('#report').innerText()
  assert.doesNotMatch(original, /Tàu hũ|Bánh bao|Đồ điện tử|18\.021|2\.635|67\.617|33 lớp/)
  assert.match(original, /17\.581 \/ 2\.515 \/ 0/)
  assert.match(original, /61\.470 tham số, 30 lớp/)
  // bản vừa train xong trong chế độ xem thử: sang trang báo cáo là trang khác, dữ liệu mẫu nạp lại từ đầu
  await page.goto(`${base}/training/report.html?v=6&demo=1`)
  await page.getByRole('heading', { name: 'Báo cáo v6', exact: true }).waitFor()
  await page.locator('article').getByRole('button', { name: 'Dùng bản này' }).waitFor()

  // báo cáo huấn luyện (số thật của một lượt train thử): bản mới chờ admin chọn, phần kỹ thuật mở bằng nút, tên món là dữ liệu lạ
  const answer = (body, status = 200) => (route) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
  const model = (version) => ({ version, created_at: new Date().toISOString(), source: 'system', job_id: version, base_top1: 0.86, foods: [] })
  const report = JSON.parse(await readFile(new URL('../js/training/demo-report.json', import.meta.url), 'utf8'))
  await page.route('**/api/v1/admin/models', answer({ current: 4, base_labels: ['pho'], versions: [model(5), model(4)] }))
  await page.route('**/api/v1/admin/models/5/report', answer(report))
  await page.route(/\/api\/v1\/foods\?/, answer({ items: [{ food_id: 34, name: payload, label: 'banh_bao' }], total: 1 }))
  await page.goto(`${base}/training/`)
  await page.locator('#train').getByText('v5 mới hơn bản đang dùng.').waitFor()
  await page.locator('#train').getByRole('link', { name: 'Xem báo cáo v5' }).click()
  await page.getByRole('heading', { name: 'Báo cáo v5', exact: true }).waitFor()
  const sheet = page.locator('article')
  assert.match(await sheet.innerText(), /86\s+trên 100 ảnh[\s\S]*75 đúng tên món[\s\S]*22 “Chưa rõ”[\s\S]*3 sai tên món/)
  await sheet.locator('strong', { hasText: payload }).waitFor()
  assert.equal(await page.evaluate(() => window.__injected), undefined)
  const tech = page.locator('#tech')
  const more = sheet.getByRole('button', { name: 'Thông số kỹ thuật cụ thể' })
  assert(await tech.isHidden(), 'technical numbers stay closed until asked for')
  await more.focus()
  await page.keyboard.press('Enter')
  assert.equal(await more.getAttribute('aria-expanded'), 'true')
  assert.equal(await tech.locator('canvas').count(), 4)
  assert.equal(await tech.locator('[data-matrix] tbody tr').count(), report.classes.length)
  const byDish = tech.getByRole('region', { name: 'Số đo từng món' })
  assert.match(await byDish.locator('tbody tr').first().innerText(), /66,7%/, 'weakest dish first')
  await byDish.getByRole('button', { name: 'F1' }).click()
  assert.match(await byDish.locator('tbody tr').first().innerText(), /0,984/)
  assert.equal(await byDish.locator('th[aria-sort=descending]').innerText().then((s) => s.slice(0, 2)), 'F1')
  await tech.locator('[data-at="28 25"]').click()
  assert.match(await tech.locator('[data-read]').innerText(), /^pho: đoán nhầm thành hu_tieu 9 trên 81 ảnh \(11,1%\)$/)
  for (const width of [320, 390, 1280]) {
    await page.setViewportSize({ width, height: 844 })
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth > 0), false, `report overflows at ${width}px`)
  }
  await more.click()
  assert(await tech.isHidden())
  await sheet.getByRole('button', { name: 'Dùng bản này' }).click()
  assert.match(await page.locator('dialog').innerText(), /Dùng v5\?[\s\S]*quay lại v4/)
  assert.equal(sent.some(([p]) => p.endsWith('/activate')), false, 'reading a report must not change the model in use')
  await page.locator('dialog [data-confirm]').click()
  await page.locator('[data-state]').getByText('Đang dùng').waitFor()
  assert.deepEqual(sent.at(-1), ['/admin/models/5/activate', null])
  assert.equal(await sheet.getByRole('button', { name: 'Dùng bản này' }).count(), 0)
  // bản học trước khi có báo cáo chỉ còn điểm lúc đầu và lúc dừng: nói rõ bằng chữ, không vẽ biểu đồ rỗng
  await page.route('**/api/v1/admin/models/5/report', answer({ ...report, training: { ...report.training, history: [[0, null, 0.6, 0.5], [16, null, 0.8, 0.9]] } }))
  await page.reload()
  await more.click()
  await tech.getByText('không lưu số đo từng vòng').waitFor()
  assert.equal(await tech.locator('canvas').count(), 2)
  await page.route('**/api/v1/admin/models/5/report', answer({ error: 'model report not available' }, 404))
  await page.reload()
  await page.getByText('Chưa lập được báo cáo của v5').waitFor()
  // Go mới, dịch vụ AI còn là bản cũ: nói rõ phải cập nhật, không báo lỗi chung chung
  await page.route('**/api/v1/admin/models/5/report', answer({ error: 'not found' }, 404))
  await page.reload()
  await page.getByText('Máy chủ chưa có báo cáo').waitFor()
  await page.unrouteAll()

  // huấn luyện toàn bộ ảnh (Kaggle): hỏi trước khi gửi, hiện tiến độ, dừng được giữa chừng; đang có bản mới chờ đọc báo cáo
  await page.route('**/api/v1/admin/models', answer({ current: 4, base_labels: ['pho'], versions: [model(5), model(4)] }))
  await page.goto(`${base}/training/`)
  const train = page.locator('#train')
  const full = train.getByRole('button', { name: 'Huấn luyện toàn bộ ảnh' })
  const jobRow = (id) => page.locator('#jobs tbody tr').filter({ hasText: `#${id}` })
  await jobRow(6).waitFor()
  assert.equal(await jobRow(6).locator('a').count(), 0, 'only real Kaggle pages become links')
  assert.equal(await page.evaluate(() => window.__injected), undefined)
  assert.match(await jobRow(5).innerText(), /Toàn bộ ảnh[\s\S]*v2[\s\S]*87\.3% → 89\.1%[\s\S]*60\.0% → 85\.0%/)
  assert.equal(await jobRow(5).getByRole('link', { name: /Kaggle/ }).getAttribute('rel'), 'noreferrer noopener')
  const [toReport, toKaggle] = await Promise.all([/báo cáo/, /Kaggle/].map((name) => jobRow(5).getByRole('link', { name }).boundingBox()))
  assert(toKaggle.x - toReport.x - toReport.width >= 8, 'the two links of a finished run must not touch')
  const trainingPosts = () => sent.filter(([p]) => p.startsWith('/admin/training-jobs'))
  await full.click()
  assert.match(await page.locator('dialog').innerText(), /Kaggle[\s\S]*riêng tư[\s\S]*phi thương mại/)
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })
  assert.deepEqual(trainingPosts(), [], 'closing the dialog must not start anything')
  await full.click()
  await page.locator('dialog [data-confirm]').click()
  await train.getByText('Kaggle đang train, xong vòng 3/10').waitFor()
  assert.deepEqual(trainingPosts(), [['/admin/training-jobs', { mode: 'full' }]])
  assert.equal(await train.getByRole('button', { name: /Huấn luyện/ }).count(), 0, 'one run at a time')
  assert(await train.getByRole('button', { name: 'Dừng lượt này' }).evaluate((b) => b === document.activeElement), 'focus must follow the button that was pressed')
  assert.equal(await train.getByRole('link', { name: /Kaggle/ }).getAttribute('href'), trainingJobs[0].kaggle_url)
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight))
  const scrolled = await page.evaluate(() => scrollY)
  assert(scrolled > 0, 'the page must be long enough to scroll')
  trainingJobs[0].progress = 'Kaggle đang train, xong vòng 4/10'
  await train.getByText('xong vòng 4/10').waitFor({ timeout: 15000 })
  assert.equal(await page.evaluate(() => scrollY), scrolled, 'a progress update must not scroll the page')
  assert(await train.getByRole('button', { name: 'Dừng lượt này' }).evaluate((b) => b === document.activeElement), 'a progress update must not steal focus')
  await train.getByRole('link', { name: /Kaggle/ }).focus()
  trainingJobs[0].progress = 'Kaggle đang train, xong vòng 5/10'
  await train.getByText('xong vòng 5/10').waitFor({ timeout: 15000 })
  assert.equal(await page.evaluate(() => document.activeElement.href), trainingJobs[0].kaggle_url, 'a progress update must keep focus on the same link')
  for (const width of [320, 390, 1280]) {
    await page.setViewportSize({ width, height: 844 })
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth > 0), false, `training page overflows at ${width}px`)
  }
  await train.getByRole('button', { name: 'Dừng lượt này' }).click()
  await page.locator('dialog [data-confirm]').click()
  await full.waitFor()
  assert.match(await jobRow(7).innerText(), /Đã dừng lượt này/)
  await train.getByRole('button', { name: 'Huấn luyện lại' }).click()
  await train.getByRole('button', { name: /Huấn luyện/ }).first().waitFor({ state: 'detached' })
  assert.deepEqual(trainingPosts().slice(1), [['/admin/training-jobs/7/cancel', null], ['/admin/training-jobs', { mode: 'head' }]])
  assert.equal(await train.getByRole('button', { name: 'Dừng lượt này' }).count(), 0, 'the quick run cannot be stopped')

  // ảnh khách góp: tên khách gõ là dữ liệu lạ; phải chọn món mới nhận được; mở, đóng lời kêu gọi góp ảnh
  foods = [{ food_id: 1, name: 'Phở', label: 'pho' }, { food_id: 31, name: 'Tàu hũ', label: 'tau_hu' }]
  photos = [photo({ photo_id: 12, scan_id: 381, name: payload, predicted: 'Phở', confidence: 0.81 }), photo({ name: 'tau hu' })]
  await page.goto(`${base}/training/`)
  const card = (id) => page.locator('#photos li').filter({ has: page.locator(`#photo-dish-${id}`) })
  const judged = () => sent.filter(([p]) => p.startsWith('/admin/training-photos/'))
  await card(12).getByText(payload).waitFor()
  assert.match(await card(12).innerText(), /AI đoán Phở 81\.0%/)
  assert.equal(await page.evaluate(() => window.__injected), undefined)
  assert.equal(await card(11).locator('select').inputValue(), '31', 'a typed name preselects the matching dish')
  await card(12).getByRole('button', { name: 'Nhận' }).click()
  assert(await card(12).locator('select').evaluate((el) => el === document.activeElement), 'a photo without a dish must send the admin to the dish field')
  assert.deepEqual(judged(), [], 'a photo cannot be accepted without a dish')
  await card(12).locator('select').selectOption('1')
  await card(12).getByText('Món gốc').waitFor()
  await card(12).getByRole('button', { name: 'Nhận' }).click()
  await card(12).waitFor({ state: 'detached' })
  await card(11).getByRole('button', { name: 'Bỏ' }).click()
  await page.locator('#photos').getByText('Không có ảnh chờ duyệt').waitFor()
  assert.deepEqual(judged(), [['/admin/training-photos/12', { approve: true, food_id: 1 }], ['/admin/training-photos/11', { approve: false }]])
  await page.locator('#call-target').fill('40')
  await page.getByRole('button', { name: 'Mở lời kêu gọi' }).click()
  await page.getByText('Khách đã gửi 3/40 ảnh, 1 ảnh được nhận.').waitFor()
  await page.getByRole('button', { name: 'Đóng', exact: true }).last().click()
  await page.getByRole('button', { name: 'Mở lời kêu gọi' }).waitFor()
  // A login next value containing backslashes must stay on the admin origin.
  await context.clearCookies()
  await page.evaluate(() => localStorage.clear())
  await page.goto(`${base}/login.html?next=${encodeURIComponent('/\\outside.example')}`)
  await page.evaluate(() => localStorage.clear())
  await page.locator('#email').fill('qa@example.test')
  await page.locator('#password').fill('Qa-password-1')
  assert(await page.locator('#code').isHidden(), 'only admins with 2FA see the code field')
  sent.length = 0
  await page.locator('button[type="submit"]').click()
  await page.locator('#code').fill('123456')
  await page.locator('button[type="submit"]').click()
  await page.waitForURL(`${base}/`)
  assert.equal(new URL(page.url()).origin, new URL(base).origin)
  assert.deepEqual(sent.filter(([p]) => p === '/auth/login').map(([, b]) => [b.code ?? '', b.cookie_session]), [['', true], ['123456', true]])
  assert.deepEqual(await stored(), { accessToken: token }, 'refresh token must never reach localStorage')

  // phiên cất kiểu cũ (còn refresh token): thu hồi rồi bắt đăng nhập lại
  await page.goto(`${base}/login.html`)
  await page.evaluate((t) => localStorage.setItem('pbl4.admin.session', JSON.stringify({ accessToken: t, refreshToken: 'cu' })), token)
  await page.goto(`${base}/login.html`)
  await page.locator('#email').waitFor()
  assert.equal(await stored(), null)
  assert.deepEqual(sent.filter(([p]) => p === '/auth/logout').at(-1)[1], { refresh_token: 'cu' })

  assert.deepEqual(blocked, [], 'pages must not violate their own CSP')

  // bị nhúng vào khung: nội dung bị xoá (GitHub Pages không gửi được X-Frame-Options), nginx gửi header đó thì contentDocument là null
  assert.equal(await page.evaluate(() => new Promise((done) => {
    const frame = document.createElement('iframe')
    frame.onload = () => done(frame.contentDocument?.documentElement ?? null)
    frame.src = '/login.html'
    document.body.append(frame)
  })), null, 'framed page must be empty')
  console.log('PASS: profile, health, CSP, 2FA, cookie session, admins, audit, low-rated queue, kiosk, devices, drawer, stats, store filters, QR, training, guest photos, login')
} finally { await browser.close() }
