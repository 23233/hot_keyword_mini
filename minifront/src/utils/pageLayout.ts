// minifront/src/utils/pageLayout.ts
import type { PageLayoutConfig } from '../types/sdui'

/** 页面内容区默认内边距，单位 rpx；与后端 services/page_layout.go 保持一致。 */
export const DEFAULT_CONTENT_PADDING = { top: 24, right: 32, bottom: 24, left: 32 } as const

/** 导航栏胶囊行下方默认留白，单位 px。 */
export const DEFAULT_NAV_BOTTOM_GAP = 8

/** 左侧导航按钮模式。 */
export type PageBackMode = 'auto' | 'show' | 'hide'

/** 客户端可直接消费的完整布局参数。 */
export interface ResolvedPageLayout {
  contentPadding: { top: number; right: number; bottom: number; left: number }
  contentMaxWidth: number
  navbar: { bottomGap: number; subtitle: string; backMode: PageBackMode }
}

/** 将服务端布局配置解析为具体值；缺失或非法字段回退默认值。 */
export function resolvePageLayout(config?: PageLayoutConfig): ResolvedPageLayout {
  const padding = config?.content_padding
  const navbar = config?.navbar
  const backMode = navbar?.back_mode
  return {
    contentPadding: {
      top: padding?.top ?? DEFAULT_CONTENT_PADDING.top,
      right: padding?.right ?? DEFAULT_CONTENT_PADDING.right,
      bottom: padding?.bottom ?? DEFAULT_CONTENT_PADDING.bottom,
      left: padding?.left ?? DEFAULT_CONTENT_PADDING.left
    },
    contentMaxWidth: Number(config?.content_max_width || 0),
    navbar: {
      bottomGap: navbar?.bottom_gap ?? DEFAULT_NAV_BOTTOM_GAP,
      subtitle: navbar?.subtitle || '',
      backMode: backMode === 'show' || backMode === 'hide' ? backMode : 'auto'
    }
  }
}

/** 生成内容区内边距样式，单位 rpx。 */
export function contentPaddingStyle(padding: ResolvedPageLayout['contentPadding']): string {
  return `${padding.top}rpx ${padding.right}rpx ${padding.bottom}rpx ${padding.left}rpx`
}