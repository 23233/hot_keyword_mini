// minifront/tests/sortable.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  clampIndex,
  computeDragTargetIndex,
  computeLongPressDragState,
  moveItem
} from '../src/utils/sortable.ts'

test('clampIndex 收敛越界索引', () => {
  assert.equal(clampIndex(0, 5), 0)
  assert.equal(clampIndex(4, 5), 4)
  assert.equal(clampIndex(-3, 5), 0)
  assert.equal(clampIndex(9, 5), 4)
  assert.equal(clampIndex(2, 0), 0)
  assert.equal(clampIndex(NaN as any, 5), 0)
})

test('computeDragTargetIndex 按位移/行高换算目标下标', () => {
  assert.equal(computeDragTargetIndex({ from: 1, deltaYPx: 0, itemHeightPx: 60, count: 5 }), 1)
  // 下移 1 行
  assert.equal(computeDragTargetIndex({ from: 1, deltaYPx: 60, itemHeightPx: 60, count: 5 }), 2)
  // 下移 2.6 行四舍五入到 3 行
  assert.equal(computeDragTargetIndex({ from: 1, deltaYPx: 156, itemHeightPx: 60, count: 5 }), 4)
  // 上移
  assert.equal(computeDragTargetIndex({ from: 3, deltaYPx: -120, itemHeightPx: 60, count: 5 }), 1)
  // 越界收敛到首尾
  assert.equal(computeDragTargetIndex({ from: 1, deltaYPx: -999, itemHeightPx: 60, count: 5 }), 0)
  assert.equal(computeDragTargetIndex({ from: 1, deltaYPx: 999, itemHeightPx: 60, count: 5 }), 4)

  // 行高非法时退化为 1px 保护，不产生 NaN
  assert.equal(computeDragTargetIndex({ from: 2, deltaYPx: 10, itemHeightPx: 0, count: 5 }), 2)
})

test('moveItem 返回新数组，不修改入参', () => {
  const list = ['a', 'b', 'c', 'd']
  const moved = moveItem(list, 0, 2)
  assert.deepEqual(moved, ['b', 'c', 'a', 'd'])
  assert.deepEqual(list, ['a', 'b', 'c', 'd'])

  assert.deepEqual(moveItem(list, 3, 0), ['d', 'a', 'b', 'c'])
  // 同下标与越界返回等值副本
  assert.deepEqual(moveItem(list, 1, 1), list)
  assert.deepEqual(moveItem(list, -1, 2), list)
  assert.deepEqual(moveItem([], 0, 0), [])
})

test('computeLongPressDragState 汇总拖拽中的视觉参数', () => {
  const state = computeLongPressDragState({ from: 2, deltaYPx: -65, itemHeightPx: 60, count: 5 })
  assert.equal(state.from, 2)
  assert.equal(state.to, 1)
  // 位移完全跟手，不做栅格化，保证拖拽手感连续
  assert.equal(state.offsetPx, -65)
  assert.equal(state.active, true)

  // 位移不足半行时不换位，但仍处于拖拽态
  const small = computeLongPressDragState({ from: 2, deltaYPx: 20, itemHeightPx: 60, count: 5 })
  assert.equal(small.to, 2)
  assert.equal(small.offsetPx, 20)

  // 未激活时不产生位移
  const idle = computeLongPressDragState({ from: 2, deltaYPx: 20, itemHeightPx: 60, count: 5, active: false })
  assert.equal(idle.active, false)
  assert.equal(idle.offsetPx, 0)
  assert.equal(idle.to, 2)
})

test('computeLongPressDragState 在行高极端值时保持安全', () => {
  const state = computeLongPressDragState({ from: 0, deltaYPx: 500, itemHeightPx: -10, count: 3 })
  assert.equal(Number.isFinite(state.offsetPx), true)
  assert.equal(state.to >= 0 && state.to < 3, true)
})
