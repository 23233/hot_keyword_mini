// minifront/src/utils/gesture.ts
/**
 * SDUI 2.0 手势判定（纯函数）
 * 小程序没有 dblclick 与原生 swipe 事件，这里把 touchstart/touchend 采样
 * 归一为方向与双击判定，组件层只负责采样与派发，便于单测覆盖全部边界。
 */

/** 默认横滑最小位移（px） */
export const DEFAULT_SWIPE_MIN_DISTANCE_PX = 40
/** 默认滑动手势最长耗时（ms），超过视为拖拽而非滑动 */
export const DEFAULT_SWIPE_MAX_DURATION_MS = 600
/** 默认纵向容差比例：纵向位移超过横向位移的该比例则判定为滚动 */
export const DEFAULT_SWIPE_MAX_VERTICAL_RATIO = 0.5
/** 默认双击间隔窗口（ms） */
export const DEFAULT_DOUBLE_TAP_INTERVAL_MS = 300
/** 默认双击允许的位置偏差（px，按单轴最大差值计） */
export const DEFAULT_DOUBLE_TAP_MAX_DISTANCE_PX = 40

/** 滑动方向 */
export type SwipeDirection = 'left' | 'right' | 'up' | 'down' | null

/** 一次触摸采样 */
export interface SwipeSample {
  /** 起点横坐标 */
  startX: number
  /** 起点纵坐标 */
  startY: number
  /** 终点横坐标 */
  endX: number
  /** 终点纵坐标 */
  endY: number
  /** 手势耗时（ms） */
  durationMs: number
}

/** 滑动判定参数 */
export interface SwipeOptions {
  /** 最小位移（px） */
  minDistancePx?: number
  /** 最长耗时（ms） */
  maxDurationMs?: number
  /** 纵向容差比例，越大越宽松 */
  maxVerticalRatio?: number
  /** 是否允许纵向滑动（默认仅识别横向） */
  allowVertical?: boolean
}

/** 判断是否为有限数字 */
function isFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

/**
 * 判定滑动方向
 * 命中规则：耗时在窗口内、主方向位移达到阈值、纵向位移未超出容差。
 * 任何非法采样一律返回 null，调用方无需再做防御。
 */
export function detectSwipe(sample: SwipeSample, options: SwipeOptions = {}): SwipeDirection {
  if (!sample || typeof sample !== 'object') return null
  const { startX, startY, endX, endY, durationMs } = sample
  if (!isFiniteNumber(startX) || !isFiniteNumber(startY) || !isFiniteNumber(endX) || !isFiniteNumber(endY)) return null
  if (!isFiniteNumber(durationMs) || durationMs < 0) return null

  const minDistance = options.minDistancePx ?? DEFAULT_SWIPE_MIN_DISTANCE_PX
  const maxDuration = options.maxDurationMs ?? DEFAULT_SWIPE_MAX_DURATION_MS
  const maxVerticalRatio = options.maxVerticalRatio ?? DEFAULT_SWIPE_MAX_VERTICAL_RATIO
  if (durationMs > maxDuration) return null

  const dx = endX - startX
  const dy = endY - startY
  const absX = Math.abs(dx)
  const absY = Math.abs(dy)

  // 纵向手势：仅在显式开启时识别，且必须纵向占优
  if (options.allowVertical && absY >= minDistance && absY > absX) {
    return dy > 0 ? 'down' : 'up'
  }

  if (absX < minDistance) return null
  // 纵向位移过大，判定为页面滚动而非横滑
  if (absY > absX * maxVerticalRatio) return null

  return dx > 0 ? 'right' : 'left'
}

/** 双击追踪器 */
export interface DoubleTapTracker {
  /** 记录一次点击，返回本次是否构成双击 */
  tap(nowMs: number, x?: number, y?: number): boolean
  /** 清空计时状态 */
  reset(): void
}

/** 双击追踪参数 */
export interface DoubleTapOptions {
  /** 双击间隔窗口（ms） */
  intervalMs?: number
  /** 允许的位置偏差（px，按单轴最大差值计） */
  maxDistancePx?: number
}

/**
 * 创建双击追踪器
 * 第二次点击落在时间窗口与位置容差内即判定为双击，并立即清空状态，
 * 保证连续三次点击不会被识别成两组双击。
 */
export function createDoubleTapTracker(options: DoubleTapOptions = {}): DoubleTapTracker {
  const intervalMs = options.intervalMs ?? DEFAULT_DOUBLE_TAP_INTERVAL_MS
  const maxDistancePx = options.maxDistancePx ?? DEFAULT_DOUBLE_TAP_MAX_DISTANCE_PX
  let last: { at: number; x: number; y: number } | null = null

  return {
    tap(nowMs: number, x = 0, y = 0): boolean {
      if (!isFiniteNumber(nowMs)) {
        last = null
        return false
      }
      if (last) {
        const elapsed = nowMs - last.at
        const distance = Math.max(Math.abs(x - last.x), Math.abs(y - last.y))
        if (elapsed >= 0 && elapsed <= intervalMs && distance <= maxDistancePx) {
          last = null
          return true
        }
      }
      last = { at: nowMs, x, y }
      return false
    },
    reset() {
      last = null
    }
  }
}
