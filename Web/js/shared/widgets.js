// Thẻ dùng chung cho trang chi tiết món và quán: yêu thích, ảnh, đánh giá
import { ChevronLeft, Heart, Languages, Pencil, Plus, Star, Trash2, Upload } from 'lucide'
import { IMAGE_TYPES, api, errorMessage, imageFilesError, imageForm, isApiError } from './api.js'
import {
  COVER_BADGE,
  alertBox,
  avatar,
  badge,
  btn,
  confirmDialog,
  emptyState,
  field,
  h,
  icon,
  imageUploader,
  loadingBlock,
  openModal,
  pagination,
  render,
  setBusy,
  showError,
  thumb,
  toast,
} from './ui.js'

/** Liên kết quay lại đặt trên tiêu đề trang */
export const backLink = (href, label) =>
  h`<a href="${href}" class="-ml-2.5 mb-3 inline-flex min-h-9 items-center gap-1 rounded-full py-1 pr-3.5 pl-2 text-sm font-medium text-muted transition-colors duration-200 hover:bg-fg/[0.05] hover:text-fg">${icon(ChevronLeft)}${label}</a>`

/** Tiêu đề trang thường (không phải khay xanh) */
export const pageHeader = ({ back, title, description = '', meta = '', actions = '' }) => h`
  <header class="mb-7 sm:mb-9">
    ${back && backLink(back.href, back.label)}
    <div class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div class="min-w-0">
        <h1 class="text-[1.75rem] leading-tight font-extrabold tracking-[-0.01em] text-balance text-fg sm:text-[2rem]">${title}</h1>
        ${meta && h`<div class="mt-2.5 flex flex-wrap items-center gap-2">${meta}</div>`}
        ${description && h`<p class="mt-2 max-w-2xl text-[15px] leading-relaxed text-pretty text-muted">${description}</p>`}
      </div>
      ${actions && h`<div class="flex shrink-0 flex-wrap items-center gap-2">${actions}</div>`}
    </div>
  </header>`

/** Ảnh chụp đặt bên phải khay đầu trang chi tiết */
export const heroPhoto = (src, alt) => thumb(src, alt, 'aspect-[16/10] rounded-tile ring-1 ring-edge lg:aspect-auto lg:min-h-72')

/**
 * Đầu trang chi tiết: khay xanh rêu nhạt viền mực, tên cỡ lớn, vài con số chính (facts: [{label, value, sub}])
 * và media (HTML: sticker món trong khung tem, ảnh bìa quán hoặc tranh quán khi chưa có ảnh) bên phải khay.
 */
export const detailHero = ({ back, title, meta = '', lede = '', facts = [], actions = '', media = '' }) => h`
  <header class="mb-6 sm:mb-8">
    ${backLink(back.href, back.label)}
    <div class="grid gap-3 rounded-panel border-2 border-ink bg-primary-soft p-2.5 sm:p-3 ${media ? 'lg:grid-cols-[minmax(0,1fr)_minmax(0,20rem)] xl:grid-cols-[minmax(0,1fr)_minmax(0,24rem)]' : ''}">
      <div class="flex min-w-0 flex-col px-3.5 pt-4 pb-3.5 sm:px-6 sm:pt-7 sm:pb-6">
        ${meta && h`<div class="mb-4 flex flex-wrap items-center gap-2">${meta}</div>`}
        <h1 class="text-[2.5rem] leading-[1.1] text-balance text-primary-soft-fg sm:text-[3rem] lg:text-[3.5rem]">${title}</h1>
        ${lede && h`<div class="mt-3 max-w-2xl text-[15px] leading-relaxed text-pretty text-fg/80 sm:text-base">${lede}</div>`}
        ${facts.length > 0 && h`<dl class="mt-7 flex flex-wrap gap-x-10 gap-y-5">${facts.map(
          (f) => h`<div class="min-w-0">
            <dt class="text-[13px] font-medium text-primary-soft-fg/80">${f.label}</dt>
            <dd class="mt-1.5 font-display text-[1.65rem] leading-none font-extrabold tracking-[-0.01em] text-primary-soft-fg tabular sm:text-[1.9rem]">${f.value}</dd>
            ${f.sub && h`<dd class="mt-1.5 text-xs text-primary-soft-fg/80">${f.sub}</dd>`}
          </div>`,
        )}</dl>`}
        ${actions && h`<div class="mt-auto flex flex-wrap items-center gap-2 pt-7" data-hero-actions>${actions}</div>`}
      </div>
      ${media}
    </div>
  </header>`

export const detailHeroSkeleton = (label) => h`
  <div aria-busy="true" aria-label="${label}">
    <div class="skeleton mb-4 h-4 w-20"></div>
    <div class="mb-8 rounded-panel bg-primary-soft/70 px-6 pt-8 pb-7 sm:px-9">
      <div class="skeleton mb-5 h-5 w-32 bg-surface/70"></div>
      <div class="skeleton h-11 w-2/3 max-w-md bg-surface/70"></div>
      <div class="skeleton mt-8 h-8 w-56 bg-surface/70"></div>
    </div>
    <div class="skeleton h-56 w-full rounded-card"></div>
  </div>`

/** Một dòng của thẻ thông tin (<dl>) ở trang chi tiết */
export const infoItem = (label, value, wide = false) =>
  h`<div class="${wide ? 'sm:col-span-2' : ''}"><dt class="text-[13px] text-muted">${label}</dt><dd class="mt-1 text-[15px] text-fg">${value}</dd></div>`

/** Chế độ sửa nằm trên URL (?edit=1): tải lại trang vẫn đang sửa */
export const isEditing = () => new URLSearchParams(location.search).get('edit') === '1'
export function setEditing(on) {
  const next = new URLSearchParams(location.search)
  if (on) next.set('edit', '1')
  else next.delete('edit')
  history.replaceState(null, '', `?${next}`)
}

/** Trang vừa tạo xong chuyển sang kèm ?created=1: báo một lần rồi bỏ khỏi URL */
export function flashCreated(message) {
  const next = new URLSearchParams(location.search)
  if (!next.has('created')) return
  toast(message)
  next.delete('created')
  history.replaceState(null, '', `?${next}`)
}

/**
 * Trang chi tiết không tải được: ID sai (không có err), không tìm thấy (404) hoặc lỗi khác (kèm Thử lại).
 * noun: "món" | "quán"; header: tiêu đề vẽ phía trên thẻ báo lỗi.
 */
export function showDetailError(el, { header = '', noun, id, listHref, err, retry }) {
  render(el, h`${header}<section class="card"></section>`)
  const card = el.lastElementChild
  if (!err) render(card, emptyState({ art: 'search', title: `ID ${noun} không hợp lệ`, description: `ID ${noun} phải là số nguyên dương.` }))
  else if (isApiError(err, 404)) {
    render(card, emptyState({ art: 'search', title: `Không tìm thấy ${noun} #${id}`, description: `${noun[0].toUpperCase()}${noun.slice(1)} có thể đã bị xoá hoặc ID không đúng.`, action: h`<a href="${listHref}" class="${btn()}">Về danh sách ${noun}</a>` }))
  } else showError(card, err, retry)
}

/** Thẻ có tiêu đề: trả về phần tử section, nội dung đặt vào [data-body] */
export function cardSection({ title, description = '', actions = '' }) {
  const el = document.createElement('section')
  el.className = 'card'
  render(
    el,
    h`<div class="flex flex-col gap-3 px-5 pt-5 sm:flex-row sm:items-start sm:justify-between sm:px-6 sm:pt-6">
      <div class="min-w-0">
        <h2 class="text-[1.375rem] leading-tight text-fg" data-title>${title}</h2>
        <p class="mt-1 text-sm leading-relaxed text-muted empty:hidden" data-description>${description}</p>
      </div>
      ${actions && h`<div class="flex shrink-0 flex-wrap items-center gap-2" data-actions>${actions}</div>`}
    </div>
    <div class="p-5 sm:p-6" data-body></div>`,
  )
  return el
}

// ================= yêu thích =================

/** Nút yêu thích của admin đang đăng nhập; kind: foods | stores */
export async function favoriteButton(button, kind, id) {
  const path = `/users/me/favorites/${kind}/${id}`
  let saved = null
  const draw = () => {
    button.className = btn()
    button.setAttribute('aria-pressed', !!saved)
    render(button, h`${icon(Heart, saved ? 'size-4 fill-current' : 'size-4')}${saved ? 'Đã yêu thích' : 'Yêu thích'}`)
  }
  draw()
  setBusy(button, true)
  try {
    saved = await api(path)
  } catch (err) {
    if (!isApiError(err, 404)) {
      button.title = errorMessage(err)
      setBusy(button, false)
      button.disabled = true
      return
    }
  }
  setBusy(button, false)
  draw()
  button.addEventListener('click', async () => {
    setBusy(button, true)
    try {
      if (saved) {
        await api(path, { method: 'DELETE' })
        saved = null
        toast('Đã bỏ yêu thích')
      } else {
        saved = await api(path, { method: 'PUT' })
        toast('Đã lưu vào yêu thích')
      }
    } catch (err) {
      toast(errorMessage(err), 'danger')
    }
    setBusy(button, false)
    draw()
  })
}

// ================= ảnh của món / quán =================

/**
 * Ảnh của món hoặc quán: tải từ máy lên, xoá; ảnh đầu tiên là ảnh bìa.
 * basePath: /foods/:id hoặc /stores/:id (đọc công khai, sửa qua /admin + basePath).
 * uploadEach: món chỉ nhận 1 file mỗi request nên gửi lần lượt; quán nhận tối đa 10 file một lần.
 */
export function imageGallery({ owner, ownerName, basePath, uploadEach = false, minimumImages = 0, onChange }) {
  const card = cardSection({ title: `Ảnh của ${owner.toLowerCase()}` })
  const body = card.querySelector('[data-body]')
  body.className += ' space-y-5'
  render(
    body,
    h`<div class="flex flex-col gap-1.5">
        <label for="gallery-file" class="label">Thêm ảnh</label>
        <input id="gallery-file" type="file" accept="${IMAGE_TYPES.join(',')}" multiple hidden>
        <div><button type="button" class="${btn('primary')}" data-upload>${icon(Upload)}Tải ảnh lên</button></div>
        <p class="field-error" role="alert" data-upload-error></p>
        <p class="hint">JPEG, PNG hoặc WebP, tối đa 5MB mỗi ảnh.</p>
      </div>
      <div data-list>${h`<div class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">${[0, 1, 2].map(() => h`<div class="skeleton aspect-[4/3] rounded-tile"></div>`)}</div>`}</div>`,
  )
  const list = body.querySelector('[data-list]')
  const file = body.querySelector('#gallery-file')
  const uploadBtn = body.querySelector('[data-upload]')
  const uploadError = body.querySelector('[data-upload-error]')
  let items = []

  const draw = () => {
    render(card.querySelector('[data-description]'), items.length ? `${items.length} ảnh · ảnh đầu tiên là ảnh bìa` : 'Chưa có ảnh nào')
    if (!items.length) {
      return render(
        list,
        emptyState({ art: 'plate', title: `${owner} chưa có ảnh`, description: 'Ảnh đầu tiên được thêm sẽ tự động trở thành ảnh bìa.', cls: 'rounded-tile border border-dashed border-line-strong py-10' }),
      )
    }
    const locked = items.length <= minimumImages
    render(
      list,
      h`<ul class="stagger grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">${items.map(
        (img, i) => h`<li class="overflow-hidden rounded-tile bg-surface shadow-raised ring-1 ring-edge">
          <div class="relative">${thumb(img.url, `${ownerName} – ảnh ${i + 1}`, 'aspect-[4/3]')}${img.is_cover && COVER_BADGE}</div>
          <div class="flex items-center justify-between gap-2 px-2.5 py-2">
            <a href="${img.url}" target="_blank" rel="noreferrer noopener" class="min-w-0 truncate text-xs text-muted hover:text-fg hover:underline" title="${img.url}">Ảnh #${img.image_id}</a>
            <button type="button" class="${btn('danger-ghost', 'icon-sm')}" data-delete="${i}" aria-label="Xoá ảnh ${i + 1}" title="${locked ? 'Món phải có ít nhất một ảnh' : 'Xoá ảnh'}" ${locked ? h`disabled` : ''}>${icon(Trash2)}</button>
          </div>
        </li>`,
      )}</ul>`,
    )
    list.querySelectorAll('[data-delete]').forEach((b) =>
      b.addEventListener('click', () => {
        const img = items[Number(b.dataset.delete)]
        confirmDialog({
          title: 'Xoá ảnh này?',
          confirmLabel: 'Xoá ảnh',
          body: h`<div class="space-y-3">${thumb(img.url, 'Ảnh sắp xoá', 'aspect-video rounded-tile')}${img.is_cover && h`<p>Đây là ảnh bìa: ảnh kế tiếp sẽ tự động trở thành ảnh bìa mới.</p>`}</div>`,
          onConfirm: async () => {
            await api(`/admin${basePath}/images/${img.image_id}`, { method: 'DELETE' })
            toast('Đã xoá ảnh')
            await load()
            onChange?.()
          },
        })
      }),
    )
  }

  async function load() {
    try {
      items = await api(`${basePath}/images`, { auth: false })
      draw()
    } catch (err) {
      showError(list, err, load)
    }
  }

  uploadBtn.addEventListener('click', () => file.click())
  file.addEventListener('change', async () => {
    const files = [...file.files]
    file.value = ''
    if (!files.length) return
    uploadError.textContent = imageFilesError(files, 10) ?? ''
    if (uploadError.textContent) return
    setBusy(uploadBtn, true)
    try {
      const created = []
      // tuần tự để server xếp thứ tự và ảnh bìa đúng
      if (uploadEach) for (const f of files) created.push(await api(`/admin${basePath}/images`, { method: 'POST', body: imageForm([f]) }))
      else created.push(...(await api(`/admin${basePath}/images`, { method: 'POST', body: imageForm(files) })))
      toast(created.length > 1 ? `Đã thêm ${created.length} ảnh` : created[0]?.is_cover ? 'Đã thêm ảnh bìa' : 'Đã thêm ảnh')
      await load()
      onChange?.()
    } catch (err) {
      uploadError.textContent = errorMessage(err)
    }
    setBusy(uploadBtn, false)
  })

  load()
  return card
}

// ================= đánh giá =================

const profileCache = new Map()

/** Tên + ảnh đại diện của người viết (GET /users/:id công khai), nhớ lại trong trang */
export function reviewAuthor(userId, own = false) {
  const el = document.createElement('span')
  el.className = 'flex items-center gap-2'
  const draw = (name, url) => render(el, h`${avatar(url)}<span class="font-medium text-fg">${name}${own ? ' (bạn)' : ''}</span>`)
  draw('Đang tải tác giả…')
  if (!profileCache.has(userId)) profileCache.set(userId, api(`/users/${encodeURIComponent(userId)}`, { auth: false }))
  profileCache.get(userId).then(
    (p) => draw(p.username, p.avatar_url),
    () => draw('Người dùng'),
  )
  return el
}

const PAGE_SIZE = 5

/** Chọn 1–5 sao: radio ẩn trong từng ngôi sao nên vẫn dùng được bàn phím (mũi tên) và trình đọc màn hình */
const starPicker = (name, value) => h`
  <fieldset class="star-picker min-w-0">
    <legend class="label mb-1.5">Điểm đánh giá<span class="ml-0.5 text-danger" aria-hidden="true">*</span></legend>
    <div class="stars flex w-fit">
      ${[1, 2, 3, 4, 5].map((v) => h`<label class="star" title="${v} sao">
        <input type="radio" name="${name}" value="${v}" class="sr-only" ${v === value ? h`checked` : ''}>${icon(Star, 'size-8')}<span class="sr-only">${v} sao</span>
      </label>`)}
    </div>
    <p class="field-error" data-error="${name}" role="alert"></p>
  </fieldset>`

/** Đánh giá của món / quán: xem, viết, sửa đánh giá của chính mình. Web chỉ cho admin đăng nhập nên xoá được
 * đánh giá của bất kỳ ai (kiểm duyệt; server cũng xét role admin). kind: foods | stores */
export function reviewsCard({ kind, id, userId, onChange }) {
  const path = `/${kind}/${id}/reviews`
  const card = cardSection({
    title: 'Đánh giá',
    description: 'Chia sẻ trải nghiệm của bạn. Bạn sửa được đánh giá do mình viết và xoá được đánh giá spam hoặc vi phạm của bất kỳ ai.',
    actions: h`<button type="button" class="${btn()}" data-new>${icon(Plus)}Viết đánh giá</button>`,
  })
  const body = card.querySelector('[data-body]')
  let page = 1

  async function load() {
    render(body, loadingBlock('Đang tải đánh giá…'))
    let data
    try {
      data = await api(path, { query: { page, size: PAGE_SIZE } }) // gửi token để server trả mine (bài của mình)
    } catch (err) {
      return showError(body, err, load)
    }
    const pageCount = Math.max(1, Math.ceil(data.total / PAGE_SIZE))
    if (page > pageCount) {
      page = pageCount
      return load()
    }
    render(card.querySelector('[data-title]'), `Đánh giá (${data.total})`)
    // mỗi người 1 đánh giá: đã có bài của mình thì chỉ cho sửa bài đó
    card.querySelector('[data-new]').hidden = !!data.mine || data.items.some((r) => r.user_id === userId)
    if (!data.items.length) {
      return render(body, emptyState({ art: 'plate', title: 'Chưa có đánh giá', description: 'Hãy chia sẻ trải nghiệm đầu tiên của bạn.' }))
    }
    render(
      body,
      h`<ul class="divide-y divide-line">${data.items.map(
        (r, i) => h`<li class="space-y-3 py-4 first:pt-0">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span data-author="${i}"></span>
            <span class="flex items-center gap-1 text-sm text-fg" aria-label="${r.score} trên 5 sao">${icon(Star, 'size-4 fill-sun text-ink')}${r.score}/5</span>
          </div>
          ${r.comment && h`<div class="space-y-1">
            <p class="text-sm break-words whitespace-pre-wrap text-fg" data-comment="${i}">${r.comment}</p>
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs text-muted" data-mt="${i}" hidden>Bản dịch máy</span>
              <button type="button" class="${btn('ghost', 'sm')}" data-translate="${i}">${icon(Languages)}Dịch sang tiếng Anh</button>
            </div>
          </div>`}
          ${r.images.length > 0 && h`<ul class="flex flex-wrap gap-2">${r.images.map(
            (url, j) => h`<li><a href="${url}" target="_blank" rel="noreferrer noopener" class="block rounded-tile">${thumb(url, `Ảnh đánh giá ${j + 1}`, 'size-20 rounded-tile ring-1 ring-edge')}</a></li>`,
          )}</ul>`}
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="flex flex-wrap items-center gap-2">
              <time datetime="${r.created_at}" class="text-xs text-muted">${new Date(r.created_at).toLocaleString('vi-VN')}</time>
              ${r.uncounted && h`<span title="Người viết chưa check-in ở quán nên số sao không tính vào điểm của quán">${badge('Không tính điểm')}</span>`}
            </span>
            <div class="flex gap-2">
              ${r.user_id === userId && h`<button type="button" class="${btn('secondary', 'sm')}" data-edit="${i}">${icon(Pencil)}Sửa đánh giá</button>`}
              <button type="button" class="${btn('danger-ghost', 'sm')}" data-delete="${i}">${icon(Trash2)}Xoá đánh giá</button>
            </div>
          </div>
        </li>`,
      )}</ul><div class="pt-4" data-pages></div>`,
    )
    body.querySelectorAll('[data-author]').forEach((el) => {
      const r = data.items[Number(el.dataset.author)]
      el.replaceWith(reviewAuthor(r.user_id, r.user_id === userId))
    })
    body.querySelectorAll('[data-edit]').forEach((b) => b.addEventListener('click', () => openEditor(data.items[Number(b.dataset.edit)].review_id)))
    // C6-3: dịch máy nội dung đánh giá sang tiếng Anh (POST /translate theo id); bấm lần nữa để xem bản gốc
    body.querySelectorAll('[data-translate]').forEach((b) =>
      b.addEventListener('click', async () => {
        const i = Number(b.dataset.translate)
        const r = data.items[i]
        const text = body.querySelector(`[data-comment="${i}"]`)
        const label = body.querySelector(`[data-mt="${i}"]`)
        if (!label.hidden) {
          text.textContent = r.comment
          label.hidden = true
          return render(b, h`${icon(Languages)}Dịch sang tiếng Anh`)
        }
        b.disabled = true
        try {
          const type = kind === 'stores' ? 'store_review' : 'food_review'
          const res = await api('/translate', { method: 'POST', body: { lang: 'en', items: [{ type, id: r.review_id }] } })
          const it = res.items[0]
          if (!it?.machine_translated) return toast('Đánh giá này đã viết bằng tiếng Anh.', 'info')
          text.textContent = it.text
          label.hidden = false
          render(b, h`${icon(Languages)}Xem bản gốc`)
        } catch (err) {
          toast(errorMessage(err), 'danger')
        } finally {
          b.disabled = false
        }
      }),
    )
    body.querySelectorAll('[data-delete]').forEach((b) =>
      b.addEventListener('click', () =>
        confirmDialog({
          title: 'Xoá đánh giá?',
          confirmLabel: 'Xoá đánh giá',
          body:
            data.items[Number(b.dataset.delete)].user_id === userId
              ? 'Đánh giá của bạn sẽ bị xoá vĩnh viễn.'
              : 'Đánh giá của người khác sẽ bị xoá vĩnh viễn. Chỉ nên xoá đánh giá spam hoặc vi phạm.',
          onConfirm: async () => {
            await api(`${path}/${data.items[Number(b.dataset.delete)].review_id}`, { method: 'DELETE' })
            toast('Đã xoá đánh giá')
            await load()
            onChange?.()
          },
        }),
      ),
    )
    pagination(body.querySelector('[data-pages]'), { page, pageSize: PAGE_SIZE, total: data.total, onChange: (p) => ((page = p), load()) })
  }

  /** reviewId: undefined = viết mới; có thì tải bản mới nhất trước khi sửa */
  async function openEditor(reviewId) {
    const m = openModal({ title: reviewId ? 'Sửa đánh giá' : 'Viết đánh giá', body: loadingBlock('Đang tải đánh giá…') })
    let review
    if (reviewId) {
      try {
        review = await api(`${path}/${reviewId}`, { auth: false })
      } catch (err) {
        return showError(m.body, err, () => (m.close(), openEditor(reviewId)))
      }
    }
    render(
      m.body,
      h`<form class="space-y-4 pb-3" novalidate>
        <div data-form-error></div>
        ${starPicker('score', review?.score ?? 5)}
        ${field('review-comment', 'comment', 'Nội dung', false, h`<textarea id="review-comment" name="comment" maxlength="1000" class="input">${review?.comment ?? ''}</textarea>`, h`<span data-count></span>`)}
        ${field('review-images', 'image_urls', 'Ảnh món / quán', false, h`<div data-images></div>`, 'Không bắt buộc, tối đa 5 ảnh JPEG, PNG hoặc WebP (5MB mỗi ảnh).')}
        <div class="flex justify-end gap-2">
          <button type="button" class="${btn()}" data-close>Huỷ</button>
          <button type="submit" class="${btn('primary')}">Lưu đánh giá</button>
        </div>
      </form>`,
    )
    const form = m.body.querySelector('form')
    const comment = form.elements.comment
    const count = () => (form.querySelector('[data-count]').textContent = `${comment.value.length}/1000 ký tự`)
    comment.addEventListener('input', count)
    count()
    const images = imageUploader(form.querySelector('[data-images]'), { id: 'review-images', value: review?.images ?? [], max: 5, cover: false })
    form.addEventListener('submit', async (e) => {
      e.preventDefault()
      if (images.uploading) return
      const submit = form.querySelector('[type=submit]')
      const input = { score: Number(form.elements.score.value), comment: comment.value.trim(), image_urls: images.value }
      m.lock(true)
      setBusy(submit, true)
      try {
        await api(review ? `${path}/${review.review_id}` : path, { method: review ? 'PATCH' : 'POST', body: input })
        m.close()
        toast(review ? 'Đã sửa đánh giá' : 'Đã gửi đánh giá')
        page = 1
        await load()
        onChange?.()
      } catch (err) {
        render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
        m.lock(false)
        setBusy(submit, false)
      }
    })
  }

  card.querySelector('[data-new]').addEventListener('click', () => openEditor())
  load()
  return card
}
