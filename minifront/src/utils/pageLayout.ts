// minifront/src/utils/pageLayout.ts
import type { PageLayoutConfig } from '../types/sdui'

/** 页面内容区默认内边距，单位 rpx；与后端 services/page_layout.go 保持一致。 */
export const DEFAULT_CONTENT_PADDING = { top: 24, right: 32, bottom: 24, left: 32 } as const

/** 导航栏胶囊行下方默认留白，单位 px。 */
export const DEFAULT_NAV_BOTTOM_GAP = 8

/** 布局参数上限；与后端 services/page_layout.go 保持一致。 */
const CONTENT_PADDING_MAX = 200
const CONTENT_MAX_WIDTH_MAX = 1200
const NAV_BOTTOM_GAP_MAX = 40

/** 左侧导航按钮模式。 */
export type PageBackMode = 'auto' | 'show' | 'hide'

/** 客户端可直接消费的完整布局参数。 */
export interface ResolvedPageLayout {
  contentPadding: { top: number; right: number; bottom: number; left: number }
  contentMaxWidth: number
  navbar: { bottomGap: number; subtitle: string; backMode: PageBackMode }
}

/** 把服务端数值收敛到合法区间，脏数据不破坏布局。 */
function clampNumber(value: unknown, fallback: number, max: number): number {
  const num = Number(value)
  if (!Number.isFinite(num)) return fallback
  return Math.min(max, Math.max(0, Math.trunc(num)))
}

/** 将服务端布局配置解析为具体值；缺失或非法字段回退默认值。 */
export function resolvePageLayout(config?: PageLayoutConfig): ResolvedPageLayout {
  const padding = config?.content_padding
  const navbar = config?.navbar
  const backMode = navbar?.back_mode
  return {
    contentPadding: {
      top: clampNumber(padding?.top, DEFAULT_CONTENT_PADDING.top, CONTENT_PADDING_MAX),
      right: clampNumber(padding?.right, DEFAULT_CONTENT_PADDING.right, CONTENT_PADDING_MAX),
      bottom: clampNumber(padding?.bottom, DEFAULT_CONTENT_PADDING.bottom, CONTENT_PADDING_MAX),
      left: clampNumber(padding?.left, DEFAULT_CONTENT_PADDING.left, CONTENT_PADDING_MAX)
    },
    // content_max_width 使用逻辑像素 px，避免 rpx 随屏宽缩放导致无法限制最大宽度。
    contentMaxWidth: clampNumber(config?.content_max_width, 0, CONTENT_MAX_WIDTH_MAX),
    navbar: {
      bottomGap: clampNumber(navbar?.bottom_gap, DEFAULT_NAV_BOTTOM_GAP, NAV_BOTTOM_GAP_MAX),
      subtitle: navbar?.subtitle || '',
      backMode: backMode === 'show' || backMode === 'hide' ? backMode : 'auto'
    }
  }
}

/** 生成内容区内边距样式，单位 rpx。 */
export function contentPaddingStyle(padding: ResolvedPageLayout['contentPadding']): string {
  return `${padding.top}rpx ${padding.right}rpx ${padding.bottom}rpx ${padding.left}rpx`
}