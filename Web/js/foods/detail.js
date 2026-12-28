import { Pencil, Trash2 } from 'lucide'
import { api } from '../shared/api.js'
import { contentCard, metaBadges, metaCard } from './content.js'
import { foodForm } from './form.js'
import { initAdmin } from '../shared/layout.js'
import { badge, btn, confirmDialog, foodStamp, h, icon, parsePositiveInt, render, toast } from '../shared/ui.js'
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

const { claims } = initAdmin('foods')
const back = { href: '/foods/', label: 'Món ăn' }
const pageEl = document.getElementById('page')
const id = parsePositiveInt(new URLSearchParams(location.search).get('id'))

async function load() {
  const error = { noun: 'món', id, listHref: back.href, retry: load }
  if (!id) return showDetailError(pageEl, { ...error, header: pageHeader({ back, title: 'Món ăn' }) })
  render(pageEl, detailHeroSkeleton('Đang tải món ăn'))
  try {
    // lang=all: name / description là bản tiếng Việt gốc + bản dịch 3 tiếng cho thẻ "Nội dung 3 ngôn ngữ"
    draw(await api(`/foods/${id}`, { query: { lang: 'all' }, auth: false }))
  } catch (err) {
    showDetailError(pageEl, { ...error, err, header: pageHeader({ back, title: `Món #${id}` }) })
  }
}

function draw(food) {
  document.title = `${food.name} · SAN Admin`
  const editing = isEditing()
  const keywords = food.search_key?.length ?? 0
  const imageCount = food.images?.length ?? 0

  render(
    pageEl,
    h`${detailHero({
      back,
      title: food.name,
      // món trong 30 lớp: sticker vẽ tay trong khung tem như app (spec 1.7); món khác: ảnh bìa
      media: foodStamp(food.label, food.name, 'mx-auto my-3 w-44 sm:w-52') ?? (food.images?.[0] && heroPhoto(food.images[0], `Ảnh bìa của ${food.name}`)),
      meta: h`${badge(`#${food.food_id}`, 'neutral', 'bg-surface/70 tabular')}${badge(food.label, 'primary', 'bg-surface/70 font-mono')}${food.not_dish && badge('Không phải món', 'warning', 'bg-surface/70')}${metaBadges(food)}`,
      lede: food.description?.trim() && h`<p class="line-clamp-3 whitespace-pre-line">${food.description}</p>`,
      facts: [
        { label: 'Từ khoá tìm kiếm', value: keywords, sub: keywords ? '' : 'Chưa có từ khoá' },
        { label: 'Ảnh', value: imageCount, sub: imageCount ? 'Ảnh đầu tiên là ảnh bìa' : 'Chưa có ảnh' },
      ],
      actions:
        !editing &&
        h`<button type="button" data-favorite></button>
          <button type="button" class="${btn()}" data-edit>${icon(Pencil)}Chỉnh sửa</button>
          <button type="button" class="${btn('danger-ghost')}" data-delete>${icon(Trash2)}Xoá món</button>`,
    })}
    <div class="space-y-6" data-sections></div>`,
  )
  const sections = pageEl.querySelector('[data-sections]')

  if (editing) {
    const card = cardSection({ title: 'Chỉnh sửa thông tin món' })
    sections.append(card)
    foodForm(card.querySelector('[data-body]'), {
      food,
      submitLabel: 'Lưu thay đổi',
      onCancel: () => (setEditing(false), draw(food)),
      async onSubmit(v) {
        // PATCH chỉ gửi các trường đã thay đổi
        const patch = {}
        if (v.name !== food.name) patch.name = v.name
        if (v.label !== food.label) patch.label = v.label
        const oldKeys = food.search_key ?? []
        if (v.search_key.length !== oldKeys.length || v.search_key.some((k, i) => k !== oldKeys[i])) patch.search_key = v.search_key
        if (v.description !== (food.description ?? '').trim()) patch.description = v.description
        if (v.not_dish !== !!food.not_dish) patch.not_dish = v.not_dish
        if (!Object.keys(patch).length) {
          toast('Không có thay đổi nào', 'info')
        } else {
          food = await api(`/admin/foods/${food.food_id}`, { method: 'PATCH', body: patch })
          toast('Đã lưu thay đổi')
        }
        setEditing(false)
        draw(food)
      },
    })
  } else {
    const info = cardSection({ title: 'Thông tin món' })
    render(
      info.querySelector('[data-body]'),
      h`<dl class="grid gap-x-8 gap-y-5 sm:grid-cols-2">
        ${infoItem('Tên món', food.name)}
        ${infoItem('Nhãn AI', h`<code class="rounded-full bg-subtle px-2.5 py-0.5 font-mono text-[13px]">${food.label}</code>`)}
        ${infoItem('Kích cỡ', food.sizes?.join(', ') || 'Chưa có')}
        ${infoItem('Từ khoá tìm kiếm', food.search_key?.length ? h`<div class="flex flex-wrap gap-1.5">${food.search_key.map((k) => badge(k))}</div>` : h`<span class="text-muted">Chưa có</span>`, true)}
        ${infoItem('Mô tả', food.description?.trim() ? h`<p class="whitespace-pre-line">${food.description}</p>` : h`<span class="text-muted">Chưa có mô tả</span>`, true)}
      </dl>`,
    )
    sections.append(info)
    // N4-W1: nội dung 3 tiếng + dị ứng / miền / chay; lưu xong vẽ lại cả trang (tên VI có thể đã đổi)
    sections.append(contentCard(food, draw), metaCard(food, draw))
    favoriteButton(pageEl.querySelector('[data-favorite]'), 'foods', food.food_id)
    pageEl.querySelector('[data-edit]').addEventListener('click', () => (setEditing(true), draw(food)))
    pageEl.querySelector('[data-delete]').addEventListener('click', () =>
      confirmDialog({
        title: 'Xoá món ăn?',
        confirmLabel: 'Xoá món',
        body: h`<p>Món <strong class="text-fg">“${food.name}”</strong> và toàn bộ ảnh của món sẽ bị xoá vĩnh viễn. Món cũng bị xoá khỏi menu của mọi quán.</p>`,
        onConfirm: async () => {
          await api(`/admin/foods/${food.food_id}`, { method: 'DELETE' })
          location.replace('/foods/')
        },
      }),
    )
  }

  // ảnh đổi thì ảnh bìa và số ảnh ở đầu trang cũng đổi (đang sửa thì giữ nguyên form)
  const refresh = async () => !editing && draw(await api(`/foods/${food.food_id}`, { query: { lang: 'all' }, auth: false }))
  sections.append(imageGallery({ owner: 'Món', ownerName: food.name, basePath: `/foods/${food.food_id}`, uploadEach: true, minimumImages: 1, onChange: refresh }))
  if (!editing) sections.append(reviewsCard({ kind: 'foods', id: food.food_id, userId: claims.sub }))
}

flashCreated('Đã tạo món mới')
load()
