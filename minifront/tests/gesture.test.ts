// minifront/tests/gesture.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  DEFAULT_DOUBLE_TAP_INTERVAL_MS,
  DEFAULT_SWIPE_MAX_DURATION_MS,
  DEFAULT_SWIPE_MIN_DISTANCE_PX,
  createDoubleTapTracker,
  detectSwipe
} from '../src/utils/gesture.ts'

test('detectSwipe 识别左右滑动，默认阈值生效', () => {
  assert.equal(detectSwipe({ startX: 200, startY: 100, endX: 120, endY: 105, durationMs: 200 }), 'left')
  assert.equal(detectSwipe({ startX: 120, startY: 100, endX: 200, endY: 95, durationMs: 200 }), 'right')
})

test('detectSwipe 距离不足、耗时过长或纵向占优时返回 null', () => {
  // 移动距离小于默认阈值
  assert.equal(detectSwipe({ startX: 100, startY: 100, endX: 100 + DEFAULT_SWIPE_MIN_DISTANCE_PX - 1, endY: 100, durationMs: 100 }), null)
  // 长按拖动（超时）不算滑动
  assert.equal(detectSwipe({ startX: 200, startY: 100, endX: 100, endY: 100, durationMs: DEFAULT_SWIPE_MAX_DURATION_MS + 1 }), null)
  // 纵向位移大于横向位移一半，判定为滚动而非横滑
  assert.equal(detectSwipe({ startX: 200, startY: 100, endX: 120, endY: 100 + 60, durationMs: 200 }), null)
})

test('detectSwipe 支持自定义阈值与纵向容差', () => {
  const sample = { startX: 100, startY: 100, endX: 130, endY: 100, durationMs: 100 }
  assert.equal(detectSwipe(sample), null)
  assert.equal(detectSwipe(sample, { minDistancePx: 20 }), 'right')
  // 纵向容差放大后可识别轻微斜向滑动
  const slanted = { startX: 200, startY: 100, endX: 100, endY: 100 + 80, durationMs: 200 }
  assert.equal(detectSwipe(slanted), null)
  assert.equal(detectSwipe(slanted, { maxVerticalRatio: 1 }), 'left')
})

test('detectSwipe 对缺失或非法触摸坐标安全返回 null', () => {
  assert.equal(detectSwipe({} as any), null)
  assert.equal(detectSwipe({ startX: NaN, startY: 0, endX: 10, endY: 0, durationMs: 10 } as any), null)
  assert.equal(detectSwipe({ startX: 0, startY: 0, endX: 100, endY: 0, durationMs: -1 } as any), null)
})

test('双击识别：间隔内同位置判定为双击，超时或位移过大重新计时', () => {
  const tracker = createDoubleTapTracker()
  assert.equal(tracker.tap(1000, 10, 10), false)
  assert.equal(tracker.tap(1000 + DEFAULT_DOUBLE_TAP_INTERVAL_MS - 1, 12, 10), true)
  // 双击后计时清零，第三次点击重新开始
  assert.equal(tracker.tap(1000 + DEFAULT_DOUBLE_TAP_INTERVAL_MS - 1 + 10, 12, 10), false)

  const slow = createDoubleTapTracker()
  assert.equal(slow.tap(0, 0, 0), false)
  assert.equal(slow.tap(DEFAULT_DOUBLE_TAP_INTERVAL_MS + 1, 0, 0), false)

  const far = createDoubleTapTracker()
  assert.equal(far.tap(0, 0, 0), false)
  assert.equal(far.tap(100, 200, 0), false)
})

test('双击识别：可配置间隔与位移容差，reset 清空状态', () => {
  const tracker = createDoubleTapTracker({ intervalMs: 500, maxDistancePx: 40 })
  assert.equal(tracker.tap(0, 0, 0), false)
  assert.equal(tracker.tap(450, 30, 30), true)

  tracker.reset()
  assert.equal(tracker.tap(460, 0, 0), false)
})
