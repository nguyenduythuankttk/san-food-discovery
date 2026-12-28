// node --test: nhãn màn kiosk có đủ 3 thứ tiếng. Thiếu dòng kiosk_web_<key> trong i18n/ui.tsv thì màn vẫn chạy nhưng hiện
// tiếng Việt cho khách nước ngoài, không báo lỗi gì.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')
// index.js chỉ chạy được trong trang (cần phiên đăng nhập, phần tử HTML) nên đọc bảng TEXT từ mã nguồn
const TEXT = new Function(`return ${read('./index.js').match(/const TEXT = (\{[\s\S]*?\n\})/)[1]}`)()
const holes = (s) => (s.match(/\{\w+\}/g) ?? []).sort().join()

for (const lang of ['vi', 'en', 'ja']) {
  test(`nhãn màn kiosk đủ bản ${lang}`, () => {
    const table = JSON.parse(read(`../shared/i18n/${lang}.json`))
    const wrong = Object.entries(TEXT).filter(([key, vi]) => {
      const label = table[`kiosk_web_${key}`]
      return !label || holes(label) !== holes(vi) || (label === vi) !== (lang === 'vi')
    })
    assert.deepEqual(wrong.map(([key]) => key), [])
  })
}
