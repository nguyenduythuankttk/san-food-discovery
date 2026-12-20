const escapeLabel = (s) => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])
// Mặt Mochi (linh vật màn kiosk) vẽ bằng SVG, cùng toạ độ và 6 biểu cảm với hàm face() trong
// Ban-giao/goi-may-B/tai-lieu/mochi_render.py (đơn vị: lưới 128 × ~70, nét 5 đơn vị, bo tròn đầu nét).
// Màu: kem (nét, mắt), vàng nắng (chữ z, dấu ?, chấm đang chạy), chàm (con ngươi) trên nền màn chàm.
// Thân Mochi chưa chốt (PROMPT-GEMINI-MOCHI.md): tạm vẽ khung màn bo tròn, để sẵn chỗ thay thân bằng ảnh.
// Chuyển động làm bằng CSS (css/kiosk/index.css: .mochi-*), tắt khi người xem chọn giảm chuyển động.

const KEM = '#f3eee0'
const VN = '#ecba3d'
const CHAM = '#1a2526'

const line = (pts, cls = '') => `<polyline class="${cls}" points="${pts.map((p) => p.join(',')).join(' ')}" fill="none" stroke="${KEM}" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/>`
const rect = (x, y, w, h, r, fill = KEM, cls = '') => `<rect class="${cls}" x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="${fill}"/>`
const smile = () => line([[54, 42], [64, 48], [74, 42]])

const FACES = {
  // bình thường: mắt chữ nhật bo góc, chớp mắt
  binh: () => `<g class="mochi-blink">${rect(27, 15, 24, 24, 4)}${rect(77, 15, 24, 24, 4)}</g>${smile()}`,
  // suy nghĩ: con ngươi đảo trái ↔ phải, 3 chấm chạy (đang quét)
  nghi: () =>
    `${rect(26, 15, 26, 24, 6)}${rect(76, 15, 26, 24, 6)}
     <g class="mochi-look">${rect(35, 20, 8, 14, 2, CHAM)}${rect(85, 20, 8, 14, 2, CHAM)}</g>
     ${[0, 1, 2].map((i) => `<circle class="mochi-dot mochi-dot-${i}" cx="${54 + i * 10}" cy="47" r="2.6" fill="${KEM}"/>`).join('')}`,
  // vui: mắt ^ ^, miệng cười to (đã nhận ra món)
  vui: () => `${line([[27, 31], [39, 18], [51, 31]])}${line([[77, 31], [89, 18], [101, 31]])}${line([[52, 40], [64, 49], [76, 40]])}`,
  // ngủ: mắt nhắm, chữ z bay lên (đang chờ)
  ngu: () =>
    `${line([[27, 26], [39, 32], [51, 26]])}${line([[77, 26], [89, 32], [101, 26]])}${line([[60, 45], [68, 45]])}
     <g class="mochi-z" fill="${VN}" font-family="Patrick Hand, sans-serif"><text x="94" y="18" font-size="15">z</text><text x="103" y="6" font-size="10">z</text></g>`,
  // không chắc: 1 mắt mở, 1 mắt nửa, miệng lượn, dấu ? (chưa rõ món)
  khong: () =>
    `${rect(28, 24, 23, 12, 4)}${rect(78, 13, 23, 25, 5)}${line([[54, 46], [60, 43], [66, 46], [72, 43]])}
     <text class="mochi-q" x="57" y="4" font-size="24" fill="${VN}" font-family="Patrick Hand, sans-serif">?</text>`,
  // lỗi: mắt X, miệng méo (mất kết nối)
  loi: () =>
    `${line([[29, 16], [49, 36]])}${line([[29, 36], [49, 16]])}${line([[79, 16], [99, 36]])}${line([[79, 36], [99, 16]])}${line([[54, 48], [64, 42], [74, 48]])}`,
}

/** expr: binh | nghi | vui | ngu | khong | loi. Trả chuỗi HTML: màn chàm bo tròn + mặt (lớp mochi-<expr> để CSS cho thân chuyển động) */
export function mochi(expr, label) {
  return `<div class="mochi-screen mochi-${expr}" role="img" aria-label="${escapeLabel(label)}">
    <svg viewBox="0 -22 128 76" class="mochi-face" aria-hidden="true">${FACES[expr]()}</svg>
  </div>`
}
