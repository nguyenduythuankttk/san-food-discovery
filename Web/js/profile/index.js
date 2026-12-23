import { Copy, Mail, Phone, ShieldCheck } from 'lucide'
import QRCode from 'qrcode'
import { api, clearSession, errorMessage, imageFilesError, imageForm, logoutAll } from '../shared/api.js'
import { initAdmin, showUser } from '../shared/layout.js'
import { E164_RE, EMAIL_RE, alertBox, avatar, badge, btn, confirmDialog, field, formValues, h, icon, loadingBlock, openModal, render, setBusy, showError, showFieldErrors, toast, trackDirty } from '../shared/ui.js'

const { me } = initAdmin('profile')
const content = document.getElementById('content')
let currentEmail = '' // email đang dùng (drawCard cập nhật sau khi đổi), để báo mã gửi tới đâu

async function load() {
  let profile
  try {
    profile = await me
  } catch (err) {
    content.className = ''
    showError(content, err, () => location.reload())
    content.classList.add('card')
    return
  }
  content.replaceChildren(document.getElementById('profile-tpl').content.cloneNode(true))
  drawCard(profile)
  wireAvatar()
  wireForm(profile)
  wirePassword()
  wireTotp()
  document.getElementById('logout-all').addEventListener('click', () =>
    confirmDialog({
      title: 'Đăng xuất mọi nơi?',
      confirmLabel: 'Đăng xuất mọi nơi',
      body: 'Mọi trình duyệt và điện thoại đang dùng tài khoản này phải đăng nhập lại.',
      onConfirm: async () => {
        await logoutAll()
        location.replace('/login.html')
      },
    }),
  )
}

function drawCard(p) {
  currentEmail = p.email
  document.getElementById('password-form').elements.username.value = p.email
  render('#avatar', avatar(p.avatar_url, 'size-20 ring-2 ring-ink'))
  document.getElementById('card-name').textContent = p.username
  render('#card-role', badge(h`${icon(ShieldCheck, 'size-3.5')} ${{ admin: 'Quản trị viên', superadmin: 'Quản trị viên cấp cao' }[p.role] ?? p.role}`, 'primary'))
  render(
    '#card-contact',
    h`<div class="flex items-center gap-2.5"><dt>${icon(Mail, 'size-4 text-muted')}<span class="sr-only">Email</span></dt><dd class="min-w-0 truncate text-fg">${p.email}</dd></div>
      <div class="flex items-center gap-2.5"><dt>${icon(Phone, 'size-4 text-muted')}<span class="sr-only">Số điện thoại</span></dt><dd class="text-fg">${p.phone || h`<span class="text-muted">Chưa có</span>`}</dd></div>`,
  )
  showUser(p)
}

/** Ảnh đại diện: gửi file lên PUT /users/me/avatar, server tải lên R2 rồi lưu link */
function wireAvatar() {
  const file = document.getElementById('avatar-file')
  const button = document.getElementById('avatar-button')
  const error = document.getElementById('avatar-error')
  button.addEventListener('click', () => file.click())
  file.addEventListener('change', async () => {
    const files = [...file.files]
    file.value = ''
    if (!files.length) return
    error.textContent = imageFilesError(files, 1) ?? ''
    if (error.textContent) return
    setBusy(button, true)
    try {
      drawCard(await api('/users/me/avatar', { method: 'PUT', body: imageForm(files) }))
      toast('Đã cập nhật ảnh đại diện')
    } catch (err) {
      error.textContent = errorMessage(err)
    }
    setBusy(button, false)
  })
}

function wireForm(profile) {
  const form = document.getElementById('profile-form')
  const save = document.getElementById('save')
  const reset = document.getElementById('reset')

  let original = profile
  const fill = (p) => {
    form.elements.username.value = p.username
    form.elements.email.value = p.email
    form.elements.phone.value = p.phone ?? ''
  }
  fill(profile)
  // Email, SĐT: phải nhập mã gửi tới email HIỆN TẠI trước rồi mới mở ô (server cũng đòi mã này). 1 mã mở được cả 2 ô.
  let currentOtp = null
  const verifyCurrent = async () => {
    await api('/users/me/otp', { method: 'POST' })
    await askOtp(original.email, async (otp) => {
      await api('/users/me/otp/verify', { method: 'POST', body: { otp } })
      currentOtp = otp
    })
  }
  const locks = [['email', 'email-unlock'], ['phone', 'phone-unlock']].map(([name, id]) => {
    const input = form.elements[name]
    const button = document.getElementById(id)
    button.addEventListener('click', async () => {
      setBusy(button, true)
      try {
        if (!currentOtp) await verifyCurrent()
        input.readOnly = false
        button.hidden = true
        input.focus()
        input.select()
      } catch (err) {
        toast(errorMessage(err), 'danger')
      }
      setBusy(button, false)
    })
    return () => {
      input.readOnly = true
      button.hidden = false
    }
  })
  const lockAll = () => {
    currentOtp = null
    locks.forEach((lock) => lock())
  }
  const dirty = trackDirty(form, save)
  const syncReset = () => (reset.disabled = save.disabled)
  form.addEventListener('input', syncReset)
  syncReset()
  reset.addEventListener('click', () => {
    fill(original)
    showFieldErrors(form, {})
    dirty.update()
    syncReset()
  })

  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    const v = formValues(form)
    // Khớp UpdateRequest trong Server/internal/user/dto.go
    const ok = showFieldErrors(form, {
      username: v.username.length < 3 ? 'Tên tối thiểu 3 ký tự' : v.username.length > 255 ? 'Tên tối đa 255 ký tự' : null,
      email: !v.email ? 'Nhập email' : !EMAIL_RE.test(v.email) ? 'Email không hợp lệ' : null,
      phone: v.phone && !E164_RE.test(v.phone) ? 'Dùng định dạng quốc tế, ví dụ +84901234567' : null,
    })
    if (!ok) return
    // chỉ gửi trường đã đổi; không gửi chuỗi rỗng: backend sẽ lưu "" vào cột phone (unique) và dễ báo trùng.
    // Tên: PATCH /users/me. SĐT, email: đã nhập mã email hiện tại lúc mở ô (currentOtp); email thêm mã gửi tới email mới.
    const newName = v.username !== original.username
    const newPhone = v.phone && v.phone !== (original.phone ?? '')
    const newEmail = v.email.toLowerCase() !== original.email.toLowerCase()
    if (!newName && !newPhone && !newEmail) return toast('Không có thay đổi nào để lưu', 'info')

    render('#form-error', '')
    setBusy(save, true)
    try {
      if (newName) original = await api('/users/me', { method: 'PATCH', body: { username: v.username } })
      if (newPhone) {
        original = await api('/users/me/phone', { method: 'POST', body: { phone: v.phone, otp: currentOtp } })
        currentOtp = null // server đã dùng mã
      }
      if (newEmail) {
        if (!currentOtp) await verifyCurrent() // vừa dùng mã cho SĐT: xin mã mới
        const current_otp = currentOtp
        await api('/users/me/email/otp', { method: 'POST', body: { email: v.email, current_otp } })
        original = await askOtp(v.email, (otp) => api('/users/me/email', { method: 'POST', body: { email: v.email, otp, current_otp } }))
      }
      if (newPhone || newEmail) lockAll()
      drawCard(original)
      fill(original)
      setBusy(save, false)
      dirty.rebase()
      toast('Đã cập nhật hồ sơ')
    } catch (err) {
      render('#form-error', alertBox(errorMessage(err), 'danger'))
      setBusy(save, false)
      dirty.update()
    }
    syncReset()
  })
}

/** Đổi mật khẩu: POST /users/me/otp gửi mã tới email hiện tại, rồi POST /users/me/password {password, otp} */
function wirePassword() {
  const form = document.getElementById('password-form')
  const save = document.getElementById('password-save')
  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    const { password, confirm } = form.elements
    // khớp luật mật khẩu quản trị trong Server/internal/auth/password_policy.go; kiểm tra trước khi xin mã để khỏi phải
    // đợi 1 phút mới xin lại được
    const ok = showFieldErrors(form, {
      password:
        [...password.value].length < 12 ? 'Mật khẩu tối thiểu 12 ký tự'
        : new TextEncoder().encode(password.value).length > 72 ? 'Mật khẩu quá dài (tối đa 72 byte)'
        : null,
      confirm: confirm.value !== password.value ? 'Hai mật khẩu chưa khớp' : null,
    })
    if (!ok) return
    render('#password-error', '')
    setBusy(save, true)
    try {
      await api('/users/me/otp', { method: 'POST' })
      await askOtp(currentEmail, (otp) => api('/users/me/password', { method: 'POST', body: { password: password.value, otp } }))
      form.reset()
      clearSession()
      location.replace('/login.html?password_changed=1')
    } catch (err) {
      render('#password-error', alertBox(errorMessage(err), 'danger'))
    }
    setBusy(save, false)
  })
}

const codeInput = (name) =>
  h`<input name="${name}" class="input text-center text-lg tracking-[0.5em]" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="\\d{6}" required aria-label="Mã xác thực">`

/** Hộp nhập mã 6 số gửi tới [email]; submit(otp) lỗi (sai mã) thì hiện trong hộp. Đóng hộp = huỷ (reject). */
const askOtp = (email, submit) =>
  askForm({
    title: 'Nhập mã xác thực',
    description: `Mã 6 số vừa được gửi tới ${email}, có hiệu lực 10 phút.`,
    body: codeInput('otp'),
    submit: (els) => submit(els.otp.value),
  })

/** Hộp thoại có 1 form; submit(form.elements) lỗi thì hiện trong hộp, xong thì trả kết quả của submit. Đóng hộp = huỷ (reject). */
function askForm({ title, description, body, confirmLabel = 'Xác nhận', submit }) {
  return new Promise((resolve, reject) => {
    let done = false
    const m = openModal({
      title,
      description,
      size: 'sm',
      body: h`<form id="ask-form" class="space-y-3 pb-2">${body}<div data-error></div></form>`,
      footer: h`<button type="button" class="${btn()}" data-close>Huỷ</button>
        <button type="submit" form="ask-form" class="${btn('primary')}" data-confirm>${confirmLabel}</button>`,
      onClose: () => done || reject(new Error('Đã huỷ, thay đổi chưa được lưu.')),
    })
    const ok = m.dialog.querySelector('[data-confirm]')
    m.dialog.querySelector('form').addEventListener('submit', async (e) => {
      e.preventDefault()
      m.lock(true)
      setBusy(ok, true)
      render(m.dialog.querySelector('[data-error]'), '')
      try {
        const res = await submit(e.target.elements)
        done = true
        m.close()
        resolve(res)
      } catch (err) {
        render(m.dialog.querySelector('[data-error]'), alertBox(errorMessage(err), 'danger'))
        m.lock(false)
        setBusy(ok, false)
      }
    })
    m.dialog.querySelector('input').focus()
  })
}

const passwordField = field('totp-password', 'password', 'Mật khẩu đang dùng', true, h`<input id="totp-password" name="password" type="password" autocomplete="current-password" required class="input">`)

/** Xác thực 2 lớp (Server/internal/auth/totp.go). Bật hay tắt xong server đều huỷ mọi phiên nên phải đăng nhập lại. */
async function wireTotp() {
  const box = document.getElementById('totp-body')
  render(box, loadingBlock('Đang tải…', 'py-4'))
  let status
  try {
    status = await api('/users/me/totp')
  } catch (err) {
    return showError(box, err, wireTotp)
  }
  const required = location.hash === '#totp' // api.js chuyển tới đây khi máy chủ bắt buộc mà tài khoản chưa bật
  render(
    box,
    status.enabled
      ? h`<div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div class="flex flex-wrap items-center gap-2.5 text-sm text-muted">${badge('Đang bật', 'success')}<span>Còn ${status.recovery_codes_left} mã dự phòng</span></div>
          <button type="button" class="${btn('danger-ghost')} self-start" data-totp-off>Tắt xác thực 2 lớp</button>
        </div>`
      : h`<div class="space-y-4">
          ${required && alertBox('Các trang khác chỉ mở sau khi bạn bật xác thực 2 lớp.', 'warning', 'Máy chủ yêu cầu xác thực 2 lớp')}
          <button type="button" class="${btn('primary')}" data-totp-on>${icon(ShieldCheck)}Bật xác thực 2 lớp</button>
        </div>`,
  )
  if (required) document.getElementById('totp').scrollIntoView()
  box.querySelector('[data-totp-on]')?.addEventListener('click', () => enableTotp().catch(() => {}))
  box.querySelector('[data-totp-off]')?.addEventListener('click', () => disableTotp().catch(() => {}))
}

async function enableTotp() {
  const setup = await askForm({
    title: 'Bật xác thực 2 lớp',
    description: 'Nhập lại mật khẩu để tiếp tục.',
    body: passwordField,
    confirmLabel: 'Tiếp tục',
    submit: (els) => api('/users/me/totp/setup', { method: 'POST', body: { password: els.password.value } }),
  })
  const qr = await QRCode.toDataURL(setup.otpauth_url, { width: 440, margin: 1 })
  const { recovery_codes: codes } = await askForm({
    title: 'Quét mã bằng ứng dụng xác thực',
    description: 'Quét mã QR, rồi nhập mã 6 số ứng dụng đang hiện.',
    body: h`<img src="${qr}" alt="Mã QR để thêm tài khoản vào ứng dụng xác thực" width="220" height="220" class="mx-auto rounded-tile border-2 border-ink">
      <p class="text-center text-xs text-muted">Không quét được? Nhập khoá này vào ứng dụng:<br><span class="font-mono text-sm text-fg wrap-anywhere select-all">${setup.secret}</span></p>
      ${codeInput('code')}`,
    confirmLabel: 'Bật',
    submit: (els) => api('/users/me/totp/enable', { method: 'POST', body: { code: els.code.value } }),
  })
  // server đã huỷ mọi phiên: đóng hộp kiểu nào cũng về trang đăng nhập
  const m = openModal({
    title: 'Lưu mã dự phòng',
    description: 'Mất điện thoại thì đăng nhập bằng một trong các mã này, mỗi mã dùng 1 lần. Mã chỉ hiện ở đây một lần.',
    size: 'sm',
    body: h`<ul class="grid grid-cols-2 gap-2 pb-2 text-center font-mono text-sm text-fg">${codes.map((c) => h`<li class="rounded-tile bg-subtle px-2 py-2 select-all">${c}</li>`)}</ul>`,
    footer: h`<button type="button" class="${btn()}" data-copy>${icon(Copy)}Sao chép</button>
      <button type="button" class="${btn('primary')}" data-close>Đăng nhập lại</button>`,
    onClose: signInAgain,
  })
  m.footer.querySelector('[data-copy]').addEventListener('click', () =>
    navigator.clipboard.writeText(codes.join('\n')).then(
      () => toast('Đã sao chép mã dự phòng'),
      () => toast('Trình duyệt không cho sao chép. Hãy ghi lại các mã.', 'danger'),
    ),
  )
}

async function disableTotp() {
  await askForm({
    title: 'Tắt xác thực 2 lớp',
    description: 'Tài khoản sẽ chỉ còn mật khẩu bảo vệ.',
    body: h`${passwordField}
      ${field('totp-code', 'code', 'Mã 6 số hoặc mã dự phòng', true, h`<input id="totp-code" name="code" maxlength="32" autocomplete="one-time-code" required class="input">`)}`,
    confirmLabel: 'Tắt',
    submit: (els) => api('/users/me/totp/disable', { method: 'POST', body: { password: els.password.value, code: els.code.value } }),
  })
  signInAgain()
}

function signInAgain() {
  clearSession()
  location.replace('/login.html?totp=1')
}

load()
