// Nội dung món 3 tiếng (N4-W1), trang chi tiết món. food = GET /foods/:id?lang=all.
//   contentCard: tab VI / EN / JA -> tên, mô tả, thành phần, "đã duyệt" -> PUT /admin/foods/:id/translations/:lang
//   metaCard: dị ứng (theo mã), miền, chay -> PUT /admin/foods/:id/allergens + PATCH /admin/foods/:id
// Ghi bản VI thì server đổi luôn tên / mô tả gốc của món (foods.name).
import { Save } from 'lucide'
import { api, errorMessage } from '../shared/api.js'
// tên chất dị ứng: file sinh từ i18n/ui.tsv (allergen_<mã>), không gõ lại ở đây
import viText from '../shared/i18n/vi.json'
import { alertBox, badge, btn, field, formValues, h, icon, render, setBusy, showFieldErrors, toast, trackDirty } from '../shared/ui.js'
import { cardSection } from '../shared/widgets.js'

const LANGS = [
  { code: 'vi', label: 'VI' },
  { code: 'en', label: 'EN' },
  { code: 'ja', label: '日本語' },
]
// = food.AllergenCodes của server (HOP-DONG-DA-NGON-NGU mục 3)
const ALLERGENS = ['peanut', 'shellfish', 'fish', 'egg', 'milk', 'gluten', 'soy', 'sesame', 'fish_sauce']
const REGIONS = ['bac', 'trung', 'nam']
const REGION_LABELS = { bac: 'Miền Bắc', trung: 'Miền Trung', nam: 'Miền Nam' }
const VEGETARIAN = ['yes', 'no', 'depends']
const VEG_LABELS = { yes: 'Món chay', no: 'Không chay', depends: 'Tuỳ cách nấu' }
// = luật oneof của food.CreateRequest.Topic trên server
export const TOPIC_LABELS = { an_vat: 'Ăn vặt', bun_pho_mi: 'Bún, phở, mì', com_xoi_chao: 'Cơm, xôi, cháo', banh: 'Bánh' }
const allergenName = (code) => viText[`allergen_${code}`] ?? code

const reload = (food) => api(`/foods/${food.food_id}`, { query: { lang: 'all' }, auth: false })

/** Tab đang mở giữ trên URL (?tab=en) để tải lại trang vẫn đúng tab */
const currentTab = () => {
  const tab = new URLSearchParams(location.search).get('tab')
  return LANGS.some((l) => l.code === tab) ? tab : 'vi'
}

export function contentCard(food, onSaved) {
  const card = cardSection({ title: 'Nội dung 3 ngôn ngữ', description: 'Tên, mô tả, thành phần theo từng tiếng. Thiếu bản dịch thì app và kiosk hiện bản tiếng Việt.' })
  const body = card.querySelector('[data-body]')
  let tab = currentTab()

  const draw = () => {
    const has = (l) => food.available_langs?.includes(l)
    render(
      body,
      h`<div role="tablist" aria-label="${'Nội dung 3 ngôn ngữ'}" class="mb-5 flex flex-wrap gap-2">
        ${LANGS.map(
          (l) => h`<button type="button" role="tab" aria-selected="${l.code === tab}" data-tab="${l.code}" class="${btn(l.code === tab ? 'primary' : 'secondary', 'sm')}">
            ${l.label}${!has(l.code) ? ' · chưa có' : !food.reviewed?.[l.code] ? ' · chưa duyệt' : ''}</button>`,
        )}
      </div>
      <form novalidate class="space-y-5" role="tabpanel">
        <div data-form-error></div>
        ${field('tr-name', 'name', 'Tên món', true, h`<input id="tr-name" name="name" maxlength="255" class="input" lang="${tab}">`)}
        ${field('tr-description', 'description', 'Mô tả', false, h`<textarea id="tr-description" name="description" rows="4" class="input" lang="${tab}"></textarea>`, tab !== 'vi' && 'Để trống thì hiện mô tả tiếng Việt.')}
        ${field('tr-ingredients', 'ingredients', 'Thành phần', false, h`<textarea id="tr-ingredients" name="ingredients" rows="4" class="input" lang="${tab}"></textarea>`, 'Mỗi dòng 1 thành phần, tối đa 50.')}
        <label class="flex min-h-11 items-center gap-2.5"><input type="checkbox" name="reviewed" class="size-4"><span>${'Đã duyệt bản này'}</span></label>
        ${tab === 'vi' && alertBox('Bản tiếng Việt là tên và mô tả gốc của món: lưu ở đây thì tên món trên mọi trang đổi theo.', 'info')}
        <div class="flex justify-end border-t border-line pt-5">
          <button type="submit" class="${btn('primary')}">${icon(Save)}Lưu bản ${LANGS.find((l) => l.code === tab).label}</button>
        </div>
      </form>`,
    )
    body.querySelectorAll('[data-tab]').forEach((b) =>
      b.addEventListener('click', () => {
        tab = b.dataset.tab
        const url = new URL(location.href)
        url.searchParams.set('tab', tab)
        history.replaceState(null, '', url)
        draw()
      }),
    )
    const form = body.querySelector('form')
    form.elements.name.value = food.names?.[tab] ?? ''
    form.elements.description.value = food.descriptions?.[tab] ?? ''
    form.elements.ingredients.value = (food.ingredients?.[tab] ?? []).join('\n')
    form.elements.reviewed.checked = food.reviewed?.[tab] ?? tab === 'vi'
    const submit = form.querySelector('[type=submit]')
    trackDirty(form, submit)
    form.addEventListener('submit', async (e) => {
      e.preventDefault()
      const v = formValues(form)
      const ingredients = v.ingredients.split('\n').map((s) => s.trim()).filter(Boolean)
      // khớp TranslationRequest (Server/internal/food/dto.go): tên ≤ 255, tối đa 50 thành phần ≤ 100 ký tự
      const ok = showFieldErrors(form, {
        name: !v.name ? 'Nhập tên món' : null,
        ingredients: ingredients.length > 50 || ingredients.some((s) => s.length > 100) ? 'Tối đa 50 thành phần, mỗi thành phần 100 ký tự' : null,
      })
      if (!ok) return
      render(form.querySelector('[data-form-error]'), '')
      setBusy(submit, true)
      try {
        await api(`/admin/foods/${food.food_id}/translations/${tab}`, {
          method: 'PUT',
          body: { name: v.name, description: v.description || null, ingredients, reviewed: v.reviewed },
        })
        toast(`Đã lưu bản ${tab.toUpperCase()}`)
        onSaved(await reload(food))
      } catch (err) {
        render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
        setBusy(submit, false)
      }
    })
  }
  draw()
  return card
}

export function metaCard(food, onSaved) {
  const card = cardSection({ title: 'Dị ứng · miền · chay · chủ đề', description: 'App và kiosk hiện chip dị ứng theo mã, chữ tự dịch theo ngôn ngữ người xem. Chủ đề để khách tìm quán dọc đường.' })
  const option = (value, label, current) => h`<option value="${value}" ${(current ?? '') === value ? h`selected` : ''}>${label}</option>`
  render(
    card.querySelector('[data-body]'),
    h`<form novalidate class="space-y-5">
      <div data-form-error></div>
      <fieldset>
        <legend class="label mb-2">${'Chất gây dị ứng'}</legend>
        <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">${ALLERGENS.map(
          (code) => h`<label class="flex min-h-11 items-center gap-2.5 rounded-tile border border-line px-3.5 py-2">
            <input type="checkbox" name="allergen_${code}" class="size-4" ${food.allergens?.includes(code) ? h`checked` : ''}><span>${allergenName(code)}</span>
            <code class="ml-auto font-mono text-[11px] text-muted">${code}</code></label>`,
        )}</div>
      </fieldset>
      <div class="grid gap-5 md:grid-cols-3">
        ${field('meta-region', 'region', 'Miền', false, h`<select id="meta-region" name="region" class="input">${option('', 'Chưa rõ', food.region)}${REGIONS.map((r) => option(r, REGION_LABELS[r], food.region))}</select>`)}
        ${field('meta-vegetarian', 'vegetarian', 'Chay', false, h`<select id="meta-vegetarian" name="vegetarian" class="input">${option('', 'Chưa rõ', food.vegetarian)}${VEGETARIAN.map((x) => option(x, VEG_LABELS[x], food.vegetarian))}</select>`)}
        ${field('meta-topic', 'topic', 'Chủ đề', false, h`<select id="meta-topic" name="topic" class="input">${option('', 'Chưa chọn', food.topic)}${Object.entries(TOPIC_LABELS).map(([code, label]) => option(code, label, food.topic))}</select>`)}
      </div>
      <div class="flex justify-end border-t border-line pt-5">
        <button type="submit" class="${btn('primary')}">${icon(Save)}${'Lưu thay đổi'}</button>
      </div>
    </form>`,
  )
  const form = card.querySelector('form')
  const submit = form.querySelector('[type=submit]')
  trackDirty(form, submit)
  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    const v = formValues(form)
    const codes = ALLERGENS.filter((code) => v[`allergen_${code}`])
    render(form.querySelector('[data-form-error]'), '')
    setBusy(submit, true)
    try {
      const sameCodes = codes.join() === (food.allergens ?? []).join()
      if (!sameCodes) await api(`/admin/foods/${food.food_id}/allergens`, { method: 'PUT', body: { codes } })
      // "" = xoá về chưa rõ (UpdateRequest của server)
      if (['region', 'vegetarian', 'topic'].some((key) => v[key] !== (food[key] ?? ''))) {
        await api(`/admin/foods/${food.food_id}`, { method: 'PATCH', body: { region: v.region, vegetarian: v.vegetarian, topic: v.topic } })
      }
      toast('Đã lưu thay đổi')
      onSaved(await reload(food))
    } catch (err) {
      render(form.querySelector('[data-form-error]'), alertBox(errorMessage(err), 'danger'))
      setBusy(submit, false)
    }
  })
  return card
}

/** Dòng tóm tắt ở đầu trang: miền, chay, chủ đề, dị ứng */
export const metaBadges = (food) => [
  food.region && badge(REGION_LABELS[food.region] ?? food.region, 'neutral', 'bg-surface/70'),
  food.vegetarian && badge(VEG_LABELS[food.vegetarian] ?? food.vegetarian, food.vegetarian === 'yes' ? 'success' : 'neutral', 'bg-surface/70'),
  food.topic && badge(TOPIC_LABELS[food.topic] ?? food.topic, 'neutral', 'bg-surface/70'),
  ...(food.allergens ?? []).map((code) => badge(allergenName(code), 'warning', 'bg-surface/70')),
]
