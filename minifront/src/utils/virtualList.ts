// minifront/src/utils/virtualList.ts
/**
 * SDUI 2.0 通用虚拟滚动核心计算引擎（无头纯函数，零平台依赖，便于单测验证）
 */

/** 虚拟滚动模式允许的最大列表条数安全上限 */
export const VIRTUAL_LIST_MAX_ITEMS = 10000
/** 虚拟列表默认单行高度（单位 rpx） */
export const DEFAULT_VIRTUAL_ITEM_HEIGHT_RPX = 120
/** 虚拟列表上下缓冲渲染条数默认值 */
export const DEFAULT_VIRTUAL_OVERSCAN = 6
/** 虚拟列表触发自动加载更多的距底阈值（单位：条数） */
export const DEFAULT_LOAD_MORE_THRESHOLD = 8

/** 虚拟滚动窗口切片结果 */
export interface VirtualWindow {
  /** 当前渲染窗口起始下标（含） */
  startIndex: number
  /** 当前渲染窗口结束下标（不含） */
  endIndex: number
  /** 顶部占位高度（px） */
  topSpacerPx: number
  /** 底部占位高度（px） */
  bottomSpacerPx: number
  /** 列表总高度（px） */
  totalHeightPx: number
  /** 视口内理论可见条数 */
  visibleCount: number
}

/** 虚拟滚动窗口计算入参 */
export interface ComputeVirtualWindowParams {
  /** 数据总条数 */
  totalCount: number
  /** 相对列表顶部的滚动距离（px） */
  scrollTop: number
  /** 视口高度（px） */
  viewportHeight: number
  /** 单行固定高度（px） */
  itemHeight: number
  /** 上下额外缓冲条数 */
  overscan?: number
}

/** 自动触底预加载判定入参 */
export interface VirtualLoadMoreCheckParams {
  /** 当前已加载总条数 */
  totalCount: number
  /** 当前渲染窗口结束下标（不含） */
  endIndex: number
  /** 上游是否还有更多页 */
  hasMore: boolean
  /** 距底多少条时触发加载 */
  threshold?: number
}

/** 将数字/rpx/px/vh 长度配置统一换算为 px，非法值回退 fallbackPx */
export function parseLengthToPx(
  raw: unknown,
  windowWidth: number,
  windowHeight: number,
  fallbackPx: number
): number {
  const safeWidth = Number.isFinite(windowWidth) && windowWidth > 0 ? windowWidth : 375
  const safeHeight = Number.isFinite(windowHeight) && windowHeight > 0 ? windowHeight : 667
  const safeFallback = Number.isFinite(fallbackPx) && fallbackPx > 0 ? fallbackPx : 60

  if (typeof raw === 'number') {
    if (!Number.isFinite(raw) || raw <= 0) return safeFallback
    return Math.max(1, Math.round((raw * safeWidth) / 750))
  }
  if (typeof raw !== 'string') return safeFallback

  const trimmed = raw.trim().toLowerCase()
  if (!trimmed) return safeFallback

  const rpxMatch = trimmed.match(/^([0-9]+(?:\.[0-9]+)?)rpx$/)
  if (rpxMatch) {
    const val = Number(rpxMatch[1])
    return Number.isFinite(val) && val > 0 ? Math.max(1, Math.round((val * safeWidth) / 750)) : safeFallback
  }

  const pxMatch = trimmed.match(/^([0-9]+(?:\.[0-9]+)?)px$/)
  if (pxMatch) {
    const val = Number(pxMatch[1])
    return Number.isFinite(val) && val > 0 ? Math.max(1, Math.round(val)) : safeFallback
  }

  const vhMatch = trimmed.match(/^([0-9]+(?:\.[0-9]+)?)vh$/)
  if (vhMatch) {
    const val = Number(vhMatch[1])
    return Number.isFinite(val) && val > 0 ? Math.max(1, Math.round((val * safeHeight) / 100)) : safeFallback
  }

  const plainNum = Number(trimmed)
  if (Number.isFinite(plainNum) && plainNum > 0) {
    return Math.max(1, Math.round((plainNum * safeWidth) / 750))
  }
  return safeFallback
}

/** 解析虚拟模式允许的最大条数上限：默认 10000，显式配置时收敛在 [1, 10000] */
export function resolveVirtualMaxItems(rawMax: unknown): number {
  const parsed = Number(rawMax)
  if (!Number.isFinite(parsed) || parsed <= 0) {
    return VIRTUAL_LIST_MAX_ITEMS
  }
  return Math.min(Math.floor(parsed), VIRTUAL_LIST_MAX_ITEMS)
}

/** 计算当前滚动位置对应的可见窗口切片与上下占位高度 */
export function computeVirtualWindow(params: ComputeVirtualWindowParams): VirtualWindow {
  const totalCount = Math.max(0, Math.floor(Number.isFinite(params.totalCount) ? params.totalCount : 0))
  if (totalCount === 0) {
    return {
      startIndex: 0,
      endIndex: 0,
      topSpacerPx: 0,
      bottomSpacerPx: 0,
      totalHeightPx: 0,
      visibleCount: 0
    }
  }

  const itemHeight = Math.max(1, Number.isFinite(params.itemHeight) ? params.itemHeight : 60)
  const viewportHeight = Math.max(itemHeight, Number.isFinite(params.viewportHeight) ? params.viewportHeight : 667)
  const rawOverscan = params.overscan !== undefined ? Number(params.overscan) : DEFAULT_VIRTUAL_OVERSCAN
  const overscan = Number.isFinite(rawOverscan)
    ? Math.max(0, Math.min(30, Math.floor(rawOverscan)))
    : DEFAULT_VIRTUAL_OVERSCAN

  const totalHeightPx = totalCount * itemHeight
  const rawScrollTop = Number.isFinite(params.scrollTop) ? params.scrollTop : 0
  const maxScrollTop = Math.max(0, totalHeightPx - viewportHeight)
  const clampedScrollTop = Math.max(0, Math.min(rawScrollTop, maxScrollTop))

  const visibleCount = Math.max(1, Math.ceil(viewportHeight / itemHeight))
  const firstVisible = Math.floor(clampedScrollTop / itemHeight)
  const startIndex = Math.max(0, firstVisible - overscan)
  const endIndex = Math.min(totalCount, firstVisible + visibleCount + overscan)

  const topSpacerPx = startIndex * itemHeight
  const bottomSpacerPx = Math.max(0, (totalCount - endIndex) * itemHeight)

  return {
    startIndex,
    endIndex,
    topSpacerPx,
    bottomSpacerPx,
    totalHeightPx,
    visibleCount
  }
}

// ============================================================================
// 变高虚拟列表引擎
// ----------------------------------------------------------------------------
// 定高引擎（computeVirtualWindow）只需一次乘除法即可定位，但不支持「同一模板
// 渲染多种行型」（横幅 220rpx / 普通行 120rpx / 空行 60rpx）。变高引擎把行高
// 收敛成一个前缀和数组，滚动时用二分查找定位窗口，复杂度 O(log n)，1 万条列表
// 下依然稳定。行高规格完全由协议声明，后端改行型无需重新提审前端。
// ============================================================================

/** 按条目字段分型的行高映射 */
export interface VirtualHeightFieldMap {
  /** 条目上用于分型的字段名（如 type / row_type） */
  field: string
  /** 字段值 -> 行高（px） */
  map: Record<string, number>
  /** 字段值未命中映射时的行高（px） */
  fallbackPx: number
}

/** 变高虚拟列表的行高规格：三种来源按优先级叠加 */
export interface VirtualHeightSpec {
  /** 默认行高（px），所有未被显式覆盖的下标都回落到它 */
  defaultPx: number
  /** 按下标给出的行高数组，缺省位置回落到默认行高 */
  byIndex?: Array<number | null | undefined>
  /** 按条目字段分型给出的行高映射，用于同一模板多行型 */
  byField?: VirtualHeightFieldMap
}

/** 变高窗口计算入参 */
export interface ComputeVariableWindowParams {
  /** 行高前缀和数组，长度 = 条目数 + 1，prefix[i] 为第 i 条之前的累计高度 */
  prefix: number[]
  /** 相对列表顶部的滚动距离（px） */
  scrollTop: number
  /** 视口高度（px） */
  viewportHeight: number
  /** 上下额外缓冲条数 */
  overscan?: number
}

/** 行高收敛：任何来源的非法值（NaN/负数/0）都回落到默认行高，保证前缀和单调不减 */
function sanitizeHeight(raw: unknown, fallbackPx: number): number {
  const num = Number(raw)
  if (!Number.isFinite(num) || num <= 0) return fallbackPx
  return Math.max(1, Math.round(num))
}

/**
 * 解析单条条目的行高：下标数组优先，其次字段映射，最后默认值。
 * 两条规则都未命中时返回默认行高，绝不允许返回非法值污染前缀和。
 */
export function resolveItemHeight(
  spec: VirtualHeightSpec,
  index: number,
  item: unknown
): number {
  const defaultPx = sanitizeHeight(spec.defaultPx, DEFAULT_VIRTUAL_ITEM_HEIGHT_RPX)
  const byIndex = spec.byIndex
  if (byIndex && index >= 0 && index < byIndex.length) {
    const hit = byIndex[index]
    if (hit !== null && hit !== undefined) return sanitizeHeight(hit, defaultPx)
  }
  const byField = spec.byField
  if (byField && item && typeof item === 'object') {
    const rawValue = (item as Record<string, any>)[byField.field]
    if (rawValue !== undefined && rawValue !== null) {
      const mapped = byField.map?.[String(rawValue)]
      if (mapped !== undefined) return sanitizeHeight(mapped, defaultPx)
      return sanitizeHeight(byField.fallbackPx, defaultPx)
    }
    return sanitizeHeight(byField.fallbackPx, defaultPx)
  }
  return defaultPx
}

/** 展开整表的行高数组（长度与条目数一致），供后续构建前缀和 */
export function buildItemHeights(items: unknown[], spec: VirtualHeightSpec): number[] {
  const total = Array.isArray(items) ? items.length : 0
  const heights: number[] = new Array(total)
  for (let i = 0; i < total; i += 1) {
    heights[i] = resolveItemHeight(spec, i, items[i])
  }
  return heights
}

/** 构建行高前缀和：prefix[0] = 0，prefix[n] = 列表总高度 */
export function buildHeightPrefix(heights: number[]): number[] {
  const total = Array.isArray(heights) ? heights.length : 0
  const prefix: number[] = new Array(total + 1)
  prefix[0] = 0
  for (let i = 0; i < total; i += 1) {
    prefix[i + 1] = prefix[i] + Math.max(1, Number(heights[i]) || 1)
  }
  return prefix
}

/** 二分查找：返回最大的下标 idx，使 prefix[idx] <= value（value 落在该行内部） */
export function findIndexByOffset(prefix: number[], offsetPx: number): number {
  const total = Array.isArray(prefix) ? prefix.length : 0
  if (total <= 1) return 0
  const target = Number.isFinite(offsetPx) ? Math.max(0, offsetPx) : 0
  let lo = 0
  let hi = total - 2
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    if (prefix[mid] <= target) {
      lo = mid
    } else {
      hi = mid - 1
    }
  }
  return lo
}

/** 计算变高列表当前滚动位置对应的可见窗口切片与上下占位高度 */
export function computeVariableWindow(params: ComputeVariableWindowParams): VirtualWindow {
  const prefix = Array.isArray(params.prefix) ? params.prefix : []
  const totalCount = Math.max(0, prefix.length - 1)
  if (totalCount === 0) {
    return {
      startIndex: 0,
      endIndex: 0,
      topSpacerPx: 0,
      bottomSpacerPx: 0,
      totalHeightPx: 0,
      visibleCount: 0
    }
  }

  const totalHeightPx = Math.max(0, prefix[totalCount] || 0)
  const viewportHeight = Math.max(1, Number.isFinite(params.viewportHeight) ? params.viewportHeight : 667)
  const rawOverscan = params.overscan !== undefined ? Number(params.overscan) : DEFAULT_VIRTUAL_OVERSCAN
  const overscan = Number.isFinite(rawOverscan)
    ? Math.max(0, Math.min(30, Math.floor(rawOverscan)))
    : DEFAULT_VIRTUAL_OVERSCAN

  const maxScrollTop = Math.max(0, totalHeightPx - viewportHeight)
  const rawScrollTop = Number.isFinite(params.scrollTop) ? params.scrollTop : 0
  const clampedScrollTop = Math.max(0, Math.min(rawScrollTop, maxScrollTop))

  const firstVisible = findIndexByOffset(prefix, clampedScrollTop)
  // 视口底部所在行：视口高不足以覆盖到下一行时停在 firstVisible
  const lastVisible = Math.min(
    totalCount - 1,
    findIndexByOffset(prefix, clampedScrollTop + viewportHeight - 1)
  )
  const startIndex = Math.max(0, firstVisible - overscan)
  const endIndex = Math.min(totalCount, lastVisible + 1 + overscan)

  const topSpacerPx = prefix[startIndex] || 0
  const bottomSpacerPx = Math.max(0, totalHeightPx - (prefix[endIndex] || totalHeightPx))

  return {
    startIndex,
    endIndex,
    topSpacerPx,
    bottomSpacerPx,
    totalHeightPx,
    visibleCount: Math.max(1, lastVisible - firstVisible + 1)
  }
}

/**
 * 锚点换算：给定「锚点下标 + 行内偏移」，换算出保持该锚点不动所需的滚动距离。
 * 追加、头部插入、行高变化后，用它把用户当前看的那一行原地钉住，避免跳动。
 */
export function computeAnchoredScrollTop(
  prefix: number[],
  anchorIndex: number,
  anchorOffsetPx: number
): number {
  const total = Array.isArray(prefix) ? prefix.length : 0
  if (total <= 1) return 0
  const maxIndex = total - 2
  const idx = Math.max(0, Math.min(maxIndex, Math.floor(Number(anchorIndex) || 0)))
  const offset = Math.max(0, Number(anchorOffsetPx) || 0)
  return Math.max(0, (prefix[idx] || 0) + offset)
}

/** 判断当前虚拟滚动窗口是否已接近底部，需要自动触发下一页加载 */
export function shouldTriggerVirtualLoadMore(params: VirtualLoadMoreCheckParams): boolean {
  if (!params.hasMore) return false
  const totalCount = Math.max(0, Math.floor(Number.isFinite(params.totalCount) ? params.totalCount : 0))
  if (totalCount === 0) return false
  const endIndex = Math.max(0, Math.floor(Number.isFinite(params.endIndex) ? params.endIndex : 0))
  const rawThreshold = params.threshold !== undefined ? Number(params.threshold) : DEFAULT_LOAD_MORE_THRESHOLD
  const threshold = Number.isFinite(rawThreshold)
    ? Math.max(1, Math.min(50, Math.floor(rawThreshold)))
    : DEFAULT_LOAD_MORE_THRESHOLD
  return endIndex >= totalCount - threshold
}
