// Dùng chung giữa trang Huấn luyện AI (index.js) và trang Báo cáo (report.js). request: hàm gọi API, hoặc demoApi khi xem bằng dữ liệu mẫu
import { confirmDialog, toast } from '../shared/ui.js'

export const MODEL_SOURCE = { factory: 'Mô hình gốc', kaggle: 'Toàn bộ ảnh (Kaggle)', system: 'Hệ thống (lớp cuối)' }

/** Mọi món, kèm nhóm không phải món ăn (GET /foods tối đa 30 / trang) */
export async function allFoods(request) {
  const out = []
  for (let page = 1; ; page++) {
    const r = await request('/foods', { query: { include_not_dish: true, page, size: 30 }, auth: false })
    out.push(...r.items)
    if (out.length >= r.total || !r.items.length) return out
  }
}

/** Hỏi rồi cho AI nhận diện bằng version; done() chạy sau khi đổi xong */
export const confirmActivate = (request, version, current, done) =>
  confirmDialog({
    title: version > current ? `Dùng v${version}?` : `Dùng lại v${version}?`,
    confirmLabel: 'Đổi phiên bản',
    body:
      version > current
        ? `AI sẽ nhận diện bằng v${version} ngay. Muốn quay lại v${current} thì chọn trong bảng Phiên bản mô hình.`
        : `AI sẽ nhận diện bằng v${version} ngay. AI sẽ không nhận ra các món chỉ có ở bản mới hơn.`,
    onConfirm: async () => {
      await request(`/admin/models/${version}/activate`, { method: 'POST' })
      toast(`Đang dùng v${version}`)
      done()
    },
  })
