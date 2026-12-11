// Primitives.tsx
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  View,
  Text,
  Image,
  ScrollView,
  Input,
  Textarea,
  Switch,
  Slider,
  Swiper,
  SwiperItem,
  Video,
  Picker,
  Button,
  Canvas,
  RootPortal
} from '@tarojs/components'
import Taro from '@tarojs/taro'
import { BlockItem, BlockAction } from '../../types/sdui'
import { capRepeatItems, resolveBindingValue, resolveRepeatMaxItems } from '../../utils/action'
import {
  computeVirtualWindow,
  DEFAULT_LOAD_MORE_THRESHOLD,
  DEFAULT_VIRTUAL_ITEM_HEIGHT_RPX,
  DEFAULT_VIRTUAL_OVERSCAN,
  parseLengthToPx,
  resolveVirtualMaxItems,
  shouldTriggerVirtualLoadMore
} from '../../utils/virtualList'
import { evaluateCondition } from '../../utils/condition'
import { resolveRemoteUrl } from '../../config/env'
import { resolveNodeStyle } from './twEngine'
import { resolvePendingPrivacy } from './PrivacyGuardModal'

/** 将动态属性安全清洗为有限数值，杜绝 NaN / Infinity 传入小程序原生组件 */
export function toFiniteNumber(raw: any, fallback: number, min?: number): number {
  if (raw === undefined || raw === null || raw === '') return fallback
  const num = Number(raw)
  if (!Number.isFinite(num)) return fallback
  return min !== undefined ? Math.max(min, num) : num
}

/** 解析 tw 字符串中的 {{...}} 动态模板插值，[ ... ] 内保留空白为下划线 _，并剥离危险字符防止类名与 CSS 注入 */
export function interpolateTWString(raw: string | undefined, context: Record<string, any> | undefined): string | undefined {
  if (typeof raw !== 'string' || !raw.includes('{{') || !raw.includes('}}')) return raw
  return raw.replace(/\{\{([^{}]+)\}\}/g, (match, _expr, offset: number, fullStr: string) => {
    const resolved = resolveBindingValue(match, context)
    if (resolved === null || resolved === undefined) return ''
    const before = fullStr.slice(0, offset)
    const insideBracket = before.lastIndexOf('[') > before.lastIndexOf(']')
    const cleaned = String(resolved).replace(/[;{}\[\]\\'"]/g, '')
    if (insideBracket) {
      return cleaned.trim().replace(/\s+/g, '_')
    }
    return cleaned.trim().replace(/\s+/g, ' ')
  })
}

/** 统一解析原语节点三态样式（常态 + conditional_tw + active_tw），支持 tw 内动态模板插值 */
function computeNodeStyle(block: BlockItem, context: Record<string, any> | undefined, isActive = false): React.CSSProperties {
  const rawTw = (block as any).tw as string | undefined
  const rawActiveTw = (block as any).active_tw as string | undefined
  const rawCondTw = (block as any).conditional_tw as Array<{ when: any; tw: string }> | undefined

  const needsTw = typeof rawTw === 'string' && rawTw.includes('{{') && rawTw.includes('}}')
  const needsActive = typeof rawActiveTw === 'string' && rawActiveTw.includes('{{') && rawActiveTw.includes('}}')
  const needsCond = Array.isArray(rawCondTw) && rawCondTw.some((c) => typeof c?.tw === 'string' && c.tw.includes('{{') && c.tw.includes('}}'))

  const targetBlock: BlockItem = (needsTw || needsActive || needsCond)
    ? ({
        ...block,
        ...(needsTw ? { tw: interpolateTWString(rawTw, context) } : {}),
        ...(needsActive ? { active_tw: interpolateTWString(rawActiveTw, context) } : {}),
        ...(needsCond
          ? {
              conditional_tw: rawCondTw!.map((item) =>
                item && typeof item.tw === 'string' && item.tw.includes('{{') && item.tw.includes('}}')
                  ? { ...item, tw: interpolateTWString(item.tw, context) || '' }
                  : item
              )
            }
          : {})
      } as BlockItem)
    : block

  return resolveNodeStyle(targetBlock, (rule) => evaluateCondition(rule, context || {}), isActive)
}

/** 原语组件统一入参 */
export interface PrimitiveProps {
  /** 当前 SDUI 节点 */
  block: BlockItem
  /** 动作派发回调 */
  onAction?: (action?: BlockAction, extraContext?: Record<string, any>) => void
  /** 运行时上下文 ($data/$state/$app/$query/$item/$index) */
  context?: Record<string, any>
  /** 递归渲染子节点 */
  renderBlock: (child: BlockItem, childCtx?: Record<string, any>) => React.ReactNode
}

/** 提取节点子节点列表（纯 SDUI 2.0：仅认一等字段 block.children） */
function getChildren(block: BlockItem): BlockItem[] {
  return Array.isArray(block.children) ? block.children : []
}

// 拦截 cover_color 中的 CSS 注入向量（url / javascript / expression / 分号 / 花括号 / @import）
const UNSAFE_COVER_COLOR_RE = /[;{}<>]|url\s*\(|expression\s*\(|@import|javascript:/i

/** 校验并净化 ImagePrimitive 的 cover_color，拦截 CSS 注入 */
export function sanitizeCoverColor(raw: unknown): string {
  if (typeof raw !== 'string') return ''
  const trimmed = raw.trim()
  if (!trimmed || trimmed.length > 256 || UNSAFE_COVER_COLOR_RE.test(trimmed)) return ''
  return trimmed
}

/** 统一解析媒体资源地址（支持绝对 URL、data URI、/api/ 及 COS/CDN 相对路径拼接） */
function resolveMediaSrc(raw: any, cosCdnUrl: string): string {
  const rawSrc = String(raw || '').trim()
  if (!rawSrc) return ''
  if (/^(https?:\/\/|data:)/i.test(rawSrc) || rawSrc.startsWith('/api/')) {
    return resolveRemoteUrl(rawSrc)
  }
  if (cosCdnUrl) {
    return `${cosCdnUrl.replace(/\/$/, '')}/${rawSrc.replace(/^\//, '')}`
  }
  return resolveRemoteUrl(rawSrc)
}

/** 1. view：万能无样式容器，支持 active_tw 按下态、conditional_tw、hoverClass、onLongPress、action、children 递归 */
export const ViewPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const [pressed, setPressed] = useState(false)
  const props = block.props || {}
  const hasPressStyle = Boolean((block as any).active_tw)
  const style = computeNodeStyle(block, context, pressed)
  const children = getChildren(block)
  const clickable = Boolean(block.action || block.events?.tap)
  const longPressable = Boolean(block.events?.longpress || props.longpress_action)

  return (
    <View
      id={block.id}
      className="sdui-p sdui-p-view"
      style={style}
      hoverClass={props.hover_class ? String(props.hover_class) : undefined}
      onTouchStart={hasPressStyle ? () => setPressed(true) : undefined}
      onTouchEnd={hasPressStyle ? () => setPressed(false) : undefined}
      onTouchCancel={hasPressStyle ? () => setPressed(false) : undefined}
      onClick={clickable ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
      onLongPress={longPressable ? (e) => { e.stopPropagation(); onAction?.(props.longpress_action, { __event: 'longpress' }) } : undefined}
    >
      {children.map((child, idx) => (
        <React.Fragment key={child.id || `${block.id}_c_${idx}`}>
          {renderBlock(child)}
        </React.Fragment>
      ))}
    </View>
  )
}

/** 2. text：纯文本原语，支持 content/text 模板绑定、userSelect、onLongPress、action */
export const TextPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const rawContent = props.content !== undefined ? props.content : (props.text !== undefined ? props.text : '')
  const textStr = rawContent === null || rawContent === undefined ? '' : String(rawContent)
  const clickable = Boolean(block.action || block.events?.tap)
  const longPressable = Boolean(block.events?.longpress || props.longpress_action)

  return (
    <Text
      id={block.id}
      className="sdui-p sdui-p-text"
      style={style}
      userSelect={Boolean(props.user_select ?? props.selectable)}
      onClick={clickable ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
      onLongPress={longPressable ? (e) => { e.stopPropagation(); onAction?.(props.longpress_action, { __event: 'longpress' }) } : undefined}
    >
      {textStr}
    </Text>
  )
}

/** 3. image：图片原语，支持 COS/CDN 图床拼接、空图/破图优雅兜底、mode、lazy_load、webp、长按菜单与快捷预览 */
export const ImagePrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const rawSrc = String(props.src || props.url || '').trim()
  const cosCdnUrl = String(context?.cos_cdn_url || '').trim()
  const src = useMemo(() => resolveMediaSrc(rawSrc, cosCdnUrl), [rawSrc, cosCdnUrl])

  const [loadError, setLoadError] = useState(false)
  useEffect(() => {
    setLoadError(false)
  }, [src])

  const mode = (props.mode || 'aspectFill') as any
  const lazyLoad = props.lazy_load !== false
  const canPreview = Boolean(props.preview) && Boolean(src) && !/^data:/i.test(src)
  const clickable = Boolean(block.action || block.events?.tap)
  const coverColor = sanitizeCoverColor(props.cover_color)

  const handleImageClick = (e: any) => {
    if (clickable) {
      e.stopPropagation()
      onAction?.(block.action)
      return
    }
    if (canPreview) {
      e.stopPropagation()
      const filteredUrls = Array.isArray(props.preview_urls) && props.preview_urls.length > 0
        ? props.preview_urls.map((u: any) => resolveMediaSrc(u, cosCdnUrl)).filter((u: string) => Boolean(u) && !/^data:/i.test(u))
        : []
      const previewUrls = filteredUrls.length > 0 ? filteredUrls : [src]
      Taro.previewImage({ current: src, urls: previewUrls }).catch(() => {})
    }
  }

  if (!src || loadError) {
    const fallbackText = props.fallback_text !== undefined && props.fallback_text !== null
      ? String(props.fallback_text)
      : ''
    const children = getChildren(block)
    const { background: _bg, backgroundColor: _bgc, ...styleWithoutBg } = style
    const isGradientCover = /gradient\(/i.test(coverColor)
    const baseFallbackStyle: React.CSSProperties = coverColor
      ? (isGradientCover ? { ...styleWithoutBg, background: coverColor } : { ...styleWithoutBg, backgroundColor: coverColor })
      : style
    const fallbackStyle: React.CSSProperties = fallbackText
      ? { display: 'flex', alignItems: 'center', justifyContent: 'center', ...baseFallbackStyle }
      : baseFallbackStyle
    return (
      <View
        id={block.id}
        className="sdui-p sdui-p-image sdui-p-image-fallback"
        style={fallbackStyle}
        onClick={clickable ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
      >
        {fallbackText ? (
          <Text style={{ fontWeight: 'bold' }}>{fallbackText}</Text>
        ) : (
          children.map((child, idx) => (
            <React.Fragment key={child.id || `${block.id}_img_fb_${idx}`}>
              {renderBlock(child)}
            </React.Fragment>
          ))
        )}
      </View>
    )
  }

  return (
    <Image
      id={block.id}
      className="sdui-p sdui-p-image"
      style={style}
      src={src}
      mode={mode}
      lazyLoad={lazyLoad}
      webp={Boolean(props.webp)}
      showMenuByLongpress={Boolean(props.show_menu_by_longpress)}
      onError={() => setLoadError(true)}
      onClick={(clickable || canPreview) ? handleImageClick : undefined}
    />
  )
}

/** 4. scroll：横向 / 纵向滚动容器，支持触底/触顶加载、下拉刷新、scrollIntoView、scrollTop 等完整属性 */
export const ScrollPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const direction = String(props.direction || 'x').toLowerCase()
  const isX = direction === 'x' || direction === 'horizontal'
  const isY = direction === 'y' || direction === 'vertical'
  const children = getChildren(block)
  const hasLowerEvent = Boolean(block.events?.scroll_to_lower || props.scroll_to_lower_action)
  const hasUpperEvent = Boolean(block.events?.scroll_to_upper || props.scroll_to_upper_action)
  const hasRefresherEvent = Boolean(block.events?.refresher_refresh || props.refresher_action)

  return (
    <ScrollView
      id={block.id}
      className="sdui-p sdui-p-scroll"
      style={style}
      scrollX={isX}
      scrollY={isY}
      enableFlex={props.enableFlex !== false && props.enable_flex !== false}
      enhanced={Boolean(props.enhanced)}
      showScrollbar={Boolean(props.show_scrollbar)}
      lowerThreshold={toFiniteNumber(props.lower_threshold, 50, 0)}
      upperThreshold={toFiniteNumber(props.upper_threshold, 50, 0)}
      scrollIntoView={props.scroll_into_view ? String(props.scroll_into_view) : undefined}
      scrollTop={props.scroll_top !== undefined ? toFiniteNumber(props.scroll_top, 0, 0) : undefined}
      scrollWithAnimation={Boolean(props.scroll_with_animation)}
      refresherEnabled={Boolean(props.refresher_enabled)}
      refresherTriggered={props.refresher_triggered !== undefined ? Boolean(props.refresher_triggered) : undefined}
      onScrollToLower={hasLowerEvent ? () => onAction?.(props.scroll_to_lower_action, { __event: 'scroll_to_lower' }) : undefined}
      onScrollToUpper={hasUpperEvent ? () => onAction?.(props.scroll_to_upper_action, { __event: 'scroll_to_upper' }) : undefined}
      onRefresherRefresh={hasRefresherEvent ? () => onAction?.(props.refresher_action, { __event: 'refresher_refresh' }) : undefined}
    >
      {children.map((child, idx) => (
        <React.Fragment key={child.id || `${block.id}_s_${idx}`}>
          {renderBlock(child)}
        </React.Fragment>
      ))}
    </ScrollView>
  )
}

/** 获取当前设备视口尺寸（px），异常时回退 375x667 */
function getViewportMetrics(): { width: number; height: number } {
  try {
    const win = (Taro as any).getWindowInfo?.() || Taro.getSystemInfoSync?.()
    const width = Number(win?.windowWidth || 375)
    const height = Number(win?.windowHeight || 667)
    return {
      width: Number.isFinite(width) && width > 0 ? width : 375,
      height: Number.isFinite(height) && height > 0 ? height : 667
    }
  } catch {
    return { width: 375, height: 667 }
  }
}

/** 虚拟滚动循环子组件：支持整页原生滚动与定高容器内滚动、自动触底加载与切榜自动回顶 */
const VirtualForPrimitive: React.FC<{
  block: BlockItem
  list: any[]
  template: BlockItem
  style: React.CSSProperties
  onAction?: PrimitiveProps['onAction']
  context?: Record<string, any>
  renderBlock: PrimitiveProps['renderBlock']
}> = ({ block, list, template, style, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const viewport = useMemo(() => getViewportMetrics(), [])
  const hasExplicitHeight = props.height !== undefined && props.height !== null && String(props.height).trim() !== ''
  const fallbackItemPx = Math.max(1, Math.round((DEFAULT_VIRTUAL_ITEM_HEIGHT_RPX * viewport.width) / 750))
  const itemHeightPx = parseLengthToPx(props.item_height ?? DEFAULT_VIRTUAL_ITEM_HEIGHT_RPX, viewport.width, viewport.height, fallbackItemPx)
  const viewportHeightPx = hasExplicitHeight
    ? parseLengthToPx(props.height, viewport.width, viewport.height, Math.round(viewport.height * 0.7))
    : viewport.height
  const overscan = toFiniteNumber(props.overscan, DEFAULT_VIRTUAL_OVERSCAN, 0)
  const loadMoreThreshold = toFiniteNumber(props.load_more_threshold, DEFAULT_LOAD_MORE_THRESHOLD, 1)
  const hasMore = Boolean(props.has_more)
  const loadMoreAction = (block.events?.load_more as any) || props.load_more_action
  const hasLoadMoreAction = Boolean(loadMoreAction)

  const listTopRef = useRef<number>(0)
  const listTopMeasuredRef = useRef<boolean>(false)
  const relScrollTopRef = useRef<number>(0)
  const prevLenRef = useRef<number>(list.length)
  const lastLoadMoreCountRef = useRef<number>(-1)
  const [containerScrollTop, setContainerScrollTop] = useState<number | undefined>(undefined)
  const [windowState, setWindowState] = useState(() =>
    computeVirtualWindow({
      totalCount: list.length,
      scrollTop: 0,
      viewportHeight: viewportHeightPx,
      itemHeight: itemHeightPx,
      overscan
    })
  )

  // 仅当切片下标或占位高度实际变化时才触发 React 更新，避免逐像素滚动重绘
  const syncWindow = useCallback((nextRelScrollTop: number, totalCount: number) => {
    relScrollTopRef.current = Math.max(0, nextRelScrollTop)
    const next = computeVirtualWindow({
      totalCount,
      scrollTop: relScrollTopRef.current,
      viewportHeight: viewportHeightPx,
      itemHeight: itemHeightPx,
      overscan
    })
    setWindowState((prev) => {
      if (
        prev.startIndex === next.startIndex &&
        prev.endIndex === next.endIndex &&
        prev.topSpacerPx === next.topSpacerPx &&
        prev.bottomSpacerPx === next.bottomSpacerPx
      ) {
        return prev
      }
      return next
    })
  }, [viewportHeightPx, itemHeightPx, overscan])

  // 测量整页滚动模式下列表容器距离页面顶部的偏移量（px）
  const measureListTop = useCallback(() => {
    if (hasExplicitHeight || !block.id) return
    try {
      const query = Taro.createSelectorQuery?.()
      if (!query) return
      query.select(`#${block.id}`).boundingClientRect((rect: any) => {
        if (!rect || typeof rect.top !== 'number') return
        const currentPageScroll = typeof context?.getPageScrollTop === 'function' ? Number(context.getPageScrollTop() || 0) : 0
        const absTop = Math.max(0, rect.top + currentPageScroll)
        listTopRef.current = absTop
        listTopMeasuredRef.current = true
        syncWindow(Math.max(0, currentPageScroll - absTop), list.length)
      }).exec()
    } catch {
      // 忽略非小程序或测量不可用环境异常
    }
  }, [hasExplicitHeight, block.id, context, list.length, syncWindow])

  // 数据长度变化处理：切榜/切日期变短时自动回顶，并同步最新切片窗口
  useEffect(() => {
    const prevLen = prevLenRef.current
    prevLenRef.current = list.length
    if (list.length !== lastLoadMoreCountRef.current) {
      lastLoadMoreCountRef.current = -1
    }
    if (list.length < prevLen) {
      relScrollTopRef.current = 0
      listTopMeasuredRef.current = false
      if (hasExplicitHeight) {
        setContainerScrollTop(0)
        setTimeout(() => setContainerScrollTop(undefined), 0)
      }
      syncWindow(0, list.length)
      if (!hasExplicitHeight) measureListTop()
      return
    }
    syncWindow(relScrollTopRef.current, list.length)
    if (!hasExplicitHeight && !listTopMeasuredRef.current && list.length > 0) {
      measureListTop()
    }
  }, [list.length, hasExplicitHeight, syncWindow, measureListTop])

  // 整页滚动模式：订阅页面滚动事件通道
  useEffect(() => {
    if (hasExplicitHeight) return
    measureListTop()
    if (typeof context?.subscribePageScroll !== 'function') return
    return context.subscribePageScroll((pageScrollTop: number) => {
      if (!listTopMeasuredRef.current) {
        measureListTop()
      }
      const relTop = Math.max(0, pageScrollTop - listTopRef.current)
      syncWindow(relTop, prevLenRef.current)
    })
  }, [hasExplicitHeight, context, measureListTop, syncWindow])

  // 统一触底自动加载派发（同一数据长度防重复触发）
  const triggerLoadMore = useCallback(() => {
    if (!hasMore || !hasLoadMoreAction || list.length === 0) return
    if (lastLoadMoreCountRef.current === list.length) return
    lastLoadMoreCountRef.current = list.length
    onAction?.(loadMoreAction, { __event: 'load_more' })
  }, [hasMore, hasLoadMoreAction, list.length, loadMoreAction, onAction])

  // 窗口逼近尾部阈值时自动触发下一页预加载
  useEffect(() => {
    if (!hasMore) {
      lastLoadMoreCountRef.current = -1
      return
    }
    if (shouldTriggerVirtualLoadMore({
      totalCount: list.length,
      endIndex: windowState.endIndex,
      hasMore,
      threshold: loadMoreThreshold
    })) {
      triggerLoadMore()
    }
  }, [list.length, windowState.endIndex, hasMore, loadMoreThreshold, triggerLoadMore])

  const parentLoopPath = context?.__loop_path ? `${String(context.__loop_path)}_` : ''
  const visibleSlice = list.slice(windowState.startIndex, windowState.endIndex)
  const renderedSlice = visibleSlice.map((itemData, offset) => {
    const idx = windowState.startIndex + offset
    const stableKey = itemData && typeof itemData === 'object' ? (itemData.id ?? itemData.key ?? itemData.playlist_id ?? itemData.song_id) : undefined
    const hasStableKey = stableKey !== undefined && stableKey !== null && String(stableKey) !== ''
    const loopPath = `${parentLoopPath}${block.id || 'for'}_${idx}`
    const reactKey = hasStableKey ? `${parentLoopPath}${block.id || 'for'}_${String(stableKey)}` : loopPath
    const cloned: BlockItem = {
      ...template,
      id: loopPath
    }
    return (
      <React.Fragment key={reactKey}>
        {renderBlock(cloned, {
          __loop_path: loopPath,
          item: itemData,
          $item: itemData,
          index: idx,
          $index: idx,
          rank: idx + 1,
          $rank: idx + 1
        })}
      </React.Fragment>
    )
  })

  const showFooter = hasLoadMoreAction && props.show_footer !== false
  const loadingText = String(props.loading_text || '正在加载更多...')
  const endText = String(props.end_text || `已展示全部 ${list.length} 条`)
  const footerNode = showFooter ? (
    <View style={{ paddingTop: '12px', paddingBottom: '16px', textAlign: 'center' }}>
      <Text style={{ fontSize: '12px', color: '#8e8e93' }}>
        {hasMore ? loadingText : endText}
      </Text>
    </View>
  ) : null

  const innerContent = (
    <View style={{ paddingTop: `${windowState.topSpacerPx}px`, paddingBottom: `${windowState.bottomSpacerPx}px` }}>
      {renderedSlice}
      {footerNode}
    </View>
  )

  if (hasExplicitHeight) {
    return (
      <ScrollView
        id={block.id}
        className="sdui-p sdui-p-for sdui-p-for-virtual"
        style={{ ...style, height: `${viewportHeightPx}px` }}
        scrollY
        scrollTop={containerScrollTop}
        lowerThreshold={Math.max(80, itemHeightPx * 2)}
        onScroll={(e: any) => {
          const top = Number(e?.detail?.scrollTop || 0)
          syncWindow(Number.isFinite(top) ? top : 0, list.length)
        }}
        onScrollToLower={triggerLoadMore}
      >
        {innerContent}
      </ScrollView>
    )
  }

  return (
    <View id={block.id} className="sdui-p sdui-p-for sdui-p-for-virtual" style={style}>
      {innerContent}
    </View>
  )
}

/** 5. for：声明式循环渲染，默认截断 200 项（支持 props.max_items 放宽至 1000，或 props.virtual=true 开启万级虚拟滚动与自动触底加载），空数组渲染 empty_node，支持 props.fragment 无包裹输出，注入 $item 与 $index */
export const ForPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const rawItems = props.items
  const resolvedItems = Array.isArray(rawItems)
    ? rawItems
    : (typeof rawItems === 'string' ? resolveBindingValue(rawItems, context) : [])
  // for_virtual 类型天然即虚拟滚动语义，无需再依赖 props.virtual 开关
  const isVirtual = props.virtual === true || block.type === 'for_virtual'
  const list = Array.isArray(resolvedItems)
    ? (isVirtual
        ? resolvedItems.slice(0, resolveVirtualMaxItems(props.max_items))
        : capRepeatItems(resolvedItems, resolveRepeatMaxItems(props.max_items)))
    : []
  const template: BlockItem | undefined = block.template
  const emptyNode: BlockItem | undefined = block.empty_node

  if (list.length === 0) {
    if (emptyNode && typeof emptyNode === 'object' && emptyNode.type) {
      return <>{renderBlock(emptyNode)}</>
    }
    return null
  }

  if (!template || typeof template !== 'object' || !template.type) {
    return null
  }

  if (isVirtual) {
    return (
      <VirtualForPrimitive
        block={block}
        list={list}
        template={template}
        style={style}
        onAction={onAction}
        context={context}
        renderBlock={renderBlock}
      />
    )
  }

  const parentLoopPath = context?.__loop_path ? `${String(context.__loop_path)}_` : ''
  const renderedItems = list.map((itemData, idx) => {
    const stableKey = itemData && typeof itemData === 'object' ? (itemData.id ?? itemData.key) : undefined
    const hasStableKey = stableKey !== undefined && stableKey !== null && String(stableKey) !== ''
    const loopPath = `${parentLoopPath}${block.id || 'for'}_${idx}`
    const reactKey = hasStableKey ? `${parentLoopPath}${block.id || 'for'}_${String(stableKey)}` : loopPath
    const cloned: BlockItem = {
      ...template,
      id: loopPath
    }
    return (
      <React.Fragment key={reactKey}>
        {renderBlock(cloned, {
          __loop_path: loopPath,
          item: itemData,
          $item: itemData,
          index: idx,
          $index: idx,
          rank: idx + 1,
          $rank: idx + 1
        })}
      </React.Fragment>
    )
  })

  if (props.fragment === true) {
    return <>{renderedItems}</>
  }

  return (
    <View id={block.id} className="sdui-p sdui-p-for" style={style}>
      {renderedItems}
    </View>
  )
}

/** 6. input：微信原生输入框，绑定 $state[state_key]、placeholder、confirm_action/action */
export const InputPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const stateKey = String(props.state_key || '')
  const boundValue = stateKey && context?.state?.[stateKey] !== undefined
    ? String(context.state[stateKey])
    : (props.value !== undefined ? String(props.value) : '')
  const [localVal, setLocalVal] = useState(boundValue)

  useEffect(() => {
    setLocalVal(boundValue)
  }, [boundValue])

  const handleInput = (e: any) => {
    const val = String(e?.detail?.value ?? '')
    setLocalVal(val)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: val } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, val)
    }
    if (props.change_action || block.events?.change) {
      onAction?.(props.change_action, {
        __event: 'change',
        state: nextState,
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const handleConfirm = (e: any) => {
    const val = String(e?.detail?.value ?? localVal)
    setLocalVal(val)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: val } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, val)
    }
    const act = props.confirm_action || block.action
    if (act || block.events?.confirm) {
      onAction?.(act, {
        __event: 'confirm',
        state: nextState,
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const handleBlur = (e: any) => {
    const val = String(e?.detail?.value ?? localVal)
    setLocalVal(val)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: val } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, val)
    }
    if (props.blur_action || block.events?.blur) {
      onAction?.(props.blur_action, {
        __event: 'blur',
        state: nextState,
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const handleFocus = (e: any) => {
    if (props.focus_action || block.events?.focus) {
      const val = String(e?.detail?.value ?? localVal)
      onAction?.(props.focus_action, {
        __event: 'focus',
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const rawMaxLen = Number(props.maxlength)
  const maxlength = rawMaxLen === -1 ? -1 : (Number.isFinite(rawMaxLen) && rawMaxLen > 0 ? Math.floor(rawMaxLen) : 140)

  return (
    <Input
      id={block.id}
      className="sdui-p sdui-p-input"
      style={style}
      type={(props.input_type || props.type || 'text') as any}
      password={Boolean(props.password)}
      focus={Boolean(props.focus)}
      value={localVal}
      placeholder={String(props.placeholder || '')}
      placeholderStyle={props.placeholder_style ? String(props.placeholder_style) : 'color: #999999;'}
      confirmType={(props.confirm_type || 'search') as any}
      confirmHold={Boolean(props.confirm_hold)}
      adjustPosition={props.adjust_position !== false}
      cursorSpacing={props.cursor_spacing !== undefined ? toFiniteNumber(props.cursor_spacing, 0, 0) : undefined}
      maxlength={maxlength}
      disabled={Boolean(props.disabled)}
      onInput={handleInput}
      onConfirm={handleConfirm}
      onBlur={handleBlur}
      onFocus={handleFocus}
    />
  )
}

/** 7. picker：微信原生选择器，支持 selector / multiSelector / time / date / region，子节点完全由 children 渲染 */
export const PickerPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const mode = (props.mode || 'selector') as 'selector' | 'multiSelector' | 'time' | 'date' | 'region'
  const stateKey = String(props.state_key || '')
  const range = Array.isArray(props.range) ? props.range : []
  const isObjectRange = mode === 'selector' && range.length > 0 && range[0] !== null && typeof range[0] === 'object'
  const rangeKey = props.range_key ? String(props.range_key) : (isObjectRange ? 'label' : undefined)
  const currentVal = stateKey && context?.state?.[stateKey] !== undefined
    ? context.state[stateKey]
    : (props.value !== undefined ? props.value : (mode === 'selector' ? 0 : (mode === 'region' || mode === 'multiSelector' ? [] : '')))
  const children = getChildren(block)

  // mode="selector" 渲染 <Picker> 前先按 value_key 或值相等反查索引（兼容数字数组与对象数组），emit_index 时直取索引
  let pickerValue: any = currentVal
  if (mode === 'selector') {
    if (props.emit_index && typeof currentVal === 'number' && Number.isInteger(currentVal) && currentVal >= 0 && currentVal < range.length) {
      pickerValue = currentVal
    } else {
      const foundIdx = range.findIndex((item) => {
        if (props.value_key && item && typeof item === 'object') {
          return item[props.value_key] === currentVal
        }
        if (isObjectRange && rangeKey && item && typeof item === 'object' && typeof currentVal === 'string') {
          return item[rangeKey] === currentVal
        }
        return item === currentVal
      })
      if (foundIdx >= 0) {
        pickerValue = foundIdx
      } else {
        const numVal = Number(currentVal)
        pickerValue = Number.isInteger(numVal) && numVal >= 0 && numVal < range.length ? numVal : 0
      }
    }
  }

  const handleChange = (e: any) => {
    const rawVal = e?.detail?.value
    let finalVal = rawVal
    if (mode === 'selector' && Array.isArray(range) && range.length > 0) {
      const idx = Number(rawVal)
      const picked = range[idx]
      if (props.value_key && picked && typeof picked === 'object') {
        finalVal = picked[props.value_key]
      } else if (props.emit_index) {
        finalVal = idx
      } else {
        finalVal = picked !== undefined ? picked : rawVal
      }
    }
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: finalVal } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, finalVal)
    }
    const act = props.change_action || block.action
    if (act || block.events?.change) {
      onAction?.(act, {
        __event: 'change',
        state: nextState,
        value: finalVal,
        actionPayload: { value: finalVal, [stateKey || 'value']: finalVal }
      })
    }
  }

  const handleColumnChange = (e: any) => {
    if (props.column_change_action || block.events?.column_change) {
      const detail = e?.detail || {}
      onAction?.(props.column_change_action, {
        __event: 'column_change',
        column: detail.column,
        value: detail.value,
        actionPayload: { column: detail.column, value: detail.value }
      })
    }
  }

  const supportsRange = mode === 'selector' || mode === 'multiSelector'

  return (
    <Picker
      id={block.id}
      className="sdui-p sdui-p-picker"
      style={style}
      mode={mode as any}
      range={supportsRange ? range : undefined}
      rangeKey={supportsRange ? rangeKey : undefined}
      value={pickerValue as any}
      start={props.start ? String(props.start) : undefined}
      end={props.end ? String(props.end) : undefined}
      fields={props.fields ? String(props.fields) as any : undefined}
      disabled={Boolean(props.disabled)}
      onChange={handleChange}
      onColumnChange={mode === 'multiSelector' ? handleColumnChange : undefined}
    >
      <View className="sdui-p-picker-trigger">
        {children.map((child, idx) => (
          <React.Fragment key={child.id || `${block.id}_p_${idx}`}>
            {renderBlock(child)}
          </React.Fragment>
        ))}
      </View>
    </Picker>
  )
}

/** 8. button：微信原生 <Button plain>，支持 getPhoneNumber / chooseAvatar / agreePrivacyAuthorization / contact / share 与点击 action */
export const ButtonPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const [pressed, setPressed] = useState(false)
  const props = block.props || {}
  const hasPressStyle = Boolean((block as any).active_tw)
  const rawStyle = computeNodeStyle(block, context, pressed)
  // 始终先置 border: 'none' 清除微信 <Button plain> 原生四边黑框，再叠加显式边框（含单边 border-b-* 等）
  const style: React.CSSProperties = { border: 'none', ...rawStyle }
  const openType = props.open_type ? String(props.open_type) : undefined
  const stateKey = String(props.state_key || '')
  const children = getChildren(block)
  const label = props.text || props.label || props.content

  const handleGetPhoneNumber = (e: any) => {
    const code = e?.detail?.code || ''
    if (!code) return
    if (block.events?.get_phone_number) {
      onAction?.(undefined, { __event: 'get_phone_number', actionPayload: { code } })
      return
    }
    if (block.action || block.events?.tap) {
      onAction?.(block.action, { actionPayload: { code } })
      return
    }
    onAction?.({ type: 'bind_phone', payload: { code } }, { actionPayload: { code } })
  }

  const handleChooseAvatar = (e: any) => {
    const avatarUrl = String(e?.detail?.avatarUrl || '')
    if (!avatarUrl) return
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: avatarUrl } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, avatarUrl)
    }
    if (block.action || block.events?.choose_avatar || block.events?.tap) {
      onAction?.(block.action, {
        __event: block.events?.choose_avatar ? 'choose_avatar' : 'tap',
        state: nextState,
        avatarUrl,
        actionPayload: { avatarUrl, [stateKey || 'avatarUrl']: avatarUrl }
      })
    }
  }

  const handleAgreePrivacyAuthorization = (e: any) => {
    if (typeof resolvePendingPrivacy === 'function') {
      resolvePendingPrivacy(block.id)
    }
    if (block.action || block.events?.agree_privacy || block.events?.tap) {
      onAction?.(block.action, {
        __event: block.events?.agree_privacy ? 'agree_privacy' : 'tap',
        actionPayload: e?.detail || {}
      })
    }
  }

  const handleContact = (e: any) => {
    if (block.events?.contact) {
      onAction?.(undefined, {
        __event: 'contact',
        actionPayload: e?.detail || {}
      })
    }
  }

  const canHandleClick = (!openType || openType === 'share') && Boolean(block.action || block.events?.tap)

  return (
    <Button
      id={block.id}
      className="sdui-p sdui-p-button"
      plain
      style={style}
      openType={openType as any}
      disabled={Boolean(props.disabled)}
      loading={Boolean(props.loading)}
      sessionFrom={props.session_from ? String(props.session_from) : undefined}
      sendMessageTitle={props.send_message_title ? String(props.send_message_title) : undefined}
      sendMessagePath={props.send_message_path ? String(props.send_message_path) : undefined}
      sendMessageImg={props.send_message_img ? String(props.send_message_img) : undefined}
      showMessageCard={props.show_message_card !== undefined ? Boolean(props.show_message_card) : undefined}
      onTouchStart={hasPressStyle ? () => setPressed(true) : undefined}
      onTouchEnd={hasPressStyle ? () => setPressed(false) : undefined}
      onTouchCancel={hasPressStyle ? () => setPressed(false) : undefined}
      onGetPhoneNumber={openType === 'getPhoneNumber' ? handleGetPhoneNumber : undefined}
      onChooseAvatar={openType === 'chooseAvatar' ? handleChooseAvatar : undefined}
      onAgreePrivacyAuthorization={openType === 'agreePrivacyAuthorization' ? handleAgreePrivacyAuthorization : undefined}
      onContact={openType === 'contact' ? handleContact : undefined}
      onClick={canHandleClick ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
    >
      {children.length > 0
        ? children.map((child, idx) => (
            <React.Fragment key={child.id || `${block.id}_b_${idx}`}>
              {renderBlock(child)}
            </React.Fragment>
          ))
        : (label ? <Text>{String(label)}</Text> : null)}
    </Button>
  )
}

/** 9. icon：内置 23+ 纯 CSS 几何/矢量图标，颜色与宽高全由 tw 控制 */
const BUILTIN_ICONS: Record<string, string> = {
  home: '⌂',
  back: '‹',
  search: '⌕',
  'caret-down': '▾',
  'chevron-right': '›',
  play: '▶',
  pause: '❚❚',
  star: '★',
  shield: '⛨',
  upload: '⇪',
  chart: '▮',
  user: '◉',
  heart: '♡',
  'heart-filled': '♥',
  close: '✕',
  check: '✓',
  music: '♪',
  game: '◈',
  sparkle: '✦',
  trend: '↗',
  coin: '◎',
  doc: '▤',
  lock: '⚿',
  disc: '◉'
}

export const IconPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const clickable = Boolean(block.action || block.events?.tap)
  const cosCdnUrl = String(context?.cos_cdn_url || '').trim()
  const iconSrc = props.src ? resolveMediaSrc(props.src, cosCdnUrl) : ''

  if (iconSrc) {
    return (
      <Image
        id={block.id}
        className="sdui-p sdui-p-icon sdui-ico-img"
        style={style}
        src={iconSrc}
        mode="aspectFit"
        onClick={clickable ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
      />
    )
  }

  const name = String(props.name || 'sparkle').toLowerCase()

  // 纯 CSS 锐利几何图标：caret-down / chevron-right / back / close / check / play / pause / search / chart / user
  const cssGeometric = new Set(['caret-down', 'chevron-right', 'back', 'close', 'check', 'play', 'pause', 'search', 'chart', 'user'])
  if (cssGeometric.has(name)) {
    return (
      <View
        id={block.id}
        className={`sdui-p sdui-p-icon sdui-ico-${name}`}
        style={style}
        onClick={clickable ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
      />
    )
  }

  const glyph = BUILTIN_ICONS[name] || '✦'
  const glyphStyle: React.CSSProperties = { ...style }
  if (!glyphStyle.fontSize && typeof glyphStyle.width === 'string') {
    const m = glyphStyle.width.match(/^(\d+(?:\.\d+)?)(rpx|px)$/i)
    if (m) {
      const scaled = Math.round(Number(m[1]) * 0.88)
      if (scaled > 0) glyphStyle.fontSize = `${scaled}${m[2]}`
    }
  }
  return (
    <View
      id={block.id}
      className="sdui-p sdui-p-icon sdui-ico-glyph"
      style={glyphStyle}
      onClick={clickable ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
    >
      <Text className="sdui-ico-char">{glyph}</Text>
    </View>
  )
}

/** 10. modal：基于 RootPortal（支持 canIUse 降级），支持 center / bottom（底部抽屉含安全区） / top 三种定位 */
export const ModalPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const openKey = String(props.visible_key || '')
  const isOpen = openKey ? Boolean(context?.state?.[openKey]) : Boolean(props.open)
  const setOverlayOpen = context?.setOverlayOpen
  const overlayLockId = useMemo(
    () => `${context?.__loop_path ? `${String(context.__loop_path)}_` : ''}${block.id || openKey || 'modal'}`,
    [context?.__loop_path, block.id, openKey]
  )
  const canUseRootPortal = useMemo(() => {
    try {
      return typeof Taro.canIUse === 'function' ? Boolean(Taro.canIUse('root-portal')) : true
    } catch {
      return false
    }
  }, [])

  useEffect(() => {
    if (typeof setOverlayOpen === 'function') {
      setOverlayOpen(isOpen, overlayLockId)
      return () => setOverlayOpen(false, overlayLockId)
    }
    return undefined
  }, [isOpen, setOverlayOpen, overlayLockId])

  if (!isOpen) return null

  const style = computeNodeStyle(block, context, false)
  const children = getChildren(block)
  const maskClosable = props.mask_closable !== false
  const showClose = Boolean(props.show_close)
  const rawPos = String(props.position || 'center').toLowerCase()
  const position: 'center' | 'bottom' | 'top' = rawPos === 'bottom' || rawPos === 'top' ? rawPos : 'center'

  const closeModal = () => {
    const nextState = openKey ? { ...(context?.state || {}), [openKey]: false } : (context?.state || {})
    if (openKey && context?.updateState) {
      context.updateState(openKey, false)
    }
    if (props.close_action || block.events?.close) {
      onAction?.(props.close_action, { __event: 'close', state: nextState })
    }
  }

  const handleMaskClose = () => {
    if (!maskClosable) return
    closeModal()
  }

  const bodyStyle: React.CSSProperties = showClose
    ? { position: 'relative', ...style }
    : { ...style }

  // 底部/顶部抽屉保护安全区，避免 tw="p-*" 或 pb-*/pt-* 覆写 env(safe-area-inset-*)
  if (position === 'bottom') {
    if (bodyStyle.padding !== undefined) {
      const prevPad = String(bodyStyle.padding)
      delete bodyStyle.padding
      bodyStyle.paddingTop = prevPad
      bodyStyle.paddingRight = prevPad
      bodyStyle.paddingLeft = prevPad
      bodyStyle.paddingBottom = prevPad.includes('safe-area-inset-bottom')
        ? prevPad
        : `calc(${prevPad} + env(safe-area-inset-bottom))`
    } else if (bodyStyle.paddingBottom !== undefined) {
      const prevPb = String(bodyStyle.paddingBottom)
      if (!prevPb.includes('safe-area-inset-bottom')) {
        bodyStyle.paddingBottom = `calc(${prevPb} + env(safe-area-inset-bottom))`
      }
    }
  } else if (position === 'top') {
    if (bodyStyle.padding !== undefined) {
      const prevPad = String(bodyStyle.padding)
      delete bodyStyle.padding
      bodyStyle.paddingRight = prevPad
      bodyStyle.paddingBottom = prevPad
      bodyStyle.paddingLeft = prevPad
      bodyStyle.paddingTop = prevPad.includes('safe-area-inset-top')
        ? prevPad
        : `calc(${prevPad} + env(safe-area-inset-top))`
    } else if (bodyStyle.paddingTop !== undefined) {
      const prevPt = String(bodyStyle.paddingTop)
      if (!prevPt.includes('safe-area-inset-top')) {
        bodyStyle.paddingTop = `calc(${prevPt} + env(safe-area-inset-top))`
      }
    }
  }

  const portalThemeClass = typeof context?.themeClass === 'string' ? context.themeClass : ''
  const portalThemeTokenStyle = context?.themeTokenStyle && typeof context.themeTokenStyle === 'object'
    ? (context.themeTokenStyle as React.CSSProperties)
    : undefined

  const modalContent = (
    <View
      id={block.id}
      className={`sdui-p sdui-p-modal-mask is-${position} ${portalThemeClass}`.trim()}
      style={portalThemeTokenStyle}
      catchMove
      onClick={handleMaskClose}
    >
      <View className={`sdui-p-modal-body is-${position}`} style={bodyStyle} onClick={(e) => e.stopPropagation()}>
        {showClose && (
          <View
            className="sdui-p-modal-close"
            style={{
              position: 'absolute',
              top: '20rpx',
              right: '20rpx',
              width: '56rpx',
              height: '56rpx',
              borderRadius: '9999px',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              backgroundColor: 'rgba(0, 0, 0, 0.08)',
              zIndex: 10
            }}
            onClick={(e) => {
              e.stopPropagation()
              closeModal()
            }}
          >
            <Text style={{ fontSize: '28rpx', lineHeight: 1, color: '#86868B' }}>✕</Text>
          </View>
        )}
        {children.map((child, idx) => (
          <React.Fragment key={child.id || `${block.id}_m_${idx}`}>
            {renderBlock(child)}
          </React.Fragment>
        ))}
      </View>
    </View>
  )

  return canUseRootPortal ? <RootPortal>{modalContent}</RootPortal> : modalContent
}

/** 11. chart：轻量高性能 Canvas 图表原语，零硬编码白框，数据与配色全由 JSON 驱动 */
const DEFAULT_CHART_PALETTE = ['#0A84FF', '#30D158', '#FF9F0A', '#FF453A', '#BF5AF2', '#64D2FF', '#FFD60A']

interface ChartSeriesItem {
  name: string
  data: number[]
  color?: string
  type?: 'line' | 'bar'
  y_axis_index?: number
}

function normalizeChartSeries(rawSeries: any, palette: string[]): ChartSeriesItem[] {
  if (!Array.isArray(rawSeries)) return []
  return rawSeries
    .filter((s) => s && typeof s === 'object')
    .map((s, idx) => ({
      name: String(s.name || `系列${idx + 1}`),
      data: Array.isArray(s.data) ? s.data.map((v: any) => (Number.isFinite(Number(v)) ? Number(v) : 0)) : [],
      color: s.color ? String(s.color) : palette[idx % palette.length],
      type: s.type === 'bar' || s.type === 'line' ? s.type : undefined,
      y_axis_index: Number(s.y_axis_index || 0)
    }))
}

/** 计算整洁的坐标轴上限刻度（对齐 1/2/2.5/5/10 步进，杜绝出现 196.9万 这类毛刺刻度） */
function computeNiceAxisMax(rawMax: number, steps = 4): number {
  if (!Number.isFinite(rawMax) || rawMax <= 0) return 10
  const roughStep = rawMax / steps
  const mag = Math.pow(10, Math.floor(Math.log10(roughStep)))
  const norm = roughStep / mag
  let niceNorm = 10
  if (norm <= 1) niceNorm = 1
  else if (norm <= 2) niceNorm = 2
  else if (norm <= 2.5) niceNorm = 2.5
  else if (norm <= 5) niceNorm = 5
  return niceNorm * mag * steps
}

function formatAxisTick(val: number): string {
  const abs = Math.abs(val)
  const trimZero = (n: number, digits = 1): string => {
    const s = n.toFixed(digits)
    return s.replace(/\.0+$/, '')
  }
  if (abs >= 100000000) return `${trimZero(val / 100000000)}亿`
  if (abs >= 10000) return `${trimZero(val / 10000)}万`
  if (abs >= 1000) return `${trimZero(val / 1000)}k`
  return Number.isInteger(val) ? String(val) : trimZero(val)
}

/** 将 #RGB / #RRGGBB 转为微信 Canvas 2D 100% 兼容的 rgba(r,g,b,a) */
function colorWithAlpha(rawColor: string, alpha: number): string {
  const c = String(rawColor || '#0A84FF').trim()
  if (c.startsWith('#')) {
    const hex = c.slice(1)
    if (hex.length === 3) {
      const r = parseInt(hex[0] + hex[0], 16)
      const g = parseInt(hex[1] + hex[1], 16)
      const b = parseInt(hex[2] + hex[2], 16)
      if (!Number.isNaN(r) && !Number.isNaN(g) && !Number.isNaN(b)) {
        return `rgba(${r}, ${g}, ${b}, ${alpha})`
      }
    } else if (hex.length >= 6) {
      const r = parseInt(hex.slice(0, 2), 16)
      const g = parseInt(hex.slice(2, 4), 16)
      const b = parseInt(hex.slice(4, 6), 16)
      if (!Number.isNaN(r) && !Number.isNaN(g) && !Number.isNaN(b)) {
        return `rgba(${r}, ${g}, ${b}, ${alpha})`
      }
    }
  }
  return c
}

/** 将主色向白色混合提亮，用于柱状图顶浅底深竖向渐变 */
function lightenHexColor(rawColor: string, ratio = 0.42): string {
  const c = String(rawColor || '#188df0').trim()
  if (!c.startsWith('#')) return c
  const hex = c.slice(1)
  let r = 24
  let g = 141
  let b = 240
  if (hex.length === 3) {
    r = parseInt(hex[0] + hex[0], 16)
    g = parseInt(hex[1] + hex[1], 16)
    b = parseInt(hex[2] + hex[2], 16)
  } else if (hex.length >= 6) {
    r = parseInt(hex.slice(0, 2), 16)
    g = parseInt(hex.slice(2, 4), 16)
    b = parseInt(hex.slice(4, 6), 16)
  }
  if (Number.isNaN(r) || Number.isNaN(g) || Number.isNaN(b)) return c
  const nr = Math.min(255, Math.round(r + (255 - r) * ratio))
  const ng = Math.min(255, Math.round(g + (255 - g) * ratio))
  const nb = Math.min(255, Math.round(b + (255 - b) * ratio))
  return `rgb(${nr}, ${ng}, ${nb})`
}

/** 格式化图表 Tooltip 数值（保留万/亿可读精度，小整数完整展示） */
function formatTooltipValue(val: number): string {
  if (!Number.isFinite(val)) return '0'
  const abs = Math.abs(val)
  const trim = (n: number, digits = 2): string => n.toFixed(digits).replace(/\.?0+$/, '')
  if (abs >= 100000000) return `${trim(val / 100000000, 2)}亿`
  if (abs >= 10000) return `${trim(val / 10000, 1)}万`
  return Number.isInteger(val) ? String(val) : trim(val, 1)
}

interface ChartGeometryMeta {
  width: number
  height: number
  padLeft: number
  padTop: number
  plotW: number
  plotH: number
  count: number
  isBarLike: boolean
}

/** 将图表高度配置解析为安全 px 数值（兼容数字、"240px"、"200rpx"，杜绝 NaN） */
function resolveChartHeightPx(rawHeight: any, fallbackPx = 180): number {
  if (typeof rawHeight === 'number' && Number.isFinite(rawHeight) && rawHeight > 0) {
    return Math.max(120, Math.min(520, rawHeight))
  }
  if (typeof rawHeight === 'string') {
    const trimmed = rawHeight.trim().toLowerCase()
    const rpxMatch = trimmed.match(/^(\d+(?:\.\d+)?)rpx$/)
    if (rpxMatch) {
      return Math.max(120, Math.min(520, Math.round(Number(rpxMatch[1]) / 2)))
    }
    const pxMatch = trimmed.match(/^(\d+(?:\.\d+)?)px$/)
    if (pxMatch) {
      return Math.max(120, Math.min(520, Math.round(Number(pxMatch[1]))))
    }
    const num = Number(trimmed)
    if (Number.isFinite(num) && num > 0) {
      return Math.max(120, Math.min(520, Math.round(num)))
    }
  }
  return fallbackPx
}

export const ChartPrimitive: React.FC<PrimitiveProps> = ({ block, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const { height: _ignoredHeight, ...restStyle } = style
  const containerStyle: React.CSSProperties = { ...restStyle, overflow: 'hidden' }
  const chartType = String(props.chart_type || 'line')
  const height = resolveChartHeightPx(props.height, 180)
  const heightStyle = resolveCanvasHeightStyle(props.height, height)
  const xAxis: string[] = useMemo(
    () => (Array.isArray(props.x_axis) ? props.x_axis.map((v: any) => String(v ?? '')) : []),
    [props.x_axis]
  )
  const palette: string[] = useMemo(
    () => (Array.isArray(props.palette) && props.palette.length > 0
      ? props.palette.map((c: any) => String(c))
      : DEFAULT_CHART_PALETTE),
    [props.palette]
  )

  const allSeries = useMemo(() => normalizeChartSeries(props.series, palette), [props.series, palette])
  const [hiddenIndices, setHiddenIndices] = useState<Record<number, boolean>>({})
  const [chartImgUrl, setChartImgUrl] = useState<string>('')
  const [activeTipIdx, setActiveTipIdx] = useState<number | null>(null)
  const [chartMeta, setChartMeta] = useState<ChartGeometryMeta | null>(null)
  const chartMetaRef = useRef<ChartGeometryMeta | null>(null)
  const seriesResetSignature = useMemo(
    () => JSON.stringify(allSeries.map((s) => s.name)),
    [allSeries]
  )
  // 切换数据源/系列结构时重置图例隐藏状态与 Tooltip 选中态，避免新数据源被旧索引误隐藏
  useEffect(() => {
    setHiddenIndices({})
    setActiveTipIdx(null)
  }, [seriesResetSignature])
  const activeSeries = useMemo(() => allSeries.filter((_, idx) => !hiddenIndices[idx]), [allSeries, hiddenIndices])
  const hasData = allSeries.some((s) => s.data.length > 0)
  const loopPrefix = context?.__loop_path ? `${String(context.__loop_path)}_` : ''
  const canvasId = useMemo(
    () => `sdui_chart_${`${loopPrefix}${String(block.id || 'c')}`.replace(/[^a-zA-Z0-9_-]/g, '_')}`,
    [block.id, loopPrefix]
  )
  const stageId = `${canvasId}_stage`
  const pageTheme = String(context?.page?.theme || '')
  const chartTitle = props.title ? String(props.title).trim() : ''
  const yAxisName = props.y_axis_name ? String(props.y_axis_name).trim() : ''
  const fillArea = Boolean(props.area)
  const yScale = String(props.y_scale || 'linear').toLowerCase() === 'log' ? 'log' : 'linear'
  const dataSignature = useMemo(
    () => JSON.stringify({
      x: xAxis,
      p: palette,
      t: chartTitle,
      yn: yAxisName,
      a: fillArea,
      ys: yScale,
      s: activeSeries.map((s) => ({ n: s.name, d: s.data, c: s.color, t: s.type, y: s.y_axis_index }))
    }),
    [xAxis, palette, chartTitle, yAxisName, fillArea, yScale, activeSeries]
  )

  useEffect(() => {
    if (!hasData) return
    let cancelled = false

    const drawOnContext = (ctx: CanvasRenderingContext2D, width: number, drawHeight: number) => {
      ctx.clearRect(0, 0, width, drawHeight)
      if (activeSeries.length === 0) return
      const isLight = pageTheme === 'light_clean'
      const gridColor = isLight ? 'rgba(29, 33, 41, 0.10)' : 'rgba(255, 255, 255, 0.14)'
      const labelColor = isLight ? '#4E5969' : 'rgba(255, 255, 255, 0.72)'
      const titleColor = isLight ? '#333333' : '#FFFFFF'

      if (chartTitle) {
        ctx.fillStyle = titleColor
        ctx.font = 'bold 13px sans-serif'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'top'
        ctx.fillText(chartTitle, width / 2, 6)
      }

      if (chartType === 'pie') {
        const values = activeSeries.map((s) => Math.max(0, s.data[0] ?? 0))
        const total = values.reduce((acc, v) => acc + v, 0)
        if (total <= 0) return
        const topOffset = chartTitle ? 24 : 0
        const cx = width / 2
        const cy = topOffset + (drawHeight - topOffset) / 2
        const outerR = Math.min(cx, (drawHeight - topOffset) / 2) - 18
        const innerR = outerR * 0.56
        let startAngle = -Math.PI / 2
        activeSeries.forEach((s, i) => {
          const sweep = (values[i] / total) * Math.PI * 2
          ctx.beginPath()
          ctx.moveTo(cx, cy)
          ctx.arc(cx, cy, outerR, startAngle, startAngle + sweep)
          ctx.closePath()
          ctx.fillStyle = s.color || palette[i % palette.length]
          ctx.fill()
          startAngle += sweep
        })
        ctx.beginPath()
        ctx.arc(cx, cy, innerR, 0, Math.PI * 2)
        ctx.fillStyle = isLight ? '#FFFFFF' : '#1C1C1E'
        ctx.fill()
        ctx.fillStyle = labelColor
        ctx.font = '12px sans-serif'
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.fillText(formatAxisTick(total), cx, cy)
        return
      }

      const padLeft = 52
      const padRight = chartType === 'dual_axis' ? 52 : 16
      const padTop = chartTitle ? (yAxisName ? 46 : 34) : (yAxisName ? 28 : 16)
      const padBottom = 28
      const plotW = Math.max(40, width - padLeft - padRight)
      const plotH = Math.max(40, drawHeight - padTop - padBottom)
      const count = Math.max(xAxis.length, ...activeSeries.map((s) => s.data.length), 1)

      if (yAxisName) {
        ctx.fillStyle = labelColor
        ctx.font = '10px sans-serif'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'top'
        ctx.fillText(yAxisName, padLeft - 12, chartTitle ? 26 : 6)
      }

      let maxLeft = 0
      let maxRight = 0
      if (chartType === 'stacked_bar') {
        for (let i = 0; i < count; i++) {
          const sum = activeSeries.reduce((acc, s) => acc + Math.max(0, s.data[i] ?? 0), 0)
          if (sum > maxLeft) maxLeft = sum
        }
      } else {
        activeSeries.forEach((s) => {
          const sMax = Math.max(0, ...s.data)
          if (chartType === 'dual_axis' && s.y_axis_index === 1) {
            if (sMax > maxRight) maxRight = sMax
          } else if (sMax > maxLeft) {
            maxLeft = sMax
          }
        })
      }
      const isLogScale = yScale === 'log' && chartType !== 'stacked_bar' && chartType !== 'dual_axis'
      let logMinExp = 1
      let logMaxExp = 5
      if (isLogScale) {
        let minPos = Number.POSITIVE_INFINITY
        activeSeries.forEach((s) => {
          s.data.forEach((v) => {
            if (v > 0 && v < minPos) minPos = v
          })
        })
        const rawMaxVal = Math.max(10, maxLeft)
        logMinExp = minPos > 0 && minPos < 10 ? 0 : 1
        logMaxExp = Math.max(logMinExp + 2, Math.ceil(Math.log10(rawMaxVal)))
      }
      const valueToRatio = (rawVal: number, axisMax: number): number => {
        const v = Math.max(0, rawVal)
        if (isLogScale) {
          if (v <= 0) return 0
          const baseMin = Math.pow(10, logMinExp)
          const exp = Math.log10(Math.max(baseMin, v))
          return Math.max(0.03, Math.min(1, (exp - logMinExp) / Math.max(1, logMaxExp - logMinExp)))
        }
        return axisMax > 0 ? Math.max(0, Math.min(1, v / axisMax)) : 0
      }

      const expSpan = Math.max(1, logMaxExp - logMinExp)
      // 对数坐标跨度超过 4 阶时按步长 2 智能抽稀刻度（每 100 倍标一格），防止纵轴挤满 8 行标签
      const logTickStep = isLogScale && expSpan > 4 ? 2 : 1
      const logTicks: number[] = []
      if (isLogScale) {
        for (let e = logMinExp; e <= logMaxExp; e += logTickStep) {
          logTicks.push(e)
        }
        if (logTicks[logTicks.length - 1] !== logMaxExp) {
          logTicks.push(logMaxExp)
        }
      }
      const gridSteps = 4
      maxLeft = computeNiceAxisMax(maxLeft, 4)
      maxRight = computeNiceAxisMax(maxRight, 4)
      ctx.strokeStyle = gridColor
      ctx.lineWidth = 1
      ctx.font = '10px sans-serif'
      ctx.fillStyle = labelColor
      ctx.textBaseline = 'middle'
      if (isLogScale) {
        logTicks.forEach((expVal) => {
          const ratio = (expVal - logMinExp) / expSpan
          const y = padTop + plotH * (1 - ratio)
          ctx.beginPath()
          ctx.moveTo(padLeft, y)
          ctx.lineTo(padLeft + plotW, y)
          ctx.stroke()
          ctx.textAlign = 'right'
          ctx.fillText(formatAxisTick(Math.pow(10, expVal)), padLeft - 6, y)
        })
      } else {
        for (let step = 0; step <= gridSteps; step++) {
          const ratio = step / gridSteps
          const y = padTop + plotH * (1 - ratio)
          ctx.beginPath()
          ctx.moveTo(padLeft, y)
          ctx.lineTo(padLeft + plotW, y)
          ctx.stroke()
          ctx.textAlign = 'right'
          ctx.fillText(formatAxisTick(maxLeft * ratio), padLeft - 6, y)
          if (chartType === 'dual_axis') {
            ctx.textAlign = 'left'
            ctx.fillText(formatAxisTick(maxRight * ratio), padLeft + plotW + 6, y)
          }
        }
      }

      const maxLabels = Math.max(2, Math.floor(plotW / 44))
      const isBarLike = chartType === 'bar' || chartType === 'stacked_bar'
      const nextMeta: ChartGeometryMeta = {
        width,
        height: drawHeight,
        padLeft,
        padTop,
        plotW,
        plotH,
        count,
        isBarLike
      }
      chartMetaRef.current = nextMeta
      if (!cancelled) {
        setChartMeta(nextMeta)
      }
      const labelStep = isBarLike && count <= 8 ? 1 : Math.max(1, Math.ceil(count / maxLabels))
      const labelSlotW = plotW / count
      ctx.textAlign = 'center'
      ctx.textBaseline = 'top'
      for (let i = 0; i < count; i += labelStep) {
        const x = isBarLike
          ? padLeft + (i + 0.5) * labelSlotW
          : (count === 1 ? padLeft + plotW / 2 : padLeft + (i / (count - 1)) * plotW)
        ctx.fillText((xAxis[i] || `${i + 1}`).slice(0, 8), x, padTop + plotH + 8)
      }

      if (chartType === 'stacked_bar') {
        const slotW = plotW / count
        const barW = Math.max(6, Math.min(36, slotW * 0.58))
        for (let i = 0; i < count; i++) {
          let accH = 0
          activeSeries.forEach((s, sIdx) => {
            const h = (Math.max(0, s.data[i] ?? 0) / maxLeft) * plotH
            const x = padLeft + i * slotW + (slotW - barW) / 2
            ctx.fillStyle = s.color || palette[sIdx % palette.length]
            ctx.fillRect(x, padTop + plotH - accH - h, barW, h)
            accH += h
          })
        }
        return
      }

      const barSeries = activeSeries.filter((s) => chartType === 'bar' || (chartType === 'dual_axis' && s.type === 'bar'))
      if (barSeries.length > 0) {
        const slotW = plotW / count
        // 单系列柱宽对齐 ECharts barWidth 60% 视觉饱满度，多系列自动分组防拥挤
        const groupW = barSeries.length === 1
          ? Math.min(60, slotW * 0.62)
          : Math.min(48, slotW * 0.72)
        const singleW = Math.max(4, barSeries.length === 1 ? groupW : groupW / barSeries.length - 2)
        barSeries.forEach((s, bIdx) => {
          const axisMax = chartType === 'dual_axis' && s.y_axis_index === 1 ? maxRight : maxLeft
          const baseColor = s.color || palette[bIdx % palette.length]
          for (let i = 0; i < count; i++) {
            const h = valueToRatio(s.data[i] ?? 0, axisMax) * plotH
            if (h <= 0) continue
            const x = padLeft + i * slotW + (slotW - groupW) / 2 + bIdx * (singleW + 2)
            const yTop = padTop + plotH - h
            const barGrad = ctx.createLinearGradient(0, yTop, 0, padTop + plotH)
            barGrad.addColorStop(0, lightenHexColor(baseColor, 0.38))
            barGrad.addColorStop(0.55, baseColor)
            barGrad.addColorStop(1, baseColor)
            ctx.fillStyle = barGrad
            const r = Math.min(4, singleW / 3, h / 2)
            ctx.beginPath()
            ctx.moveTo(x, padTop + plotH)
            ctx.lineTo(x, yTop + r)
            ctx.quadraticCurveTo(x, yTop, x + r, yTop)
            ctx.lineTo(x + singleW - r, yTop)
            ctx.quadraticCurveTo(x + singleW, yTop, x + singleW, yTop + r)
            ctx.lineTo(x + singleW, padTop + plotH)
            ctx.closePath()
            ctx.fill()
          }
        })
      }

      const lineSeries = activeSeries.filter((s) => chartType === 'line' || (chartType === 'dual_axis' && s.type !== 'bar'))
      lineSeries.forEach((s, lIdx) => {
        const axisMax = chartType === 'dual_axis' && s.y_axis_index === 1 ? maxRight : maxLeft
        const color = s.color || palette[lIdx % palette.length]
        const pts: Array<{ x: number; y: number }> = []
        for (let i = 0; i < count; i++) {
          const x = count === 1 ? padLeft + plotW / 2 : padLeft + (i / (count - 1)) * plotW
          const y = padTop + plotH - valueToRatio(s.data[i] ?? 0, axisMax) * plotH
          pts.push({ x, y })
        }
        if (fillArea && pts.length > 1) {
          ctx.save()
          ctx.beginPath()
          ctx.moveTo(pts[0].x, padTop + plotH)
          pts.forEach((p) => ctx.lineTo(p.x, p.y))
          ctx.lineTo(pts[pts.length - 1].x, padTop + plotH)
          ctx.closePath()
          const grad = ctx.createLinearGradient(0, padTop, 0, padTop + plotH)
          grad.addColorStop(0, colorWithAlpha(color, 0.26))
          grad.addColorStop(1, colorWithAlpha(color, 0.02))
          ctx.fillStyle = grad
          ctx.fill()
          ctx.restore()
        }
        ctx.strokeStyle = color
        ctx.lineWidth = 2
        ctx.beginPath()
        pts.forEach((p, i) => {
          if (i === 0) ctx.moveTo(p.x, p.y)
          else ctx.lineTo(p.x, p.y)
        })
        ctx.stroke()
        pts.forEach((p) => {
          ctx.beginPath()
          ctx.arc(p.x, p.y, 3, 0, Math.PI * 2)
          ctx.fillStyle = isLight ? '#FFFFFF' : '#1C1C1E'
          ctx.fill()
          ctx.lineWidth = 1.8
          ctx.strokeStyle = color
          ctx.stroke()
        })
      })
    }

    let retryTimer: ReturnType<typeof setTimeout> | undefined
    const scheduleDraw = (attempt: number) => {
      if (cancelled) return
      const runQuery = () => {
        if (cancelled) return
        try {
          const query = Taro.createSelectorQuery?.()
          if (!query) return
          query.select(`#${canvasId}`).fields({ node: true, size: true }).exec((res: any) => {
            if (cancelled) return
            try {
              const target = Array.isArray(res) ? res[0] : null
              if (target?.node) {
                const canvas = target.node
                const ctx = canvas.getContext('2d')
                if (!ctx) return
                const winInfo = (Taro as any).getWindowInfo?.()
                const dpr = winInfo?.pixelRatio || Taro.getSystemInfoSync?.()?.pixelRatio || 2
                const w = target.width || 300
                const h = target.height || height
                canvas.width = w * dpr
                canvas.height = h * dpr
                ctx.setTransform?.(1, 0, 0, 1, 0, 0)
                ctx.scale(dpr, dpr)
                drawOnContext(ctx, w, h)
                // 将 Canvas 2D 绘制结果导出为标准图片展示，彻底杜绝微信小程序原生 Canvas 同层错位、弹窗穿透与离屏飘移
                try {
                  if (typeof canvas.toDataURL === 'function') {
                    const dataUrl = String(canvas.toDataURL('image/png') || '')
                    if (dataUrl.startsWith('data:image/') && !cancelled) {
                      setChartImgUrl(dataUrl)
                    }
                  }
                } catch {
                  // 极老基础库不支持 toDataURL 时优雅降级继续显示原生 Canvas
                }
                return
              }
              // 低端机首帧 Canvas 节点尚未就绪时最多退避重试 3 次防白板
              if (attempt < 3) {
                retryTimer = setTimeout(() => scheduleDraw(attempt + 1), 60 * attempt)
              }
            } catch {
              // 忽略 Canvas 上下文创建或绘制异常，防止页面崩溃
            }
          })
        } catch {
          // 忽略非小程序环境异常
        }
      }

      if (attempt === 1 && typeof Taro.nextTick === 'function') {
        Taro.nextTick(runQuery)
      } else {
        retryTimer = setTimeout(runQuery, attempt === 1 ? 30 : 0)
      }
    }

    scheduleDraw(1)

    return () => {
      cancelled = true
      if (retryTimer !== undefined) clearTimeout(retryTimer)
    }
    // 仅由内容签名与画布几何/主题驱动重绘，避免父组件重渲染导致 Canvas 闪烁
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [chartType, canvasId, hasData, height, pageTheme, dataSignature])

  const tooltipMeta = useMemo(() => {
    if (activeTipIdx === null || chartType === 'pie') return null
    const meta = chartMeta || chartMetaRef.current
    if (!meta || activeTipIdx < 0 || activeTipIdx >= meta.count) return null
    const guideX = meta.isBarLike
      ? meta.padLeft + (activeTipIdx + 0.5) * (meta.plotW / meta.count)
      : (meta.count === 1 ? meta.padLeft + meta.plotW / 2 : meta.padLeft + (activeTipIdx / (meta.count - 1)) * meta.plotW)
    const placeRight = guideX < meta.width * 0.55
    return {
      label: xAxis[activeTipIdx] || `${activeTipIdx + 1}`,
      guideX,
      padTop: meta.padTop,
      plotH: meta.plotH,
      width: meta.width,
      placeRight,
      items: activeSeries.map((s) => ({
        name: s.name,
        color: s.color,
        valueText: formatTooltipValue(s.data[activeTipIdx] ?? 0)
      }))
    }
  }, [activeTipIdx, activeSeries, chartMeta, chartType, xAxis])

  const hitIndices = useMemo(() => {
    if (chartType === 'pie' || !chartMeta || chartMeta.count <= 0) return [] as number[]
    return Array.from({ length: chartMeta.count }, (_, idx) => idx)
  }, [chartMeta, chartType])

  const shouldShowLegend = props.show_legend === true || (props.show_legend !== false && allSeries.length > 1)
  const wrapperStyle: React.CSSProperties = {
    display: 'flex',
    flexDirection: 'column',
    width: '100%',
    ...containerStyle
  }

  return (
    <View id={block.id} className="sdui-p sdui-p-chart" style={wrapperStyle}>
      {!hasData ? (
        <Text className="sdui-chart-empty">{String(props.empty_text || '暂无图表数据')}</Text>
      ) : (
        <>
          {shouldShowLegend && allSeries.length > 0 && (
            <View className="sdui-chart-legend" style={{ flexShrink: 0 }}>
              {allSeries.map((s, idx) => (
                <View
                  key={`${s.name}_${idx}`}
                  className={`sdui-chart-legend-item ${hiddenIndices[idx] ? 'is-muted' : ''}`}
                  onClick={() => setHiddenIndices((prev) => ({ ...prev, [idx]: !prev[idx] }))}
                >
                  <View className="sdui-chart-legend-dot" style={{ backgroundColor: s.color }} />
                  <Text className="sdui-chart-legend-label">{s.name}</Text>
                </View>
              ))}
            </View>
          )}
          <View
            id={stageId}
            className="sdui-chart-stage"
            style={{ width: '100%', height: heightStyle }}
          >
            {chartImgUrl ? (
              <Image
                src={chartImgUrl}
                mode="scaleToFill"
                style={{ width: '100%', height: '100%', display: 'block' }}
              />
            ) : null}
            <Canvas
              id={canvasId}
              canvasId={canvasId}
              type="2d"
              style={
                chartImgUrl
                  ? { position: 'fixed', left: '-9999px', top: '-9999px', width: '100%', height: heightStyle, opacity: 0, pointerEvents: 'none' }
                  : { width: '100%', height: '100%', display: 'block' }
              }
            />
            {/* 精准分列透明交互热区：0ms 同步命中任意柱子/折线节点/X轴标签，不依赖平台坐标差异 */}
            {chartMeta && hitIndices.length > 0 ? (
              <View
                style={{
                  position: 'absolute',
                  left: `${chartMeta.padLeft}px`,
                  top: `${chartMeta.padTop}px`,
                  width: `${chartMeta.plotW}px`,
                  height: `${chartMeta.plotH + 24}px`,
                  display: 'flex',
                  flexDirection: 'row',
                  zIndex: 6
                }}
              >
                {hitIndices.map((idx) => (
                  <View
                    key={`hit_${idx}`}
                    id={`${stageId}_col_${idx}`}
                    style={{ flex: 1, height: '100%' }}
                    onClick={(ev) => {
                      ev?.stopPropagation?.()
                      setActiveTipIdx((prev) => (prev === idx ? null : idx))
                    }}
                  />
                ))}
              </View>
            ) : null}
            {tooltipMeta ? (
              <>
                <View
                  className="sdui-chart-guide-line"
                  style={{
                    left: `${tooltipMeta.guideX}px`,
                    top: `${tooltipMeta.padTop}px`,
                    height: `${tooltipMeta.plotH}px`
                  }}
                />
                <View
                  className="sdui-chart-tooltip"
                  style={
                    tooltipMeta.placeRight
                      ? { left: `${Math.min(tooltipMeta.guideX + 10, tooltipMeta.width - 130)}px` }
                      : { right: `${Math.max(8, tooltipMeta.width - tooltipMeta.guideX + 10)}px` }
                  }
                >
                  <Text className="sdui-chart-tooltip-title">{tooltipMeta.label}</Text>
                  {tooltipMeta.items.map((item, i) => (
                    <View key={`${item.name}_${i}`} className="sdui-chart-tooltip-row">
                      <View className="sdui-chart-tooltip-left">
                        <View className="sdui-chart-tooltip-dot" style={{ backgroundColor: item.color }} />
                        <Text className="sdui-chart-tooltip-name">{item.name}</Text>
                      </View>
                      <Text className="sdui-chart-tooltip-val">{item.valueText}</Text>
                    </View>
                  ))}
                </View>
              </>
            ) : null}
          </View>
        </>
      )}
    </View>
  )
}

/** 12. webview：受控 WebView 入口，点击按 action / events.tap 或 url_key 跳转至受控 WebView 页 */
export const WebViewPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const children = getChildren(block)

  const handleOpen = (e: any) => {
    if (block.action || block.events?.tap) {
      e?.stopPropagation?.()
      onAction?.(block.action)
      return
    }
    if (props.url_key) {
      e?.stopPropagation?.()
      onAction?.({
        type: 'open_webview',
        payload: { url_key: props.url_key, title: props.title || '' }
      })
    }
  }

  return (
    <View id={block.id} className="sdui-p sdui-p-webview" style={style} onClick={handleOpen}>
      {children.length > 0
        ? children.map((child, idx) => (
            <React.Fragment key={child.id || `${block.id}_w_${idx}`}>
              {renderBlock(child)}
            </React.Fragment>
          ))
        : <Text>{String(props.title || '打开网页')}</Text>}
    </View>
  )
}

/** 安全解析画布高度（支持 "200rpx" / "200px" / 正数，杜绝 NaNpx） */
export function resolveCanvasHeightStyle(rawHeight: any, fallbackPx = 240): string {
  if (typeof rawHeight === 'number' && Number.isFinite(rawHeight) && rawHeight > 0) {
    return `${rawHeight}px`
  }
  if (typeof rawHeight === 'string') {
    const trimmed = rawHeight.trim()
    if (/^\d+(\.\d+)?(rpx|px|vh|%)$/i.test(trimmed)) return trimmed
    const parsed = Number(trimmed)
    if (Number.isFinite(parsed) && parsed > 0) return `${parsed}px`
  }
  return `${fallbackPx}px`
}

/** 13. canvas_stage：未来 PixiJS / GPU 自绘互动画布预留原语 */
export const CanvasStagePrimitive: React.FC<PrimitiveProps> = ({ block, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const loopPrefix = context?.__loop_path ? `${String(context.__loop_path)}_` : ''
  const canvasId = `sdui_stage_${`${loopPrefix}${String(block.id || 's')}`.replace(/[^a-zA-Z0-9_-]/g, '_')}`
  const heightStyle = resolveCanvasHeightStyle(props.height, 240)

  return (
    <View id={block.id} className="sdui-p sdui-p-canvas-stage" style={style}>
      <Canvas id={canvasId} canvasId={canvasId} type="2d" style={{ width: '100%', height: heightStyle }} />
    </View>
  )
}

/** 14. textarea：微信原生多行输入框，支持 $state[state_key] 双向绑定、自动增高、确认/失焦/聚焦事件 */
export const TextareaPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const stateKey = String(props.state_key || '')
  const boundValue = stateKey && context?.state?.[stateKey] !== undefined
    ? String(context.state[stateKey])
    : (props.value !== undefined ? String(props.value) : '')
  const [localVal, setLocalVal] = useState(boundValue)

  useEffect(() => {
    setLocalVal(boundValue)
  }, [boundValue])

  const handleInput = (e: any) => {
    const val = String(e?.detail?.value ?? '')
    setLocalVal(val)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: val } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, val)
    }
    if (props.change_action || block.events?.change) {
      onAction?.(props.change_action, {
        __event: 'change',
        state: nextState,
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const handleConfirm = (e: any) => {
    const val = String(e?.detail?.value ?? localVal)
    setLocalVal(val)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: val } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, val)
    }
    const act = props.confirm_action || block.action
    if (act || block.events?.confirm) {
      onAction?.(act, {
        __event: 'confirm',
        state: nextState,
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const handleBlur = (e: any) => {
    const val = String(e?.detail?.value ?? localVal)
    setLocalVal(val)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: val } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, val)
    }
    if (props.blur_action || block.events?.blur) {
      onAction?.(props.blur_action, {
        __event: 'blur',
        state: nextState,
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const handleFocus = (e: any) => {
    if (props.focus_action || block.events?.focus) {
      const val = String(e?.detail?.value ?? localVal)
      onAction?.(props.focus_action, {
        __event: 'focus',
        value: val,
        actionPayload: { value: val, [stateKey || 'value']: val }
      })
    }
  }

  const rawMaxLen = Number(props.maxlength)
  const maxlength = rawMaxLen === -1 ? -1 : (Number.isFinite(rawMaxLen) && rawMaxLen > 0 ? Math.floor(rawMaxLen) : 500)

  return (
    <Textarea
      id={block.id}
      className="sdui-p sdui-p-textarea"
      style={style}
      value={localVal}
      placeholder={String(props.placeholder || '')}
      placeholderStyle={props.placeholder_style ? String(props.placeholder_style) : 'color: #999999;'}
      maxlength={maxlength}
      autoHeight={Boolean(props.auto_height)}
      disabled={Boolean(props.disabled)}
      focus={Boolean(props.focus)}
      showConfirmBar={props.show_confirm_bar !== false}
      adjustPosition={props.adjust_position !== false}
      confirmHold={Boolean(props.confirm_hold)}
      confirmType={props.confirm_type ? (String(props.confirm_type) as any) : undefined}
      cursorSpacing={props.cursor_spacing !== undefined ? toFiniteNumber(props.cursor_spacing, 0, 0) : undefined}
      onInput={handleInput}
      onConfirm={handleConfirm}
      onBlur={handleBlur}
      onFocus={handleFocus}
    />
  )
}

/** 15. switch：微信原生开关原语，支持 $state[state_key] 布尔绑定、主题色与变更动作 */
export const SwitchPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const stateKey = String(props.state_key || '')
  const checked = stateKey && context?.state?.[stateKey] !== undefined
    ? Boolean(context.state[stateKey])
    : Boolean(props.checked ?? props.value)

  const handleChange = (e: any) => {
    const nextVal = Boolean(e?.detail?.value)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: nextVal } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, nextVal)
    }
    const act = props.change_action || block.action
    if (act || block.events?.change) {
      onAction?.(act, {
        __event: 'change',
        state: nextState,
        value: nextVal,
        checked: nextVal,
        actionPayload: { value: nextVal, checked: nextVal, [stateKey || 'value']: nextVal }
      })
    }
  }

  return (
    <Switch
      id={block.id}
      className="sdui-p sdui-p-switch"
      style={style}
      checked={checked}
      type={(props.switch_type || 'switch') as any}
      color={props.color ? String(props.color) : '#07c160'}
      disabled={Boolean(props.disabled)}
      onChange={handleChange}
    />
  )
}

/** 16. slider：微信原生滑块原语，支持音频进度拖动（onChange + onChanging）与 $state 同步 */
export const SliderPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const stateKey = String(props.state_key || '')
  const min = toFiniteNumber(props.min, 0)
  const max = toFiniteNumber(props.max, 100)
  const safeMax = max > min ? max : min + 1
  const step = toFiniteNumber(props.step, 1, 0.001)
  const rawValue = stateKey && context?.state?.[stateKey] !== undefined
    ? context.state[stateKey]
    : (props.value ?? min)
  const value = Math.min(safeMax, toFiniteNumber(rawValue, min, min))

  // 拖动期间用本地预览值锁定滑块，避免音频 500ms 播放进度回写导致拖动弹回
  const draggingRef = useRef(false)
  const [dragValue, setDragValue] = useState<number | null>(null)
  const displayValue = draggingRef.current && dragValue !== null ? dragValue : value

  const handleChange = (e: any) => {
    const nextVal = Math.min(safeMax, toFiniteNumber(e?.detail?.value, value, min))
    draggingRef.current = false
    setDragValue(null)
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: nextVal } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, nextVal)
    }
    const act = props.change_action || block.action
    if (act || block.events?.change) {
      onAction?.(act, {
        __event: 'change',
        state: nextState,
        value: nextVal,
        actionPayload: { value: nextVal, position: nextVal, [stateKey || 'value']: nextVal }
      })
    }
  }

  const handleChanging = (e: any) => {
    const nextVal = Math.min(safeMax, toFiniteNumber(e?.detail?.value, value, min))
    draggingRef.current = true
    setDragValue(nextVal)
    if (props.changing_action || block.events?.changing) {
      onAction?.(props.changing_action, {
        __event: 'changing',
        value: nextVal,
        actionPayload: { value: nextVal, position: nextVal, [stateKey || 'value']: nextVal }
      })
    }
  }

  return (
    <Slider
      id={block.id}
      className="sdui-p sdui-p-slider"
      style={style}
      min={min}
      max={safeMax}
      step={step}
      value={displayValue}
      disabled={Boolean(props.disabled)}
      activeColor={props.active_color ? String(props.active_color) : undefined}
      backgroundColor={props.background_color ? String(props.background_color) : undefined}
      blockSize={props.block_size !== undefined ? toFiniteNumber(props.block_size, 28, 12) : undefined}
      blockColor={props.block_color ? String(props.block_color) : undefined}
      showValue={Boolean(props.show_value)}
      onChange={handleChange}
      onChanging={handleChanging}
    />
  )
}

/** 17. swiper：微信原生轮播容器，支持静态 children 与 items + template 数据驱动轮播 */
export const SwiperPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const stateKey = String(props.state_key || '')
  const children = getChildren(block)
  const rawItems = props.items
  const resolvedItems = Array.isArray(rawItems)
    ? rawItems
    : (typeof rawItems === 'string' ? resolveBindingValue(rawItems, context) : [])
  const list = Array.isArray(resolvedItems) ? capRepeatItems(resolvedItems) : []
  const template: BlockItem | undefined = block.template
  const itemCount = list.length > 0 && template && template.type ? list.length : children.length

  const isControlledCurrent = Boolean(
    (stateKey && context?.state?.[stateKey] !== undefined) || props.current !== undefined
  )
  const rawCurrent = stateKey && context?.state?.[stateKey] !== undefined
    ? toFiniteNumber(context.state[stateKey], 0, 0)
    : toFiniteNumber(props.current, 0, 0)
  const clampedCurrent = itemCount > 0 ? Math.max(0, Math.min(itemCount - 1, Math.floor(rawCurrent))) : 0
  const lastCurrentRef = useRef<number>(clampedCurrent)
  lastCurrentRef.current = clampedCurrent

  const handleChange = (e: any) => {
    const rawNext = toFiniteNumber(e?.detail?.current, 0, 0)
    const nextCurrent = itemCount > 0 ? Math.max(0, Math.min(itemCount - 1, Math.floor(rawNext))) : 0
    // 防止 autoplay 并发触发重复状态回写导致轮播抖动
    if (Boolean(props.autoplay) && e?.detail?.source === 'autoplay' && nextCurrent === lastCurrentRef.current) {
      return
    }
    lastCurrentRef.current = nextCurrent
    const nextState = stateKey ? { ...(context?.state || {}), [stateKey]: nextCurrent } : (context?.state || {})
    if (stateKey && context?.updateState) {
      context.updateState(stateKey, nextCurrent)
    }
    const act = props.change_action || block.action
    if (act || block.events?.change) {
      onAction?.(act, {
        __event: 'change',
        state: nextState,
        current: nextCurrent,
        value: nextCurrent,
        actionPayload: { current: nextCurrent, value: nextCurrent, [stateKey || 'current']: nextCurrent }
      })
    }
  }

  const parentLoopPath = context?.__loop_path ? `${String(context.__loop_path)}_` : ''
  const autoplay = Boolean(props.autoplay)

  return (
    <Swiper
      id={block.id}
      className="sdui-p sdui-p-swiper"
      style={style}
      indicatorDots={Boolean(props.indicator_dots)}
      indicatorColor={props.indicator_color ? String(props.indicator_color) : undefined}
      indicatorActiveColor={props.indicator_active_color ? String(props.indicator_active_color) : undefined}
      autoplay={autoplay}
      current={autoplay && !isControlledCurrent ? undefined : clampedCurrent}
      interval={toFiniteNumber(props.interval, 5000, 100)}
      duration={toFiniteNumber(props.duration, 500, 0)}
      circular={Boolean(props.circular)}
      vertical={Boolean(props.vertical)}
      previousMargin={props.previous_margin ? String(props.previous_margin) : undefined}
      nextMargin={props.next_margin ? String(props.next_margin) : undefined}
      displayMultipleItems={Math.floor(toFiniteNumber(props.display_multiple_items, 1, 1))}
      onChange={handleChange}
    >
      {list.length > 0 && template && template.type
        ? list.map((itemData, idx) => {
            const loopPath = `${parentLoopPath}${block.id || 'swiper'}_${idx}`
            const cloned: BlockItem = { ...template, id: loopPath }
            return (
              <SwiperItem key={loopPath} className="sdui-p-swiper-item">
                {renderBlock(cloned, {
                  __loop_path: loopPath,
                  item: itemData,
                  $item: itemData,
                  index: idx,
                  $index: idx,
                  rank: idx + 1,
                  $rank: idx + 1
                })}
              </SwiperItem>
            )
          })
        : children.map((child, idx) => (
            <SwiperItem key={child.id || `${block.id}_sw_${idx}`} className="sdui-p-swiper-item">
              {renderBlock(child)}
            </SwiperItem>
          ))}
    </Swiper>
  )
}

/** 18. video：微信原生 Video 播放器，支持 COS/CDN 地址拼接、海报封面与完整播放生命周期事件 */
export const VideoPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const cosCdnUrl = String(context?.cos_cdn_url || '').trim()
  const src = useMemo(() => resolveMediaSrc(props.src || props.url, cosCdnUrl), [props.src, props.url, cosCdnUrl])
  const poster = useMemo(() => resolveMediaSrc(props.poster || props.cover_url, cosCdnUrl), [props.poster, props.cover_url, cosCdnUrl])

  if (!src) return null

  return (
    <Video
      id={block.id}
      className="sdui-p sdui-p-video"
      style={style}
      src={src}
      poster={poster || undefined}
      controls={props.controls !== false}
      autoplay={Boolean(props.autoplay)}
      loop={Boolean(props.loop)}
      muted={Boolean(props.muted)}
      initialTime={toFiniteNumber(props.initial_time, 0, 0)}
      objectFit={(props.object_fit || 'contain') as any}
      showFullscreenBtn={props.show_fullscreen_btn !== false}
      showPlayBtn={props.show_play_btn !== false}
      showCenterPlayBtn={props.show_center_play_btn !== false}
      enableProgressGesture={props.enable_progress_gesture !== false}
      danmuBtn={Boolean(props.danmu_btn)}
      enableDanmu={Boolean(props.enable_danmu)}
      onPlay={block.events?.play ? () => onAction?.(undefined, { __event: 'play' }) : undefined}
      onPause={block.events?.pause ? () => onAction?.(undefined, { __event: 'pause' }) : undefined}
      onEnded={block.events?.ended ? () => onAction?.(undefined, { __event: 'ended' }) : undefined}
      onTimeUpdate={block.events?.time_update ? (e: any) => onAction?.(undefined, { __event: 'time_update', actionPayload: e?.detail || {} }) : undefined}
      onError={block.events?.error ? (e: any) => onAction?.(undefined, { __event: 'error', actionPayload: e?.detail || {} }) : undefined}
    />
  )
}
