// Form quán ăn (trang thêm quán và chế độ sửa ở trang chi tiết), cùng các mảnh hiển thị trạng thái quán
import { Clock, ExternalLink, Images, LocateFixed, MapPin, Moon, Save, Star, Store } from 'lucide'
import { errorMessage, isApiError } from '../shared/api.js'
import {
  CLOCK_RE,
  alertBox,
  badge,
  btn,
  coordinateError,
  currentPosition,
  field,
  formValues,
  h,
  icon,
  imageUploader,
  isOvernight,
  mapsUrl,
  render,
  setBusy,
  showFieldErrors,
  toast,
  trackDirty,
} from '../shared/ui.js'

export const openBadge = (s) => (s.is_open ? badge('Đang mở cửa', 'success') : badge('Đã đóng cửa'))

export const openingHours = (s) =>
  h`<span class="inline-flex items-center gap-1.5 tabular">${s.open_time} – ${s.close_time}${isOvernight(s.open_time, s.close_time) && h`<span title="mở qua đêm">${icon(Moon, 'size-3.5 text-info')}<span class="sr-only">mở qua đêm</span></span>`}</span>`

export const rating = (s) =>
  s.rating_count
    ? h`<span class="inline-flex items-center gap-1 tabular">${icon(Star, 'size-3.5 fill-sun text-ink')}${s.rating.toFixed(1)}<span class="text-muted">(${s.rating_count})</span></span>`
    : h`<span class="text-muted">Chưa có đánh giá</span>`

const PHONE_RE = /^\+?[\d\s.-]+$/

const section = (ic, title, description, body) => h`
  <div class="grid gap-5 px-5 py-6 lg:grid-cols-[14rem_minmax(0,1fr)] lg:gap-8">
    <div>
      <h2 class="flex items-center gap-2 text-sm font-semibold text-fg">${icon(ic, 'size-4 text-muted')}${title}</h2>
      <p class="mt-1 text-xs text-muted">${description}</p>
    </div>
    <div class="space-y-5">${body}</div>
  </div>`

/**
 * store: quán đang sửa (không có = tạo mới, kèm tải ảnh).
 * onSubmit(values) ném ApiError 409 thì báo trùng Place ID ngay tại ô nhập.
 */
export function storeForm(container, { store, submitLabel, onSubmit, onCancel }) {
  const creating = !store
  render(
    container,
    h`<form novalidate class="card divide-y divide-line">
      <div class="px-5 pt-5 empty:hidden" data-form-error></div>
      ${section(Store, 'Thông tin chung', 'Tên và địa chỉ hiển thị trong ứng dụng.', h`
        ${field('store-name', 'name', 'Tên quán', true, h`<input id="store-name" name="name" maxlength="255" placeholder="Phở Thìn Bờ Hồ" class="input">`)}
        ${field('store-address', 'address', 'Địa chỉ', true, h`<input id="store-address" name="address" maxlength="255" placeholder="13 Lò Đúc, Hai Bà Trưng, Hà Nội" class="input">`)}
        <div class="grid gap-5 sm:grid-cols-2">
          ${field('store-phone', 'phone', 'Số điện thoại', false, h`<input id="store-phone" name="phone" type="tel" inputmode="tel" maxlength="20" placeholder="0901 234 567" class="input">`)}
          ${field('store-place-id', 'place_id', 'Google Place ID', false, h`<input id="store-place-id" name="place_id" maxlength="255" placeholder="ChIJ…" spellcheck="false" class="input font-mono">`, 'Mỗi Place ID chỉ dùng cho một quán.')}
        </div>`)}
      ${section(MapPin, 'Vị trí', 'Giúp khách tìm quán gần đây.', h`
        <div class="grid gap-5 sm:grid-cols-2">
          ${field('store-lat', 'latitude', 'Vĩ độ', true, h`<input id="store-lat" name="latitude" inputmode="decimal" placeholder="21.028511" class="input tabular">`)}
          ${field('store-lng', 'longitude', 'Kinh độ', true, h`<input id="store-lng" name="longitude" inputmode="decimal" placeholder="105.804817" class="input tabular">`)}
        </div>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="${btn('secondary', 'sm')}" data-locate>${icon(LocateFixed)}Dùng vị trí hiện tại</button>
          <a target="_blank" rel="noreferrer noopener" hidden data-map class="inline-flex h-9 items-center gap-1.5 rounded-full px-3.5 text-sm font-medium text-primary transition-colors duration-200 hover:bg-primary-soft">${icon(ExternalLink)}Kiểm tra trên Google Maps</a>
        </div>`)}
      ${section(Clock, 'Giờ mở cửa', 'Giờ đóng sớm hơn giờ mở được tính sang hôm sau.', h`
        <div class="grid gap-5 sm:grid-cols-2">
          ${field('store-open', 'open_time', 'Giờ mở cửa', true, h`<input id="store-open" name="open_time" type="time" step="60" class="input tabular">`)}
          ${field('store-close', 'close_time', 'Giờ đóng cửa', true, h`<input id="store-close" name="close_time" type="time" step="60" class="input tabular">`)}
        </div>
        <p class="flex items-center gap-2 text-sm text-info" hidden data-overnight></p>`)}
      ${creating && section(Images, 'Ảnh quán', 'Không bắt buộc. Ảnh đầu tiên là ảnh bìa.', field('store-images', 'images', 'Ảnh', false, h`<div data-images></div>`, 'JPEG, PNG hoặc WebP, tối đa 5MB mỗi ảnh.'))}
      <div class="flex flex-col-reverse gap-2 px-5 py-4 sm:flex-row sm:justify-end">
        <button type="button" class="${btn()}" data-cancel>Huỷ</button>
        <button type="submit" class="${btn('primary')}">${icon(Save)}${submitLabel}</button>
      </div>
    </form>`,
  )
  const form = container.querySelector('form')
  const submit = form.querySelector('[type=submit]')
  const el = form.elements
  el.name.value = store?.name ?? ''
  el.address.value = store?.address ?? ''
  el.phone.value = store?.phone ?? ''
  el.place_id.value = store?.place_id ?? ''
  el.latitude.value = store ? String(store.latitude) : ''
  el.longitude.value = store ? String(store.longitude) : ''
  el.open_time.value = store?.open_time ?? '07:00'
  el.close_time.value = store?.close_time ?? '22:00'
  const images = creating ? imageUploader(form.querySelector('[data-images]'), { id: 'store-images' }) : null
  const dirty = creating ? null : trackDirty(form, submit)

  // gợi ý theo giá trị đang nhập: link bản đồ khi toạ độ hợp lệ, dòng "mở qua đêm"
  const hints = () => {
    const v = formValues(form)
    const map = form.querySelector('[data-map]')
    map.hidden = !!(coordinateError(v.latitude, 'Vĩ độ', 90) || coordinateError(v.longitude, 'Kinh độ', 180))
    map.href = mapsUrl(Number(v.latitude), Number(v.longitude))
    const overnight = form.querySelector('[data-overnight]')
    overnight.hidden = !(CLOCK_RE.test(v.open_time) && CLOCK_RE.test(v.close_time) && isOvernight(v.open_time, v.close_time))
    render(overnight, h`${icon(Moon)}Quán mở qua đêm: từ ${v.open_time} hôm nay đến ${v.close_time} sáng hôm sau.`)
  }
  form.addEventListener('input', hints)
  hints()

  const locate = form.querySelector('[data-locate]')
  locate.addEventListener('click', async () => {
    setBusy(locate, true)
    try {
      const pos = await currentPosition()
      el.latitude.value = pos.latitude
      el.longitude.value = pos.longitude
      form.dispatchEvent(new Event('input'))
    } catch (err) {
      toast(err.message, 'danger')
    }
    setBusy(locate, false)
  })
  form.querySelector('[data-cancel]').addEventListener('click', onCancel)

  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    const v = formValues(form)
    // Khớp binding của CreateRequest trong Server/internal/store/dto.go
    const ok = showFieldErrors(form, {
      name: !v.name ? 'Nhập tên quán' : null,
      address: !v.address ? 'Nhập địa chỉ' : null,
      phone: v.phone && !PHONE_RE.test(v.phone) ? 'Số điện thoại chỉ gồm chữ số, dấu +, khoảng trắng, dấu chấm, gạch ngang' : null,
      latitude: coordinateError(v.latitude, 'Vĩ độ', 90),
      longitude: coordinateError(v.longitude, 'Kinh độ', 180),
      open_time: CLOCK_RE.test(v.open_time) ? null : 'Chọn giờ mở cửa',
      // backend coi open == close là luôn đóng cửa
      close_time: !CLOCK_RE.test(v.close_time) ? 'Chọn giờ đóng cửa' : v.close_time === v.open_time ? 'Giờ đóng cửa phải khác giờ mở cửa' : null,
    })
    if (!ok || images?.uploading) return
    render(form.querySelector('[data-form-error]'), '')
    setBusy(submit, true)
    try {
      await onSubmit({ ...v, image_urls: images?.value ?? [] })
    } catch (err) {
      // place_id là cột unique
      if (isApiError(err, 409)) showFieldErrors(form, { place_id: err.message })
      else render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
    }
    setBusy(submit, false)
    dirty?.update()
  })
}
