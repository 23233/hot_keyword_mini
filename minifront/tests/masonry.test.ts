// minifront/tests/masonry.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import { computeMasonryLayout, normalizeColumnCount } from '../src/utils/masonry.ts'

test('normalizeColumnCount 收敛非法列数到 [1, 6]', () => {
  assert.equal(normalizeColumnCount(2), 2)
  assert.equal(normalizeColumnCount('3'), 3)
  assert.equal(normalizeColumnCount(0), 1)
  assert.equal(normalizeColumnCount(-1), 1)
  assert.equal(normalizeColumnCount(99), 6)
  assert.equal(normalizeColumnCount('abc'), 2)
  assert.equal(normalizeColumnCount(undefined), 2)
})

test('空心输入返回对应列数的空列与零高度', () => {
  const layout = computeMasonryLayout([], 2)
  assert.deepEqual(layout.columns, [[], []])
  assert.deepEqual(layout.heights, [0, 0])
  assert.equal(layout.totalHeight, 0)
  assert.equal(layout.count, 0)
})

test('贪心装箱：每个条目进入当前最矮的列，列高差不超过最高条目', () => {
  // 高度: 100, 60, 60, 60 -> col0: [0,3] 160 ; col1: [1,2] 120
  const layout = computeMasonryLayout([100, 60, 60, 60], 2)
  assert.deepEqual(layout.columns, [[0, 3], [1, 2]])
  assert.deepEqual(layout.heights, [160, 120])
  assert.equal(layout.totalHeight, 160)
  assert.deepEqual(layout.positions[0], { index: 0, column: 0, y: 0 })
  assert.deepEqual(layout.positions[1], { index: 1, column: 1, y: 0 })
  assert.deepEqual(layout.positions[2], { index: 2, column: 1, y: 60 })
  assert.deepEqual(layout.positions[3], { index: 3, column: 0, y: 100 })
})

test('相同高度时按列序号稳定优先，保证同一份数据渲染顺序确定', () => {
  const layout = computeMasonryLayout([50, 50, 50, 50], 2)
  assert.deepEqual(layout.columns, [[0, 2], [1, 3]])
})

test('非法高度收敛为 0，不产生 NaN 与负高度', () => {
  const layout = computeMasonryLayout([NaN as any, -20, '80' as any, undefined as any], 2)
  assert.deepEqual(layout.heights, [80, 0].sort((a, b) => b - a))
  assert.equal(layout.count, 4)
  for (const item of layout.positions) {
    assert.equal(Number.isFinite(item.y), true)
    assert.equal(item.y >= 0, true)
  }
})

test('单列时退化为顺序堆叠', () => {
  const layout = computeMasonryLayout([30, 40, 50], 1)
  assert.deepEqual(layout.columns, [[0, 1, 2]])
  assert.deepEqual(layout.heights, [120])
  assert.deepEqual(layout.positions.map((p) => p.y), [0, 30, 70])
})

test('列数大于条目数时多余列为空', () => {
  const layout = computeMasonryLayout([10, 20], 4)
  assert.equal(layout.columns.length, 4)
  assert.deepEqual(layout.columns[2], [])
  assert.deepEqual(layout.columns[3], [])

  // 条目分布均衡
  assert.deepEqual(layout.columns[0], [0])
  assert.deepEqual(layout.columns[1], [1])
})

test('positions 顺序与原始输入一致，便于按索引复用模板', () => {
  const heights = [10, 300, 20, 40, 50, 60]
  const layout = computeMasonryLayout(heights, 2)
  assert.deepEqual(layout.positions.map((p) => p.index), [0, 1, 2, 3, 4, 5])
  // 每个索引只出现一次
  assert.equal(new Set(layout.positions.map((p) => p.index)).size, heights.length)
})
