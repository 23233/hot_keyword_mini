// minifront/src/utils/dateRange.ts
/**
 * SDUI 2.0 日期区间计算（纯函数）
 * 统一以 YYYY-MM-DD 字符串作为协议存储格式：可直接比较、可直接绑定原生 date picker，
 * 且不引入时区偏移问题（本地 0 点与 UTC 0 点在字符串语义下等价）。
 */

// 严格日期字面量
const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})$/

/** 判断是否为合法的 YYYY-MM-DD 日历日期（拒绝 2 月 30 日这类溢出日期） */
export function isDateString(raw: unknown): boolean {
  if (typeof raw !== 'string') return false
  const match = DATE_RE.exec(raw.trim())
  if (!match) return false
  const year = Number(match[1])
  const month = Number(match[2])
  const day = Number(match[3])
  if (month < 1 || month > 12 || day < 1 || day > 31) return false
  const date = new Date(Date.UTC(year, month - 1, day))
  return date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day
}

/** 归一化日期：非法值一律转为空串 */
function normalizeDate(raw: unknown): string {
  if (!isDateString(raw)) return ''
  return (raw as string).trim()
}

/**
 * 比较两个日期字符串：a < b 返回 -1，a > b 返回 1，相等返回 0
 * 非法值视为最小值，便于把「未填写」稳定排在最前。
 */
export function compareDateStrings(a: unknown, b: unknown): number {
  const left = normalizeDate(a)
  const right = normalizeDate(b)
  if (!left && !right) return 0
  if (!left) return -1
  if (!right) return 1
  if (left === right) return 0
  return left < right ? -1 : 1
}

/** 区间收敛参数 */
export interface DateRangeLimits {
  /** 允许的最小日期 */
  min?: string
  /** 允许的最大日期 */
  max?: string
  /** 起止冲突时保留哪一端，默认 end（即调整 start） */
  prefer?: 'start' | 'end'
}

/**
 * 收敛日期区间
 * 1) 非法值转空串；2) 起止分别夹到 min/max；3) 冲突时按 prefer 对齐两端。
 * 结果始终满足 start <= end（两端都非空时）。
 */
export function clampDateRange(start: unknown, end: unknown, limits: DateRangeLimits = {}): { start: string; end: string } {
  const min = normalizeDate(limits.min)
  const max = normalizeDate(limits.max)
  let nextStart = normalizeDate(start)
  let nextEnd = normalizeDate(end)

  const clampOne = (value: string): string => {
    if (!value) return ''
    if (min && value < min) value = min
    if (max && value > max) value = max
    return value
  }

  nextStart = clampOne(nextStart)
  nextEnd = clampOne(nextEnd)

  if (nextStart && nextEnd && nextStart > nextEnd) {
    if (limits.prefer === 'end') {
      nextStart = nextEnd
    } else {
      nextEnd = nextStart
    }
  }

  return { start: nextStart, end: nextEnd }
}

/** 判断日期是否落在闭区间内；边界留空视为不限 */
export function isDateWithinRange(date: unknown, min: unknown, max: unknown): boolean {
  const target = normalizeDate(date)
  if (!target) return false
  const lower = normalizeDate(min)
  const upper = normalizeDate(max)
  if (lower && target < lower) return false
  if (upper && target > upper) return false
  return true
}

/**
 * 生成日期区间两个选择器的互斥边界
 * 起点最晚只能选到终点，终点最早只能选到起点，从交互层直接消灭非法区间。
 */
export function resolveDateRangeLimits(params: {
  /** 当前起点 */
  start?: string
  /** 当前终点 */
  end?: string
  /** 全局最小日期 */
  min?: string
  /** 全局最大日期 */
  max?: string
}): { startPickerMin: string; startPickerMax: string; endPickerMin: string; endPickerMax: string } {
  const start = normalizeDate(params?.start)
  const end = normalizeDate(params?.end)
  const min = normalizeDate(params?.min)
  const max = normalizeDate(params?.max)
  return {
    startPickerMin: min,
    startPickerMax: end || max,
    endPickerMin: start,
    endPickerMax: max
  }
}
