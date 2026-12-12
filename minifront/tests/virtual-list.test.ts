// minifront/tests/virtual-list.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildHeightPrefix,
  buildItemHeights,
  computeAnchoredScrollTop,
  computeVariableWindow,
  computeVirtualWindow,
  findIndexByOffset,
  parseLengthToPx,
  resolveItemHeight,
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

// —— 变高虚拟列表引擎 ——

test('resolveItemHeight 按 下标数组 > 字段映射 > 默认值 的优先级解析，非法值回落默认行高', () => {
  const spec = {
    defaultPx: 60,
    byIndex: [200, null, 40],
    byField: { field: 'type', map: { banner: 180 }, fallbackPx: 90 }
  }
  // 下标命中最优先
  assert.equal(resolveItemHeight(spec, 0, { type: 'banner' }), 200)
  // 下标为 null 时回落到字段映射
  assert.equal(resolveItemHeight(spec, 1, { type: 'banner' }), 180)
  // 字段未命中映射时使用 fallbackPx
  assert.equal(resolveItemHeight(spec, 1, { type: 'normal' }), 90)
  // 字段缺失同样使用 fallbackPx
  assert.equal(resolveItemHeight(spec, 1, {}), 90)
  // 无任何来源时使用默认行高
  assert.equal(resolveItemHeight({ defaultPx: 60 }, 5, null), 60)
  // 非法值不得污染前缀和
  assert.equal(resolveItemHeight({ defaultPx: 60, byIndex: [0] }, 0, null), 60)
  assert.equal(resolveItemHeight({ defaultPx: 60, byIndex: [-20] }, 0, null), 60)
})

test('buildItemHeights + buildHeightPrefix 生成单调不减的前缀和', () => {
  const items = [{ type: 'banner' }, { type: 'normal' }, { type: 'normal' }]
  const heights = buildItemHeights(items, {
    defaultPx: 60,
    byField: { field: 'type', map: { banner: 180 }, fallbackPx: 90 }
  })
  assert.deepEqual(heights, [180, 90, 90])
  assert.deepEqual(buildHeightPrefix(heights), [0, 180, 270, 360])
  // 空列表前缀和只有一个 0
  assert.deepEqual(buildHeightPrefix([]), [0])
})

test('findIndexByOffset 二分定位滚动距离所在行，边界不越界', () => {
  const prefix = buildHeightPrefix([100, 50, 50, 200])
  assert.equal(findIndexByOffset(prefix, 0), 0)
  assert.equal(findIndexByOffset(prefix, 99), 0)
  assert.equal(findIndexByOffset(prefix, 100), 1)
  assert.equal(findIndexByOffset(prefix, 149), 1)
  assert.equal(findIndexByOffset(prefix, 150), 2)
  assert.equal(findIndexByOffset(prefix, 199), 2)
  assert.equal(findIndexByOffset(prefix, 200), 3)
  // 超出总高度时停在最后一行
  assert.equal(findIndexByOffset(prefix, 999999), 3)
  // 空前缀和返回 0
  assert.equal(findIndexByOffset([0], 100), 0)
})

test('computeVariableWindow 变高列表的窗口切片与上下占位正确', () => {
  // 10 行：第 0 行 200，其余 50
  const heights = [200, ...new Array(9).fill(50)]
  const prefix = buildHeightPrefix(heights)
  assert.equal(prefix[10], 650)
  const win = computeVariableWindow({ prefix, scrollTop: 0, viewportHeight: 100, overscan: 0 })
  assert.equal(win.startIndex, 0)
  // 视口 100 覆盖第 0 行(200) 的一部分，只渲染第 0 行
  assert.equal(win.endIndex, 1)
  assert.equal(win.topSpacerPx, 0)
  assert.equal(win.bottomSpacerPx, 450)
  assert.equal(win.totalHeightPx, 650)

  // 滚动到第 4 行内部：顶部占位应等于前两行累计高度
  const mid = computeVariableWindow({ prefix, scrollTop: 300, viewportHeight: 100, overscan: 1 })
  assert.equal(mid.startIndex, 2)
  assert.equal(mid.topSpacerPx, 200 + 50)
  // 300 落在下标 3 这一行，视口 100 覆盖到下标 4，缓冲 1 行
  assert.equal(mid.endIndex, 6)
  assert.equal(mid.bottomSpacerPx, 650 - (200 + 50 * 5))
})

test('computeVariableWindow 空列表返回全零窗口', () => {
  const win = computeVariableWindow({ prefix: [0], scrollTop: 0, viewportHeight: 600, overscan: 6 })
  assert.deepEqual(win, {
    startIndex: 0,
    endIndex: 0,
    topSpacerPx: 0,
    bottomSpacerPx: 0,
    totalHeightPx: 0,
    visibleCount: 0
  })
})

test('computeAnchoredScrollTop 头部插入后钉住原锚点行', () => {
  const before = buildHeightPrefix([60, 60, 60, 60])
  // 用户停在第二行行首
  const anchorIndex = findIndexByOffset(before, 60)
  const anchorOffset = 60 - before[anchorIndex]
  assert.equal(anchorIndex, 1)
  assert.equal(anchorOffset, 0)
  // 头部插入一行 200 高的横幅后，第二行整体下移 200，滚动距离应同步 +200
  const after = buildHeightPrefix([200, 60, 60, 60, 60])
  assert.equal(computeAnchoredScrollTop(after, anchorIndex, anchorOffset), 200)
  // 锚点下标越界时收敛到最后一行（prefix[4] = 200 + 60*3）
  assert.equal(computeAnchoredScrollTop(after, 999, 0), 380)
  assert.equal(computeAnchoredScrollTop([0], 0, 0), 0)
})
