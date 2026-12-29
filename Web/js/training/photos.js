// Ảnh khách góp: món chọn sẵn cho admin (food_id, 0 = để admin tự chọn). Khách chọn món thì theo món đó; chỉ gõ tên thì tìm
// món trùng tên hoặc trùng nhãn, không kể dấu.
import { dishCode } from '../shared/dish-code.js'

export function guessDish({ food_id, name }, foods) {
  const code = dishCode(name)
  const found = foods.find((f) => f.food_id === food_id) ?? (code && foods.find((f) => dishCode(f.name) === code || dishCode(f.label) === code))
  return found?.food_id ?? 0
}
