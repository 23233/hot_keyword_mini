// condition.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import { evaluateCondition, isKnownScopedPath } from '../src/utils/condition.ts'

const context = {
  state: {
    enabled: true,
    score: 88,
    role: 'member',
    tags: ['new', 'verified']
  }
}

test('SDUI 条件简写与数组语法保持同一结果', () => {
  const cases = [
    { condition: { path: '$state.enabled', eq: true }, expected: true },
    { condition: { path: '$state.enabled', eq: false }, expected: false },
    { condition: { path: '$state.role', neq: 'guest' }, expected: true },
    { condition: { path: '$state.role', exists: true }, expected: true },
    { condition: { path: '$state.missing', exists: false }, expected: true },
    { condition: { path: '$state.role', in: ['guest', 'member'] }, expected: true },
    { condition: { path: '$state.score', gt: 60 }, expected: true },
    { condition: { path: '$state.score', gte: 88 }, expected: true },
    { condition: { path: '$state.score', lt: 100 }, expected: true },
    { condition: { path: '$state.score', lte: 88 }, expected: true },
    { condition: { eq: [{ path: '$state.enabled' }, true] }, expected: true }
  ]

  for (const { condition, expected } of cases) {
    assert.equal(evaluateCondition(condition, context), expected, JSON.stringify(condition))
  }
})

test('SDUI 2.0 纯协议：仅认 $ 前缀受控路径，移除旧 hide:true', () => {
  assert.equal(isKnownScopedPath('$state.enabled'), true)
  assert.equal(isKnownScopedPath('state.enabled'), false)
  assert.equal(evaluateCondition({ path: 'state.enabled', eq: true }, context), false)
  assert.equal(evaluateCondition({ hide: true }, context), true)
})


test('P1 回归：保护 $99 等非作用域字面量，区间比较全部操作符 AND 校验', () => {
  const ctx = {
    state: {
      price: '$99',
      score: 85
    }
  }
  assert.equal(evaluateCondition({ eq: ['$state.price', '$99'] }, ctx), true)
  assert.equal(evaluateCondition({ path: '$state.price', eq: '$99' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$state.score', gte: 60, lte: 100 }, ctx), true)
  assert.equal(evaluateCondition({ path: '$state.score', gte: 60, lte: 80 }, ctx), false)
  assert.equal(evaluateCondition({ path: '$state.score', gt: 90, lte: 100 }, ctx), false)
})

test('SDUI 2.0 封板：env/storage 作用域与新增字符串/空值/长度操作符', () => {
  const ctx = {
    env: { platform: 'ios', version: '2.0.0' },
    storage: { draft: 'hello_world', items: ['a', 'b', 'c'], empty_arr: [] }
  }
  assert.equal(evaluateCondition({ path: '$env.platform', eq: 'ios' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$storage.draft', contains: 'world' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$storage.draft', starts_with: 'hello' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$storage.draft', ends_with: 'world' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$storage.items', contains: 'b' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$storage.empty_arr', empty: true }, ctx), true)
  assert.equal(evaluateCondition({ path: '$storage.items', empty: false }, ctx), true)
  assert.equal(evaluateCondition({ path: '$storage.items', length_gt: 2, length_lte: 3 }, ctx), true)
  assert.equal(evaluateCondition({ contains: ['$storage.draft', 'hello'] }, ctx), true)
  assert.equal(evaluateCondition({ starts_with: ['$env.version', '2.0'] }, ctx), true)
  assert.equal(evaluateCondition({ ends_with: ['$env.version', '.0'] }, ctx), true)
  assert.equal(evaluateCondition({ empty: '$storage.empty_arr' }, ctx), true)
  assert.equal(evaluateCondition({ length_gt: ['$storage.items', 2] }, ctx), true)
  assert.equal(evaluateCondition({ length_lte: ['$storage.items', 3] }, ctx), true)
})

test('R5 终验：empty 使用 parseBoolean 解析字符串布尔值，字符串操作符拒绝普通对象转 [object Object]', () => {
  const ctx = {
    state: {
      nonEmpty: 'abc',
      emptyStr: '',
      obj: { a: 1 },
      num: 12345,
      flag: true
    }
  }
  // empty: "false" 必须按 false 语义求值而非 Boolean("false") === true
  assert.equal(evaluateCondition({ path: '$state.nonEmpty', empty: 'false' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$state.emptyStr', empty: 'false' }, ctx), false)
  assert.equal(evaluateCondition({ path: '$state.emptyStr', empty: 'true' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$state.emptyStr', empty: 'invalid' }, ctx), false)

  // 普通对象不可被隐式转为 "[object Object]" 匹配 contains / starts_with / ends_with
  assert.equal(evaluateCondition({ path: '$state.obj', contains: 'object' }, ctx), false)
  assert.equal(evaluateCondition({ path: '$state.obj', starts_with: '[object' }, ctx), false)
  assert.equal(evaluateCondition({ path: '$state.obj', ends_with: 'Object]' }, ctx), false)
  assert.equal(evaluateCondition({ contains: ['$state.obj', 'object'] }, ctx), false)
  assert.equal(evaluateCondition({ starts_with: ['$state.obj', '[object'] }, ctx), false)
  assert.equal(evaluateCondition({ ends_with: ['$state.obj', 'Object]'] }, ctx), false)

  // number / boolean 仍允许作为可比较字符串参与匹配
  assert.equal(evaluateCondition({ path: '$state.num', starts_with: '123' }, ctx), true)
  assert.equal(evaluateCondition({ path: '$state.flag', ends_with: 'ue' }, ctx), true)
})
