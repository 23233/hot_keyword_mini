// minifront/tests/state-path.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  getStatePath,
  isNestedStatePath,
  isUnsafeStatePath,
  setStatePath,
  setStatePaths,
  splitStatePath
} from '../src/utils/statePath.ts'

test('splitStatePath 拆分点号路径并阻断原型链危险键', () => {
  assert.deepEqual(splitStatePath('form.user.name'), ['form', 'user', 'name'])
  assert.deepEqual(splitStatePath(' name '), ['name'])
  assert.deepEqual(splitStatePath(''), [])
  assert.deepEqual(splitStatePath(undefined), [])
  assert.deepEqual(splitStatePath('a..b'), [])
  assert.deepEqual(splitStatePath('__proto__.polluted'), [])
  assert.deepEqual(splitStatePath('a.constructor'), [])
  assert.deepEqual(splitStatePath('a.prototype'), [])

  assert.equal(isUnsafeStatePath('__proto__'), true)
  assert.equal(isUnsafeStatePath('form.__proto__.x'), true)
  assert.equal(isUnsafeStatePath('form.user'), false)
  assert.equal(isNestedStatePath('form.user.name'), true)
  assert.equal(isNestedStatePath('form'), false)
})

test('getStatePath 优先读取嵌套路径并兼容历史扁平键', () => {
  const state = { form: { user: { name: '张三' } }, 'form.user.name': '扁平值', empty: null }
  assert.equal(getStatePath(state, 'form.user.name'), '张三')
  assert.equal(getStatePath(state, 'form.user'), state.form.user)
  assert.equal(getStatePath(state, 'empty'), null)
  assert.equal(getStatePath(state, 'missing.path'), undefined)
  assert.equal(getStatePath(state, '__proto__.polluted'), undefined)
})

test('setStatePath 不可变写入且不污染原状态', () => {
  const original = { form: { user: { name: '张三', age: 18 } }, filters: { page: 1 } }
  const next = setStatePath(original, 'form.user.name', '李四')
  assert.notEqual(next, original)
  assert.notEqual(next.form, original.form)
  assert.notEqual(next.form.user, original.form.user)
  assert.equal(next.form.user.name, '李四')
  assert.equal(next.form.user.age, 18)
  assert.equal(next.filters, original.filters)
  assert.equal(original.form.user.name, '张三')

  // 普通扁平键写入同样返回新对象
  const flat = setStatePath(original, 'keyword', '热榜')
  assert.notEqual(flat, original)
  assert.equal(flat.keyword, '热榜')
  assert.equal(original.keyword, undefined)

  // 危险路径与空路径原样返回
  assert.equal(setStatePath(original, '__proto__.polluted', true), original)
  assert.equal(setStatePath(original, '', 1), original)
})

test('setStatePath 拒绝把原型链键写入新对象', () => {
  const original = {}
  const next = setStatePath(original, '__proto__.polluted', true)
  assert.equal(next, original)
  assert.equal(({} as any).polluted, undefined)
})

test('setStatePaths 批量写入只复制一次状态树并保持同级字段', () => {
  const original = { form: { user: { name: '张三' } }, errors: { name: '' } }
  const next = setStatePaths(original, {
    'form.user.name': '李四',
    'form.user.phone': '13800000000',
    'errors.name': '昵称不能为空'
  })
  assert.notEqual(next, original)
  assert.notEqual(next.form, original.form)
  assert.notEqual(next.form.user, original.form.user)
  assert.equal(next.form.user.name, '李四')
  assert.equal(next.form.user.phone, '13800000000')
  assert.deepEqual(next.errors, { name: '昵称不能为空' })
  assert.equal(original.form.user.name, '张三')
  assert.equal(original.form.user.phone, undefined)
})
