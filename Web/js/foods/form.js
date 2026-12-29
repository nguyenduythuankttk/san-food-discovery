// Form món ăn dùng cho trang thêm món và chế độ sửa ở trang chi tiết
import { Save } from 'lucide'
import { api, errorMessage, isApiError } from '../shared/api.js'
import { dishCode, labelField } from '../shared/dish-code.js'
import { alertBox, btn, field, formValues, h, icon, imageUploader, loadingBlock, render, setBusy, showError, showFieldErrors, tagInput, trackDirty } from '../shared/ui.js'
import { TOPIC_LABELS } from './content.js'

/** Ô tick của nhóm chỉ dùng để dạy AI (foods.not_dish), dùng chung với "Món mới" ở trang Huấn luyện AI */
export const notDishField = (id) => h`
  <label class="flex min-h-11 cursor-pointer items-start gap-2.5 rounded-tile border border-line px-4 py-2.5">
    <input type="checkbox" id="${id}" name="not_dish" class="mt-1 size-4 shrink-0" aria-describedby="${id}-hint">
    <span class="min-w-0"><span class="block">Không phải món ăn</span>
      <span class="hint block" id="${id}-hint">Nhóm để dạy AI khỏi nhận nhầm, ví dụ đồ điện tử. Khách không thấy nhóm này, quét trúng thì báo “Chưa rõ”.</span></span>
  </label>`

/**
 * food: món đang sửa (không có = tạo mới, kèm chọn chủ đề, kích cỡ và ảnh); initial: giá trị điền sẵn khi tạo mới (món người dùng gợi ý).
 * onSubmit(values) ném ApiError 409 thì báo trùng label ngay tại ô nhập.
 * values: { name, label, search_key, description, not_dish, topic, sizes, image_urls }
 */
export function foodForm(container, { food, initial, submitLabel, onSubmit, onCancel }) {
  const creating = !food
  const start = food ?? initial
  render(
    container,
    h`<form novalidate class="space-y-5">
      <div data-form-error></div>
      <div class="grid gap-5 md:grid-cols-2">
        ${field('food-name', 'name', 'Tên món', true, h`<input id="food-name" name="name" maxlength="255" placeholder="Phở bò" class="input">`)}
        ${field('food-label', 'label', 'Nhãn AI', true, h`<input id="food-label" name="label" maxlength="255" placeholder="pho_bo" spellcheck="false" class="input font-mono">`, 'Nhãn riêng cho từng món, khớp với AI. Phở bò → pho_bo.')}
      </div>
      ${field('food-search-key', 'search_key', 'Từ khoá tìm kiếm', true, h`<div data-tags></div>`, 'Nhấn Enter hoặc dấu phẩy để thêm.')}
      ${field('food-description', 'description', 'Mô tả', false, h`<textarea id="food-description" name="description" rows="4" placeholder="Giới thiệu ngắn về món ăn" class="input"></textarea>`)}
      ${notDishField('food-not-dish')}
      ${creating && h`
        ${field('food-topic', 'topic', 'Chủ đề', false, h`<select id="food-topic" name="topic" class="input"><option value="">Chưa chọn</option>${Object.entries(TOPIC_LABELS).map(([code, label]) => h`<option value="${code}">${label}</option>`)}</select>`, 'Để khách tìm quán dọc đường theo chủ đề.')}
        <fieldset class="space-y-2">
          <legend class="label">Kích cỡ <span class="text-danger">*</span></legend>
          <div data-sizes>${loadingBlock('Đang tải kích cỡ…', 'py-6')}</div>
          <p class="field-error" data-error="sizes" role="alert"></p>
        </fieldset>
        ${field('food-images', 'images', 'Ảnh món', true, h`<div data-images></div>`, 'JPEG, PNG hoặc WebP, tối đa 5 MB/ảnh. Ảnh đầu là ảnh bìa.')}`}
      <div class="flex flex-col-reverse gap-2 border-t border-line pt-5 sm:flex-row sm:justify-end">
        <button type="button" class="${btn()}" data-cancel>Huỷ</button>
        <button type="submit" class="${btn('primary')}">${icon(Save)}${submitLabel}</button>
      </div>
    </form>`,
  )
  const form = container.querySelector('form')
  const submit = form.querySelector('[type=submit]')
  form.elements.name.value = start?.name ?? ''
  form.elements.label.value = start?.label ?? ''
  form.elements.description.value = start?.description ?? ''
  form.elements.not_dish.checked = !!start?.not_dish
  const tags = tagInput(form.querySelector('[data-tags]'), {
    id: 'food-search-key',
    value: start?.search_key ?? [],
    placeholder: 'pho, pho bo, bun pho…',
    onChange: () => dirty?.update(),
  })
  form.querySelector('[data-cancel]').addEventListener('click', onCancel)
  // server lưu label ở dạng mã chuẩn của AI ("Bún chả" -> "bun_cha"): đổi ngay trong ô để admin thấy đúng giá trị sẽ lưu.
  // Label cũ đang lưu (vd "Tau-Hu") mà admin không sửa thì để nguyên: sửa mô tả không kéo theo PATCH label (có thể 409)
  const labelEl = form.elements.label
  const normalizeLabel = () => {
    labelEl.value = labelField(labelEl.value, food?.label)
    dirty?.update()
  }
  labelEl.addEventListener('blur', normalizeLabel)

  let dirty
  let images
  if (creating) {
    images = imageUploader(form.querySelector('[data-images]'), { id: 'food-images', value: initial?.image_urls ?? [] })
    const sizesEl = form.querySelector('[data-sizes]')
    submit.disabled = true
    const loadSizes = async () => {
      render(sizesEl, loadingBlock('Đang tải kích cỡ…', 'py-6'))
      try {
        const sizes = await api('/sizes', { auth: false })
        if (!sizes.length) return render(sizesEl, alertBox('Chưa có kích cỡ nào. Vui lòng thử lại sau.'))
        render(
          sizesEl,
          h`<div class="flex flex-wrap gap-3">${sizes.map(
            (s) => h`<label class="flex min-h-11 cursor-pointer items-center gap-2 rounded-tile border border-line px-4 py-2"><input type="checkbox" data-size value="${s.code}"><span>${s.code} – ${s.name}</span></label>`,
          )}</div>`,
        )
        submit.disabled = false
      } catch (err) {
        showError(sizesEl, err, loadSizes)
      }
    }
    loadSizes()
  } else {
    dirty = trackDirty(form, submit, () => tags.value)
  }

  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    normalizeLabel() // Enter trong ô label gửi form mà không blur
    const v = formValues(form)
    const values = {
      name: v.name,
      label: v.label,
      search_key: tags.value,
      description: v.description,
      not_dish: v.not_dish,
      topic: v.topic,
      sizes: [...form.querySelectorAll('[data-size]:checked')].map((c) => c.value),
      image_urls: images?.value ?? [],
    }
    // Khớp binding của CreateRequest / UpdateRequest trong Server/internal/food/dto.go
    const ok = showFieldErrors(form, {
      name: !values.name ? 'Nhập tên món' : null,
      label: !values.label ? 'Nhập nhãn AI' : labelEl.value !== food?.label && !dishCode(values.label) ? 'Nhãn phải có chữ cái hoặc chữ số không dấu (a–z, 0–9)' : null,
      search_key: !values.search_key.length ? 'Thêm ít nhất 1 từ khoá tìm kiếm' : null,
      // cột TEXT của MySQL giới hạn 65.535 byte
      description: values.description.length > 20000 ? 'Mô tả tối đa 20.000 ký tự' : null,
      sizes: creating && !values.sizes.length ? 'Chọn ít nhất 1 kích cỡ' : null,
      images: creating && !values.image_urls.length ? 'Thêm ít nhất 1 ảnh cho món' : null,
    })
    if (!ok || images?.uploading) return
    render(form.querySelector('[data-form-error]'), '')
    setBusy(submit, true)
    try {
      await onSubmit(values)
    } catch (err) {
      // label là cột unique: báo lỗi ngay tại ô nhập
      if (isApiError(err, 409)) showFieldErrors(form, { label: err.message })
      else render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
    }
    setBusy(submit, false)
    dirty?.update()
  })
}
