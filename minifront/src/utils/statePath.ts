// minifront/src/utils/statePath.ts
/**
 * SDUI 2.0 页面状态路径读写（纯函数）
 * 表单、日期区间与嵌套对象都通过 `form.user.name` 这类点号路径绑定状态，
 * 这里统一实现安全取值与不可变写入：阻断原型链穿透，始终返回新对象，
 * 避免子组件原地修改 $state 造成状态污染。
 */

// 原型链危险键：任何一段路径命中都拒绝
const UNSAFE_PROTO_KEYS = new Set(['__proto__', 'prototype', 'constructor'])

/** 拆分并校验点号路径；非法路径返回空数组 */
export function splitStatePath(raw: unknown): string[] {
  if (typeof raw !== 'string') return []
  const path = raw.trim()
  if (!path) return []
  const segments = path.split('.').map((segment) => segment.trim())
  // 空段（如 "a..b"、"a."）视为非法路径：静默纠偏会把值写到非预期层级
  if (segments.some((segment) => !segment)) return []
  if (segments.some((segment) => UNSAFE_PROTO_KEYS.has(segment))) return []
  return segments
}

/** 判断路径中是否包含原型链危险键 */
export function isUnsafeStatePath(raw: unknown): boolean {
  if (typeof raw !== 'string') return true
  return raw.split('.').some((segment) => UNSAFE_PROTO_KEYS.has(segment.trim()))
}

/**
 * 按点号路径读取状态值
 * 只读取对象自有属性；路径非法、任一层缺失或命中危险键时返回 undefined。
 */
export function getStatePath(state: unknown, path: unknown): any {
  const segments = splitStatePath(path)
  if (segments.length === 0) return undefined
  let cursor: any = state
  for (const segment of segments) {
    if (cursor === null || typeof cursor !== 'object') return undefined
    if (!Object.prototype.hasOwnProperty.call(cursor, segment)) return undefined
    cursor = cursor[segment]
  }
  return cursor
}

/**
 * 按点号路径写入状态值（不可变）
 * 返回全新对象，沿途缺失的层级自动补空对象；数组按下标写入并复制。
 * 路径非法时原样返回入参，方便调用方统一按「新状态」处理。
 */
export function setStatePath<T extends Record<string, any>>(state: T, path: unknown, value: any): T {
  const segments = splitStatePath(path)
  if (segments.length === 0) return state

  const write = (node: any, depth: number): any => {
    const key = segments[depth]
    const isLast = depth === segments.length - 1
    const baseIsArray = Array.isArray(node)
    const current = node !== null && typeof node === 'object' ? node : (baseIsArray ? [] : {})
    const next = Array.isArray(current) ? current.slice() : { ...current }
    next[key] = isLast ? value : write(current[key], depth + 1)
    return next
  }

  return write(state, 0) as T
}

/**
 * 一次性写入多个路径（不可变）
 * 批量写入时只在最终结果上复制一次，供日期区间同时更新起止两端。
 */
export function setStatePaths<T extends Record<string, any>>(state: T, updates: Record<string, any>): T {
  let next = state
  for (const [path, value] of Object.entries(updates || {})) {
    next = setStatePath(next, path, value)
  }
  return next
}

/**
 * 判断路径是否嵌套（包含至少两级）
 * 嵌套路径必须走 updateStatePath，否则顶层 updateState 会覆盖整个父对象。
 */
export function isNestedStatePath(raw: unknown): boolean {
  return splitStatePath(raw).length > 1
}
