// minifront/src/utils/masonry.ts
/**
 * SDUI 2.0 瀑布流装列算法（纯函数）
 * 小程序无法同步测量子节点高度，因此统一采用「高度估算 + 贪心装箱」：
 * 后端按文案长度或字段给出估算高度，客户端据此一次性确定每条目的列与纵向位置，
 * 渲染阶段只做静态布局，不触发二次 setData，天然规避抖动。
 */

/** 单条目布局结果 */
export interface MasonryPosition {
  /** 原始数据下标 */
  index: number
  /** 所在列下标（0 起） */
  column: number
  /** 列内纵向偏移（px） */
  y: number
}

/** 整块布局结果 */
export interface MasonryLayout {
  /** 每列包含的条目下标，按列内顺序排列 */
  columns: number[][]
  /** 每列累计高度（px） */
  heights: number[]
  /** 按原始下标升序排列的条目位置 */
  positions: MasonryPosition[]
  /** 最高列高度，即内容总高 */
  totalHeight: number
  /** 条目总数 */
  count: number
}

/** 列数上限，避免超宽屏出现碎片化细列 */
const MAX_COLUMN_COUNT = 6
/** 默认列数 */
const DEFAULT_COLUMN_COUNT = 2

/** 把列数收敛到 [1, MAX_COLUMN_COUNT]，非法值回退默认列数 */
export function normalizeColumnCount(raw: unknown, fallback = DEFAULT_COLUMN_COUNT): number {
  const num = Number(raw)
  if (!Number.isFinite(num)) return fallback
  return Math.min(MAX_COLUMN_COUNT, Math.max(1, Math.floor(num)))
}

/** 高度净化：非有限值一律按 0 处理，保证列高单调不减 */
function sanitizeHeight(raw: unknown): number {
  const num = Number(raw)
  return Number.isFinite(num) && num > 0 ? num : 0
}

/**
 * 贪心装列：逐条放入当前累计高度最小的列，等高时优先靠前的列。
 * 该策略保证列间高度差不超过单条最大高度，视觉上接近 masonry 效果。
 */
export function computeMasonryLayout(heights: unknown[], columnCount: unknown): MasonryLayout {
  const columnTotal = normalizeColumnCount(columnCount)
  const columns: number[][] = Array.from({ length: columnTotal }, () => [])
  const columnHeights: number[] = new Array(columnTotal).fill(0)
  const positions: MasonryPosition[] = []
  const source = Array.isArray(heights) ? heights : []

  for (let index = 0; index < source.length; index++) {
    const height = sanitizeHeight(source[index])

    // 选取当前最矮的列（严格小于，保证等高时取靠前列）
    let target = 0
    for (let c = 1; c < columnTotal; c++) {
      if (columnHeights[c] < columnHeights[target]) target = c
    }

    positions.push({ index, column: target, y: columnHeights[target] })
    columns[target].push(index)
    columnHeights[target] += height
  }

  const totalHeight = columnHeights.reduce((max, h) => (h > max ? h : max), 0)
  return {
    columns,
    heights: columnHeights,
    positions,
    totalHeight,
    count: source.length
  }
}
