import { Mail, Phone, ShieldCheck } from 'lucide'
import { api, clearSession, errorMessage, imageFilesError, imageForm } from '../shared/api.js'
import { initAdmin, showUser } from '../shared/layout.js'
import { E164_RE, EMAIL_RE, alertBox, avatar, badge, btn, formValues, h, icon, openModal, render, setBusy, showError, showFieldErrors, toast, trackDirty } from '../shared/ui.js'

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
    // khớp ChangePasswordRequest (min=6) và hashPassword (tối đa 72 byte) trong Server/internal/auth/password.go;
    // kiểm tra trước khi xin mã để khỏi phải đợi 1 phút mới xin lại được
    const ok = showFieldErrors(form, {
      password:
        password.value.length < 6 ? 'Mật khẩu tối thiểu 6 ký tự'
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

/** Hộp nhập mã 6 số gửi tới [email]; submit(otp) lỗi (sai mã) thì hiện trong hộp. Đóng hộp = huỷ (reject). */
function askOtp(email, submit) {
  return new Promise((resolve, reject) => {
    let done = false
    const m = openModal({
      title: 'Nhập mã xác thực',
      description: `Mã 6 số vừa được gửi tới ${email}, có hiệu lực 10 phút.`,
      size: 'sm',
      body: h`<form id="otp-form" class="space-y-3 pb-2">
        <input name="otp" class="input text-center text-lg tracking-[0.5em]" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="\\d{6}" required aria-label="Mã xác thực">
        <div data-error></div></form>`,
      footer: h`<button type="button" class="${btn()}" data-close>Huỷ</button>
        <button type="submit" form="otp-form" class="${btn('primary')}" data-confirm>Xác nhận</button>`,
      onClose: () => done || reject(new Error('Đã huỷ, thay đổi chưa được lưu.')),
    })
    const ok = m.dialog.querySelector('[data-confirm]')
    m.dialog.querySelector('form').addEventListener('submit', async (e) => {
      e.preventDefault()
      m.lock(true)
      setBusy(ok, true)
      render(m.dialog.querySelector('[data-error]'), '')
      try {
        const res = await submit(e.target.elements.otp.value)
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

load()
