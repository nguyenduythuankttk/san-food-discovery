import { ExternalLink, MapPin, Pencil, Star, Trash2, UtensilsCrossed } from 'lucide'
import { api } from '../shared/api.js'
import { initAdmin } from '../shared/layout.js'
import { openBadge, openingHours, storeForm } from './form.js'
import { badge, btn, confirmDialog, h, icon, isOvernight, mapsUrl, parsePositiveInt, render, sanArt, toast } from '../shared/ui.js'
import {
  cardSection,
  detailHero,
  detailHeroSkeleton,
  favoriteButton,
  flashCreated,
  heroPhoto,
  imageGallery,
  infoItem,
  isEditing,
  pageHeader,
  reviewsCard,
  setEditing,
  showDetailError,
} from '../shared/widgets.js'

const { claims } = initAdmin('stores')
const back = { href: '/stores/', label: 'Quán ăn' }
const pageEl = document.getElementById('page')
const id = parsePositiveInt(new URLSearchParams(location.search).get('id'))

async function load() {
  const error = { noun: 'quán', id, listHref: back.href, retry: load }
  if (!id) return showDetailError(pageEl, { ...error, header: pageHeader({ back, title: 'Quán ăn' }) })
  render(pageEl, detailHeroSkeleton('Đang tải quán'))
  try {
    draw(await api(`/admin/stores/${id}`))
  } catch (err) {
    showDetailError(pageEl, { ...error, err, header: pageHeader({ back, title: `Quán #${id}` }) })
  }
}

function draw(store) {
  document.title = `${store.name} · SAN Admin`
  const editing = isEditing()

  render(
    pageEl,
    h`${detailHero({
      back,
      title: store.name,
      // quán chưa có ảnh: tranh tem quán của app
      media: store.images?.[0] ? heroPhoto(store.images[0], `Ảnh bìa của ${store.name}`) : sanArt('store', 'mx-auto my-3 w-40 -rotate-2 sm:w-48'),
      meta: h`${badge(`#${store.store_id}`, 'neutral', 'bg-surface/70 tabular')}${openBadge(store)}`,
      lede: h`<p class="flex items-start gap-2">${icon(MapPin, 'mt-1 size-4 text-primary-soft-fg/80')}${store.address}</p>`,
      facts: [
        { label: 'Giờ mở cửa', value: openingHours(store), sub: isOvernight(store.open_time, store.close_time) ? 'Mở qua đêm' : '' },
        store.rating_count
          ? { label: 'Đánh giá', value: h`<span class="inline-flex items-center gap-2">${icon(Star, 'size-[0.8em] fill-sun text-ink')}${store.rating.toFixed(1)}</span>`, sub: `${store.rating_count.toLocaleString('vi-VN')} lượt đánh giá` }
          : { label: 'Đánh giá', value: '—', sub: 'Chưa có đánh giá' },
      ],
      actions:
        !editing &&
        h`<button type="button" data-favorite></button>
          <a href="/stores/menu.html?id=${store.store_id}" class="${btn('primary')}">${icon(UtensilsCrossed)}Quản lý menu</a>
          <button type="button" class="${btn()}" data-edit>${icon(Pencil)}Chỉnh sửa</button>
          <button type="button" class="${btn('danger-ghost')}" data-delete>${icon(Trash2)}Xoá</button>`,
    })}
    <div class="space-y-6" data-sections></div>`,
  )
  const sections = pageEl.querySelector('[data-sections]')

  if (editing) {
    const holder = document.createElement('div')
    sections.append(holder)
    storeForm(holder, {
      store,
      submitLabel: 'Lưu thay đổi',
      onCancel: () => (setEditing(false), draw(store)),
      async onSubmit(v) {
        // PATCH chỉ gửi trường đã đổi; phone / place_id để trống thì gửi "" để backend xoá giá trị cũ
        const patch = {}
        if (v.name !== store.name) patch.name = v.name
        if (v.address !== store.address) patch.address = v.address
        if (v.phone !== (store.phone ?? '')) patch.phone = v.phone
        if (v.place_id !== (store.place_id ?? '')) patch.place_id = v.place_id
        if (Number(v.latitude) !== store.latitude) patch.latitude = Number(v.latitude)
        if (Number(v.longitude) !== store.longitude) patch.longitude = Number(v.longitude)
        if (v.open_time !== store.open_time) patch.open_time = v.open_time
        if (v.close_time !== store.close_time) patch.close_time = v.close_time
        if (!Object.keys(patch).length) {
          toast('Không có thay đổi nào', 'info')
        } else {
          store = await api(`/admin/stores/${store.store_id}`, { method: 'PATCH', body: patch })
          toast('Đã lưu thay đổi')
        }
        setEditing(false)
        draw(store)
      },
    })
  } else {
    const info = cardSection({ title: 'Thông tin quán' })
    render(
      info.querySelector('[data-body]'),
      h`<dl class="grid gap-x-8 gap-y-5 sm:grid-cols-2">
        ${infoItem('Số điện thoại', store.phone || h`<span class="text-muted">Chưa có</span>`)}
        ${infoItem('Toạ độ', h`<a href="${mapsUrl(store.latitude, store.longitude)}" target="_blank" rel="noreferrer noopener" class="inline-flex items-center gap-1.5 tabular hover:underline">${store.latitude}, ${store.longitude}${icon(ExternalLink, 'size-3.5 text-muted')}</a>`)}
        ${infoItem('Google Place ID', store.place_id ? h`<code class="rounded-full bg-subtle px-2.5 py-0.5 font-mono text-[13px] break-all">${store.place_id}</code>` : h`<span class="text-muted">Chưa gắn</span>`, true)}
      </dl>`,
    )
    sections.append(info)
    favoriteButton(pageEl.querySelector('[data-favorite]'), 'stores', store.store_id)
    pageEl.querySelector('[data-edit]').addEventListener('click', () => (setEditing(true), draw(store)))
    pageEl.querySelector('[data-delete]').addEventListener('click', () =>
      confirmDialog({
        title: 'Xoá quán?',
        confirmLabel: 'Xoá quán',
        body: h`<p>Quán <strong class="text-fg">“${store.name}”</strong> và toàn bộ ảnh của quán sẽ bị xoá vĩnh viễn. Menu của quán cũng bị xoá theo. Thao tác này không thể hoàn tác.</p>`,
        onConfirm: async () => {
          await api(`/admin/stores/${store.store_id}`, { method: 'DELETE' })
          location.replace('/stores/')
        },
      }),
    )
  }

  // ảnh hoặc đánh giá đổi thì ảnh bìa / điểm đánh giá ở đầu trang cũng đổi (đang sửa thì giữ nguyên form)
  const refresh = async () => !editing && draw(await api(`/admin/stores/${store.store_id}`))
  sections.append(imageGallery({ owner: 'Quán', ownerName: store.name, basePath: `/stores/${store.store_id}`, onChange: refresh }))
  if (!editing) sections.append(reviewsCard({ kind: 'stores', id: store.store_id, userId: claims.sub, onChange: refresh }))
}

flashCreated('Đã tạo quán mới')
load()
