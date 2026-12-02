// minifront/src/utils/condition.ts
/**
 * SDUI 受控条件表达式求值引擎 (Safe Condition Evaluator)
 * 严格遵循无 eval、受控语法树执行原则，防止任意代码注入
 */

/**
 * 架构规范中允许的受控数据作用域白名单集合
 */
export const KNOWN_SCOPES = new Set([
  'query', 'entity', 'item', 'state', 'page', 'session', 'tenant', 'props', 'result', 'data', 'app', 'index', 'rank',
  'env', 'storage',
  'accepted_template_ids', 'accepted_count', 'rejected_template_ids', 'subscribe_result', 'error'
])

// 原型污染危险键：严禁通过路径穿透原型链
const UNSAFE_PROTO_KEYS = new Set(['__proto__', 'constructor', 'prototype'])

// 条件表达式最大递归求值深度，防止恶意或循环结构导致栈溢出
const MAX_CONDITION_DEPTH = 16

// 合法点路径格式正则（严格要求以 $ 开头及点分层级）
const SCOPED_PATH_RE = /^\$[a-zA-Z_][a-zA-Z0-9_]*(?:\.[a-zA-Z0-9_-]+)*$/

/**
 * 判断路径是否以合法受控作用域开头 (如 "$entity.status" 或 "$state.active")
 */
export function isKnownScopedPath(path: string): boolean {
  if (!path || typeof path !== 'string') return false
  if (!SCOPED_PATH_RE.test(path)) return false
  const raw = path.slice(1)
  const root = raw.split('.')[0]
  return KNOWN_SCOPES.has(root)
}

/**
 * 解析受控路径 (如 $entity.is_locked, $query.id, $props.title)
 */
export function resolveValue(val: any, context: Record<string, any> = {}): any {
  if (typeof val === 'string') {
    const trimmed = val.trim()
    if (isKnownScopedPath(trimmed)) {
      return resolveScopedPath(trimmed, context)
    }
  }
  if (val && typeof val === 'object' && typeof val.path === 'string') {
    const trimmed = val.path.trim()
    if (!trimmed.startsWith('$')) return undefined
    return resolveScopedPath(trimmed, context)
  }
  return val
}

/** 统一解析所有受控作用域，保证字符串和 {path} 两种协议写法语义一致。 */
function resolveScopedPath(path: string, context: Record<string, any>): any {
  if (!path || !path.startsWith('$')) return undefined
  const segments = path.split('.')
  const root = segments[0]
  const rawRoot = root.slice(1)
  if (UNSAFE_PROTO_KEYS.has(rawRoot)) return undefined

  // 支持 context 中以 $xxx 或无 $ 存储的顶层作用域对象
  const scopeVal = Object.prototype.hasOwnProperty.call(context, root)
    ? context[root]
    : Object.prototype.hasOwnProperty.call(context, rawRoot)
      ? context[rawRoot]
      : undefined
  if (scopeVal === undefined || scopeVal === null) return undefined

  let current = scopeVal
  for (let i = 1; i < segments.length; i++) {
    const seg = segments[i]
    if (UNSAFE_PROTO_KEYS.has(seg)) return undefined
    if (current === undefined || current === null || typeof current !== 'object') return undefined
    if (!Object.prototype.hasOwnProperty.call(current, seg)) return undefined
    current = current[seg]
  }
  return current
}

/** 受控宽松等值比较，规则与服务端 compareLooseEqual 保持一致。 */
function isLooseEqual(a: any, b: any): boolean {
  if (a === b) return true
  if (a == null && b == null) return true
  if (a == null || b == null) return false
  const boolA = parseBoolean(a)
  const boolB = parseBoolean(b)
  if (boolA !== undefined && boolB !== undefined) {
    return boolA === boolB
  }
  const numA = parseNumber(a)
  const numB = parseNumber(b)
  if (numA !== undefined && numB !== undefined) {
    return numA === numB
  }
  return String(a) === String(b)
}

/** 只接受协议定义的布尔值与 true/false 字符串，避免 JavaScript 真值转换歧义。 */
function parseBoolean(value: any): boolean | undefined {
  if (typeof value === 'boolean') return value
  if (typeof value !== 'string') return undefined
  const normalized = value.trim().toLowerCase()
  if (normalized === 'true') return true
  if (normalized === 'false') return false
  return undefined
}

/** 只接受有限数字或非空数字字符串，规则与服务端 strconv.ParseFloat 对齐。 */
function parseNumber(value: any): number | undefined {
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value !== 'string' || !value.trim()) return undefined
  const result = Number(value)
  return Number.isFinite(result) ? result : undefined
}

/** 判断值是否为空（undefined / null / 空串 / 空数组 / 空对象） */
function isEmptyValue(value: any): boolean {
  if (value === undefined || value === null || value === '') return true
  if (Array.isArray(value)) return value.length === 0
  if (typeof value === 'object' && !(value instanceof Date)) return Object.keys(value).length === 0
  return false
}

/** 安全获取数组、字符串（按 Unicode 码点）或对象的长度 */
function getValueLength(value: any): number | undefined {
  if (value === undefined || value === null) return 0
  if (Array.isArray(value)) return value.length
  if (typeof value === 'string') return Array.from(value).length
  if (typeof value === 'object' && !(value instanceof Date)) return Object.keys(value).length
  return undefined
}

/** 仅将 string / 有限 number / boolean 转为可比较字符串，拒绝将普通对象转为 "[object Object]" */
function toComparableString(value: any): string | undefined {
  if (typeof value === 'string') return value
  if (typeof value === 'number' && Number.isFinite(value)) return String(value)
  if (typeof value === 'boolean') return String(value)
  return undefined
}

/** 受控包含判定：数组按宽松等值匹配元素，字符串按子串包含匹配 */
function evalContains(left: any, right: any): boolean {
  if (Array.isArray(left)) {
    return left.some((item: any) => isLooseEqual(item, right))
  }
  const leftStr = toComparableString(left)
  const rightStr = toComparableString(right)
  if (leftStr === undefined || rightStr === undefined) return false
  return leftStr.includes(rightStr)
}

/**
 * 受控条件表达式求值器
 * 支持: and, or, not, eq, neq, in, exists, gt, gte, lt, lte, contains, starts_with, ends_with, empty, length_gt, length_lte
 */
export function evaluateCondition(cond: any, context: Record<string, any> = {}, depth = 0): boolean {
  if (depth > MAX_CONDITION_DEPTH) {
    return false
  }
  if (cond === undefined || cond === null) {
    return true // 未配置条件，默认展示
  }

  // 1. 布尔直接值
  if (typeof cond === 'boolean') {
    return cond
  }

  if (typeof cond !== 'object') {
    return true
  }

  // 2. 逻辑连接符: and
  if (Array.isArray(cond.and)) {
    return cond.and.every((sub: any) => evaluateCondition(sub, context, depth + 1))
  }

  // 3. 逻辑连接符: or
  if (Array.isArray(cond.or)) {
    return cond.or.some((sub: any) => evaluateCondition(sub, context, depth + 1))
  }

  // 4. 逻辑非: not
  if (cond.not !== undefined) {
    return !evaluateCondition(cond.not, context, depth + 1)
  }

  // 5. 属性简写: { path: '$state.enabled', eq: true } 或多操作符区间比较 { path: '$state.x', gte: 1, lte: 10 }。
  // 与服务端 IR 同时兼容，所有存在的操作符按 AND 联合校验。
  if (typeof cond.path === 'string' && cond.path.trim()) {
    const left = resolveValue({ path: cond.path }, context)
    let hasOperator = false
    if (cond.eq !== undefined) {
      hasOperator = true
      if (!isLooseEqual(left, resolveValue(cond.eq, context))) return false
    }
    if (cond.neq !== undefined) {
      hasOperator = true
      if (isLooseEqual(left, resolveValue(cond.neq, context))) return false
    }
    if (cond.exists !== undefined) {
      hasOperator = true
      const exists = left !== undefined && left !== null && left !== ''
      const matched = typeof cond.exists === 'boolean' ? exists === cond.exists : exists
      if (!matched) return false
    }
    if (cond.in !== undefined) {
      hasOperator = true
      const values = resolveValue(cond.in, context)
      if (!Array.isArray(values) || !values.some((value: any) => isLooseEqual(value, left))) return false
    }
    for (const operator of ['gt', 'gte', 'lt', 'lte'] as const) {
      if (cond[operator] === undefined) continue
      hasOperator = true
      const right = parseNumber(resolveValue(cond[operator], context))
      const leftNumber = parseNumber(left)
      if (leftNumber === undefined || right === undefined) return false
      if (operator === 'gt' && !(leftNumber > right)) return false
      if (operator === 'gte' && !(leftNumber >= right)) return false
      if (operator === 'lt' && !(leftNumber < right)) return false
      if (operator === 'lte' && !(leftNumber <= right)) return false
    }
    if (cond.contains !== undefined) {
      hasOperator = true
      if (!evalContains(left, resolveValue(cond.contains, context))) return false
    }
    if (cond.starts_with !== undefined) {
      hasOperator = true
      const leftStr = toComparableString(left)
      const rightStr = toComparableString(resolveValue(cond.starts_with, context))
      if (leftStr === undefined || rightStr === undefined || !leftStr.startsWith(rightStr)) return false
    }
    if (cond.ends_with !== undefined) {
      hasOperator = true
      const leftStr = toComparableString(left)
      const rightStr = toComparableString(resolveValue(cond.ends_with, context))
      if (leftStr === undefined || rightStr === undefined || !leftStr.endsWith(rightStr)) return false
    }
    if (cond.empty !== undefined) {
      hasOperator = true
      const empty = isEmptyValue(left)
      const expected = typeof cond.empty === 'boolean' ? cond.empty : parseBoolean(resolveValue(cond.empty, context))
      if (expected === undefined || empty !== expected) return false
    }
    if (cond.length_gt !== undefined) {
      hasOperator = true
      const len = getValueLength(left)
      const right = parseNumber(resolveValue(cond.length_gt, context))
      if (len === undefined || right === undefined || !(len > right)) return false
    }
    if (cond.length_lte !== undefined) {
      hasOperator = true
      const len = getValueLength(left)
      const right = parseNumber(resolveValue(cond.length_lte, context))
      if (len === undefined || right === undefined || !(len <= right)) return false
    }
    // 仅含 path 且无其他操作符时，按路径值的布尔真值求值
    return hasOperator ? true : Boolean(left)
  }

  // 6. 等值比较: eq: [A, B]
  if (Array.isArray(cond.eq) && cond.eq.length >= 2) {
    const left = resolveValue(cond.eq[0], context)
    const right = resolveValue(cond.eq[1], context)
    return isLooseEqual(left, right)
  }

  // 7. 不等比较: neq: [A, B]
  if (Array.isArray(cond.neq) && cond.neq.length >= 2) {
    const left = resolveValue(cond.neq[0], context)
    const right = resolveValue(cond.neq[1], context)
    return !isLooseEqual(left, right)
  }

  // 8. 存在性检查: exists: { path: "..." }
  if (cond.exists !== undefined) {
    const val = resolveValue(cond.exists, context)
    return val !== undefined && val !== null && val !== ''
  }

  // 9. 集合包含: in: [Item, Array] 或 [Array, Item] (双向容错与类型安全宽松等值比较)
  if (Array.isArray(cond.in) && cond.in.length >= 2) {
    const val0 = resolveValue(cond.in[0], context)
    const val1 = resolveValue(cond.in[1], context)
    if (Array.isArray(val1)) {
      return val1.some((element: any) => isLooseEqual(element, val0))
    }
    if (Array.isArray(val0)) {
      return val0.some((element: any) => isLooseEqual(element, val1))
    }
    return false
  }

  // 10. 大于/小于比较: gt, gte, lt, lte
  if (Array.isArray(cond.gt) && cond.gt.length >= 2) {
    const left = parseNumber(resolveValue(cond.gt[0], context))
    const right = parseNumber(resolveValue(cond.gt[1], context))
    return left !== undefined && right !== undefined && left > right
  }
  if (Array.isArray(cond.gte) && cond.gte.length >= 2) {
    const left = parseNumber(resolveValue(cond.gte[0], context))
    const right = parseNumber(resolveValue(cond.gte[1], context))
    return left !== undefined && right !== undefined && left >= right
  }
  if (Array.isArray(cond.lt) && cond.lt.length >= 2) {
    const left = parseNumber(resolveValue(cond.lt[0], context))
    const right = parseNumber(resolveValue(cond.lt[1], context))
    return left !== undefined && right !== undefined && left < right
  }
  if (Array.isArray(cond.lte) && cond.lte.length >= 2) {
    const left = parseNumber(resolveValue(cond.lte[0], context))
    const right = parseNumber(resolveValue(cond.lte[1], context))
    return left !== undefined && right !== undefined && left <= right
  }

  // 11. 字符串/集合包含、前后缀、空值与长度比较
  if (Array.isArray(cond.contains) && cond.contains.length >= 2) {
    return evalContains(resolveValue(cond.contains[0], context), resolveValue(cond.contains[1], context))
  }
  if (Array.isArray(cond.starts_with) && cond.starts_with.length >= 2) {
    const leftStr = toComparableString(resolveValue(cond.starts_with[0], context))
    const rightStr = toComparableString(resolveValue(cond.starts_with[1], context))
    return leftStr !== undefined && rightStr !== undefined && leftStr.startsWith(rightStr)
  }
  if (Array.isArray(cond.ends_with) && cond.ends_with.length >= 2) {
    const leftStr = toComparableString(resolveValue(cond.ends_with[0], context))
    const rightStr = toComparableString(resolveValue(cond.ends_with[1], context))
    return leftStr !== undefined && rightStr !== undefined && leftStr.endsWith(rightStr)
  }
  if (cond.empty !== undefined) {
    return isEmptyValue(resolveValue(cond.empty, context))
  }
  if (Array.isArray(cond.length_gt) && cond.length_gt.length >= 2) {
    const len = getValueLength(resolveValue(cond.length_gt[0], context))
    const right = parseNumber(resolveValue(cond.length_gt[1], context))
    return len !== undefined && right !== undefined && len > right
  }
  if (Array.isArray(cond.length_lte) && cond.length_lte.length >= 2) {
    const len = getValueLength(resolveValue(cond.length_lte[0], context))
    const right = parseNumber(resolveValue(cond.length_lte[1], context))
    return len !== undefined && right !== undefined && len <= right
  }

  return true
}
