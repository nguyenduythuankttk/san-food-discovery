import { api } from '../shared/api.js'
import { foodForm } from './form.js'
import { initAdmin } from '../shared/layout.js'
import { alertBox, h, loadingBlock, render } from '../shared/ui.js'

const container = document.getElementById('form')
// ?suggestion=<key>: thêm món từ 1 hàng của trang Món đề xuất (suggestions/index.js), tạo xong thì xoá nhóm đề xuất đó
const key = new URLSearchParams(location.search).get('suggestion')
initAdmin(key ? 'suggestions' : 'foods')
const backTo = key ? '/suggestions/' : '/foods/'
if (key) {
  const back = document.querySelector('main header a')
  back.href = backTo
  back.lastChild.textContent = 'Món đề xuất'
}

async function suggestion() {
  if (!key) return null
  render(container, loadingBlock('Đang tải đề xuất…', 'py-10'))
  try {
    return (await api('/admin/food-suggestions')).find((g) => g.key === key) ?? null
  } catch {
    return null // không tải được thì vẫn cho thêm món bằng form trống
  }
}

suggestion().then((g) => {
  foodForm(container, {
    initial: g && {
      name: g.name,
      label: g.key,
      search_key: [...new Set([g.name, ...g.items.map((s) => s.name)].map((n) => n.trim().toLowerCase()))],
      description: g.items.find((s) => s.description)?.description ?? '',
      image_urls: g.items.flatMap((s) => s.images).slice(0, 10),
    },
    submitLabel: 'Tạo món',
    onCancel: () => (location.href = backTo),
    async onSubmit(v) {
      const food = await api('/admin/foods', {
        method: 'POST',
        body: {
          name: v.name,
          label: v.label,
          search_key: v.search_key,
          ...(v.description ? { description: v.description } : {}),
          ...(v.not_dish ? { not_dish: true } : {}),
          ...(v.topic ? { topic: v.topic } : {}),
          image_urls: v.image_urls,
          sizes: v.sizes,
        },
      })
      // món đã tạo: lỗi xoá gợi ý không chặn (người dùng không gợi ý lại được vì server báo món đã có)
      if (g) await api(`/admin/food-suggestions/${encodeURIComponent(g.key)}`, { method: 'DELETE' }).catch(() => {})
      location.replace(`/foods/detail.html?id=${food.food_id}&created=1`)
    },
  })
  if (g)
    container.insertAdjacentHTML(
      'afterbegin',
      String(h`<div class="mb-5">${alertBox(h`Kiểm tra tên, nhãn và kích cỡ. Khi tạo món, <strong>${g.count}</strong> đề xuất cùng tên sẽ được xoá.`, 'info', 'Thêm món từ đề xuất')}</div>`),
    )
  else if (key) container.insertAdjacentHTML('afterbegin', String(h`<div class="mb-5">${alertBox('Không tìm thấy đề xuất này (có thể đã được xử lý). Bạn vẫn có thể thêm món bằng form trống.', 'warning')}</div>`))
})
