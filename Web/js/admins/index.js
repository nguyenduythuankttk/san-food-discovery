// Quản trị viên (chỉ superadmin): xem tài khoản quản trị, thêm và gỡ admin (GET / POST / DELETE /admin/admins).
// Admin mới đăng nhập trang quản trị bằng email + mật khẩu superadmin đặt, rồi tự đổi mật khẩu ở Hồ sơ.
import { Save, ShieldCheck, ShieldOff, UserMinus } from 'lucide'
import { api, errorMessage, isApiError } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { EMAIL_RE, alertBox, badge, btn, confirmDialog, emptyState, field, formValues, formatDateTime, h, icon, loadingBlock, openModal, render, setBusy, showError, showFieldErrors, toast } from '../shared/ui.js'

const { claims } = initAdmin('admins')
const list = document.getElementById('list')
const ROLES = { superadmin: ['Cấp cao', 'primary'], admin: ['Admin', 'neutral'] }

async function load() {
  if (!list.children.length) render(list, loadingBlock('Đang tải tài khoản quản trị…'))
  let items
  try {
    items = await api('/admin/admins')
  } catch (err) {
    // admin thường mở thẳng link: server trả 403, thử lại cũng vậy nên không có nút Thử lại
    if (isApiError(err, 403)) {
      return render(list, emptyState({ art: 'search', title: 'Cần quyền quản trị viên cấp cao', action: h`<a href="/" class="${btn('primary')}">Về Tổng quan</a>` }))
    }
    return showError(list, err, load)
  }
  render('#count', items.length)
  render(
    list,
    h`<ul class="stagger divide-y divide-line">${items.map((a) => {
      const [label, tone] = ROLES[a.role] ?? [a.role, 'neutral']
      return h`<li class="flex flex-wrap items-center gap-x-4 gap-y-1.5 px-5 py-4 sm:px-6">
        <div class="min-w-0 flex-1">
          <p class="font-display text-base font-bold text-fg">${a.username}${a.user_id === claims.sub && h` <span class="font-normal text-muted">(bạn)</span>`}</p>
          <p class="truncate text-sm text-muted">${a.email}</p>
        </div>
        ${a.totp_enabled ? badge(h`${icon(ShieldCheck, 'size-3.5')}2 lớp`, 'success') : badge('Chưa bật 2 lớp', 'warning')}
        ${badge(label, tone)}
        <p class="w-full text-xs text-muted tabular sm:w-40 sm:text-right">Tạo lúc ${formatDateTime(a.created_at)}</p>
        ${a.totp_enabled && a.user_id !== claims.sub && h`<button type="button" class="${btn('danger-ghost', 'sm')}" data-reset-totp="${a.user_id}">${icon(ShieldOff)}Gỡ 2 lớp</button>`}
        ${a.user_id !== claims.sub && h`<button type="button" class="${btn('danger-ghost', 'sm')}" data-remove="${a.user_id}">${icon(UserMinus)}Gỡ quyền</button>`}
      </li>`
    })}</ul>`,
  )
  list.querySelectorAll('[data-reset-totp]').forEach((b) =>
    b.addEventListener('click', () => {
      const a = items.find((x) => x.user_id === b.dataset.resetTotp)
      confirmDialog({
        title: 'Gỡ xác thực 2 lớp?',
        confirmLabel: 'Gỡ',
        body: h`<p>Dùng khi <strong class="text-fg">${a.username}</strong> mất điện thoại và hết mã dự phòng. Hãy xác nhận đúng người qua kênh khác trước. Tài khoản bị đăng xuất mọi nơi và chỉ còn mật khẩu bảo vệ tới khi bật lại.</p>`,
        onConfirm: async () => {
          await api(`/admin/admins/${a.user_id}/totp`, { method: 'DELETE' })
          toast(`Đã gỡ xác thực 2 lớp của ${a.username}`)
          load()
        },
      })
    }),
  )
  list.querySelectorAll('[data-remove]').forEach((b) =>
    b.addEventListener('click', () => {
      const a = items.find((x) => x.user_id === b.dataset.remove)
      confirmDialog({
        title: 'Gỡ quyền quản trị?',
        confirmLabel: 'Gỡ quyền',
        body: h`<p><strong class="text-fg">${a.username}</strong> mất quyền quản trị ngay, bị đăng xuất mọi nơi và trở thành người dùng thường. Muốn cấp lại phải thêm admin bằng email khác.</p>`,
        onConfirm: async () => {
          await api(`/admin/admins/${a.user_id}`, { method: 'DELETE' })
          toast(`Đã gỡ quyền quản trị của ${a.username}`)
          load()
        },
      })
    }),
  )
}

const create = document.getElementById('create')
create.hidden = claims.role !== 'superadmin'
create.addEventListener('click', addDialog)

function addDialog() {
  const m = openModal({
    title: 'Thêm admin',
    description: 'Tài khoản mới đăng nhập bằng email và có thể đổi mật khẩu trong Hồ sơ.',
    body: h`<form id="admin-form" novalidate class="space-y-5 pb-2">
      <div data-form-error></div>
      ${field('admin-username', 'username', 'Tên hiển thị', true, h`<input id="admin-username" name="username" maxlength="255" autocomplete="off" class="input">`)}
      ${field('admin-email', 'email', 'Email', true, h`<input id="admin-email" name="email" type="email" maxlength="255" autocomplete="off" class="input">`)}
      <div class="grid gap-5 sm:grid-cols-2">
        ${field('admin-password', 'password', 'Mật khẩu', true, h`<input id="admin-password" name="password" type="password" autocomplete="new-password" class="input">`, 'Tối thiểu 12 ký tự.')}
        ${field('admin-confirm', 'confirm', 'Nhập lại mật khẩu', true, h`<input id="admin-confirm" name="confirm" type="password" autocomplete="new-password" class="input">`)}
      </div>
    </form>`,
    footer: h`<button type="button" class="${btn()}" data-close>Huỷ</button>
      <button type="submit" form="admin-form" class="${btn('primary')}">${icon(Save)}Thêm admin</button>`,
  })
  const form = m.body.querySelector('form')
  const submit = m.footer.querySelector('[type=submit]')
  form.elements.username.focus()
  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    const v = formValues(form) // formValues cắt khoảng trắng: mật khẩu lấy nguyên văn
    const password = form.elements.password.value
    // khớp CreateAdminRequest và luật mật khẩu quản trị (Server/internal/auth/password_policy.go)
    const ok = showFieldErrors(form, {
      username: v.username.length < 3 ? 'Tên tối thiểu 3 ký tự' : null,
      email: !v.email ? 'Nhập email' : !EMAIL_RE.test(v.email) ? 'Email không hợp lệ' : null,
      password:
        [...password].length < 12 ? 'Mật khẩu tối thiểu 12 ký tự'
        : new TextEncoder().encode(password).length > 72 ? 'Mật khẩu quá dài (tối đa 72 byte)'
        : null,
      confirm: form.elements.confirm.value !== password ? 'Hai mật khẩu chưa khớp' : null,
    })
    if (!ok) return
    m.lock(true)
    setBusy(submit, true)
    try {
      const a = await api('/admin/admins', { method: 'POST', body: { username: v.username, email: v.email, password } })
      m.close()
      toast(`Đã thêm admin ${a.username}`)
      load()
    } catch (err) {
      render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
      m.lock(false)
      setBusy(submit, false)
    }
  })
}

load()
