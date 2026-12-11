// minifront/tests/virtual-list.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  computeVirtualWindow,
  parseLengthToPx,
  resolveVirtualMaxItems,
  shouldTriggerVirtualLoadMore,
  VIRTUAL_LIST_MAX_ITEMS
} from '../src/utils/virtualList.ts'

test('parseLengthToPx 正确换算 rpx / px / vh 与无单位数字', () => {
  assert.equal(parseLengthToPx(148, 375, 667, 60), 74)
  assert.equal(parseLengthToPx('148rpx', 375, 667, 60), 74)
  assert.equal(parseLengthToPx('80px', 375, 667, 60), 80)
  assert.equal(parseLengthToPx('50vh', 375, 800, 60), 400)
  assert.equal(parseLengthToPx('invalid', 375, 667, 60), 60)
  assert.equal(parseLengthToPx(-10, 375, 667, 60), 60)
})

test('computeVirtualWindow 万级列表仅渲染视口与缓冲切片且总高度恒定', () => {
  const topWin = computeVirtualWindow({
    totalCount: 5000,
    scrollTop: 0,
    viewportHeight: 600,
    itemHeight: 60,
    overscan: 6
  })
  assert.equal(topWin.startIndex, 0)
  assert.equal(topWin.endIndex, 16)
  assert.equal(topWin.topSpacerPx, 0)
  assert.equal(topWin.totalHeightPx, 300000)
  assert.equal(topWin.topSpacerPx + (topWin.endIndex - topWin.startIndex) * 60 + topWin.bottomSpacerPx, 300000)

  const midWin = computeVirtualWindow({
    totalCount: 5000,
    scrollTop: 12000,
    viewportHeight: 600,
    itemHeight: 60,
    overscan: 6
  })
  assert.equal(midWin.startIndex, 194)
  assert.equal(midWin.endIndex, 216)
  assert.equal(midWin.endIndex - midWin.startIndex, 22)
  assert.equal(midWin.topSpacerPx, 194 * 60)
  assert.equal(midWin.bottomSpacerPx, (5000 - 216) * 60)
})

test('shouldTriggerVirtualLoadMore 接近末尾阈值时触发预加载，无更多页时不触发', () => {
  assert.equal(shouldTriggerVirtualLoadMore({ totalCount: 100, endIndex: 91, hasMore: true, threshold: 8 }), false)
  assert.equal(shouldTriggerVirtualLoadMore({ totalCount: 100, endIndex: 92, hasMore: true, threshold: 8 }), true)
  assert.equal(shouldTriggerVirtualLoadMore({ totalCount: 100, endIndex: 100, hasMore: false, threshold: 8 }), false)
  assert.equal(shouldTriggerVirtualLoadMore({ totalCount: 0, endIndex: 0, hasMore: true, threshold: 8 }), false)
})

test('resolveVirtualMaxItems 默认 10000 且收敛越界输入', () => {
  assert.equal(resolveVirtualMaxItems(undefined), VIRTUAL_LIST_MAX_ITEMS)
  assert.equal(resolveVirtualMaxItems(3000), 3000)
  assert.equal(resolveVirtualMaxItems(999999), VIRTUAL_LIST_MAX_ITEMS)
})
