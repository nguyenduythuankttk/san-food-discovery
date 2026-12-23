// Khung chung của các trang quản trị: kiểm tra đăng nhập, header 3 khối SAN, sidebar, menu tài khoản, trạng thái API
import { Activity, BrainCircuit, ChartColumn, ChevronDown, Cpu, LayoutDashboard, Lightbulb, LogOut, Menu, QrCode, ScanEye, ScrollText, ShieldCheck, Soup, Store, UserRound, X } from 'lucide'
import { API_ORIGIN, adminClaims, api, isApiError, logout } from './api.js'
import { avatar, btn, h, icon, render, toast } from './ui.js'

/** Logo chữ S của app (bump_logo.webp, spec 1.9): ảnh có sẵn, không vẽ lại bằng code */
export const logo = (cls = 'size-10') => h`<img src="/san/bump_logo.webp" alt="" width="512" height="512" class="shrink-0 rounded-full ${cls}">`

// ================= trạng thái API =================

// Hai menu và trang Tổng quan/Trạng thái cùng dùng một lần kiểm tra đang chạy.
let healthRequest
export function checkHealth() {
  if (healthRequest) return healthRequest
  const started = performance.now()
  healthRequest = api('/health', { auth: false, root: true })
    .then((res) => ({ ...res, latencyMs: Math.round(performance.now() - started), at: Date.now() }))
    .finally(() => { healthRequest = null })
  return healthRequest
}

function serverStatus() {
  const indicators = document.querySelectorAll('[data-server-status]')
  const host = API_ORIGIN.replace(/^https?:\/\//, '')
  const draw = (state, ms) => {
    const label = { checking: 'Đang kiểm tra API…', down: 'API mất kết nối', up: 'API đang chạy' }[state]
    const dot = { checking: 'animate-pulse bg-line-strong', down: 'bg-danger', up: 'bg-success' }[state]
    for (const el of indicators) render(
      el,
      h`<p class="flex items-center gap-2">
        <span class="size-1.5 shrink-0 rounded-full ${dot}" aria-hidden="true"></span>
        <span class="${state === 'down' ? 'font-medium text-danger' : ''}">${label}</span>
        ${state === 'up' && h`<span class="ml-auto tabular">${ms} ms</span>`}
      </p>
      <p class="mt-0.5 pl-3.5 font-mono text-[11px] wrap-anywhere opacity-80" title="${API_ORIGIN}">${host}</p>`,
    )
  }
  const check = () =>
    checkHealth().then(
      (r) => draw(r.status === 'ok' ? 'up' : 'down', r.latencyMs),
      () => draw('down'),
    )
  draw('checking')
  check()
  setInterval(check, 60_000)
}

// ================= sidebar =================

const NAV = [
  {
    title: 'Quản lý',
    items: [
      { key: 'home', href: '/', label: 'Tổng quan', icon: LayoutDashboard },
      { key: 'live', href: '/live/', label: 'Camera nhận diện', icon: ScanEye },
      { key: 'foods', href: '/foods/', label: 'Món ăn', icon: Soup },
      { key: 'suggestions', href: '/suggestions/', label: 'Món đề xuất', icon: Lightbulb },
      { key: 'training', href: '/training/', label: 'Huấn luyện AI', icon: BrainCircuit },
      { key: 'stores', href: '/stores/', label: 'Quán ăn & menu', icon: Store },
      { key: 'devices', href: '/devices/', label: 'Thiết bị ESP', icon: Cpu },
      { key: 'qr', href: '/stores/qr.html', label: 'In mã QR quán', icon: QrCode },
      { key: 'status', href: '/status/', label: 'Trạng thái hệ thống', icon: Activity },
      { key: 'stats', href: '/stats/', label: 'Thống kê', icon: ChartColumn },
    ],
  },
  {
    title: 'Tài khoản',
    items: [
      { key: 'profile', href: '/profile/', label: 'Hồ sơ của tôi', icon: UserRound },
      { key: 'admins', href: '/admins/', label: 'Quản trị viên', icon: ShieldCheck, role: 'superadmin' }, // role: chỉ role này thấy
      { key: 'audit', href: '/audit/', label: 'Nhật ký quản trị', icon: ScrollText, role: 'superadmin' },
    ],
  },
]

const navLink = ({ key, href, label, icon: ic }, active) => {
  const on = key === active
  return h`<li><a href="${href}" ${on ? h`aria-current="page"` : ''}
    class="group relative isolate flex min-h-11 items-center gap-3 rounded-tile px-3.5 text-[15px] font-semibold transition-[color,background-color,transform] duration-200 ease-soft active:scale-[0.98] motion-reduce:transform-none ${on ? 'text-ink' : 'text-muted hover:bg-subtle hover:text-fg'}">
    ${on && h`<span class="absolute inset-0 -z-10 rounded-tile border-2 border-ink bg-turmeric" data-vt="nav-pill" aria-hidden="true"></span>`}
    <span class="flex items-center gap-3" ${on ? h`data-vt="nav-text"` : ''}>${icon(ic, `size-[18px] ${on ? 'text-ink' : 'text-muted group-hover:text-fg'}`)}${label}</span>
  </a></li>`
}

/** Nút tài khoản (khối xanh rêu của header) + menu bật xuống */
const userMenu = () => h`
  <div class="relative min-w-0" data-user-menu>
    <button type="button" aria-haspopup="menu" aria-expanded="false" data-user-button
      class="flex min-h-11 max-w-full items-center gap-2.5 rounded-tile p-1.5 text-paper transition-colors duration-200 hover:bg-paper/15 aria-expanded:bg-paper/15 md:pr-3"></button>
    <div role="menu" hidden data-user-popup
      class="absolute top-full right-0 z-50 mt-2 w-64 origin-top-right animate-menu-in overflow-hidden rounded-card border-2 border-ink bg-paper p-1.5 text-ink shadow-float">
      <div class="px-3.5 pt-2.5 pb-2"><p class="truncate text-sm font-semibold" data-user-name></p><p class="truncate text-xs text-muted" data-user-email></p></div>
      <a href="/profile/" role="menuitem" class="flex min-h-11 items-center gap-2.5 rounded-tile px-3.5 text-sm transition-colors duration-200 hover:bg-subtle">${icon(UserRound, 'size-4 text-muted')} Hồ sơ của tôi</a>
      <button type="button" role="menuitem" data-logout class="flex min-h-11 w-full items-center gap-2.5 rounded-tile px-3.5 text-sm text-danger transition-colors duration-200 hover:bg-danger-soft">${icon(LogOut)} Đăng xuất</button>
    </div>
  </div>`

/**
 * Header 3 khối đỏ gạch / vàng nghệ / xanh rêu, tỉ lệ ngang 1 : 2 : 1 (spec 1.14), như BumpHeader của app:
 * trái = logo S (+ nút mở menu trên màn hẹp), giữa = tên mục đang mở, phải = tài khoản.
 * Tên mục chỉ để nhìn (aria-hidden): mỗi trang đã có h1 riêng.
 */
const header = (title) => h`
  <header class="sticky top-0 z-30 grid h-16 grid-cols-[1fr_2fr_1fr]">
    <div class="flex min-w-0 items-center gap-1 bg-brick px-1 min-[368px]:px-2 sm:gap-3 sm:px-5">
      <button type="button" class="${btn('ghost', 'icon', 'text-paper hover:bg-paper/15 lg:hidden')}" data-drawer-open aria-label="Mở menu" aria-expanded="false">${icon(Menu, 'size-6')}</button>
      <a href="/" class="flex min-w-0 items-center gap-2.5 rounded-full" aria-label="SAN, về trang Tổng quan">
        ${logo('size-6 min-[368px]:size-8 sm:size-11')}
        <span class="hidden font-hand text-[1.75rem] leading-none text-paper sm:block">SAN</span>
        <span class="hidden truncate text-sm text-paper/85 xl:block">Quản trị</span>
      </a>
    </div>
    <div class="flex min-w-0 items-center justify-center bg-turmeric px-1 sm:px-3"><p class="san-title truncate px-1 text-[clamp(1rem,5.5vw,1.5rem)] sm:text-[2rem]" aria-hidden="true">${title}</p></div>
    <div class="flex min-w-0 items-center justify-center bg-moss px-2">${userMenu()}</div>
  </header>`

const sidebarContent = (active, drawer, role) => h`
  <div class="flex h-full flex-col">
    ${drawer && h`<div class="flex h-16 shrink-0 items-center gap-2.5 bg-brick pr-3 pl-5">
      ${logo('size-11')}<span class="font-hand text-[1.75rem] leading-none text-paper">SAN</span>
      <button type="button" class="${btn('ghost', 'icon', 'ml-auto text-paper hover:bg-paper/15')}" data-drawer-close aria-label="Đóng menu">${icon(X, 'size-5')}</button>
    </div>`}
    <nav class="flex-1 space-y-6 overflow-y-auto px-4 py-6" aria-label="Điều hướng chính">
      ${NAV.map((s) => h`<div><p class="mb-1.5 px-3 text-xs font-semibold text-muted">${s.title}</p><ul class="space-y-1">${s.items.filter((i) => !i.role || i.role === role).map((i) => navLink(i, active))}</ul></div>`)}
    </nav>
    <div class="shrink-0 border-t-2 border-ink px-7 py-4 text-xs text-muted" role="status" data-server-status></div>
  </div>`

/** Điền tên / email / ảnh đại diện vào menu tài khoản (gọi lại sau khi sửa hồ sơ) */
export function showUser(me) {
  const name = me?.username ?? 'Quản trị viên'
  document.querySelectorAll('[data-user-menu]').forEach((menu) => {
    const button = menu.querySelector('[data-user-button]')
    render(
      button,
      h`${avatar(me?.avatar_url, 'size-9 ring-2 ring-paper')}<span class="hidden min-w-0 truncate text-sm font-semibold md:block">${name}</span>${icon(ChevronDown, 'hidden size-4 md:block')}`,
    )
    button.setAttribute('aria-label', `Tài khoản: ${name}`)
    menu.querySelector('[data-user-name]').replaceChildren(name)
    menu.querySelector('[data-user-email]').replaceChildren(me?.email ?? '—')
  })
}

function wireUserMenus() {
  document.querySelectorAll('[data-user-menu]').forEach((menu) => {
    const button = menu.querySelector('[data-user-button]')
    const popup = menu.querySelector('[data-user-popup]')
    const set = (open) => {
      popup.hidden = !open
      button.setAttribute('aria-expanded', open)
    }
    button.addEventListener('click', () => set(popup.hidden))
    document.addEventListener('pointerdown', (e) => !menu.contains(e.target) && set(false))
    document.addEventListener('keydown', (e) => e.key === 'Escape' && set(false))
  })
  document.querySelectorAll('[data-logout]').forEach((b) =>
    b.addEventListener('click', async () => {
      await logout()
      location.replace('/login.html')
    }),
  )
}

/**
 * Gọi ở đầu mỗi trang quản trị. Chưa đăng nhập bằng admin thì chuyển về trang đăng nhập.
 * active: mục sidebar đang chọn (tên mục hiện ở khối giữa header). Trả { claims, me } — me là Promise hồ sơ (GET /users/me).
 */
export function initAdmin(active) {
  const claims = adminClaims()
  if (!claims) {
    location.replace(`/login.html?next=${encodeURIComponent(location.pathname + location.search + location.hash)}`)
    // Ném lỗi để dừng script của trang (nếu chạy tiếp sẽ gọi API không có token),
    // nhưng đánh dấu đã xử lý để console không in "Uncaught Error" trong lúc chờ chuyển trang.
    const stop = new Error('Chưa đăng nhập')
    addEventListener('error', (e) => e.error === stop && e.preventDefault())
    throw stop
  }

  const title = NAV.flatMap((s) => s.items).find((i) => i.key === active)?.label ?? ''
  document.getElementById('shell').insertAdjacentHTML(
    'beforebegin',
    String(h`
    <a href="#main" class="sr-only z-50 rounded-tile bg-turmeric px-4 py-2 font-semibold text-ink focus:not-sr-only focus:fixed focus:top-3 focus:left-3">Bỏ qua điều hướng</a>
    ${header(title)}
    <aside class="fixed top-16 bottom-0 left-0 z-20 hidden w-68 border-r-2 border-ink bg-canvas lg:block">${sidebarContent(active, false, claims.role)}</aside>
    <div class="pointer-events-none fixed inset-0 z-40 lg:hidden" data-drawer>
      <div class="absolute inset-0 bg-ink/35 opacity-0 transition-opacity duration-300 ease-soft" data-drawer-backdrop></div>
      <aside inert aria-label="Menu điều hướng" data-drawer-panel
        class="absolute inset-y-0 left-0 w-72 max-w-[85vw] -translate-x-full border-r-2 border-ink bg-canvas shadow-float transition-[transform,opacity] duration-300 ease-soft motion-reduce:translate-x-0 motion-reduce:opacity-0">
        ${sidebarContent(active, true, claims.role)}
      </aside>
    </div>`),
  )

  // View Transition giữa các trang: chỉ phần tử trong sidebar đang hiện mới được đặt tên (tên phải duy nhất)
  const desktop = matchMedia('(min-width: 64rem)')
  const nameTransitions = () => {
    document.querySelectorAll('[data-vt]').forEach((el) => (el.style.viewTransitionName = ''))
    const root = desktop.matches ? document.querySelector('aside.lg\\:block') : null
    root?.querySelectorAll('[data-vt]').forEach((el) => (el.style.viewTransitionName = el.dataset.vt))
  }
  desktop.addEventListener('change', nameTransitions)
  nameTransitions()
  document.getElementById('main').style.viewTransitionName = 'page'

  // ngăn kéo trên điện thoại
  const drawer = document.querySelector('[data-drawer]')
  const panel = drawer.querySelector('[data-drawer-panel]')
  const openBtn = document.querySelector('[data-drawer-open]')
  const setDrawer = (open) => {
    if (openBtn.getAttribute('aria-expanded') === String(open)) return
    drawer.classList.toggle('pointer-events-none', !open)
    drawer.querySelector('[data-drawer-backdrop]').classList.toggle('opacity-0', !open)
    panel.classList.toggle('-translate-x-full', !open)
    panel.classList.toggle('motion-reduce:opacity-0', !open)
    panel.inert = !open
    openBtn.setAttribute('aria-expanded', open)
    document.body.style.overflow = open ? 'hidden' : ''
    if (open) panel.querySelector('[data-drawer-close]').focus()
    else if (!desktop.matches) openBtn.focus()
  }
  desktop.addEventListener('change', () => { if (desktop.matches) setDrawer(false) })
  openBtn.addEventListener('click', () => setDrawer(true))
  drawer.querySelector('[data-drawer-backdrop]').addEventListener('click', () => setDrawer(false))
  drawer.querySelector('[data-drawer-close]').addEventListener('click', () => setDrawer(false))
  document.addEventListener('keydown', (e) => e.key === 'Escape' && setDrawer(false))

  serverStatus()
  wireUserMenus()
  showUser(null)

  const me = api('/users/me')
  me.then(showUser, async (err) => {
    // tài khoản đã bị xoá trong lúc còn phiên
    if (!isApiError(err, 404)) return
    toast('Tài khoản không còn tồn tại, vui lòng đăng nhập lại.', 'danger')
    await logout()
    location.replace('/login.html')
  })
  me.catch(() => {}) // trang tự xử lý lỗi khi cần
  return { claims, me }
}

// tab khác đăng xuất: rời trang quản trị
addEventListener('storage', (e) => {
  if (e.key === 'pbl4.admin.session' && !e.newValue && !location.pathname.startsWith('/login')) location.replace('/login.html')
})
