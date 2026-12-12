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
  RootPortal,
  RichText,
  Progress
} from '@tarojs/components'
import Taro from '@tarojs/taro'
import { BlockItem, BlockAction } from '../../types/sdui'
import { capRepeatItems, resolveBindingValue, resolveBooleanFlag, resolveRepeatMaxItems } from '../../utils/action'
import {
  DEFAULT_LOAD_MORE_THRESHOLD,
  DEFAULT_VIRTUAL_ITEM_HEIGHT_RPX,
  DEFAULT_VIRTUAL_OVERSCAN,
  buildHeightPrefix,
  buildItemHeights,
  computeAnchoredScrollTop,
  computeVariableWindow,
  findIndexByOffset,
  parseLengthToPx,
  resolveVirtualMaxItems,
  shouldTriggerVirtualLoadMore,
  VirtualHeightSpec
} from '../../utils/virtualList'
import { evaluateCondition } from '../../utils/condition'
import { resolveRemoteUrl } from '../../config/env'
import { resolveNodeStyle } from './twEngine'
import { resolvePendingPrivacy } from './PrivacyGuardModal'
import { parseMarkdown } from '../../utils/markdown'
import { computeMasonryLayout, normalizeColumnCount } from '../../utils/masonry'
import {
  DEFAULT_DOUBLE_TAP_INTERVAL_MS,
  DEFAULT_DOUBLE_TAP_MAX_DISTANCE_PX,
  DEFAULT_SWIPE_MAX_DURATION_MS,
  DEFAULT_SWIPE_MAX_VERTICAL_RATIO,
  DEFAULT_SWIPE_MIN_DISTANCE_PX,
  createDoubleTapTracker,
  detectSwipe
} from '../../utils/gesture'
import { clampDateRange, resolveDateRangeLimits } from '../../utils/dateRange'
import { computeLongPressDragState, moveItem } from '../../utils/sortable'
import { FormFieldRule, getFormValue, normalizeFieldRules, validateFormFields } from '../../utils/formRules'
import { getStatePath, setStatePath, setStatePaths, splitStatePath } from '../../utils/statePath'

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

/** 解析列表型绑定：数组直接使用，字符串按 $data/$state 等作用域求值，其余回退空数组 */
function resolveListBinding(raw: any, context?: Record<string, any>): any[] {
  const resolved = Array.isArray(raw) ? raw : (typeof raw === 'string' ? resolveBindingValue(raw, context) : [])
  return Array.isArray(resolved) ? resolved : []
}

/** 读取 $state 点号路径，并兼容历史扁平键 */
function readBoundState(context: Record<string, any> | undefined, key: string): any {
  if (!key) return undefined
  const value = getStatePath(context?.state, key)
  if (value !== undefined) return value
  return context?.state && Object.prototype.hasOwnProperty.call(context.state, key) ? context.state[key] : undefined
}

/**
 * 写入单个状态路径，返回最新状态快照。
 * 不回写 context.state：上下文是渲染期只读快照，状态一律经 updateState/updateStatePath
 * 提交给页面容器，避免在事件期原地篡改共享对象造成状态污染。
 */
function writeBoundState(context: Record<string, any> | undefined, key: string, value: any): Record<string, any> {
  const segments = splitStatePath(key)
  if (segments.length === 0) return context?.state || {}
  const nextState = setStatePath(context?.state || {}, key, value)
  if (segments.length > 1 && typeof context?.updateStatePath === 'function') {
    context.updateStatePath(key, value)
  } else if (typeof context?.updateState === 'function') {
    if (segments.length > 1) {
      context.updateState(segments[0], nextState[segments[0]])
    } else {
      context.updateState(key, value)
    }
  }
  return nextState
}

/** 批量写入多个状态路径，只复制一次状态树 */
function writeBoundStates(
  context: Record<string, any> | undefined,
  updates: Record<string, any>
): Record<string, any> {
  const nextState = setStatePaths(context?.state || {}, updates)
  Object.entries(updates || {}).forEach(([key, value]) => {
    const segments = splitStatePath(key)
    if (segments.length === 0) return
    if (segments.length > 1 && typeof context?.updateStatePath === 'function') {
      context.updateStatePath(key, value)
    } else if (typeof context?.updateState === 'function') {
      if (segments.length > 1) context.updateState(segments[0], nextState[segments[0]])
      else context.updateState(key, value)
    }
  })
  return nextState
}

/** 输入类控件统一写状态：change 阶段触发字段校验，blur 阶段触发失焦校验 */
function commitFieldState(
  context: Record<string, any> | undefined,
  stateKey: string,
  value: any,
  phase: 'change' | 'blur'
): Record<string, any> {
  const nextState = stateKey ? writeBoundState(context, stateKey, value) : (context?.state || {})
  const form = context?.__form
  if (stateKey && form) {
    if (phase === 'change') form.onFieldChange?.(stateKey, value, nextState)
    else form.onFieldBlur?.(stateKey)
  }
  return nextState
}

/** 解析间距：显式 0 / "0" / "0rpx" / "0px" 必须返回 0，不能回落到默认间距 */
function parseGapPx(raw: unknown, viewport: { width: number; height: number }, fallbackPx = 0): number {
  if (raw === 0 || raw === '0' || raw === '0rpx' || raw === '0px') return 0
  if (raw === undefined || raw === null || raw === '') return fallbackPx
  return parseLengthToPx(raw, viewport.width, viewport.height, fallbackPx)
}

/** 提取触摸点坐标（兼容 touches / changedTouches） */
function getTouchPoint(e: any): { x: number; y: number } | null {
  const touch = e?.touches?.[0] || e?.changedTouches?.[0]
  if (!touch) return null
  const x = Number(touch.clientX ?? touch.pageX ?? touch.x)
  const y = Number(touch.clientY ?? touch.pageY ?? touch.y)
  return Number.isFinite(x) && Number.isFinite(y) ? { x, y } : null
}

/** 手势事件名清单：由协议 events 声明后才会绑定触摸监听 */
const GESTURE_SWIPE_EVENTS = ['swipe_left', 'swipe_right', 'swipe_up', 'swipe_down'] as const

/**
 * 手势事件桥接
 * 把 touchstart/touchend 采样归一为 swipe_* 与 double_tap 事件，
 * 手势命中时吞掉随后的 tap，避免「滑一下同时触发点击」。
 */
function useGestureEvents(
  block: BlockItem,
  onAction?: PrimitiveProps['onAction']
): {
  onTouchStart?: (e: any) => void
  onTouchEnd?: (e: any) => void
  onTouchCancel?: (e: any) => void
  consumeSuppressedTap?: () => boolean
} | null {
  const props = block.props || {}
  const events = block.events || {}
  const config = props.gesture && typeof props.gesture === 'object' ? props.gesture : {}
  const swipeCfg = config.swipe && typeof config.swipe === 'object' ? config.swipe : {}
  const doubleCfg = config.double_tap && typeof config.double_tap === 'object' ? config.double_tap : {}
  const hasSwipe = GESTURE_SWIPE_EVENTS.some((name) => {
    const value = events[name]
    return Array.isArray(value) ? value.length > 0 : Boolean(value)
  })
  const hasDouble = Boolean(events.double_tap)
  const trackerRef = useRef(
    hasDouble
      ? createDoubleTapTracker({
          intervalMs: toFiniteNumber(doubleCfg.interval_ms, DEFAULT_DOUBLE_TAP_INTERVAL_MS, 0),
          maxDistancePx: toFiniteNumber(doubleCfg.max_distance, DEFAULT_DOUBLE_TAP_MAX_DISTANCE_PX, 0)
        })
      : null
  )
  const startRef = useRef<{ x: number; y: number; at: number } | null>(null)
  const suppressRef = useRef(false)

  if (!hasSwipe && !hasDouble) return null

  const onTouchStart = (e: any) => {
    const point = getTouchPoint(e)
    if (!point) return
    startRef.current = { ...point, at: Date.now() }
    suppressRef.current = false
  }

  const onTouchEnd = (e: any) => {
    const start = startRef.current
    startRef.current = null
    if (!start) return
    const point = getTouchPoint(e)
    if (!point) return
    const durationMs = Math.max(0, Date.now() - start.at)

    // 1. 滑动优先：命中协议声明的方向事件才吞掉点击
    if (hasSwipe) {
      const direction = detectSwipe(
        { startX: start.x, startY: start.y, endX: point.x, endY: point.y, durationMs },
        {
          minDistancePx: toFiniteNumber(swipeCfg.min_distance, DEFAULT_SWIPE_MIN_DISTANCE_PX, 1),
          maxDurationMs: toFiniteNumber(swipeCfg.max_duration, DEFAULT_SWIPE_MAX_DURATION_MS, 1),
          maxVerticalRatio: toFiniteNumber(swipeCfg.vertical_ratio, DEFAULT_SWIPE_MAX_VERTICAL_RATIO, 0),
          allowVertical: Boolean(swipeCfg.vertical)
        }
      )
      const eventName = direction ? `swipe_${direction}` : ''
      if (eventName && events[eventName]) {
        suppressRef.current = true
        onAction?.(undefined, { __event: eventName })
        return
      }
    }

    // 2. 双击：第二次轻触落在时间与位置窗口内即命中
    if (hasDouble) {
      const maxMove = toFiniteNumber(doubleCfg.max_distance, DEFAULT_DOUBLE_TAP_MAX_DISTANCE_PX, 0)
      const moved = Math.max(Math.abs(point.x - start.x), Math.abs(point.y - start.y))
      if (moved <= maxMove && trackerRef.current?.tap(Date.now(), point.x, point.y)) {
        suppressRef.current = true
        onAction?.(undefined, { __event: 'double_tap' })
      }
    }
  }

  const consumeSuppressedTap = () => {
    if (!suppressRef.current) return false
    suppressRef.current = false
    return true
  }

  return {
    onTouchStart,
    onTouchEnd,
    onTouchCancel: () => {
      startRef.current = null
    },
    consumeSuppressedTap
  }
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
  // 手势事件（滑动 / 双击）由协议 events 声明后启用，命中手势时吞掉随后的点击
  const gesture = useGestureEvents(block, onAction)

  return (
    <View
      id={block.id}
      className="sdui-p sdui-p-view"
      style={style}
      hoverClass={props.hover_class ? String(props.hover_class) : undefined}
      onTouchStart={(e) => {
        if (hasPressStyle) setPressed(true)
        gesture?.onTouchStart?.(e)
      }}
      onTouchMove={(e) => {
        // touchmove 仅用于按键态复位判定，手势采样在 touchend 完成
        if (!hasPressStyle) return
        void e
      }}
      onTouchEnd={(e) => {
        if (hasPressStyle) setPressed(false)
        gesture?.onTouchEnd?.(e)
      }}
      onTouchCancel={(e) => {
        if (hasPressStyle) setPressed(false)
        gesture?.onTouchCancel?.(e)
      }}
      onClick={clickable ? (e) => {
        e.stopPropagation()
        if (gesture?.consumeSuppressedTap?.()) return
        onAction?.(block.action)
      } : undefined}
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
  const gesture = useGestureEvents(block, onAction)

  return (
    <Text
      id={block.id}
      className="sdui-p sdui-p-text"
      style={style}
      userSelect={Boolean(props.user_select ?? props.selectable)}
      onTouchStart={gesture?.onTouchStart}
      onTouchEnd={gesture?.onTouchEnd}
      onTouchCancel={gesture?.onTouchCancel}
      onClick={clickable ? (e) => {
        e.stopPropagation()
        if (gesture?.consumeSuppressedTap?.()) return
        onAction?.(block.action)
      } : undefined}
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
  const gesture = useGestureEvents(block, onAction)

  const handleImageClick = (e: any) => {
    if (gesture?.consumeSuppressedTap?.()) return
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
        onTouchStart={gesture?.onTouchStart}
        onTouchEnd={gesture?.onTouchEnd}
        onTouchCancel={gesture?.onTouchCancel}
        onClick={clickable ? (e) => {
          e.stopPropagation()
          if (gesture?.consumeSuppressedTap?.()) return
          onAction?.(block.action)
        } : undefined}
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
      onTouchStart={gesture?.onTouchStart}
      onTouchEnd={gesture?.onTouchEnd}
      onTouchCancel={gesture?.onTouchCancel}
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
  // 行高规格：完全由协议声明，支持「同模板多行型」（by_field）与「按下标指定」（by_index）。
  // 未配置 item_heights 时退化为单一默认行高，行为与旧版定高虚拟列表完全一致。
  const rawHeightSpec: any = (props as any).item_heights
  const heightSpec = useMemo<VirtualHeightSpec>(() => {
    if (!rawHeightSpec || typeof rawHeightSpec !== 'object' || Array.isArray(rawHeightSpec)) {
      return { defaultPx: itemHeightPx }
    }
    const toPx = (raw: unknown, fb: number) => parseLengthToPx(raw, viewport.width, viewport.height, fb)
    const defaultPx = toPx(rawHeightSpec.default ?? props.item_height, itemHeightPx)
    const byIndex = Array.isArray(rawHeightSpec.by_index)
      ? rawHeightSpec.by_index.map((v: unknown) => (v === null || v === undefined ? defaultPx : toPx(v, defaultPx)))
      : undefined
    let byField: VirtualHeightSpec['byField']
    const rawField = rawHeightSpec.by_field
    if (rawField && typeof rawField === 'object' && typeof rawField.field === 'string' && rawField.field) {
      const map: Record<string, number> = {}
      if (rawField.map && typeof rawField.map === 'object') {
        Object.keys(rawField.map).forEach((key) => {
          map[key] = toPx(rawField.map[key], defaultPx)
        })
      }
      byField = { field: rawField.field, map, fallbackPx: toPx(rawField.default, defaultPx) }
    }
    return { defaultPx, byIndex, byField }
  }, [rawHeightSpec, props.item_height, itemHeightPx, viewport.width, viewport.height])
  // 行高前缀和：只在列表或规格变化时重算，滚动期仅做二分查找（1 万条下 O(log n)）
  const heights = useMemo(() => buildItemHeights(list, heightSpec), [list, heightSpec])
  const heightPrefix = useMemo(() => buildHeightPrefix(heights), [heights])
  const loadMoreThreshold = toFiniteNumber(props.load_more_threshold, DEFAULT_LOAD_MORE_THRESHOLD, 1)
  const hasMore = resolveBooleanFlag(props.has_more)
  const loadMoreAction = (block.events?.load_more as any) || props.load_more_action
  const hasLoadMoreAction = Boolean(loadMoreAction)

  const listTopRef = useRef<number>(0)
  const listTopMeasuredRef = useRef<boolean>(false)
  const relScrollTopRef = useRef<number>(0)
  const prevLenRef = useRef<number>(list.length)
  // 上一帧的行高前缀和：列表变化时用它反解锚点下标，变高列表才能钉住当前位置
  const prevPrefixRef = useRef<number[]>(heightPrefix)
  const lastLoadMoreCountRef = useRef<number>(-1)
  const [containerScrollTop, setContainerScrollTop] = useState<number | undefined>(undefined)
  const [windowState, setWindowState] = useState(() =>
    computeVariableWindow({
      prefix: heightPrefix,
      scrollTop: 0,
      viewportHeight: viewportHeightPx,
      overscan
    })
  )

  // 仅当切片下标或占位高度实际变化时才触发 React 更新，避免逐像素滚动重绘
  const syncWindow = useCallback((nextRelScrollTop: number) => {
    relScrollTopRef.current = Math.max(0, nextRelScrollTop)
    const next = computeVariableWindow({
      prefix: heightPrefix,
      scrollTop: relScrollTopRef.current,
      viewportHeight: viewportHeightPx,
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
  }, [heightPrefix, viewportHeightPx, overscan])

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
        syncWindow(Math.max(0, currentPageScroll - absTop))
      }).exec()
    } catch {
      // 忽略非小程序或测量不可用环境异常
    }
  }, [hasExplicitHeight, block.id, context, list.length, syncWindow])

  // 数据长度变化处理：默认切榜/切日期变短时自动回顶；
  // keep_position="anchor" 时改为钉住当前锚点行，头部插入或行高变化都不跳动。
  const keepPosition = String((props as any).keep_position || 'reset')
  useEffect(() => {
    const prevLen = prevLenRef.current
    const prevPrefix = prevPrefixRef.current
    prevLenRef.current = list.length
    prevPrefixRef.current = heightPrefix
    if (list.length !== lastLoadMoreCountRef.current) {
      lastLoadMoreCountRef.current = -1
    }
    if (list.length < prevLen && keepPosition !== 'anchor') {
      relScrollTopRef.current = 0
      listTopMeasuredRef.current = false
      if (hasExplicitHeight) {
        setContainerScrollTop(0)
        setTimeout(() => setContainerScrollTop(undefined), 0)
      }
      syncWindow(0)
      if (!hasExplicitHeight) measureListTop()
      return
    }
    // 锚点换算：先用旧前缀和反解出「当前视口顶部那一行 + 行内偏移」，再用新前缀和换回滚动距离
    let nextScrollTop = relScrollTopRef.current
    if (keepPosition === 'anchor' && prevPrefix.length > 1) {
      const anchorIndex = findIndexByOffset(prevPrefix, relScrollTopRef.current)
      const anchorOffset = relScrollTopRef.current - (prevPrefix[anchorIndex] || 0)
      nextScrollTop = computeAnchoredScrollTop(heightPrefix, anchorIndex, anchorOffset)
      if (hasExplicitHeight && nextScrollTop !== relScrollTopRef.current) {
        setContainerScrollTop(nextScrollTop)
        setTimeout(() => setContainerScrollTop(undefined), 0)
      }
    }
    syncWindow(nextScrollTop)
    if (!hasExplicitHeight && !listTopMeasuredRef.current && list.length > 0) {
      measureListTop()
    }
  }, [list.length, heightPrefix, keepPosition, hasExplicitHeight, syncWindow, measureListTop])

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
      syncWindow(relTop)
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
          __dep_source: template,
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

  const showFooter = hasLoadMoreAction && resolveBooleanFlag(props.show_footer, true)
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
          syncWindow(Number.isFinite(top) ? top : 0)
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

  // 分页请求状态：进行中标记用 ref 做同步闸门（state 要等下一次渲染才生效，同一帧内连点会漏拦），
  // 列表引用变化即视为本次回写完成；长度没涨说明服务端已无新数据，直接提示「没有更多了」。
  const [loadMorePending, setLoadMorePending] = useState(false)
  const [loadMoreEmpty, setLoadMoreEmpty] = useState(false)
  const loadMorePendingRef = useRef(false)
  const loadMoreBaseCountRef = useRef(-1)
  const finishLoadMore = useCallback(() => {
    loadMorePendingRef.current = false
    setLoadMorePending(false)
  }, [])
  useEffect(() => {
    if (loadMoreBaseCountRef.current < 0) return
    const grew = list.length > loadMoreBaseCountRef.current
    loadMoreBaseCountRef.current = -1
    setLoadMoreEmpty(!grew)
    finishLoadMore()
  }, [list, finishLoadMore])
  useEffect(() => {
    if (!loadMorePending) return
    // 兜底：请求被丢弃或异常返回时自动解锁，避免按钮永久卡在加载中
    const timer = setTimeout(finishLoadMore, 8000)
    return () => clearTimeout(timer)
  }, [loadMorePending, finishLoadMore])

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
          __dep_source: template,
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

  // 非虚拟列表的分页能力：由协议声明 has_more 与 load_more 事件，
  // 点击尾部按钮派发下一页请求（request 动作配合 append 合并），避免一次性拉全量撑爆 setData。
  const hasMore = resolveBooleanFlag(props.has_more)
  const loadMoreAction = (block.events?.load_more as any) || props.load_more_action
  const totalCount = Array.isArray(resolvedItems) ? resolvedItems.length : 0
  // 数据已超过单页渲染上限时，继续翻页也看不到新条目，直接停掉分页并如实说明
  const renderCapReached = totalCount > list.length
  const showPager = Boolean(loadMoreAction) && resolveBooleanFlag(props.show_footer, true)
  // 已无更多：协议声明 has_more=false，或上一次翻页没有拿到新数据
  const exhausted = !hasMore || loadMoreEmpty
  const canLoadMore = !exhausted && !renderCapReached && !loadMorePending
  const handleLoadMoreTap = () => {
    if (!canLoadMore || loadMorePendingRef.current) return
    loadMorePendingRef.current = true
    loadMoreBaseCountRef.current = list.length
    setLoadMoreEmpty(false)
    setLoadMorePending(true)
    onAction?.(loadMoreAction, { __event: 'load_more' })
  }
  const pagerText = renderCapReached
    ? `已展示前 ${list.length} 条（共 ${totalCount} 条）`
    : exhausted
      ? String(props.end_text || `已展示全部 ${list.length} 条`)
      : loadMorePending
        ? String(props.loading_text || '正在加载更多...')
        : String(props.load_more_text || '加载更多')
  const pagerNode = showPager ? (
    <View
      id={`${block.id || 'for'}_pager`}
      style={{ paddingTop: '12px', paddingBottom: '16px', textAlign: 'center' }}
      onClick={canLoadMore ? handleLoadMoreTap : undefined}
    >
      <Text style={{ fontSize: '12px', color: canLoadMore ? 'var(--sdui-accent, #ff2d55)' : 'var(--sdui-text-muted, #8e8e93)' }}>
        {pagerText}
      </Text>
    </View>
  ) : null

  if (props.fragment === true) {
    // 无包裹输出同样保留分页脚，否则协议声明了 load_more 却永远没有可点击的入口
    return (
      <>
        {renderedItems}
        {pagerNode}
      </>
    )
  }

  return (
    <View id={block.id} className="sdui-p sdui-p-for" style={style}>
      {renderedItems}
      {pagerNode}
    </View>
  )
}

/** 6. input：微信原生输入框，绑定 $state[state_key]、placeholder、confirm_action/action */
export const InputPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const stateKey = String(props.state_key || '')
  const boundState = stateKey ? readBoundState(context, stateKey) : undefined
  const boundValue = boundState !== undefined
    ? String(boundState)
    : (props.value !== undefined ? String(props.value) : '')
  const [localVal, setLocalVal] = useState(boundValue)

  useEffect(() => {
    setLocalVal(boundValue)
  }, [boundValue])

  const handleInput = (e: any) => {
    const val = String(e?.detail?.value ?? '')
    setLocalVal(val)
    const nextState = commitFieldState(context, stateKey, val, 'change')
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
    const nextState = commitFieldState(context, stateKey, val, 'change')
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
    const nextState = commitFieldState(context, stateKey, val, 'blur')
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
  const boundPickerState = stateKey ? readBoundState(context, stateKey) : undefined
  const currentVal = boundPickerState !== undefined
    ? boundPickerState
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
    const nextState = commitFieldState(context, stateKey, finalVal, 'change')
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

/**
 * Canvas 2D 单边最大物理像素。
 * 微信官方约束：Canvas 2D 必须显式设置宽高，且最大 1365×1365，超出在部分安卓机型会直接崩溃。
 */
const CANVAS_MAX_PX = 1365

/**
 * 把已绘制完成的 Canvas 2D 导出为可交给 <Image> 展示的地址。
 * 优先落地临时文件：桥接层只需下发几十字节的路径，而不是上百 KB 的 base64 位图；
 * 低版本基础库或临时文件导出失败时回退到 toDataURL，保证图表始终可见。
 */
function exportChartBitmap(
  canvas: any,
  preferFile: boolean,
  onReady: (src: string) => void
): void {
  const readDataUrl = () => {
    try {
      if (typeof canvas?.toDataURL !== 'function') return
      const dataUrl = String(canvas.toDataURL('image/png') || '')
      if (dataUrl.startsWith('data:image/')) onReady(dataUrl)
    } catch {
      // 极老基础库既不能导出临时文件也不支持 toDataURL：保留原生 Canvas 展示
    }
  }

  try {
    const capture = (Taro as any).canvasToTempFilePath
    if (!preferFile || typeof capture !== 'function' || !canvas) {
      readDataUrl()
      return
    }
    capture({
      canvas,
      x: 0,
      y: 0,
      width: canvas.width,
      height: canvas.height,
      destWidth: canvas.width,
      destHeight: canvas.height,
      fileType: 'png',
      success: (res: any) => {
        const path = String(res?.tempFilePath || '')
        if (path) onReady(path)
        else readDataUrl()
      },
      fail: readDataUrl
    })
  } catch {
    readDataUrl()
  }
}

/** 图表位图缓存上限：只缓存临时文件路径，避免 base64 长字符串常驻逻辑层内存 */
const CHART_BITMAP_CACHE_LIMIT = 8
const chartBitmapCache = new Map<string, string>()

/** 读取已缓存的图表位图路径，命中后刷新 LRU 顺序 */
function readChartBitmap(key: string): string | undefined {
  const hit = chartBitmapCache.get(key)
  if (hit === undefined) return undefined
  chartBitmapCache.delete(key)
  chartBitmapCache.set(key, hit)
  return hit
}

/** 写入图表位图路径；base64 内联结果不入缓存，防止大字符串长期占用内存 */
function writeChartBitmap(key: string, src: string): void {
  if (!src || src.startsWith('data:')) return
  chartBitmapCache.delete(key)
  chartBitmapCache.set(key, src)
  while (chartBitmapCache.size > CHART_BITMAP_CACHE_LIMIT) {
    const oldest = chartBitmapCache.keys().next().value
    if (oldest === undefined) break
    chartBitmapCache.delete(oldest)
  }
}

export const ChartPrimitive: React.FC<PrimitiveProps> = ({ block, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const { height: _ignoredHeight, ...restStyle } = style
  const containerStyle: React.CSSProperties = { ...restStyle, overflow: 'hidden' }
  const chartType = String(props.chart_type || 'line')
  // 渲染模式：canvas 直绘（默认，同层渲染，桥接零位图流量）；image 为旧版位图兜底
  const renderMode = String(props.render_mode || 'canvas') === 'image' ? 'image' : 'canvas'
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
  // 位图导出方式：file 走临时文件（桥接层只传路径），临时文件失效后降级为 data（base64 内联）
  const [bitmapMode, setBitmapMode] = useState<'file' | 'data'>('file')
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
                // 物理像素收敛：按 dpr 放大后若超出 1365 上限，等比缩放回安全区，避免安卓端 Canvas 崩溃
                const rawPxW = Math.max(1, Math.round(w * dpr))
                const rawPxH = Math.max(1, Math.round(h * dpr))
                const shrink = Math.min(1, CANVAS_MAX_PX / rawPxW, CANVAS_MAX_PX / rawPxH)
                const pxW = Math.max(1, Math.floor(rawPxW * shrink))
                const pxH = Math.max(1, Math.floor(rawPxH * shrink))
                // 同一视觉状态（数据签名 + 画布几何 + 像素比）只编码一次：来回切榜直接复用位图路径，省掉重绘与 PNG 编码
                const bitmapKey = `${dataSignature}|${Math.round(w)}x${Math.round(h)}@${dpr}`
                const cachedBitmap = renderMode === 'image' ? readChartBitmap(bitmapKey) : undefined
                if (cachedBitmap) {
                  if (!cancelled) setChartImgUrl(cachedBitmap)
                  return
                }
                canvas.width = pxW
                canvas.height = pxH
                ctx.setTransform?.(1, 0, 0, 1, 0, 0)
                ctx.scale(pxW / w, pxH / h)
                drawOnContext(ctx, w, h)
                // 默认 canvas 直绘：Canvas 2D 自基础库 2.9.0 起支持同层渲染，
                // 不再需要把整张位图经 setData 桥接下发给视图层（单 key 曾高达 90KB）。
                if (renderMode !== 'image') {
                  if (!cancelled && chartImgUrl) setChartImgUrl('')
                  return
                }
                // image 兜底模式：导出为图片地址，兼容极老基础库
                exportChartBitmap(canvas, bitmapMode === 'file', (src) => {
                  if (cancelled) return
                  setChartImgUrl(src)
                  writeChartBitmap(bitmapKey, src)
                })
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
  }, [bitmapMode, renderMode, chartType, canvasId, hasData, height, pageTheme, dataSignature])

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
                onError={() => {
                  // 临时文件可能已被平台清理：清空后降级为 base64 内联，并触发一次重绘
                  // （仅在 image 兜底模式下存在图片节点，canvas 直绘模式不会走到这里）
                  if (bitmapMode === 'file') {
                    setChartImgUrl('')
                    setBitmapMode('data')
                  }
                }}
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
  const boundState = stateKey ? readBoundState(context, stateKey) : undefined
  const boundValue = boundState !== undefined
    ? String(boundState)
    : (props.value !== undefined ? String(props.value) : '')
  const [localVal, setLocalVal] = useState(boundValue)

  useEffect(() => {
    setLocalVal(boundValue)
  }, [boundValue])

  const handleInput = (e: any) => {
    const val = String(e?.detail?.value ?? '')
    setLocalVal(val)
    const nextState = commitFieldState(context, stateKey, val, 'change')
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
    const nextState = commitFieldState(context, stateKey, val, 'change')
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
    const nextState = commitFieldState(context, stateKey, val, 'blur')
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
                  __dep_source: template,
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

/** 用一段 Mini-Tailwind 生成内联样式；非法或空值回落到 fallbackTw */
function resolveTWStyle(tw: string | undefined, fallbackTw: string): React.CSSProperties {
  const token = typeof tw === 'string' && tw.trim() ? tw : fallbackTw
  return resolveNodeStyle(
    { id: 'sdui_style_probe', type: 'view', tw: token } as BlockItem,
    () => false
  ) as React.CSSProperties
}

/** 解析可能为 JSON 字符串的规则数组，避免服务端编排工具把数组序列化后下发 */
function normalizeRulesInput(raw: unknown): unknown {
  if (typeof raw !== 'string') return raw
  try {
    return JSON.parse(raw)
  } catch {
    return []
  }
}

/** 19. markdown：把 Markdown 文本编译为 RichText 节点树，支持标题/列表/引用/代码块/强调/链接/图片 */
export const MarkdownPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const rawContent = props.content !== undefined ? props.content : (props.text !== undefined ? props.text : props.source)
  // 超长文本硬截断：Markdown 解析是同步 CPU 操作，避免异常协议阻塞渲染线程
  const content = rawContent === null || rawContent === undefined ? '' : String(rawContent).slice(0, 50000)
  const allowImages = props.allow_images !== false
  const allowLinks = props.allow_links !== false
  const nodes = useMemo(
    () => parseMarkdown(content, { allowImages, allowLinks }),
    [content, allowImages, allowLinks]
  )
  const clickable = Boolean(block.action || block.events?.tap)

  if (nodes.length === 0) return null

  return (
    <RichText
      id={block.id}
      className="sdui-p sdui-p-markdown"
      style={style}
      nodes={nodes as any}
      userSelect={Boolean(props.user_select ?? props.selectable)}
      space={props.space ? String(props.space) as any : undefined}
      mode={(props.mode || 'default') as any}
      onClick={clickable ? (e) => { e.stopPropagation(); onAction?.(block.action) } : undefined}
    />
  )
}

/** 20. form：表单容器，读取 $state 模型执行校验，写回错误字典并派发提交/失败动作 */
export const FormPrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const stateKey = String(props.state_key || props.model_key || 'form')
  const errorsKey = String(props.errors_key || `${stateKey.replace(/\./g, '_')}_errors`)
  const validKey = String(props.valid_key || `${stateKey.replace(/\./g, '_')}_valid`)

  // 规则键统一为「相对表单模型」的路径，服务端误传绝对路径时自动剥离前缀
  const rules = useMemo<FormFieldRule[]>(() => {
    const normalized = normalizeFieldRules(normalizeRulesInput(props.rules))
    return normalized.map((rule) => ({
      ...rule,
      key: stateKey && rule.key.startsWith(`${stateKey}.`) ? rule.key.slice(stateKey.length + 1) : rule.key
    }))
  }, [props.rules, stateKey])

  const validateOn = useMemo(() => {
    const raw = props.validate_on
    const list = Array.isArray(raw) ? raw : [raw]
    return list.map((item) => String(item || 'submit').toLowerCase())
  }, [props.validate_on])

  const errorMapRaw = readBoundState(context, errorsKey)
  const errorMap: Record<string, string> = errorMapRaw && typeof errorMapRaw === 'object' && !Array.isArray(errorMapRaw)
    ? errorMapRaw
    : {}
  const validFlag = readBoundState(context, validKey)
  const submittingRef = useRef(false)

  /** 把字段路径归一为相对表单模型的键 */
  const toRelativeKey = (fieldKey: string): string => {
    const key = String(fieldKey || '').trim()
    return stateKey && key.startsWith(`${stateKey}.`) ? key.slice(stateKey.length + 1) : key
  }

  /** 执行整表校验并返回模型值与结果 */
  const validateAll = (stateOverride?: Record<string, any>) => {
    const state = stateOverride || context?.state || {}
    const model = getFormValue(state, stateKey)
    const values = model && typeof model === 'object' && !Array.isArray(model) ? model : {}
    return { values, result: validateFormFields(rules, values) }
  }

  /** 只校验单个字段，并把结果合并进现有错误字典 */
  const validateField = (fieldKey: string, stateOverride?: Record<string, any>) => {
    const relative = toRelativeKey(fieldKey)
    if (!relative) return
    const rule = rules.find((item) => item.key === relative)
    if (!rule) return
    const state = stateOverride || context?.state || {}
    const model = getFormValue(state, stateKey)
    const values = model && typeof model === 'object' && !Array.isArray(model) ? model : {}
    const result = validateFormFields([rule], values)
    const currentErrors = readBoundState({ state } as any, errorsKey)
    const nextErrors: Record<string, string> = currentErrors && typeof currentErrors === 'object' && !Array.isArray(currentErrors)
      ? { ...currentErrors }
      : {}
    if (result.errors[relative]) nextErrors[relative] = result.errors[relative]
    else delete nextErrors[relative]
    writeBoundStates(context, {
      [errorsKey]: nextErrors,
      [validKey]: Object.keys(nextErrors).length === 0
    })
  }

  /** 提交表单：写回校验结果，通过则派发 submit_action，失败则派发 invalid_action */
  const submit = (override?: any) => {
    if (props.disabled || submittingRef.current) return
    submittingRef.current = true
    try {
      const { values, result } = validateAll()
      const nextState = writeBoundStates(context, {
        [errorsKey]: result.errors,
        [validKey]: result.valid
      })
      const actionPayload = {
        valid: result.valid,
        errors: result.errors,
        list: result.list,
        values,
        state_key: stateKey,
        errors_key: errorsKey,
        valid_key: validKey
      }
      const submitAction = override || props.submit_action || block.events?.submit
      if (result.valid) {
        if (submitAction) onAction?.(submitAction, { __event: 'submit', state: nextState, actionPayload })
      } else {
        const invalidAction = props.invalid_action || block.events?.invalid
        if (invalidAction) onAction?.(invalidAction, { __event: 'invalid', state: nextState, actionPayload })
      }
    } finally {
      // 同帧重复点击只允许一次提交；setTimeout 让下一次事件循环恢复
      setTimeout(() => { submittingRef.current = false }, 0)
    }
  }

  /** 重置表单：有默认值则回写模型，同时清空错误与有效标记 */
  const reset = () => {
    const defaults = props.defaults && typeof props.defaults === 'object' && !Array.isArray(props.defaults)
      ? props.defaults
      : null
    if (defaults) writeBoundState(context, stateKey, defaults)
    const nextState = writeBoundStates(context, { [errorsKey]: {}, [validKey]: false })
    const resetAction = props.reset_action || block.events?.reset
    if (resetAction) onAction?.(resetAction, { __event: 'reset', state: nextState })
  }

  /** 表单上下文：供 input/textarea/picker 等子控件在 change/blur 时联动校验 */
  const formApi = {
    stateKey,
    errorsKey,
    validKey,
    rules,
    errors: errorMap,
    valid: Boolean(validFlag),
    submit,
    reset,
    getValue: (key: string) => {
      const model = getFormValue(context?.state || {}, stateKey)
      return getFormValue(model, toRelativeKey(key))
    },
    getError: (key: string) => errorMap[toRelativeKey(key)] || '',
    onFieldChange: (fieldKey: string, _value: any, nextState?: Record<string, any>) => {
      if (validateOn.includes('change')) validateField(fieldKey, nextState)
    },
    onFieldBlur: (fieldKey: string) => {
      if (validateOn.includes('blur')) validateField(fieldKey)
    }
  }

  const children = getChildren(block)
  const footer = Array.isArray(block.slots?.footer) ? block.slots!.footer : []

  return (
    <View id={block.id} className="sdui-p sdui-p-form" style={style}>
      {children.map((child, idx) => (
        <React.Fragment key={child.id || `${block.id}_f_${idx}`}>
          {renderBlock(child, { __form: formApi })}
        </React.Fragment>
      ))}
      {footer.map((child, idx) => (
        <React.Fragment key={child.id || `${block.id}_ff_${idx}`}>
          {renderBlock(child, { __form: formApi })}
        </React.Fragment>
      ))}
    </View>
  )
}

/** 21. field：表单字段包装器，负责标签、必填标记与错误/提示文案，控件本身仍由 children 组合 */
export const FieldPrimitive: React.FC<PrimitiveProps> = ({ block, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const form = context?.__form as any
  const errorKey = String(props.error_key || '')
  const explicitError = props.error !== undefined && props.error !== null ? String(props.error) : ''
  const autoError = errorKey && form ? String(form.getError?.(errorKey) || '') : ''
  const errorText = explicitError || autoError
  const relativeKey = errorKey && form?.stateKey && errorKey.startsWith(`${form.stateKey}.`)
    ? errorKey.slice(form.stateKey.length + 1)
    : errorKey
  const rule = form && Array.isArray(form.rules) && relativeKey
    ? form.rules.find((item: FormFieldRule) => item.key === relativeKey)
    : undefined
  const required = props.required !== undefined ? Boolean(props.required) : Boolean(rule?.required)
  const label = props.label !== undefined ? String(props.label) : (props.title !== undefined ? String(props.title) : '')
  const hint = props.hint !== undefined ? String(props.hint) : ''
  const children = getChildren(block)

  const labelStyle = resolveTWStyle(
    props.label_tw ? String(props.label_tw) : undefined,
    'flex items-center text-[26rpx] text-[#8e8e93] mb-[10rpx]'
  )
  const requiredStyle = resolveTWStyle(
    props.required_tw ? String(props.required_tw) : undefined,
    'text-[#ff3b30] ml-[4rpx]'
  )
  const errorStyle = resolveTWStyle(
    props.error_tw ? String(props.error_tw) : undefined,
    'text-[24rpx] text-[#ff3b30] mt-[8rpx] leading-[1.4]'
  )
  const hintStyle = resolveTWStyle(
    props.hint_tw ? String(props.hint_tw) : undefined,
    'text-[24rpx] text-[#8e8e93] mt-[8rpx] leading-[1.4]'
  )

  return (
    <View id={block.id} className="sdui-p sdui-p-field" style={style}>
      {label ? (
        <View style={labelStyle}>
          <Text>{label}</Text>
          {required && props.show_required !== false ? <Text style={requiredStyle}>*</Text> : null}
        </View>
      ) : null}
      {children.map((child, idx) => (
        <React.Fragment key={child.id || `${block.id}_fd_${idx}`}>
          {renderBlock(child)}
        </React.Fragment>
      ))}
      {errorText ? (
        <Text style={errorStyle}>{errorText}</Text>
      ) : hint ? (
        <Text style={hintStyle}>{hint}</Text>
      ) : null}
    </View>
  )
}

/** 22. masonry：瀑布流/不等高多列布局，按协议给出的估算高度贪心装列，渲染期零测量 */
export const MasonryPrimitive: React.FC<PrimitiveProps> = ({ block, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const viewport = useMemo(() => getViewportMetrics(), [])
  const rawItems = props.items
  const resolved = resolveListBinding(rawItems, context)
  const list = capRepeatItems(resolved, resolveRepeatMaxItems(props.max_items))
  const columnCount = normalizeColumnCount(props.columns ?? props.column_count ?? 2)
  const gapPx = parseGapPx(props.gap !== undefined ? props.gap : props.gap_px, viewport, 6)
  const fallbackPx = parseLengthToPx(props.item_height ?? '320rpx', viewport.width, viewport.height, 160)
  const heightField = String(props.height_field || 'height')
  const template: BlockItem | undefined = block.template
  const emptyNode: BlockItem | undefined = block.empty_node

  if (list.length === 0) {
    return emptyNode && emptyNode.type ? <>{renderBlock(emptyNode)}</> : null
  }
  if (!template || !template.type) return null

  // 逐条估算高度：字段值优先，其次协议数组，最后回落到统一估算值
  const heights = list.map((item, index) => {
    const fromItem = item && typeof item === 'object'
      ? (item[heightField] ?? item.est_height ?? item.item_height)
      : undefined
    const fromProp = Array.isArray(props.heights) ? props.heights[index] : undefined
    const raw = fromItem !== undefined && fromItem !== null ? fromItem : (fromProp !== undefined ? fromProp : fallbackPx)
    return parseLengthToPx(raw, viewport.width, viewport.height, fallbackPx)
  })
  const layout = computeMasonryLayout(heights, columnCount)
  const parentLoopPath = context?.__loop_path ? `${String(context.__loop_path)}_` : ''

  const renderItem = (itemData: any, index: number) => {
    const stableKey = itemData && typeof itemData === 'object' ? (itemData.id ?? itemData.key) : undefined
    const loopPath = `${parentLoopPath}${block.id || 'masonry'}_${index}`
    const reactKey = stableKey !== undefined && stableKey !== null && String(stableKey) !== ''
      ? `${parentLoopPath}${block.id || 'masonry'}_${String(stableKey)}`
      : loopPath
    const cloned: BlockItem = { ...template, id: loopPath }
    return (
      <React.Fragment key={reactKey}>
        {renderBlock(cloned, {
          __dep_source: template,
          __loop_path: loopPath,
          item: itemData,
          $item: itemData,
          index,
          $index: index,
          rank: index + 1,
          $rank: index + 1
        })}
      </React.Fragment>
    )
  }

  return (
    <View
      id={block.id}
      className="sdui-p sdui-p-masonry"
      style={{
        ...style,
        display: 'flex',
        flexDirection: 'row',
        alignItems: 'flex-start',
        columnGap: `${gapPx}px`
      }}
    >
      {layout.columns.map((columnIndexes, columnIdx) => (
        <View
          key={`${block.id || 'masonry'}_col_${columnIdx}`}
          className="sdui-p-masonry-col"
          style={{
            flex: 1,
            minWidth: 0,
            display: 'flex',
            flexDirection: 'column',
            rowGap: `${gapPx}px`
          }}
        >
          {columnIndexes.map((itemIndex) => renderItem(list[itemIndex], itemIndex))}
        </View>
      ))}
    </View>
  )
}

/** 23. sticky_group：分组吸顶列表，头部按组渲染并保持 sticky，支持页面滚动与容器内滚动两种模式 */
export const StickyGroupPrimitive: React.FC<PrimitiveProps> = ({ block, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const viewport = useMemo(() => getViewportMetrics(), [])
  const groups = resolveListBinding(props.groups ?? props.items, context)
  const itemsField = String(props.items_field || 'items')
  const headerTemplate: BlockItem | undefined = block.slots?.header?.[0] || (props.header_template as BlockItem)
  const itemTemplate: BlockItem | undefined = block.slots?.item?.[0] || (props.item_template as BlockItem) || block.template
  const sticky = props.sticky !== false
  const rawTop = props.sticky_top
  const stickyTopPx = rawTop === undefined || rawTop === null || rawTop === '' || Number(rawTop) === 0
    ? 0
    : parseLengthToPx(rawTop, viewport.width, viewport.height, 0)
  const itemGapPx = parseGapPx(props.item_gap, viewport, 0)
  const groupGapPx = parseGapPx(props.group_gap, viewport, 0)
  const emptyNode: BlockItem | undefined = block.empty_node
  const scroll = Boolean(props.scroll)
  const heightPx = parseLengthToPx(props.height ?? '70vh', viewport.width, viewport.height, Math.round(viewport.height * 0.6))
  const parentLoopPath = context?.__loop_path ? `${String(context.__loop_path)}_` : ''
  const headerTW = props.header_tw ? String(props.header_tw) : 'text-[26rpx] font-semibold text-[#1d1d1f] px-[24rpx] py-[16rpx] bg-[#f5f5f7]'

  if (groups.length === 0) {
    return emptyNode && emptyNode.type ? <>{renderBlock(emptyNode)}</> : null
  }

  const renderGroup = (group: any, groupIndex: number) => {
    const groupPath = `${parentLoopPath}${block.id || 'sticky_group'}_g${groupIndex}`
    const items = Array.isArray(group)
      ? group
      : (group && typeof group === 'object' && Array.isArray(group[itemsField])
          ? group[itemsField]
          : (itemTemplate ? [group] : []))
    const groupKey = group && typeof group === 'object'
      ? (group.id ?? group.key ?? group.title ?? groupIndex)
      : groupIndex

    const headerNode = headerTemplate && headerTemplate.type
      ? renderBlock({ ...headerTemplate, id: `${groupPath}_h` }, {
          __dep_source: headerTemplate,
          __loop_path: `${groupPath}_h`,
          group,
          $group: group,
          group_index: groupIndex,
          $group_index: groupIndex,
          index: groupIndex,
          $index: groupIndex
        })
      : (
          <Text style={resolveTWStyle(headerTW, 'text-[26rpx] font-semibold text-[#1d1d1f] px-[24rpx] py-[16rpx] bg-[#f5f5f7]')}>
            {String(group?.title ?? group?.name ?? group?.label ?? '')}
          </Text>
        )

    return (
      <View key={`${groupPath}_${String(groupKey)}`} className="sdui-p-sticky-group">
        <View
          className="sdui-p-sticky-group-header"
          style={sticky ? { position: 'sticky', top: `${stickyTopPx}px`, zIndex: 2 } : { position: 'relative', zIndex: 2 }}
        >
          {headerNode}
        </View>
        <View style={{ display: 'flex', flexDirection: 'column', rowGap: `${itemGapPx}px` }}>
          {itemTemplate && itemTemplate.type
            ? items.map((itemData: any, itemIndex: number) => {
                const itemPath = `${groupPath}_i${itemIndex}`
                const cloned: BlockItem = { ...itemTemplate, id: itemPath }
                return (
                  <React.Fragment key={`${itemPath}_${String(itemData?.id ?? itemData?.key ?? itemIndex)}`}>
                    {renderBlock(cloned, {
                      __dep_source: itemTemplate,
                      __loop_path: itemPath,
                      item: itemData,
                      $item: itemData,
                      index: itemIndex,
                      $index: itemIndex,
                      rank: itemIndex + 1,
                      $rank: itemIndex + 1,
                      group,
                      $group: group,
                      group_index: groupIndex,
                      $group_index: groupIndex
                    })}
                  </React.Fragment>
                )
              })
            : null}
        </View>
      </View>
    )
  }

  const content = (
    <View style={{ display: 'flex', flexDirection: 'column', rowGap: `${groupGapPx}px` }}>
      {groups.map(renderGroup)}
    </View>
  )

  if (scroll) {
    return (
      <ScrollView
        id={block.id}
        className="sdui-p sdui-p-sticky-group-scroll"
        style={{ ...style, height: `${heightPx}px` }}
        scrollY
        enhanced={Boolean(props.enhanced)}
      >
        {content}
      </ScrollView>
    )
  }

  return (
    <View id={block.id} className="sdui-p sdui-p-sticky-group" style={style}>
      {content}
    </View>
  )
}

/** 24. date_range：日期区间选择，起止互斥限位并原子写回 $state，杜绝非法区间 */
export const DateRangePrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const startKey = String(props.start_key || props.start_state_key || 'date_start')
  const endKey = String(props.end_key || props.end_state_key || 'date_end')
  const start = String(readBoundState(context, startKey) || props.start || '')
  const end = String(readBoundState(context, endKey) || props.end || '')
  const min = props.min ? String(props.min) : ''
  const max = props.max ? String(props.max) : ''
  const disabled = Boolean(props.disabled)
  const limits = resolveDateRangeLimits({ start, end, min, max })

  const handleChange = (role: 'start' | 'end') => (e: any) => {
    const value = String(e?.detail?.value || '')
    let nextStart = start
    let nextEnd = end
    if (role === 'start') {
      nextStart = value
      // 起点晚于终点时，终点跟随起点，保持区间恒合法
      if (nextEnd && nextStart > nextEnd) nextEnd = nextStart
    } else {
      nextEnd = value
      if (nextStart && nextEnd < nextStart) nextStart = nextEnd
    }
    const clamped = clampDateRange(nextStart, nextEnd, { min, max, prefer: role === 'start' ? 'start' : 'end' })
    const nextState = writeBoundStates(context, { [startKey]: clamped.start, [endKey]: clamped.end })
    const action = props.change_action || block.events?.change
    if (action) {
      onAction?.(action, {
        __event: 'change',
        state: nextState,
        actionPayload: { start: clamped.start, end: clamped.end, role, value: clamped[role] }
      })
    }
  }

  const triggerStyle = resolveTWStyle(
    props.trigger_tw ? String(props.trigger_tw) : undefined,
    'flex-1 flex items-center justify-center py-[14rpx] bg-white rounded-[16rpx]'
  )
  const separatorStyle = resolveTWStyle(
    props.separator_tw ? String(props.separator_tw) : undefined,
    'text-[26rpx] text-[#8e8e93] mx-[16rpx]'
  )
  const textStyle: React.CSSProperties = { fontSize: '14px', color: '#1d1d1f' }
  const placeholderStyle: React.CSSProperties = { fontSize: '14px', color: '#8e8e93' }

  const renderTrigger = (role: 'start' | 'end', value: string, template: any) => {
    if (template && template.type) {
      return renderBlock({ ...template, id: `${block.id}_${role}` }, {
        __dep_source: template,
        __loop_path: `${block.id}_${role}`,
        $date: value,
        $role: role,
        $start: start,
        $end: end,
        date: value,
        role,
        index: role === 'start' ? 0 : 1,
        $index: role === 'start' ? 0 : 1
      })
    }
    const placeholder = role === 'start'
      ? String(props.start_placeholder || '开始日期')
      : String(props.end_placeholder || '结束日期')
    return <Text style={value ? textStyle : placeholderStyle}>{value || placeholder}</Text>
  }

  return (
    <View id={block.id} className="sdui-p sdui-p-date-range" style={{ ...style, display: 'flex', alignItems: 'center' }}>
      <Picker
        mode="date"
        value={start}
        start={limits.startPickerMin || undefined}
        end={limits.startPickerMax || undefined}
        disabled={disabled}
        onChange={handleChange('start')}
      >
        <View style={triggerStyle}>{renderTrigger('start', start, props.start_template)}</View>
      </Picker>
      <Text style={separatorStyle}>{String(props.separator || '至')}</Text>
      <Picker
        mode="date"
        value={end}
        start={limits.endPickerMin || undefined}
        end={limits.endPickerMax || undefined}
        disabled={disabled}
        onChange={handleChange('end')}
      >
        <View style={triggerStyle}>{renderTrigger('end', end, props.end_template)}</View>
      </Picker>
    </View>
  )
}

/** 25. sortable：长按拖拽排序，位移换算目标下标，排序结果交回 action 层保持单一数据源 */
export const SortablePrimitive: React.FC<PrimitiveProps> = ({ block, onAction, context, renderBlock }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const viewport = useMemo(() => getViewportMetrics(), [])
  const rawItems = props.items
  const resolved = resolveListBinding(rawItems, context)
  const list = capRepeatItems(resolved, resolveRepeatMaxItems(props.max_items))
  const template: BlockItem | undefined = block.template
  const itemHeightPx = parseLengthToPx(props.item_height ?? '96rpx', viewport.width, viewport.height, 48)
  const gapPx = parseGapPx(props.item_gap, viewport, 0)
  const stepPx = itemHeightPx + gapPx
  const longPressMs = toFiniteNumber(props.long_press_ms, 300, 100)
  const disabled = Boolean(props.disabled)
  const stateKey = String(props.state_key || '')
  const autoReorder = Boolean(props.auto_reorder) && Boolean(stateKey)
  const emptyNode: BlockItem | undefined = block.empty_node

  const [drag, setDrag] = useState<{ from: number; to: number; offsetPx: number } | null>(null)
  const dragRef = useRef<{ from: number; to: number; offsetPx: number } | null>(null)
  dragRef.current = drag
  const startPointRef = useRef<{ x: number; y: number } | null>(null)
  const activeIndexRef = useRef<number>(-1)
  const timerRef = useRef<any>(null)
  // 手势/拖拽结束后短时间内屏蔽子模板的点击动作，避免「拖完又触发跳转」
  const suppressUntilRef = useRef(0)

  useEffect(() => () => {
    if (timerRef.current) clearTimeout(timerRef.current)
  }, [])

  if (list.length === 0) {
    return emptyNode && emptyNode.type ? <>{renderBlock(emptyNode)}</> : null
  }
  if (!template || !template.type) return null

  const cancelTimer = () => {
    if (timerRef.current) {
      clearTimeout(timerRef.current)
      timerRef.current = null
    }
  }

  const handleTouchStart = (index: number, e: any) => {
    if (disabled || list.length < 2) return
    const point = getTouchPoint(e)
    if (!point) return
    startPointRef.current = point
    activeIndexRef.current = index
    cancelTimer()
    timerRef.current = setTimeout(() => {
      if (activeIndexRef.current !== index) return
      suppressUntilRef.current = Date.now() + 600
      setDrag({ from: index, to: index, offsetPx: 0 })
      try {
        Taro.vibrateShort({ type: 'light' })
      } catch {
        // 部分基础库不支持震动，忽略即可
      }
    }, longPressMs)
  }

  const handleTouchMove = (e: any) => {
    const point = getTouchPoint(e)
    const start = startPointRef.current
    if (!point || !start) return
    const deltaY = point.y - start.y
    if (!dragRef.current) {
      // 未进入拖拽态前出现明显位移，判定为滚动，取消长按计时
      if (Math.abs(deltaY) > 8) cancelTimer()
      return
    }
    const next = computeLongPressDragState({
      from: dragRef.current.from,
      deltaYPx: deltaY,
      itemHeightPx: stepPx,
      count: list.length
    })
    setDrag({ from: next.from, to: next.to, offsetPx: next.offsetPx })
  }

  const finishDrag = (commit: boolean) => {
    cancelTimer()
    activeIndexRef.current = -1
    const current = dragRef.current
    startPointRef.current = null
    if (!current) return
    suppressUntilRef.current = Date.now() + 300
    setDrag(null)
    if (!commit) return
    const { from, to } = current
    if (from === to) return

    // 自动重排：只在协议声明 state_key 时启用，直接改写状态数组
    if (autoReorder) {
      const source = getStatePath(context?.state, stateKey)
      if (Array.isArray(source)) {
        writeBoundState(context, stateKey, moveItem(source, from, to))
      }
    }

    const explicitAction = block.events?.sort || props.sort_action
    const defaultAction = autoReorder
      ? undefined
      : (stateKey ? ({ type: 'reorder_list', payload: { key: stateKey } } as BlockAction) : undefined)
    const action = explicitAction || defaultAction
    if (action) {
      onAction?.(action, { __event: 'sort', actionPayload: { from, to } })
    }
  }

  const parentLoopPath = context?.__loop_path ? `${String(context.__loop_path)}_` : ''

  return (
    <View
      id={block.id}
      className="sdui-p sdui-p-sortable"
      style={{ ...style, display: 'flex', flexDirection: 'column', rowGap: `${gapPx}px` }}
    >
      {list.map((itemData, index) => {
        const active = drag?.from === index
        const offset = active ? drag!.offsetPx : 0
        const stableKey = itemData && typeof itemData === 'object' ? (itemData.id ?? itemData.key) : undefined
        const loopPath = `${parentLoopPath}${block.id || 'sortable'}_${index}`
        const reactKey = stableKey !== undefined && stableKey !== null && String(stableKey) !== ''
          ? `${parentLoopPath}${block.id || 'sortable'}_${String(stableKey)}`
          : loopPath
        const cloned: BlockItem = { ...template, id: loopPath }
        return (
          <View
            key={reactKey}
            className="sdui-p-sortable-row"
            style={{
              position: 'relative',
              zIndex: active ? 10 : 1,
              transform: `translate3d(0, ${offset}px, 0)`,
              transition: drag ? 'none' : 'transform 0.18s ease',
              width: '100%'
            }}
            onTouchStart={(e) => handleTouchStart(index, e)}
            onTouchMove={handleTouchMove}
            onTouchEnd={() => finishDrag(true)}
            onTouchCancel={() => finishDrag(false)}
            catchMove={Boolean(drag)}
          >
            {renderBlock(cloned, {
              __dep_source: template,
              __loop_path: loopPath,
              item: itemData,
              $item: itemData,
              index,
              $index: index,
              rank: index + 1,
              $rank: index + 1,
              __suppressTap: () => Date.now() < suppressUntilRef.current
            })}
          </View>
        )
      })}
    </View>
  )
}

/** 26. progress：微信原生进度条，百分比与配色全由协议控制 */
export const ProgressPrimitive: React.FC<PrimitiveProps> = ({ block, context }) => {
  const props = block.props || {}
  const style = computeNodeStyle(block, context, false)
  const percent = Math.max(0, Math.min(100, toFiniteNumber(props.percent ?? props.value, 0, 0)))

  return (
    <Progress
      id={block.id}
      className="sdui-p sdui-p-progress"
      style={style}
      percent={percent}
      showInfo={Boolean(props.show_info)}
      strokeWidth={toFiniteNumber(props.stroke_width, 6, 1)}
      activeColor={props.active_color ? String(props.active_color) : undefined}
      backgroundColor={props.background_color ? String(props.background_color) : undefined}
      borderRadius={props.border_radius !== undefined ? toFiniteNumber(props.border_radius, 0, 0) : undefined}
      fontSize={toFiniteNumber(props.font_size, 16, 8)}
      active={Boolean(props.active)}
      activeMode={(props.active_mode || 'backwards') as any}
      duration={toFiniteNumber(props.duration, 30, 0)}
    />
  )
}
