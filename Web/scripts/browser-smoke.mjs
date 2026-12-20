// Browser regression with deterministic HTTP fixtures; no real accounts or API writes.
import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import { mkdir } from 'node:fs/promises'
const base = process.env.PBL4_WEB_URL || 'http://127.0.0.1:8000'
const browser = await chromium.launch({ headless: true })
const context = await browser.newContext({ viewport: { width: 1280, height: 900 } })
const token = `e30.${Buffer.from(JSON.stringify({ sub: 'qa', role: 'admin', exp: Math.floor(Date.now() / 1000) + 3600 })).toString('base64url')}.qa`
const session = { accessToken: token, refreshToken: 'qa-only' }
const payload = '<img src=x onerror="window.__injected=1">'
let enabled = true
let healthCalls = 0
const stores = [
  { store_id: 1, name: 'Mì Quảng', address: 'Đà Nẵng' },
  { store_id: 2, name: 'Phở', address: 'Hà Nội' },
]
const device = (id) => ({ device_id: id, name: id === 31 ? payload : `Scanner ${id}`, enabled: id === 31 ? enabled : true, latitude: 16, longitude: 108, role: 'admin', owner_id: 'qa', last_seen_at: null, created_at: new Date().toISOString() })
await context.addInitScript((session) => { if (!location.pathname.endsWith('/login.html')) localStorage.setItem('pbl4.admin.session', JSON.stringify(session)) }, session)
await context.route('**/*', async route => {
  const url = new URL(route.request().url())
  const path = url.pathname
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
  else if (path === '/api/v1/auth/login') body = { access_token: token, refresh_token: 'qa-only' }
  else if (path.startsWith('/api/v1/')) body = { items: [], total: 0 }
  else if (url.origin === new URL(base).origin) return route.continue()
  else return route.abort()
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
})
const page = await context.newPage()
try {
  await page.goto(`${base}/profile/`)
  await page.locator('#card-name').filter({ hasText: payload }).waitFor()
  await page.locator('[data-server-status]').first().getByText('API đang chạy').waitFor()
  assert.equal(healthCalls, 1, 'desktop and mobile navigation share a single health check')
  assert.equal(await page.locator('#card-name img').count(), 0)
  assert.equal(await page.evaluate(() => window.__injected), undefined)
  await page.goto(`${base}/kiosk/`)
  await page.locator('[data-next]').click()
  await page.locator('[data-device="31"]').click()
  await page.waitForURL('**/kiosk/?device=31')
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
  // A login next value containing backslashes must stay on the admin origin.
  await context.clearCookies()
  await page.evaluate(() => localStorage.clear())
  await page.goto(`${base}/login.html?next=${encodeURIComponent('/\\outside.example')}`)
  await page.evaluate(() => localStorage.clear())
  await page.locator('#email').fill('qa@example.test')
  await page.locator('#password').fill('Qa-password-1')
  await page.locator('button[type="submit"]').click()
  await page.waitForURL(`${base}/`)
  assert.equal(new URL(page.url()).origin, new URL(base).origin)
  console.log('PASS: profile, health, kiosk, devices, drawer, stats, store filters, QR, training, login')
} finally { await browser.close() }
