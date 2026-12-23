import { ArrowRight, Eye, EyeOff, KeyRound, Lock, Mail } from 'lucide'
import { END_REASON_KEY, adminClaims, errorMessage, login } from './shared/api.js'
import { safeNext } from './shared/redirect.js'
import { EMAIL_RE, alertBox, formValues, icon, render, setBusy, showFieldErrors } from './shared/ui.js'

// chỉ cho quay về trang trong cùng site
const nextParam = new URLSearchParams(location.search).get('next')
const next = safeNext(nextParam, location.origin)

if (adminClaims()) location.replace(next)

const still = matchMedia('(prefers-reduced-motion: reduce)')

// icon đứng ngay sau ô nhập để CSS đổi màu theo ô (input:focus ~ .float-icon)
for (const [id, ic] of [['email', Mail], ['password', Lock], ['code', KeyRound]]) {
  document.getElementById(id).insertAdjacentHTML('afterend', String(icon(ic, 'float-icon')))
}

const notice = document.getElementById('notice')
if (new URLSearchParams(location.search).has('password_changed')) {
  render('#notice', alertBox('Đã đổi mật khẩu. Vui lòng đăng nhập lại.', 'success'))
}
if (new URLSearchParams(location.search).has('totp')) {
  render('#notice', alertBox('Đã cập nhật xác thực 2 lớp. Vui lòng đăng nhập lại.', 'success'))
}
const endReason = sessionStorage.getItem(END_REASON_KEY)
sessionStorage.removeItem(END_REASON_KEY)
if (endReason === 'expired') render(notice, alertBox('Vui lòng đăng nhập lại để tiếp tục.', 'warning', 'Phiên đăng nhập đã hết hạn'))
if (endReason === 'forbidden') render(notice, alertBox('Tài khoản của bạn không còn quyền quản trị.', 'danger', 'Không đủ quyền'))

const password = document.getElementById('password')
const toggle = document.getElementById('toggle-password')
const drawToggle = () => {
  const shown = password.type === 'text'
  render(toggle, icon(shown ? EyeOff : Eye))
  toggle.setAttribute('aria-label', shown ? 'Ẩn mật khẩu' : 'Hiện mật khẩu')
  toggle.setAttribute('aria-pressed', shown)
}
toggle.addEventListener('click', () => {
  password.type = password.type === 'password' ? 'text' : 'password'
  drawToggle()
})
drawToggle()

// mã xác thực 2 lớp: chỉ hiện sau khi server báo tài khoản này cần
const codeField = document.getElementById('code-field')
const form = document.getElementById('login-form')
const submit = document.getElementById('submit')
const submitLabel = document.getElementById('submit-label')
// setBusy trả icon về đầu nút, order-last giữ mũi tên luôn đứng sau chữ
submit.insertAdjacentHTML('beforeend', String(icon(ArrowRight, 'order-last')))

// gợn sóng từ chỗ bấm; bấm bằng bàn phím (Enter trong ô nhập) thì từ giữa nút
submit.addEventListener('click', (e) => {
  if (still.matches) return
  const r = submit.getBoundingClientRect()
  const d = Math.max(r.width, r.height)
  const x = e.detail ? e.clientX - r.left : r.width / 2
  const y = e.detail ? e.clientY - r.top : r.height / 2
  const wave = Object.assign(document.createElement('span'), { className: 'ripple' })
  wave.style.cssText = `width:${d}px;height:${d}px;left:${x - d / 2}px;top:${y - d / 2}px`
  wave.addEventListener('animationend', () => wave.remove())
  submit.prepend(wave)
})

form.addEventListener('submit', async (e) => {
  e.preventDefault()
  const { email, code } = formValues(form)
  const ok = showFieldErrors(form, {
    email: !email ? 'Nhập email' : !EMAIL_RE.test(email) ? 'Email không hợp lệ' : null,
    password: !password.value ? 'Nhập mật khẩu' : null,
    code: !codeField.hidden && !code ? 'Nhập mã xác thực' : null,
  })
  if (!ok) return
  render(notice, '')
  setBusy(submit, true)
  submitLabel.textContent = 'Đang đăng nhập…'
  try {
    await login(email, password.value, code || undefined)
    location.replace(next)
  } catch (err) {
    if (err.code === 'totp required') codeField.hidden = false
    else render(notice, alertBox(errorMessage(err), 'danger'))
    if (!codeField.hidden) form.elements.code.select()
    setBusy(submit, false)
    submitLabel.textContent = 'Đăng nhập'
  }
})
