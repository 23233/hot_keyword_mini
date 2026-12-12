// minifront/src/utils/formRules.ts
/**
 * SDUI 2.0 表单校验规则引擎（纯函数）
 * 设计原则：表单不另造状态通道，一律读取页面 $state 的既有键；
 * 校验只产出结构化错误，由协议决定错误如何呈现（通常写回 $state 后由 text 绑定展示）。
 */

/** 表单字段校验规则 */
export interface FormFieldRule {
  /** 字段路径，支持 user.name 形式的点号路径 */
  key: string
  /** 展示名称，用于默认错误文案 */
  label?: string
  /** 是否必填 */
  required?: boolean
  /** 是否在校验前去除首尾空白，默认 true */
  trim?: boolean
  /** 最小字符数 */
  min_length?: number
  /** 最大字符数 */
  max_length?: number
  /** 数值下限 */
  min?: number
  /** 数值上限 */
  max?: number
  /** 自定义正则（字符串形式） */
  pattern?: string
  /** 自定义正则的标志位 */
  pattern_flags?: string
  /** 内置格式：email / phone / url / integer */
  format?: string
  /** 字段类型：number 会强制数值解析 */
  type?: string
  /** 统一覆盖该字段的默认错误文案 */
  message?: string
  /** 单独覆盖必填错误文案 */
  required_message?: string
}

/** 单条字段错误 */
export interface FormFieldError {
  /** 出错字段路径 */
  key: string
  /** 错误提示文案 */
  message: string
}

/** 整表校验结果 */
export interface FormValidationResult {
  /** 是否全部通过 */
  valid: boolean
  /** 以字段路径为键的错误字典，便于直接写回 $state */
  errors: Record<string, string>
  /** 按规则声明顺序排列的错误列表 */
  list: FormFieldError[]
}

// 原型链危险键，杜绝通过字段路径穿透
const UNSAFE_PROTO_KEYS = new Set(['__proto__', 'prototype', 'constructor'])

// 内置格式正则
const FORMAT_PATTERNS: Record<string, RegExp> = {
  email: /^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/,
  phone: /^1[3-9]\d{9}$/,
  url: /^https?:\/\/[^\s]+$/i,
  integer: /^-?\d+$/
}

/** 安全转换为有限数字，非法值返回 undefined */
function toOptionalNumber(raw: unknown): number | undefined {
  if (raw === undefined || raw === null || raw === '') return undefined
  const num = Number(raw)
  return Number.isFinite(num) ? num : undefined
}

/** 规范化后端下发的字段规则：过滤非法项、去重并收敛数值字段 */
export function normalizeFieldRules(raw: unknown): FormFieldRule[] {
  if (!Array.isArray(raw)) return []
  const seen = new Set<string>()
  const rules: FormFieldRule[] = []

  for (const item of raw) {
    if (!item || typeof item !== 'object' || Array.isArray(item)) continue
    const src = item as Record<string, any>
    const key = String(src.key ?? src.field ?? '').trim()
    if (!key || UNSAFE_PROTO_KEYS.has(key)) continue
    if (key.split('.').some((seg) => UNSAFE_PROTO_KEYS.has(seg))) continue
    if (seen.has(key)) continue
    seen.add(key)

    const rule: FormFieldRule = { key }
    if (src.label !== undefined && src.label !== null) rule.label = String(src.label)
    if (src.required !== undefined) rule.required = Boolean(src.required)
    if (src.trim !== undefined) rule.trim = src.trim !== false
    const minLength = toOptionalNumber(src.min_length ?? src.minLength)
    if (minLength !== undefined) rule.min_length = Math.max(0, Math.floor(minLength))
    const maxLength = toOptionalNumber(src.max_length ?? src.maxLength)
    if (maxLength !== undefined) rule.max_length = Math.max(0, Math.floor(maxLength))
    const min = toOptionalNumber(src.min)
    if (min !== undefined) rule.min = min
    const max = toOptionalNumber(src.max)
    if (max !== undefined) rule.max = max
    if (typeof src.pattern === 'string' && src.pattern) rule.pattern = src.pattern
    if (typeof src.pattern_flags === 'string' && src.pattern_flags) rule.pattern_flags = src.pattern_flags
    if (typeof src.format === 'string' && src.format) rule.format = src.format.toLowerCase()
    if (typeof src.type === 'string' && src.type) rule.type = src.type.toLowerCase()
    if (typeof src.message === 'string' && src.message) rule.message = src.message
    if (typeof src.required_message === 'string' && src.required_message) rule.required_message = src.required_message

    rules.push(rule)
  }

  return rules
}

/** 按点号路径读取表单值，逐段校验自有属性并阻断原型链 */
export function getFormValue(state: unknown, key: string): any {
  if (!state || typeof state !== 'object' || !key) return undefined
  let cursor: any = state
  for (const segment of key.split('.')) {
    if (!segment || UNSAFE_PROTO_KEYS.has(segment)) return undefined
    if (cursor === null || typeof cursor !== 'object') return undefined
    if (!Object.prototype.hasOwnProperty.call(cursor, segment)) return undefined
    cursor = cursor[segment]
  }
  return cursor
}

/** 判定表单值是否为空：未填、纯空白、空数组均视为空；0 与 false 不算空 */
export function isEmptyFormValue(value: unknown): boolean {
  if (value === undefined || value === null) return true
  if (typeof value === 'string') return value.trim() === ''
  if (Array.isArray(value)) return value.length === 0
  if (typeof value === 'object') return Object.keys(value as object).length === 0
  return false
}

/** 按字符（码点）统计长度，emoji 与生僻字计为 1 */
function charLength(value: unknown): number {
  return Array.from(String(value ?? '')).length
}

/** 编译自定义正则，非法表达式返回 null（不阻断整表校验） */
function compilePattern(rule: FormFieldRule): RegExp | null {
  if (!rule.pattern) return null
  try {
    return new RegExp(rule.pattern, rule.pattern_flags || '')
  } catch {
    return null
  }
}

/**
 * 执行整表校验
 * 规则优先级：必填 → 数值解析 → 数值区间 → 字符长度 → 格式/正则；
 * 任一规则命中即记录该字段的首条错误，同字段不再重复报错。
 */
export function validateFormFields(rules: FormFieldRule[], state: unknown): FormValidationResult {
  const errors: Record<string, string> = {}
  const list: FormFieldError[] = []

  const pushError = (rule: FormFieldRule, message: string) => {
    if (Object.prototype.hasOwnProperty.call(errors, rule.key)) return
    errors[rule.key] = message
    list.push({ key: rule.key, message })
  }

  for (const rule of rules) {
    const label = rule.label || rule.key
    const rawValue = getFormValue(state, rule.key)
    const value = typeof rawValue === 'string' && rule.trim !== false ? rawValue.trim() : rawValue
    const fail = (fallback: string) => pushError(rule, rule.message || fallback)

    // 1. 必填
    if (isEmptyFormValue(value)) {
      if (rule.required) {
        pushError(rule, rule.required_message || rule.message || `${label}不能为空`)
      }
      continue
    }

    // 2. 数值解析与区间
    const numericIntent = rule.type === 'number' || rule.format === 'integer' || rule.min !== undefined || rule.max !== undefined
    if (numericIntent) {
      const num = Number(value)
      if (!Number.isFinite(num) || (typeof value === 'string' && value.trim() === '')) {
        fail(`${label}必须是数字`)
        continue
      }
      if (rule.min !== undefined && num < rule.min) {
        fail(`${label}不能小于 ${rule.min}`)
        continue
      }
      if (rule.max !== undefined && num > rule.max) {
        fail(`${label}不能大于 ${rule.max}`)
        continue
      }
      if (rule.format === 'integer' && !Number.isInteger(num)) {
        fail(`${label}格式不正确`)
        continue
      }
    }

    // 3. 字符长度
    const length = charLength(value)
    if (rule.min_length !== undefined && length < rule.min_length) {
      fail(`${label}至少 ${rule.min_length} 个字符`)
      continue
    }
    if (rule.max_length !== undefined && length > rule.max_length) {
      fail(`${label}最多 ${rule.max_length} 个字符`)
      continue
    }

    // 4. 内置格式
    if (rule.format) {
      const pattern = FORMAT_PATTERNS[rule.format]
      if (pattern && !pattern.test(String(value))) {
        fail(`${label}格式不正确`)
        continue
      }
    }

    // 5. 自定义正则
    const custom = compilePattern(rule)
    if (custom && !custom.test(String(value))) {
      fail(`${label}格式不正确`)
      continue
    }
  }

  return { valid: list.length === 0, errors, list }
}
