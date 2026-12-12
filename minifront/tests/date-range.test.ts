// minifront/tests/date-range.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  clampDateRange,
  compareDateStrings,
  isDateString,
  isDateWithinRange,
  resolveDateRangeLimits
} from '../src/utils/dateRange.ts'

test('isDateString 仅接受合法的 YYYY-MM-DD', () => {
  assert.equal(isDateString('2026-01-01'), true)
  assert.equal(isDateString('2026-12-31'), true)
  assert.equal(isDateString('2026-1-1'), false)
  assert.equal(isDateString('2026-13-01'), false)
  assert.equal(isDateString('2026-02-30'), false)
  assert.equal(isDateString('20260201'), false)
  assert.equal(isDateString(''), false)
  assert.equal(isDateString(undefined), false)
})

test('compareDateStrings 按日历顺序比较，非法值视为最小', () => {
  assert.equal(compareDateStrings('2026-01-01', '2026-01-02'), -1)
  assert.equal(compareDateStrings('2026-01-02', '2026-01-01'), 1)
  assert.equal(compareDateStrings('2026-01-01', '2026-01-01'), 0)
  assert.equal(compareDateStrings('', '2026-01-01'), -1)
  assert.equal(compareDateStrings('bad', '2026-01-01'), -1)
})

test('clampDateRange 保持 start <= end，并同步收敛到 min/max', () => {
  // 起点晚于终点：把终点推到起点
  assert.deepEqual(clampDateRange('2026-05-10', '2026-05-01'), { start: '2026-05-10', end: '2026-05-10' })
  // 终点早于起点：把起点拉回终点
  assert.deepEqual(clampDateRange('2026-05-10', '2026-05-01', { prefer: 'end' }), { start: '2026-05-01', end: '2026-05-01' })
  // 合法区间原样返回
  assert.deepEqual(clampDateRange('2026-05-01', '2026-05-10'), { start: '2026-05-01', end: '2026-05-10' })
  // 超出上下限时收敛
  assert.deepEqual(clampDateRange('2025-01-01', '2026-05-01', { min: '2026-01-01', max: '2026-06-30' }), {
    start: '2026-01-01',
    end: '2026-05-01'
  })
  assert.deepEqual(clampDateRange('2026-05-01', '2027-01-01', { min: '2026-01-01', max: '2026-06-30' }), {
    start: '2026-05-01',
    end: '2026-06-30'
  })
  // 空值不报错
  assert.deepEqual(clampDateRange('', ''), { start: '', end: '' })
})

test('isDateWithinRange 判定区间包含关系', () => {
  assert.equal(isDateWithinRange('2026-05-10', '2026-05-01', '2026-05-31'), true)
  assert.equal(isDateWithinRange('2026-05-01', '2026-05-01', '2026-05-31'), true)
  assert.equal(isDateWithinRange('2026-05-31', '2026-05-01', '2026-05-31'), true)
  assert.equal(isDateWithinRange('2026-06-01', '2026-05-01', '2026-05-31'), false)
  // 缺省边界视为不限
  assert.equal(isDateWithinRange('2026-06-01', '', ''), true)
  assert.equal(isDateWithinRange('', '2026-05-01', ''), false)
})

test('resolveDateRangeLimits 生成两个选择器的互斥边界', () => {
  assert.deepEqual(resolveDateRangeLimits({ start: '2026-05-10', end: '2026-05-20', min: '2026-01-01', max: '2026-12-31' }), {
    startPickerMin: '2026-01-01',
    startPickerMax: '2026-05-20',
    endPickerMin: '2026-05-10',
    endPickerMax: '2026-12-31'
  })
  // 未填终点时，起点上限回落到全局上限
  assert.deepEqual(resolveDateRangeLimits({ start: '2026-05-10', max: '2026-12-31' }), {
    startPickerMin: '',
    startPickerMax: '2026-12-31',
    endPickerMin: '2026-05-10',
    endPickerMax: '2026-12-31'
  })
})
