import test from 'node:test'
import assert from 'node:assert/strict'
import { safeNext } from './redirect.js'

test('login redirect stays on origin, including backslashes and control characters', () => {
  const origin = 'https://admin.example'
  for (const value of [null, '', '//outside.example', '/\\outside.example', '/\n/outside.example', 'https://outside.example', 'javascript:alert(1)',
    '/.//outside.example/login', '/a/..//outside.example', '/%2e//outside.example', '/./\\outside.example']) {
    assert.equal(safeNext(value, origin), '/', String(value))
  }
  assert.equal(safeNext('/foods/?q=bun#result', origin), '/foods/?q=bun#result')
  assert.equal(safeNext('/a/../stores/', origin), '/stores/')
})
