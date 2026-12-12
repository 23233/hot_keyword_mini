// minifront/src/utils/sortable.ts
/**
 * SDUI 2.0 拖拽排序计算（纯函数）
 * 拖拽只负责把手指位移换算成「目标下标」，真正的列表变更交回 action 层
 * （reorder_list 写入 $state），确保排序状态只有一个真实来源。
 */

/** 下标收敛：非数字按 0，越界夹到 [0, count-1] */
export function clampIndex(raw: unknown, count: number): number {
  const total = Number(count)
  if (!Number.isFinite(total) || total <= 0) return 0
  const num = Number(raw)
  if (!Number.isFinite(num)) return 0
  return Math.min(Math.floor(total) - 1, Math.max(0, Math.floor(num)))
}

/** 行高净化：非法值返回 0，由调用方判定是否可拖拽 */
function normalizeItemHeight(raw: unknown): number {
  const num = Number(raw)
  return Number.isFinite(num) && num > 0 ? num : 0
}

/**
 * 根据纵向位移换算目标下标
 * 行高非法（<=0）时直接返回原下标，避免除零产生不可控位移。
 */
export function computeDragTargetIndex(params: {
  /** 拖拽起始下标 */
  from: number
  /** 相对按下点的纵向位移（px） */
  deltaYPx: number
  /** 单行高度（px） */
  itemHeightPx: number
  /** 列表长度 */
  count: number
}): number {
  const count = Number(params?.count)
  if (!Number.isFinite(count) || count <= 0) return 0
  const from = clampIndex(params.from, count)
  const height = normalizeItemHeight(params.itemHeightPx)
  const delta = Number(params.deltaYPx)
  if (!height || !Number.isFinite(delta)) return from
  return clampIndex(from + Math.round(delta / height), count)
}

/** 拖拽中的视觉状态 */
export interface LongPressDragState {
  /** 起始下标 */
  from: number
  /** 目标下标 */
  to: number
  /** 跟手位移（px），用于 transform 平移 */
  offsetPx: number
  /** 是否处于拖拽态 */
  active: boolean
}

/** 汇总长按拖拽的视觉参数；未激活时位移归零，保证松手即可回位 */
export function computeLongPressDragState(params: {
  /** 拖拽起始下标 */
  from: number
  /** 相对按下点的纵向位移（px） */
  deltaYPx: number
  /** 单行高度（px） */
  itemHeightPx: number
  /** 列表长度 */
  count: number
  /** 是否已激活拖拽，默认 true */
  active?: boolean
}): LongPressDragState {
  const count = Number(params?.count)
  const from = Number.isFinite(count) && count > 0 ? clampIndex(params.from, count) : 0
  const active = params.active !== false
  const rawDelta = Number(params.deltaYPx)
  const deltaYPx = Number.isFinite(rawDelta) ? rawDelta : 0

  if (!active) {
    return { from, to: from, offsetPx: 0, active: false }
  }

  return {
    from,
    to: computeDragTargetIndex({ from, deltaYPx, itemHeightPx: params.itemHeightPx, count }),
    offsetPx: deltaYPx,
    active: true
  }
}

/**
 * 返回重排后的新数组，不修改入参
 * 下标非法或首尾相同时返回等值副本，方便调用方统一按「新数组」处理。
 */
export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  const source = Array.isArray(list) ? list.slice() : []
  const count = source.length
  const fromIndex = Number(from)
  const toIndex = Number(to)
  if (!Number.isInteger(fromIndex) || !Number.isInteger(toIndex)) return source
  if (fromIndex < 0 || toIndex < 0 || fromIndex >= count || toIndex >= count) return source
  if (fromIndex === toIndex) return source
  const [moved] = source.splice(fromIndex, 1)
  source.splice(toIndex, 0, moved)
  return source
}
