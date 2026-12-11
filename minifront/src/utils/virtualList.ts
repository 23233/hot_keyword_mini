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
