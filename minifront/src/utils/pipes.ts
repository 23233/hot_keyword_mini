// minifront/src/utils/pipes.ts
/**
 * SDUI v2 受控只读 Safe Pipes 管道引擎
 * 严格遵循无 eval、白名单只读转换与原型污染防护原则，行为与 Go 后端同构。
 */
import { isKnownScopedPath } from './condition'

/** 支持的管道描述格式：字符串简写（如 "format_wan" 或 "default:暂无"）或结构化对象 */
export type PipeSpec =
  | string
  | {
      name: string
      arg?: any
      args?: any
    }

const UNSAFE_KEYS = new Set(['__proto__', 'constructor', 'prototype'])

/** 将输入安全解析为有限数字，失败返回 undefined */
function toFiniteNumber(value: any): number | undefined {
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value === 'string') {
    const trimmed = value.trim()
    if (!trimmed) return undefined
    const parsed = Number(trimmed)
    return Number.isFinite(parsed) ? parsed : undefined
  }
  return undefined
}

/** 将输入安全解析为 Date 实例（兼容秒/毫秒时间戳与 ISO 字符串） */
function toValidDate(value: any): Date | null {
  if (value instanceof Date) {
    return Number.isNaN(value.getTime()) ? null : value
  }
  if (typeof value === 'number' && Number.isFinite(value)) {
    // 10 位时间戳按秒处理，13 位及以上按毫秒处理
    const ms = Math.abs(value) < 1e11 ? value * 1000 : value
    const d = new Date(ms)
    return Number.isNaN(d.getTime()) ? null : d
  }
  if (typeof value === 'string') {
    const trimmed = value.trim()
    if (!trimmed) return null
    if (/^-?\d+(\.\d+)?$/.test(trimmed)) {
      const num = Number(trimmed)
      if (Number.isFinite(num)) {
        const ms = Math.abs(num) < 1e11 ? num * 1000 : num
        const d = new Date(ms)
        return Number.isNaN(d.getTime()) ? null : d
      }
    }
    // 纯日期 YYYY-MM-DD 按本地时区构造，避免被 ES 规范按 UTC 00:00 解析导致负时区跨日偏移
    if (/^\d{4}-\d{2}-\d{2}$/.test(trimmed)) {
      const [y, m, day] = trimmed.split('-').map(Number)
      const d = new Date(y, m - 1, day)
      if (Number.isNaN(d.getTime()) || d.getFullYear() !== y || d.getMonth() !== m - 1 || d.getDate() !== day) {
        return null
      }
      return d
    }
    const normalized = /^\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}(:\d{2})?$/.test(trimmed)
      ? trimmed.replace(/-/g, '/')
      : trimmed
    const d = new Date(normalized)
    return Number.isNaN(d.getTime()) ? null : d
  }
  return null
}

/** 两位数字补零 */
function pad2(n: number): string {
  return n < 10 ? `0${n}` : String(n)
}

/** 去除字符串参数首尾成对单/双引号 */
function stripQuotes(raw: string): string {
  const trimmed = raw.trim()
  if (
    (trimmed.startsWith("'") && trimmed.endsWith("'") && trimmed.length >= 2) ||
    (trimmed.startsWith('"') && trimmed.endsWith('"') && trimmed.length >= 2)
  ) {
    return trimmed.slice(1, -1)
  }
  return trimmed
}

/** 1. format_wan：中文万/亿单位缩写格式化 */
function pipeFormatWan(value: any, arg?: any): string {
  const num = toFiniteNumber(value)
  if (num === undefined) return value == null ? '' : String(value)

  const decimalsRaw = toFiniteNumber(arg)
  const decimals = decimalsRaw !== undefined ? Math.max(0, Math.min(4, Math.floor(decimalsRaw))) : 1
  const sign = num < 0 ? '-' : ''
  const abs = Math.abs(num)

  const formatScaled = (scaled: number, unit: string): string => {
    const fixed = scaled.toFixed(decimals)
    // 去掉多余尾随零，例如 1.0万 -> 1万，1.20万 -> 1.2万
    const normalized = decimals > 0 ? fixed.replace(/\.?0+$/, '') : fixed
    return `${sign}${normalized}${unit}`
  }

  if (abs >= 1e8) {
    return formatScaled(abs / 1e8, '亿')
  }
  if (abs >= 1e4) {
    return formatScaled(abs / 1e4, '万')
  }
  return String(num)
}

/** 2. format_number：千分位数字格式化，可选小数位数 */
function pipeFormatNumber(value: any, arg?: any): string {
  const num = toFiniteNumber(value)
  if (num === undefined) return value == null ? '' : String(value)

  const decimalsRaw = toFiniteNumber(arg)
  const fixedStr =
    decimalsRaw !== undefined
      ? num.toFixed(Math.max(0, Math.min(6, Math.floor(decimalsRaw))))
      : String(num)

  const [intPart, decPart] = fixedStr.split('.')
  const formattedInt = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return decPart !== undefined ? `${formattedInt}.${decPart}` : formattedInt
}

/** 3. format_date：日期格式化（默认 YYYY-MM-DD） */
function pipeFormatDate(value: any, arg?: any): string {
  const date = toValidDate(value)
  if (!date) return value == null ? '' : String(value)

  const pattern = typeof arg === 'string' && arg.trim() ? stripQuotes(arg) : 'YYYY-MM-DD'
  const tokens: Record<string, string> = {
    YYYY: String(date.getFullYear()),
    MM: pad2(date.getMonth() + 1),
    DD: pad2(date.getDate()),
    HH: pad2(date.getHours()),
    mm: pad2(date.getMinutes()),
    ss: pad2(date.getSeconds())
  }
  return pattern.replace(/YYYY|MM|DD|HH|mm|ss/g, (token) => tokens[token] ?? token)
}

/** 4. format_duration：秒数转 mm:ss 或 HH:mm:ss */
function pipeFormatDuration(value: any): string {
  const num = toFiniteNumber(value)
  if (num === undefined || num <= 0) return '00:00'

  const totalSeconds = Math.floor(num)
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60

  if (hours > 0) {
    return `${pad2(hours)}:${pad2(minutes)}:${pad2(seconds)}`
  }
  return `${pad2(minutes)}:${pad2(seconds)}`
}

/** 5. length：获取数组、字符串（按 Unicode 码点）或对象的长度 */
function pipeLength(value: any): number {
  if (value == null) return 0
  if (Array.isArray(value)) return value.length
  if (typeof value === 'string') return Array.from(value).length
  if (typeof value === 'object') return Object.keys(value).length
  return 0
}

/** 6. join：将数组按分隔符拼接为字符串（默认 " / "，跳过 null/undefined，保留分隔符空格） */
function pipeJoin(value: any, arg?: any): string {
  if (value == null) return ''
  let sep = ' / '
  if (arg !== undefined && arg !== null) {
    const raw = String(arg)
    if (
      (raw.startsWith("'") && raw.endsWith("'") && raw.length >= 2) ||
      (raw.startsWith('"') && raw.endsWith('"') && raw.length >= 2)
    ) {
      sep = raw.slice(1, -1)
    } else {
      sep = raw
    }
  }
  if (Array.isArray(value)) {
    return value.filter((item) => item !== null && item !== undefined).map((item) => String(item)).join(sep)
  }
  return String(value)
}

/** 7. default：空值（undefined/null/空串/空数组/空对象）兜底替换 */
function pipeDefault(value: any, arg?: any): any {
  const isEmptyArray = Array.isArray(value) && value.length === 0
  const isEmptyObj =
    value !== null &&
    typeof value === 'object' &&
    !Array.isArray(value) &&
    !(value instanceof Date) &&
    Object.keys(value).length === 0

  if (value === undefined || value === null || value === '' || isEmptyArray || isEmptyObj) {
    if (typeof arg === 'string') return stripQuotes(arg)
    return arg !== undefined ? arg : ''
  }
  return value
}

/** 8. map_label：枚举值到展示文案的受控映射 */
function pipeMapLabel(value: any, arg?: any): string {
  const key = value == null ? '' : String(value)
  if (!key || UNSAFE_KEYS.has(key)) return key

  if (arg && typeof arg === 'object' && !Array.isArray(arg)) {
    if (Object.prototype.hasOwnProperty.call(arg, key)) {
      const mapped = arg[key]
      return mapped == null ? '' : String(mapped)
    }
    return key
  }

  if (typeof arg === 'string' && arg.trim()) {
    const raw = stripQuotes(arg)
    const pairs = raw.split(',')
    for (const pair of pairs) {
      const sepIdx = pair.includes('=') ? pair.indexOf('=') : pair.indexOf(':')
      if (sepIdx <= 0) continue
      const k = pair.slice(0, sepIdx).trim()
      const v = pair.slice(sepIdx + 1).trim()
      if (!UNSAFE_KEYS.has(k) && k === key) {
        return v
      }
    }
  }
  return key
}

/** 9. date_diff_days：按日历日计算含两端日期的天数差（同日返回 1），与 Go 侧完全同构 */
function pipeDateDiffDays(value: any, arg?: any): number {
  let startRaw: any = value
  let endRaw: any = arg

  if (endRaw === undefined || endRaw === null || endRaw === '') {
    if (typeof value === 'string' && value.includes(',')) {
      const [s, e] = value.split(',')
      startRaw = s
      endRaw = e
    } else if (Array.isArray(value) && value.length >= 2) {
      startRaw = value[0]
      endRaw = value[1]
    } else if (value && typeof value === 'object' && !(value instanceof Date)) {
      startRaw = value.start ?? value.start_date
      endRaw = value.end ?? value.end_date
    }
  }

  const fromDate = toValidDate(startRaw)
  if (!fromDate) return 0
  const toDate = endRaw !== undefined && endRaw !== null && endRaw !== '' ? toValidDate(stripQuotes(String(endRaw))) : new Date()
  if (!toDate) return 0

  const startDay = Date.UTC(fromDate.getFullYear(), fromDate.getMonth(), fromDate.getDate())
  const endDay = Date.UTC(toDate.getFullYear(), toDate.getMonth(), toDate.getDate())
  const diffDays = Math.floor(Math.abs(endDay - startDay) / 86400000)
  return diffDays + 1
}

/** 10. pick_key：按动态或静态键从对象取子值（如 rank_list[active_ranking_tab]），阻断原型危险键 */
function pipePickKey(value: any, arg?: any): any {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return undefined
  if (arg === undefined || arg === null) return undefined
  const key = typeof arg === 'string' ? stripQuotes(arg) : String(arg).trim()
  if (!key || UNSAFE_KEYS.has(key)) return undefined
  return Object.prototype.hasOwnProperty.call(value, key) ? value[key] : undefined
}

/** 安全按点路径读取对象字段，阻断原型危险键 */
function readFieldByPath(obj: any, fieldPath: string): any {
  if (obj == null) return undefined
  if (!fieldPath) return obj
  const parts = fieldPath.split('.').map((s) => s.trim()).filter(Boolean)
  let current = obj
  for (const part of parts) {
    if (UNSAFE_KEYS.has(part) || current == null || typeof current !== 'object') return undefined
    if (!Object.prototype.hasOwnProperty.call(current, part)) return undefined
    current = current[part]
  }
  return current
}

/** 11. join_field：从对象数组提取指定字段拼接为字符串（默认分隔符 " / "） */
function pipeJoinField(value: any, arg?: any): string {
  if (!Array.isArray(value)) return value == null ? '' : String(value)
  let field = 'name'
  let sep = ' / '

  if (Array.isArray(arg)) {
    if (arg[0] !== undefined) field = stripQuotes(String(arg[0]))
    if (arg[1] !== undefined) sep = stripQuotes(String(arg[1]))
  } else if (arg && typeof arg === 'object') {
    if (arg.field !== undefined) field = stripQuotes(String(arg.field))
    if (arg.sep !== undefined) sep = String(arg.sep)
    else if (arg.separator !== undefined) sep = String(arg.separator)
  } else if (typeof arg === 'string' && arg.trim()) {
    const commaIdx = arg.indexOf(',')
    if (commaIdx > -1) {
      field = stripQuotes(arg.slice(0, commaIdx))
      const rawSep = arg.slice(commaIdx + 1)
      sep =
        (rawSep.trim().startsWith("'") && rawSep.trim().endsWith("'")) ||
        (rawSep.trim().startsWith('"') && rawSep.trim().endsWith('"'))
          ? stripQuotes(rawSep)
          : rawSep
    } else {
      field = stripQuotes(arg)
    }
  }

  return value
    .map((item) => {
      if (item == null) return ''
      if (typeof item === 'object') {
        const extracted = readFieldByPath(item, field)
        return extracted == null ? '' : String(extracted).trim()
      }
      return String(item).trim()
    })
    .filter((text) => text !== '')
    .join(sep)
}

/** 12. slice：截取数组前 N 项或指定区间 [start, end) */
function pipeSlice(value: any, arg?: any): any {
  if (value == null) return value
  let start = 0
  let end: number | undefined

  if (typeof arg === 'number' && Number.isFinite(arg)) {
    end = Math.max(0, Math.floor(arg))
  } else if (Array.isArray(arg)) {
    const s = toFiniteNumber(arg[0])
    const e = toFiniteNumber(arg[1])
    if (arg.length === 1 && s !== undefined) {
      end = Math.max(0, Math.floor(s))
    } else {
      start = s !== undefined ? Math.max(0, Math.floor(s)) : 0
      end = e !== undefined ? Math.max(0, Math.floor(e)) : undefined
    }
  } else if (arg && typeof arg === 'object') {
    const s = toFiniteNumber(arg.start)
    const e = toFiniteNumber(arg.end ?? arg.count ?? arg.limit)
    start = s !== undefined ? Math.max(0, Math.floor(s)) : 0
    end = e !== undefined ? Math.max(0, Math.floor(e)) : undefined
  } else if (typeof arg === 'string' && arg.trim()) {
    const parts = stripQuotes(arg).split(',').map((s) => s.trim()).filter(Boolean)
    if (parts.length === 1) {
      const n = toFiniteNumber(parts[0])
      if (n !== undefined) end = Math.max(0, Math.floor(n))
    } else if (parts.length >= 2) {
      const s = toFiniteNumber(parts[0])
      const e = toFiniteNumber(parts[1])
      start = s !== undefined ? Math.max(0, Math.floor(s)) : 0
      end = e !== undefined ? Math.max(0, Math.floor(e)) : undefined
    }
  }

  if (Array.isArray(value)) {
    return value.slice(start, end)
  }
  if (typeof value === 'string') {
    return Array.from(value).slice(start, end).join('')
  }
  return value
}

/** 受控宽松等值比较（供 filter_eq 使用，与 condition.ts 保持一致） */
function isPipeLooseEqual(a: any, b: any): boolean {
  if (a === b) return true
  if (a == null && b == null) return true
  if (a == null || b == null) return false
  const toBool = (v: any): boolean | undefined => {
    if (typeof v === 'boolean') return v
    if (typeof v === 'string') {
      const low = v.trim().toLowerCase()
      if (low === 'true') return true
      if (low === 'false') return false
    }
    return undefined
  }
  const ba = toBool(a)
  const bb = toBool(b)
  if (ba !== undefined && bb !== undefined) return ba === bb
  const na = toFiniteNumber(a)
  const nb = toFiniteNumber(b)
  if (na !== undefined && nb !== undefined) return na === nb
  return String(a) === String(b)
}

/** 13. filter_eq：按指定字段等值过滤数组（如歌单按 is_official 过滤达人/非达人） */
function pipeFilterEq(value: any, arg?: any): any[] {
  if (!Array.isArray(value)) return []
  let field = ''
  let expected: any = undefined

  if (Array.isArray(arg) && arg.length >= 2) {
    field = stripQuotes(String(arg[0] ?? ''))
    expected = arg[1]
  } else if (arg && typeof arg === 'object') {
    field = stripQuotes(String(arg.field ?? arg.key ?? ''))
    expected = arg.value !== undefined ? arg.value : arg.eq
  } else if (typeof arg === 'string' && arg.trim()) {
    const raw = stripQuotes(arg)
    const eqIdx = raw.includes('=') ? raw.indexOf('=') : raw.indexOf(':')
    if (eqIdx > 0) {
      field = raw.slice(0, eqIdx).trim()
      expected = stripQuotes(raw.slice(eqIdx + 1))
    }
  }

  if (!field) return value
  return value.filter((item) => {
    if (!item || typeof item !== 'object') return false
    const actual = readFieldByPath(item, field)
    return isPipeLooseEqual(actual, expected)
  })
}

/** 14. format_currency：货币金额格式化（默认前缀 ¥，保留 2 位小数并带千分位） */
function pipeFormatCurrency(value: any, arg?: any): string {
  const num = toFiniteNumber(value)
  if (num === undefined) return value == null ? '' : String(value)

  let symbol = '¥'
  let decimals = 2
  if (arg && typeof arg === 'object' && !Array.isArray(arg)) {
    if (arg.symbol !== undefined) symbol = String(arg.symbol)
    const d = toFiniteNumber(arg.decimals)
    if (d !== undefined) decimals = Math.max(0, Math.min(6, Math.floor(d)))
  } else if (Array.isArray(arg)) {
    if (arg[0] !== undefined) symbol = stripQuotes(String(arg[0]))
    const d = toFiniteNumber(arg[1])
    if (d !== undefined) decimals = Math.max(0, Math.min(6, Math.floor(d)))
  } else if (typeof arg === 'string' && arg.trim()) {
    const trimmedArg = arg.trim()
    if (!trimmedArg.includes(',') && /^\d+$/.test(trimmedArg)) {
      // 无逗号纯数字串（如 format_currency:0）按小数位数解析，保留默认货币符号
      decimals = Math.max(0, Math.min(6, Math.floor(Number(trimmedArg))))
    } else {
      const parts = trimmedArg.split(',').map((s) => s.trim())
      if (parts[0]) symbol = stripQuotes(parts[0])
      if (parts[1] !== undefined) {
        const d = toFiniteNumber(parts[1])
        if (d !== undefined) decimals = Math.max(0, Math.min(6, Math.floor(d)))
      }
    }
  } else if (typeof arg === 'number' && Number.isFinite(arg)) {
    decimals = Math.max(0, Math.min(6, Math.floor(arg)))
  }

  // 避免 -0.004 格式化后出现 -¥0.00
  const absNum = Math.abs(num)
  const isRoundedZero = Number(absNum.toFixed(decimals)) === 0
  const sign = num < 0 && !isRoundedZero ? '-' : ''
  const formatted = pipeFormatNumber(isRoundedZero ? 0 : absNum, decimals)
  return `${sign}${symbol}${formatted}`
}

/** 15. relative_time：将时间转换为中文相对时间（刚刚/N分钟前/N小时前/N天前，超 30 天回退 YYYY-MM-DD） */
function pipeRelativeTime(value: any, arg?: any): string {
  const date = toValidDate(value)
  if (!date) return value == null ? '' : String(value)
  const now = arg !== undefined && arg !== null && arg !== '' ? (toValidDate(arg) || new Date()) : new Date()
  const diffSec = Math.floor((now.getTime() - date.getTime()) / 1000)
  if (diffSec < 60) return '刚刚'
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)}分钟前`
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)}小时前`
  const days = Math.floor(diffSec / 86400)
  if (days <= 30) return `${days}天前`
  return pipeFormatDate(date, 'YYYY-MM-DD')
}

/** 16. mask_phone：手机号脱敏（保留前 3 位与后 4 位，中间替换为 ****） */
function pipeMaskPhone(value: any): string {
  if (value == null) return ''
  const str = String(value).trim()
  if (str.length < 7) return str
  return `${str.slice(0, 3)}****${str.slice(-4)}`
}

/** 17. trim：去除字符串首尾空白 */
function pipeTrim(value: any): string {
  return value == null ? '' : String(value).trim()
}

/** 18. upper：字符串转大写 */
function pipeUpper(value: any): string {
  return value == null ? '' : String(value).toUpperCase()
}

/** 19. lower：字符串转小写 */
function pipeLower(value: any): string {
  return value == null ? '' : String(value).toLowerCase()
}

/** 20. replace：字面量全量替换（无正则注入风险） */
function pipeReplace(value: any, arg?: any): string {
  if (value == null) return ''
  const text = String(value)
  let from = ''
  let to = ''
  if (Array.isArray(arg)) {
    from = arg[0] !== undefined ? stripQuotes(String(arg[0])) : ''
    to = arg[1] !== undefined ? stripQuotes(String(arg[1])) : ''
  } else if (arg && typeof arg === 'object') {
    from = arg.from !== undefined ? String(arg.from) : (arg.search !== undefined ? String(arg.search) : '')
    to = arg.to !== undefined ? String(arg.to) : (arg.replace !== undefined ? String(arg.replace) : '')
  } else if (typeof arg === 'string') {
    const commaIdx = arg.indexOf(',')
    if (commaIdx > -1) {
      from = stripQuotes(arg.slice(0, commaIdx))
      to = stripQuotes(arg.slice(commaIdx + 1))
    }
  }
  if (!from) return text
  return text.split(from).join(to)
}

/** 21-24. add / sub / mul / div：受控数值四则运算（溢出或非有限结果归零） */
function pipeAdd(value: any, arg?: any): number {
  const a = toFiniteNumber(value) ?? 0
  const b = toFiniteNumber(arg) ?? 0
  const res = a + b
  return Number.isFinite(res) ? res : 0
}

function pipeSub(value: any, arg?: any): number {
  const a = toFiniteNumber(value) ?? 0
  const b = toFiniteNumber(arg) ?? 0
  const res = a - b
  return Number.isFinite(res) ? res : 0
}

function pipeMul(value: any, arg?: any): number {
  const a = toFiniteNumber(value) ?? 0
  const b = toFiniteNumber(arg) ?? 0
  const res = a * b
  return Number.isFinite(res) ? res : 0
}

function pipeDiv(value: any, arg?: any): number {
  const a = toFiniteNumber(value) ?? 0
  const b = toFiniteNumber(arg)
  if (b === undefined || b === 0) return 0
  const res = a / b
  return Number.isFinite(res) ? res : 0
}

/** 25. sort_by：按指定字段不可变排序数组（支持 "field" / "field,desc" / "-field" / { field, order }） */
function pipeSortBy(value: any, arg?: any): any[] {
  if (!Array.isArray(value)) return []
  let field = ''
  let desc = false
  if (Array.isArray(arg)) {
    field = stripQuotes(String(arg[0] ?? ''))
    desc = String(arg[1] ?? '').trim().toLowerCase() === 'desc'
  } else if (arg && typeof arg === 'object') {
    field = stripQuotes(String(arg.field ?? arg.key ?? ''))
    desc = String(arg.order ?? arg.dir ?? '').trim().toLowerCase() === 'desc' || arg.desc === true
  } else if (typeof arg === 'string' && arg.trim()) {
    const raw = stripQuotes(arg)
    if (raw.includes(',')) {
      const [f, o] = raw.split(',')
      field = stripQuotes(f)
      desc = stripQuotes(o).toLowerCase() === 'desc'
    } else if (raw.startsWith('-')) {
      field = raw.slice(1).trim()
      desc = true
    } else {
      field = raw.trim()
    }
  }

  const copy = [...value]
  if (!field) return copy
  copy.sort((a, b) => {
    const va = a && typeof a === 'object' ? readFieldByPath(a, field) : a
    const vb = b && typeof b === 'object' ? readFieldByPath(b, field) : b
    if (va == null && vb == null) return 0
    if (va == null) return desc ? 1 : -1
    if (vb == null) return desc ? -1 : 1
    const na = toFiniteNumber(va)
    const nb = toFiniteNumber(vb)
    let cmp = 0
    if (na !== undefined && nb !== undefined) {
      cmp = na - nb
    } else {
      cmp = String(va).localeCompare(String(vb))
    }
    return desc ? -cmp : cmp
  })
  return copy
}

/** 受控只读 Safe Pipe 白名单注册表 */
const SAFE_PIPES: Record<string, (value: any, arg?: any) => any> = {
  format_wan: pipeFormatWan,
  format_number: pipeFormatNumber,
  format_date: pipeFormatDate,
  format_duration: pipeFormatDuration,
  format_currency: pipeFormatCurrency,
  relative_time: pipeRelativeTime,
  mask_phone: pipeMaskPhone,
  trim: pipeTrim,
  upper: pipeUpper,
  lower: pipeLower,
  replace: pipeReplace,
  add: pipeAdd,
  sub: pipeSub,
  mul: pipeMul,
  div: pipeDiv,
  sort_by: pipeSortBy,
  length: pipeLength,
  count: pipeLength,
  join: pipeJoin,
  join_field: pipeJoinField,
  default: pipeDefault,
  map_label: pipeMapLabel,
  date_diff_days: pipeDateDiffDays,
  pick_key: pipePickKey,
  slice: pipeSlice,
  filter_eq: pipeFilterEq
}

/** 所有受控 Safe Pipe 名称白名单 */
export const SAFE_PIPE_NAMES = new Set(Object.keys(SAFE_PIPES))

/**
 * 解析单段管道文本，如 "format_date:YYYY/MM/DD" 或 "default:'暂无'"
 */
function parsePipeSegment(segment: string): { name: string; arg?: string } {
  const trimmed = segment.trim()
  const colonIdx = trimmed.indexOf(':')
  if (colonIdx === -1) {
    return { name: trimmed }
  }
  const name = trimmed.slice(0, colonIdx).trim()
  const arg = trimmed.slice(colonIdx + 1).trim()
  return { name, arg }
}

/**
 * 执行单个受控 Safe Pipe；未知管道名直接原样返回输入值，不抛出异常。
 */
export function applyPipe(value: any, pipeName: string, arg?: any): any {
  const name = String(pipeName || '').trim()
  if (!name || UNSAFE_KEYS.has(name)) return value
  const fn = Object.prototype.hasOwnProperty.call(SAFE_PIPES, name) ? SAFE_PIPES[name] : undefined
  if (!fn) return value
  return fn(value, arg)
}

/** 解析管道参数中的动态作用域路径（跳过带引号字面量，且仅对 filter_eq 启用 key=$path 拆解） */
function resolvePipeArg(arg: any, resolvePath?: (path: string) => any, pipeName?: string): any {
  if (!resolvePath || arg === undefined || arg === null) return arg
  if (typeof arg === 'string') {
    const trimmed = arg.trim()
    // 跳过带引号的字面量字符串，避免 "$99" 或 "a=$b" 被误求值
    if (
      (trimmed.startsWith("'") && trimmed.endsWith("'") && trimmed.length >= 2) ||
      (trimmed.startsWith('"') && trimmed.endsWith('"') && trimmed.length >= 2)
    ) {
      return arg
    }
    if (trimmed.startsWith('$') && isKnownScopedPath(trimmed)) {
      return resolvePath(trimmed)
    }
    // 仅对 filter_eq 启用 key=$path 拆解（如 filter_eq:field=$state.active_type）
    if (pipeName === 'filter_eq') {
      const eqIdx = trimmed.indexOf('=')
      if (eqIdx > 0) {
        const rhs = trimmed.slice(eqIdx + 1).trim()
        if (rhs.startsWith('$') && isKnownScopedPath(rhs)) {
          const resolvedRhs = resolvePath(rhs)
          return { field: trimmed.slice(0, eqIdx).trim(), value: resolvedRhs }
        }
      }
    }
    return arg
  }
  if (Array.isArray(arg)) {
    return arg.map((item) => resolvePipeArg(item, resolvePath, pipeName))
  }
  if (typeof arg === 'object') {
    const out: Record<string, any> = {}
    for (const k of Object.keys(arg)) {
      if (UNSAFE_KEYS.has(k)) continue
      out[k] = resolvePipeArg(arg[k], resolvePath, pipeName)
    }
    return out
  }
  return arg
}

/**
 * 依次执行多个受控 Safe Pipe（可选传入 resolvePath 以支持 pick_key / filter_eq 动态参数求值）。
 */
export function applyPipes(value: any, pipes?: PipeSpec[], resolvePath?: (path: string) => any): any {
  if (!Array.isArray(pipes) || pipes.length === 0) return value
  let current = value
  for (const spec of pipes) {
    if (typeof spec === 'string') {
      const { name, arg } = parsePipeSegment(spec)
      current = applyPipe(current, name, resolvePipeArg(arg, resolvePath, name))
    } else if (spec && typeof spec === 'object' && typeof spec.name === 'string') {
      const rawArg = spec.arg !== undefined ? spec.arg : spec.args
      current = applyPipe(current, spec.name, resolvePipeArg(rawArg, resolvePath, spec.name))
    }
  }
  return current
}

/**
 * 按未在引号内的 "|" 拆分管道表达式，避免参数中出现 "|" 时误拆。
 */
function splitPipeExpression(expr: string): string[] {
  const parts: string[] = []
  let current = ''
  let quote: "'" | '"' | null = null

  for (let i = 0; i < expr.length; i++) {
    const ch = expr[i]
    if (quote) {
      current += ch
      if (ch === quote && expr[i - 1] !== '\\') {
        quote = null
      }
      continue
    }
    if (ch === "'" || ch === '"') {
      quote = ch
      current += ch
      continue
    }
    if (ch === '|') {
      parts.push(current.trim())
      current = ''
      continue
    }
    current += ch
  }
  if (current.trim() || parts.length > 0) {
    parts.push(current.trim())
  }
  return parts
}

/**
 * 求值带管道的绑定表达式，例如 "$data.views | format_wan | default:'0'"
 * @param expr 绑定表达式字符串（不含外层 {{ }}）
 * @param resolvePath 左侧路径求值函数
 */
export function evaluatePipeExpression(expr: string, resolvePath: (path: string) => any): any {
  if (!expr || typeof expr !== 'string') return undefined
  const segments = splitPipeExpression(expr)
  if (segments.length === 0) return undefined

  const basePath = segments[0]
  const baseValue = resolvePath(basePath)
  if (segments.length === 1) return baseValue

  return applyPipes(baseValue, segments.slice(1), resolvePath)
}
