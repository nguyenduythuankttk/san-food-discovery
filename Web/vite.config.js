import tailwindcss from '@tailwindcss/vite'
import { readdirSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig } from 'vite'

/*
 * Chia theo loại tệp: html/ (các trang), css/, js/, public/ (file tĩnh giữ nguyên tên).
 * html/ là gốc của trang web nên đường dẫn không có chữ html: html/foods/detail.html -> /foods/detail.html.
 * CSS và JS của trang nằm cùng đường dẫn trong css/, js/: html/foods/detail.html dùng /css/foods/detail.css và /js/foods/detail.js.
 */
const web = import.meta.dirname
// The public image must never silently use the local demo API.
if (process.env.PBL4_ENV === 'production') {
  for (const key of ['VITE_API_URL', 'VITE_APP_DOWNLOAD_URL', 'VITE_AI_URL']) {
    const raw = process.env[key]
    if (!raw && key !== 'VITE_API_URL') continue
    const url = URL.canParse(raw) && new URL(raw)
    if (!url || url.protocol !== 'https:' || url.username || url.password ||
        ['localhost', '127.0.0.1', '[::1]', '0.0.0.0'].includes(url.hostname) ||
        (key === 'VITE_API_URL' && (url.pathname !== '/' || url.search || url.hash))) {
      throw new Error(`Invalid HTTPS address for ${key}`)
    }
  }
}
const root = resolve(web, 'html')
const pages = Object.fromEntries(
  readdirSync(root, { recursive: true })
    .filter((f) => f.endsWith('.html'))
    .map((f) => [f.slice(0, -5), resolve(root, f)]),
)

/*
 * Content-Security-Policy (ASVS 3.4.3): mã chèn được vào trang cũng không chạy, vì chỉ script trong /assets của web được phép.
 * Đặt trong <meta> của từng trang vì GitHub Pages không gửi được header; phần <meta> không hỗ trợ (chống nhúng khung) ở Dockerfile
 * và đầu js/shared/api.js. Chỉ có ở bản build: Vite dev tự chèn script vào trang. Kiểm bằng npm run test:browser.
 * 'unsafe-inline' chỉ cho style: thanh phần trăm viết style="width: …".
 */
let content
const csp = {
  name: 'csp',
  apply: 'build',
  configResolved({ env }) {
    // cùng mặc định với js/shared/api.js
    const servers = [env.VITE_API_URL || 'http://localhost:8080', env.VITE_AI_URL || 'http://localhost:8002'].map((u) => new URL(u).origin).join(' ')
    content = [
      "default-src 'self'",
      "script-src 'self'",
      "style-src 'self' 'unsafe-inline'",
      `img-src 'self' data: blob: https: ${servers}`, // ảnh quán, món, đại diện nằm ở R2, Google
      "media-src 'self' blob:",
      `connect-src 'self' ${servers}`,
      "object-src 'none'",
      "base-uri 'none'",
      "form-action 'self'",
    ].join('; ')
  },
  transformIndexHtml() {
    return [{ tag: 'meta', attrs: { 'http-equiv': 'Content-Security-Policy', content }, injectTo: 'head-prepend' }]
  },
}

export default defineConfig({
  root,
  publicDir: resolve(web, 'public'),
  envDir: web, // .env nằm ở Web/
  // trang viết <script src="/js/..."> và <link href="/css/...">: trỏ về thư mục Web/js/, Web/css/ (nằm ngoài gốc html/)
  resolve: { alias: [{ find: /^\/(js|css)\//, replacement: `${web}/$1/` }] },
  plugins: [tailwindcss(), csp],
  appType: 'mpa',
  build: { outDir: resolve(web, 'dist'), emptyOutDir: true, rollupOptions: { input: pages } },
  server: {
    // Backend chỉ cho phép CORS từ ADMIN_WEB_URL (mặc định http://localhost:8000),
    // nên không để Vite tự nhảy sang cổng khác khi 8000 bận.
    port: 8000,
    strictPort: true,
  },
})
