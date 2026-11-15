// page-layout.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  DEFAULT_CONTENT_PADDING,
  DEFAULT_NAV_BOTTOM_GAP,
  contentPaddingStyle,
  resolvePageLayout
} from '../src/utils/pageLayout.ts'

test('缺失布局配置时使用与后端一致的默认值', () => {
  const layout = resolvePageLayout(undefined)
  assert.deepEqual(layout.contentPadding, { ...DEFAULT_CONTENT_PADDING })
  assert.equal(layout.contentMaxWidth, 0)
  assert.equal(layout.navbar.bottomGap, DEFAULT_NAV_BOTTOM_GAP)
  assert.equal(layout.navbar.subtitle, '')
  assert.equal(layout.navbar.backMode, 'auto')
})

test('部分配置只覆盖对应字段', () => {
  const layout = resolvePageLayout({
    content_padding: { top: 8 },
    content_max_width: 1200,
    navbar: { bottom_gap: 12, subtitle: '今日精选', back_mode: 'hide' }
  })
  assert.deepEqual(layout.contentPadding, { top: 8, right: 32, bottom: 24, left: 32 })
  assert.equal(layout.contentMaxWidth, 1200)
  assert.equal(layout.navbar.bottomGap, 12)
  assert.equal(layout.navbar.subtitle, '今日精选')
  assert.equal(layout.navbar.backMode, 'hide')
})

test('显式 0 不会被默认值覆盖', () => {
  const layout = resolvePageLayout({
    content_padding: { top: 0, bottom: 0 },
    navbar: { bottom_gap: 0 }
  })
  assert.equal(layout.contentPadding.top, 0)
  assert.equal(layout.contentPadding.bottom, 0)
  assert.equal(layout.navbar.bottomGap, 0)
})

test('非法 back_mode 回退 auto', () => {
  const layout = resolvePageLayout({ navbar: { back_mode: 'always' as any } })
  assert.equal(layout.navbar.backMode, 'auto')
})

test('越界或负数被收敛到合法区间', () => {
  const layout = resolvePageLayout({
    content_padding: { top: -10, right: 9999, bottom: 12.8 },
    content_max_width: 9999,
    navbar: { bottom_gap: -1 }
  })
  assert.equal(layout.contentPadding.top, 0)
  assert.equal(layout.contentPadding.right, 200)
  assert.equal(layout.contentPadding.bottom, 12)
  assert.equal(layout.contentMaxWidth, 1200)
  assert.equal(layout.navbar.bottomGap, 0)
})

test('内容内边距样式按 rpx 输出', () => {
  assert.equal(contentPaddingStyle({ top: 24, right: 32, bottom: 24, left: 32 }), '24rpx 32rpx 24rpx 32rpx')
  assert.equal(contentPaddingStyle({ top: 0, right: 0, bottom: 0, left: 0 }), '0rpx 0rpx 0rpx 0rpx')
})