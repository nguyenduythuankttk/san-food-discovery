// node --test: món chọn sẵn khi duyệt ảnh khách góp
import assert from 'node:assert/strict'
import test from 'node:test'
import { guessDish } from './photos.js'

const foods = [
  { food_id: 1, name: 'Phở', label: 'pho' },
  { food_id: 32, name: 'Tàu hũ nước đường', label: 'tau_hu' },
]

test('chọn sẵn món khách đã chọn; chỉ gõ tên thì tìm món trùng tên hoặc nhãn, không kể dấu', () => {
  assert.equal(guessDish({ food_id: 32, name: 'phở' }, foods), 32)
  assert.equal(guessDish({ food_id: null, name: ' PHO ' }, foods), 1)
  assert.equal(guessDish({ food_id: null, name: 'Tàu hũ' }, foods), 32) // trùng nhãn
  assert.equal(guessDish({ food_id: null, name: 'tau hu nuoc duong' }, foods), 32)
})

test('không đoán bừa: tên lạ, tên không có chữ Latin, bỏ trống, món đã bị xoá', () => {
  for (const p of [{ food_id: null, name: 'Bún mắm' }, { food_id: null, name: '' }, { food_id: 99, name: '' }, { food_id: null, name: '豆腐' }])
    assert.equal(guessDish(p, [...foods, { food_id: 50, name: '寿司', label: 'sushi' }]), 0)
})
