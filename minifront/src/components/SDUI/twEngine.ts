// twEngine.ts
import type { BlockItem } from '../../types/sdui'

// 运行时 Mini-Tailwind JIT 样式对象类型
export type TWStyleMap = Record<string, string | number>

// LRU 缓存上限（避免长驻页面内存无限增长）
const LRU_MAX_SIZE = 500
const styleCache = new Map<string, TWStyleMap>()

// 安全红线：拦截任何 CSS 注入、外部资源加载、注释、反斜杠转义与控制字符
const UNSAFE_TW_PATTERN = /url\s*\(|image-set\s*\(|expression\s*\(|@|javascript:|data:|\/\*|[;{}\\]|[\u0000-\u001f\u007f]/i

// 标准间距档位表（小程序 rpx 基准：1 单位 = 8rpx，与 750rpx 设计稿对齐）
const SPACING_SCALE: Record<string, string> = {
  '0': '0',
  '0.5': '4rpx',
  '1': '8rpx',
  '1.5': '12rpx',
  '2': '16rpx',
  '2.5': '20rpx',
  '3': '24rpx',
  '3.5': '28rpx',
  '4': '32rpx',
  '5': '40rpx',
  '6': '48rpx',
  '7': '56rpx',
  '8': '64rpx',
  '9': '72rpx',
  '10': '80rpx',
  '11': '88rpx',
  '12': '96rpx',
  '14': '112rpx',
  '16': '128rpx',
  '20': '160rpx',
  '24': '192rpx',
  'px': '2rpx',
  'auto': 'auto'
}

// 标准尺寸关键字与分数表
const SIZE_KEYWORDS: Record<string, string> = {
  full: '100%',
  auto: 'auto',
  fit: 'fit-content',
  min: 'min-content',
  max: 'max-content',
  '1/2': '50%',
  '1/3': '33.333333%',
  '2/3': '66.666667%',
  '1/4': '25%',
  '3/4': '75%'
}

// 标准色板
const COLOR_TOKENS: Record<string, string> = {
  transparent: 'transparent',
  white: '#ffffff',
  black: '#000000',
  page: '#f5f5f7',
  soft: '#f2f2f7',
  dark: '#1d1d1f',
  primary: '#1d1d1f',
  secondary: '#666666',
  muted: '#8e8e93',
  accent: '#07c160'
}

// 标准字号档位
const FONT_SIZE_SCALE: Record<string, string> = {
  xs: '22rpx',
  sm: '24rpx',
  base: '28rpx',
  lg: '32rpx',
  xl: '36rpx',
  '2xl': '44rpx',
  '3xl': '52rpx'
}

// 标准字重档位
const FONT_WEIGHT_SCALE: Record<string, number> = {
  thin: 100,
  light: 300,
  normal: 400,
  medium: 500,
  semibold: 600,
  bold: 700,
  extrabold: 800,
  black: 900
}

// 标准行高档位
const LEADING_SCALE: Record<string, number | string> = {
  none: 1,
  tight: 1.25,
  snug: 1.375,
  normal: 1.5,
  relaxed: 1.625,
  loose: 2
}

// 标准字距档位
const TRACKING_SCALE: Record<string, string> = {
  tighter: '-0.05em',
  tight: '-0.025em',
  normal: '0',
  wide: '0.025em',
  wider: '0.05em',
  widest: '0.1em'
}

// 标准圆角档位
const RADIUS_SCALE: Record<string, string> = {
  none: '0',
  sm: '4rpx',
  DEFAULT: '8rpx',
  md: '12rpx',
  lg: '16rpx',
  xl: '24rpx',
  '2xl': '32rpx',
  '3xl': '48rpx',
  full: '9999rpx'
}

// 标准阴影档位
const SHADOW_SCALE: Record<string, string> = {
  none: 'none',
  xs: '0 2rpx 6rpx rgba(0, 0, 0, 0.04)',
  sm: '0 4rpx 12rpx rgba(0, 0, 0, 0.06)',
  DEFAULT: '0 8rpx 20rpx rgba(0, 0, 0, 0.08)',
  md: '0 10rpx 24rpx rgba(0, 0, 0, 0.10)',
  lg: '0 16rpx 36rpx rgba(0, 0, 0, 0.14)'
}

// 静态直出令牌映射
const STATIC_TOKENS: Record<string, TWStyleMap> = {
  flex: { display: 'flex' },
  'inline-flex': { display: 'inline-flex' },
  block: { display: 'block' },
  'inline-block': { display: 'inline-block' },
  inline: { display: 'inline' },
  hidden: { display: 'none' },
  grid: { display: 'grid' },
  'flex-col': { flexDirection: 'column' },
  'flex-row': { flexDirection: 'row' },
  'flex-col-reverse': { flexDirection: 'column-reverse' },
  'flex-row-reverse': { flexDirection: 'row-reverse' },
  'flex-wrap': { flexWrap: 'wrap' },
  'flex-nowrap': { flexWrap: 'nowrap' },
  'flex-1': { flex: '1 1 0%' },
  'flex-auto': { flex: '1 1 auto' },
  'flex-none': { flex: 'none' },
  'shrink-0': { flexShrink: 0 },
  shrink: { flexShrink: 1 },
  'grow-0': { flexGrow: 0 },
  grow: { flexGrow: 1 },
  'items-start': { alignItems: 'flex-start' },
  'items-end': { alignItems: 'flex-end' },
  'items-center': { alignItems: 'center' },
  'items-baseline': { alignItems: 'baseline' },
  'items-stretch': { alignItems: 'stretch' },
  'self-auto': { alignSelf: 'auto' },
  'self-start': { alignSelf: 'flex-start' },
  'self-end': { alignSelf: 'flex-end' },
  'self-center': { alignSelf: 'center' },
  'self-stretch': { alignSelf: 'stretch' },
  'justify-start': { justifyContent: 'flex-start' },
  'justify-end': { justifyContent: 'flex-end' },
  'justify-center': { justifyContent: 'center' },
  'justify-between': { justifyContent: 'space-between' },
  'justify-around': { justifyContent: 'space-around' },
  'justify-evenly': { justifyContent: 'space-evenly' },
  relative: { position: 'relative' },
  absolute: { position: 'absolute' },
  fixed: { position: 'fixed' },
  sticky: { position: 'sticky' },
  static: { position: 'static' },
  'inset-0': { top: '0', right: '0', bottom: '0', left: '0' },
  'inset-x-0': { left: '0', right: '0' },
  'inset-y-0': { top: '0', bottom: '0' },
  'text-left': { textAlign: 'left' },
  'text-center': { textAlign: 'center' },
  'text-right': { textAlign: 'right' },
  'text-justify': { textAlign: 'justify' },
  'overflow-hidden': { overflow: 'hidden' },
  'overflow-visible': { overflow: 'visible' },
  'overflow-auto': { overflow: 'auto' },
  'overflow-scroll': { overflow: 'scroll' },
  'overflow-x-auto': { overflowX: 'auto' },
  'overflow-y-auto': { overflowY: 'auto' },
  'overflow-x-hidden': { overflowX: 'hidden' },
  'overflow-y-hidden': { overflowY: 'hidden' },
  'whitespace-nowrap': { whiteSpace: 'nowrap' },
  'whitespace-normal': { whiteSpace: 'normal' },
  'whitespace-pre': { whiteSpace: 'pre' },
  'whitespace-pre-wrap': { whiteSpace: 'pre-wrap' },
  truncate: { overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
  'box-border': { boxSizing: 'border-box' },
  'box-content': { boxSizing: 'content-box' },
  'break-all': { wordBreak: 'break-all' },
  'break-words': { overflowWrap: 'break-word', wordBreak: 'break-word' },
  underline: { textDecoration: 'underline' },
  'line-through': { textDecoration: 'line-through' },
  'tabular-nums': { fontVariantNumeric: 'tabular-nums' },
  'aspect-square': { aspectRatio: '1 / 1' },
  'aspect-video': { aspectRatio: '16 / 9' },
  'object-cover': { objectFit: 'cover' },
  'object-contain': { objectFit: 'contain' },
  'border-dashed': { borderStyle: 'dashed' },
  'border-dotted': { borderStyle: 'dotted' },
  'pointer-events-none': { pointerEvents: 'none' },
  'pointer-events-auto': { pointerEvents: 'auto' },
  transition: { transitionProperty: 'color, background-color, border-color, opacity, transform', transitionDuration: '150ms', transitionTimingFunction: 'cubic-bezier(0.4, 0, 0.2, 1)' },
  'transition-all': { transitionProperty: 'all', transitionDuration: '150ms', transitionTimingFunction: 'cubic-bezier(0.4, 0, 0.2, 1)' },
  'animate-pulse': { animation: 'sdui-pulse 2s cubic-bezier(0.4, 0, 0.6, 1) infinite' },
  'animate-spin': { animation: 'sdui-spin 1s linear infinite' },
  'col-span-full': { gridColumn: '1 / -1' }
}

// 提取 [...] 中的任意值，若非合法任意值则返回 null
function extractBracketValue(raw: string): string | null {
  if (!raw.startsWith('[') || !raw.endsWith(']') || raw.length < 3) return null
  const inner = raw.slice(1, -1).trim()
  if (!inner || UNSAFE_TW_PATTERN.test(inner)) return null
  return inner
}

// 判断值是否为合法颜色（仅允许合法色值与 var(--sdui-*) 主题变量，用于 text-[...]/bg-[...]/border-[...]）
function isColorValue(val: string): boolean {
  if (val === 'transparent' || val === 'currentColor' || val === 'inherit') return true
  if (/^#(?:[0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(val)) return true
  if (/^(?:rgb|rgba|hsl|hsla)\(\s*[0-9.%\s,/+-]+\s*\)$/i.test(val)) return true
  if (/^var\(\s*--sdui-[a-z0-9-]+(?:\s*,\s*(?:#(?:[0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})|(?:rgb|rgba|hsl|hsla)\(\s*[0-9.%\s,/+-]+\s*\)|transparent|currentColor|inherit))?\s*\)$/i.test(val)) {
    return true
  }
  return false
}

// 判断值是否为合法渐变表达式（拒绝连续空逗号及括号首尾孤立逗号）
function isSafeGradientValue(val: string): boolean {
  if (!/^(linear|radial|repeating-linear|repeating-radial)-gradient\([0-9a-zA-Z#%.,\s()+-]+\)$/i.test(val)) {
    return false
  }
  if (/,\s*,|\(\s*,|,\s*\)/.test(val)) {
    return false
  }
  return true
}

// 判断值是否为安全 calc() 表达式
function isSafeCalcValue(val: string): boolean {
  return /^calc\([0-9a-zA-Z.%+\-*/\s()]+\)$/i.test(val)
}

// 判断值是否为尺寸/长度（默认仅允许 0 或带单位长度；仅 leading-[...] 允许无单位裸数字）
function isLengthValue(val: string, allowUnitless = false): boolean {
  if (allowUnitless) {
    return /^-?\d+(?:\.\d+)?(?:rpx|px|em|rem|%|vw|vh|vmin|vmax)?$/i.test(val)
  }
  return /^(?:0|-?\d+(?:\.\d+)?(?:rpx|px|em|rem|%|vw|vh|vmin|vmax))$/i.test(val)
}

// 判断值是否为多段长度（如圆角 16rpx 16rpx 0 0）
function isSafeMultiLength(val: string): boolean {
  const parts = val.trim().split(/\s+/)
  return parts.length >= 1 && parts.length <= 4 && parts.every((p) => isLengthValue(p))
}

// 判断值是否为安全的 grid-template-columns 表达式
function isSafeGridTemplateColumns(val: string): boolean {
  const trimmed = val.trim()
  if (!trimmed || trimmed === 'none') return trimmed === 'none'
  if (!/^[0-9a-zA-Z.%(),\s-]+$/.test(trimmed)) return false
  // 仅允许 repeat / minmax / fit-content 函数调用，禁止任意 CSS 函数
  const funcMatches = trimmed.match(/([a-zA-Z-]+)\s*\(/g)
  if (funcMatches) {
    for (const fn of funcMatches) {
      const name = fn.replace(/\s*\($/, '').toLowerCase()
      if (name !== 'repeat' && name !== 'minmax' && name !== 'fit-content') return false
    }
  }
  return true
}

// 判断值是否为安全的 flex 简写表达式
function isSafeFlexValue(val: string): boolean {
  const trimmed = val.trim()
  if (trimmed === 'none' || trimmed === 'auto' || trimmed === 'initial') return true
  const parts = trimmed.split(/\s+/)
  if (parts.length < 1 || parts.length > 3) return false
  return parts.every((p) =>
    /^\d+(?:\.\d+)?$/.test(p) ||
    isLengthValue(p) ||
    p === 'auto' ||
    p === 'content'
  )
}

// 按括号深度拆分顶层空格分隔的 token（支持嵌套括号，如 var(--sdui-shadow, rgba(0, 0, 0, 0.1))）
function splitTopLevelTokens(input: string): string[] | null {
  const tokens: string[] = []
  let depth = 0
  let start = -1
  for (let i = 0; i < input.length; i += 1) {
    const ch = input[i]
    if (ch === '(') {
      if (start === -1) start = i
      depth += 1
    } else if (ch === ')') {
      depth -= 1
      if (depth < 0) return null
    } else if (/\s/.test(ch) && depth === 0) {
      if (start !== -1) {
        tokens.push(input.slice(start, i))
        start = -1
      }
    } else if (start === -1) {
      start = i
    }
  }
  if (depth !== 0) return null
  if (start !== -1) {
    tokens.push(input.slice(start))
  }
  return tokens
}

// 判断值是否为安全的 box-shadow 表达式
function isSafeBoxShadowValue(val: string): boolean {
  const trimmed = val.trim()
  if (trimmed === 'none') return true
  if (!trimmed) return false
  // 按括号外的逗号拆分多层阴影
  const layers: string[] = []
  let depth = 0
  let start = 0
  for (let i = 0; i < trimmed.length; i += 1) {
    const ch = trimmed[i]
    if (ch === '(') depth += 1
    else if (ch === ')') {
      depth -= 1
      if (depth < 0) return false
    } else if (ch === ',' && depth === 0) {
      layers.push(trimmed.slice(start, i).trim())
      start = i + 1
    }
  }
  if (depth !== 0) return false
  layers.push(trimmed.slice(start).trim())
  if (layers.length === 0 || layers.length > 4) return false

  return layers.every((layer) => {
    if (!layer) return false
    const tokens = splitTopLevelTokens(layer)
    if (!tokens || tokens.length < 2 || tokens.length > 6) return false
    let lengthCount = 0
    let colorCount = 0
    let insetCount = 0
    for (const tok of tokens) {
      if (tok === 'inset') {
        insetCount += 1
        if (insetCount > 1) return false
      } else if (isLengthValue(tok)) {
        lengthCount += 1
      } else if (isColorValue(tok)) {
        colorCount += 1
        if (colorCount > 1) return false
      } else {
        return false
      }
    }
    return lengthCount >= 2 && lengthCount <= 4
  })
}

// 解析间距值（支持标准档位与安全格式白名单校验后的任意值）
function resolveSpacing(val: string, negative = false): string | null {
  const bracket = extractBracketValue(val)
  let resolved: string | undefined
  if (bracket !== null) {
    const normalized = bracket.replace(/_/g, ' ')
    if (isLengthValue(normalized) || normalized === 'auto' || isSafeCalcValue(normalized)) {
      resolved = normalized
    }
  } else {
    resolved = SPACING_SCALE[val]
  }
  if (resolved === undefined) return null
  if (!negative || resolved === '0' || resolved === 'auto') return resolved
  return resolved.startsWith('-') ? resolved : `-${resolved}`
}

// 解析定位偏移值（支持分数百分比、full、标准档位与任意值）
const POSITION_FRACTIONS: Record<string, string> = {
  full: '100%',
  '1/2': '50%',
  '1/3': '33.333333%',
  '2/3': '66.666667%',
  '1/4': '25%',
  '3/4': '75%'
}

function resolvePositionOffset(val: string, negative = false): string | null {
  const frac = POSITION_FRACTIONS[val]
  if (frac !== undefined) {
    return negative ? `-${frac}` : frac
  }
  return resolveSpacing(val, negative)
}

// 简写与分属性冲突清理工具：写入简写时删除分属性；写入分属性前先将原简写展开到四边/四角再覆写目标边
function clearPaddingSides(out: TWStyleMap): void {
  delete out.paddingTop
  delete out.paddingRight
  delete out.paddingBottom
  delete out.paddingLeft
}

function expandPadding(out: TWStyleMap): void {
  if (out.padding === undefined) return
  const prev = out.padding
  delete out.padding
  out.paddingTop = prev
  out.paddingRight = prev
  out.paddingBottom = prev
  out.paddingLeft = prev
}

function clearMarginSides(out: TWStyleMap): void {
  delete out.marginTop
  delete out.marginRight
  delete out.marginBottom
  delete out.marginLeft
}

function expandMargin(out: TWStyleMap): void {
  if (out.margin === undefined) return
  const prev = out.margin
  delete out.margin
  out.marginTop = prev
  out.marginRight = prev
  out.marginBottom = prev
  out.marginLeft = prev
}

function clearBorderRadiusCorners(out: TWStyleMap): void {
  delete out.borderTopLeftRadius
  delete out.borderTopRightRadius
  delete out.borderBottomLeftRadius
  delete out.borderBottomRightRadius
}

function expandBorderRadius(out: TWStyleMap): void {
  if (out.borderRadius === undefined) return
  const parts = String(out.borderRadius).trim().split(/\s+/)
  delete out.borderRadius
  const tl = parts[0]
  const tr = parts[1] ?? parts[0]
  const br = parts[2] ?? parts[0]
  const bl = parts[3] ?? parts[1] ?? parts[0]
  out.borderTopLeftRadius = tl
  out.borderTopRightRadius = tr
  out.borderBottomRightRadius = br
  out.borderBottomLeftRadius = bl
}

function clearBorderColorSides(out: TWStyleMap): void {
  delete out.borderTopColor
  delete out.borderRightColor
  delete out.borderBottomColor
  delete out.borderLeftColor
}

function expandBorderColor(out: TWStyleMap): void {
  if (out.borderColor === undefined) return
  const prev = out.borderColor
  delete out.borderColor
  out.borderTopColor = prev
  out.borderRightColor = prev
  out.borderBottomColor = prev
  out.borderLeftColor = prev
}

function clearBorderWidthSides(out: TWStyleMap): void {
  delete out.borderTopWidth
  delete out.borderRightWidth
  delete out.borderBottomWidth
  delete out.borderLeftWidth
}

function expandBorderWidth(out: TWStyleMap): void {
  if (out.borderWidth === undefined) return
  const prev = out.borderWidth
  delete out.borderWidth
  out.borderTopWidth = prev
  out.borderRightWidth = prev
  out.borderBottomWidth = prev
  out.borderLeftWidth = prev
}

function clearBorderStyleSides(out: TWStyleMap): void {
  delete out.borderTopStyle
  delete out.borderRightStyle
  delete out.borderBottomStyle
  delete out.borderLeftStyle
}

function expandBorderStyle(out: TWStyleMap): void {
  if (out.borderStyle === undefined) return
  const prev = out.borderStyle
  delete out.borderStyle
  out.borderTopStyle = prev
  out.borderRightStyle = prev
  out.borderBottomStyle = prev
  out.borderLeftStyle = prev
}

// 解析尺寸值（w/h/min-w/min-h/max-w/max-h）
function resolveSize(val: string, axis: 'w' | 'h'): string | null {
  if (val === 'screen') return axis === 'w' ? '100vw' : '100vh'
  if (SIZE_KEYWORDS[val] !== undefined) return SIZE_KEYWORDS[val]
  return resolveSpacing(val, false)
}

// 写入单边或四边边框样式（自动区分宽度与颜色，同步处理 borderWidth/borderStyle/borderColor 简写展开与清理）
function applyBorder(out: TWStyleMap, side: '' | 'Top' | 'Bottom' | 'Left' | 'Right', raw: string): void {
  const widthProp = side ? `border${side}Width` : 'borderWidth'
  const styleProp = side ? `border${side}Style` : 'borderStyle'
  const colorProp = side ? `border${side}Color` : 'borderColor'

  const setBorderWidth = (val: string) => {
    if (side) {
      expandBorderWidth(out)
    } else {
      clearBorderWidthSides(out)
    }
    out[widthProp] = val
  }

  const setBorderStyle = (val: string) => {
    if (side) {
      expandBorderStyle(out)
    } else {
      clearBorderStyleSides(out)
    }
    out[styleProp] = val
  }

  if (!raw) {
    setBorderWidth('1rpx')
    setBorderStyle('solid')
    return
  }
  if (raw === '0') {
    setBorderWidth('0')
    return
  }
  if (/^(2|4|8)$/.test(raw)) {
    setBorderWidth(`${raw}rpx`)
    setBorderStyle('solid')
    return
  }
  const setBorderColor = (val: string) => {
    if (side) {
      expandBorderColor(out)
    } else {
      clearBorderColorSides(out)
    }
    out[colorProp] = val
  }

  if (COLOR_TOKENS[raw]) {
    setBorderColor(COLOR_TOKENS[raw])
    return
  }
  const bracket = extractBracketValue(raw)
  if (bracket === null) return
  const normalized = bracket.replace(/_/g, ' ')
  if (isColorValue(normalized)) {
    setBorderColor(normalized)
  } else if (isLengthValue(normalized)) {
    setBorderWidth(normalized)
    setBorderStyle('solid')
  }
}

// 解析单个 token 并写入样式字典，同时按变换函数名索引收集 transform（同名后者覆盖前者）
function parseToken(token: string, out: TWStyleMap, transforms: Map<string, string>): void {
  if (!token || UNSAFE_TW_PATTERN.test(token)) return

  // 1. 静态映射快速命中
  const staticStyle = STATIC_TOKENS[token]
  if (staticStyle) {
    Object.assign(out, staticStyle)
    return
  }

  // 1.5. 安全区内外边距（写入前先展开简写，避免与 p-*/m-* 简写冲突）
  if (token === 'pb-safe') {
    expandPadding(out)
    out.paddingBottom = 'env(safe-area-inset-bottom)'
    return
  }
  if (token === 'pt-safe') {
    expandPadding(out)
    out.paddingTop = 'env(safe-area-inset-top)'
    return
  }
  if (token === 'mb-safe') {
    expandMargin(out)
    out.marginBottom = 'env(safe-area-inset-bottom)'
    return
  }

  // 2. Transform 平移、缩放与旋转（支持 full、分数百分比、标准档位与任意值，同名函数后者覆盖前者）
  const translateMatch = token.match(/^(-)?translate-(x|y)-(.+)$/)
  if (translateMatch) {
    const [, neg, axis, raw] = translateMatch
    const v = resolvePositionOffset(raw, Boolean(neg))
    if (v !== null) {
      const fn = `translate${axis.toUpperCase()}`
      transforms.set(fn, `${fn}(${v})`)
    }
    return
  }
  const scaleMatch = token.match(/^scale(?:-(x|y))?-(.+)$/)
  if (scaleMatch) {
    const [, axis, raw] = scaleMatch
    const bracket = extractBracketValue(raw)
    let v: string | null = null
    if (bracket !== null && /^\d+(?:\.\d+)?$/.test(bracket)) {
      v = bracket
    } else if (/^\d+$/.test(raw)) {
      v = String(Number(raw) / 100)
    }
    if (v !== null) {
      const fn = axis ? `scale${axis.toUpperCase()}` : 'scale'
      transforms.set(fn, `${fn}(${v})`)
    }
    return
  }
  const rotateMatch = token.match(/^(-)?rotate-(.+)$/)
  if (rotateMatch) {
    const [, neg, raw] = rotateMatch
    const bracket = extractBracketValue(raw)
    let v: string | null = null
    if (bracket !== null && /^-?\d+(?:\.\d+)?(?:deg|rad|turn)$/i.test(bracket)) {
      v = neg && !bracket.startsWith('-') ? `-${bracket}` : bracket
    } else if (/^\d+(?:\.\d+)?$/.test(raw)) {
      v = `${neg ? '-' : ''}${raw}deg`
    }
    if (v !== null) transforms.set('rotate', `rotate(${v})`)
    return
  }

  // 2.5. Backdrop Blur 毛玻璃模糊（-webkit-backdrop-filter 走 Taro 4 setProperty 确保 iOS 真机生效）
  if (token === 'backdrop-blur') {
    out.backdropFilter = 'blur(8px)'
    ;(out as any)['-webkit-backdrop-filter'] = 'blur(8px)'
    return
  }
  if (token.startsWith('backdrop-blur-')) {
    const rest = token.slice(14)
    const blurScale: Record<string, string> = {
      none: '0px',
      sm: '4px',
      md: '12px',
      lg: '16px',
      xl: '24px',
      '2xl': '40px',
      '3xl': '64px'
    }
    let val: string | null = null
    if (blurScale[rest] !== undefined) {
      val = blurScale[rest]
    } else {
      const bracket = extractBracketValue(rest)
      if (bracket !== null && isLengthValue(bracket)) {
        val = bracket
      }
    }
    if (val !== null) {
      const expr = val === '0px' || val === '0' ? 'none' : `blur(${val})`
      out.backdropFilter = expr
      ;(out as any)['-webkit-backdrop-filter'] = expr
    }
    return
  }

  // 2.6. 过渡时长 duration-*
  if (token.startsWith('duration-')) {
    const rest = token.slice(9)
    const bracket = extractBracketValue(rest)
    if (bracket !== null && /^\d+(?:\.\d+)?(?:ms|s)$/i.test(bracket)) {
      out.transitionDuration = bracket
    } else if (/^\d+$/.test(rest)) {
      out.transitionDuration = `${rest}ms`
    }
    return
  }

  // 2.7. 宽高比 aspect-[...]
  if (token.startsWith('aspect-[')) {
    const bracket = extractBracketValue(token.slice(7))
    if (bracket !== null) {
      const normalized = bracket.replace(/_/g, ' ').trim()
      if (/^\d+(?:\.\d+)?(?:\s*\/\s*\d+(?:\.\d+)?)?$/.test(normalized)) {
        out.aspectRatio = normalized
      }
    }
    return
  }

  // 2.8. Grid 跨列 col-span-*
  if (token.startsWith('col-span-')) {
    const rest = token.slice(9)
    if (/^\d+$/.test(rest)) {
      const span = Number(rest)
      if (span >= 1 && span <= 12) {
        out.gridColumn = `span ${span} / span ${span}`
      }
    }
    return
  }

  // 3. Grid 列定义
  if (token.startsWith('grid-cols-')) {
    const rest = token.slice(10)
    const bracket = extractBracketValue(rest)
    if (bracket !== null) {
      const normalized = bracket.replace(/_/g, ' ')
      if (isSafeGridTemplateColumns(normalized)) {
        out.gridTemplateColumns = normalized
      }
    } else if (/^\d+$/.test(rest)) {
      const cols = Number(rest)
      if (cols >= 1 && cols <= 12) {
        out.gridTemplateColumns = `repeat(${cols}, minmax(0, 1fr))`
      }
    }
    return
  }

  // 4. Flex 任意值
  if (token.startsWith('flex-[')) {
    const bracket = extractBracketValue(token.slice(5))
    if (bracket !== null) {
      const normalized = bracket.replace(/_/g, ' ')
      if (isSafeFlexValue(normalized)) {
        out.flex = normalized
      }
    }
    return
  }

  // 5. Z-index
  if (token.startsWith('z-')) {
    const rest = token.slice(2)
    if (rest === 'auto') {
      out.zIndex = 'auto'
    } else {
      const bracket = extractBracketValue(rest)
      const val = bracket !== null ? bracket : rest
      if (/^-?\d+$/.test(val)) out.zIndex = Number(val)
    }
    return
  }

  // 6. 定位偏移（top/right/bottom/left/inset，支持负值与分数百分比）
  const posMatch = token.match(/^(-)?(top|right|bottom|left|inset)-(.+)$/)
  if (posMatch) {
    const [, neg, dir, raw] = posMatch
    const v = resolvePositionOffset(raw, Boolean(neg))
    if (v !== null) {
      if (dir === 'inset') {
        out.top = v
        out.right = v
        out.bottom = v
        out.left = v
      } else {
        out[dir] = v
      }
    }
    return
  }

  // 7. 尺寸（w/h/min-w/min-h/max-w/max-h）
  const sizeMatch = token.match(/^(min-w|min-h|max-w|max-h|w|h)-(.+)$/)
  if (sizeMatch) {
    const [, prefix, raw] = sizeMatch
    const axis = prefix.endsWith('w') ? 'w' : 'h'
    const v = resolveSize(raw, axis)
    if (v !== null) {
      const propMap: Record<string, string> = {
        w: 'width',
        h: 'height',
        'min-w': 'minWidth',
        'min-h': 'minHeight',
        'max-w': 'maxWidth',
        'max-h': 'maxHeight'
      }
      out[propMap[prefix]] = v
    }
    return
  }

  // 8. 内外边距（p/px/py/pt/pb/pl/pr、m/mx/my/mt/mb/ml/mr，m 支持负值）
  const padMarginMatch = token.match(/^(-)?(p|px|py|pt|pb|pl|pr|m|mx|my|mt|mb|ml|mr)-(.+)$/)
  if (padMarginMatch) {
    const [, neg, prefix, raw] = padMarginMatch
    const isMargin = prefix.startsWith('m')
    if (neg && !isMargin) return
    const v = resolveSpacing(raw, Boolean(neg))
    if (v === null) return
    const base = isMargin ? 'margin' : 'padding'
    const dir = prefix.slice(1)
    if (!dir) {
      if (isMargin) clearMarginSides(out)
      else clearPaddingSides(out)
      out[base] = v
    } else if (dir === 'x') {
      if (isMargin) expandMargin(out)
      else expandPadding(out)
      out[`${base}Left`] = v
      out[`${base}Right`] = v
    } else if (dir === 'y') {
      if (isMargin) expandMargin(out)
      else expandPadding(out)
      out[`${base}Top`] = v
      out[`${base}Bottom`] = v
    } else {
      if (isMargin) expandMargin(out)
      else expandPadding(out)
      const sideMap: Record<string, string> = { t: 'Top', b: 'Bottom', l: 'Left', r: 'Right' }
      out[`${base}${sideMap[dir]}`] = v
    }
    return
  }

  // 9. Gap（gap/gap-x/gap-y，处理 gap 与 columnGap/rowGap 简写展开与清理）
  const gapMatch = token.match(/^gap(?:-(x|y))?-(.+)$/)
  if (gapMatch) {
    const [, axis, raw] = gapMatch
    const v = resolveSpacing(raw, false)
    if (v !== null) {
      if (axis === 'x') {
        if (out.gap !== undefined) {
          out.rowGap = out.gap
          delete out.gap
        }
        out.columnGap = v
      } else if (axis === 'y') {
        if (out.gap !== undefined) {
          out.columnGap = out.gap
          delete out.gap
        }
        out.rowGap = v
      } else {
        delete out.columnGap
        delete out.rowGap
        out.gap = v
      }
    }
    return
  }

  // 10. 背景色与线性/径向渐变（自动将下划线 _ 转为空格，并执行白名单校验与简写冲突清理）
  if (token.startsWith('bg-')) {
    const rest = token.slice(3)
    if (COLOR_TOKENS[rest]) {
      delete out.background
      out.backgroundColor = COLOR_TOKENS[rest]
      return
    }
    const bracket = extractBracketValue(rest)
    if (bracket !== null) {
      const normalized = bracket.replace(/_/g, ' ')
      if (isSafeGradientValue(normalized)) {
        delete out.backgroundColor
        out.background = normalized
      } else if (isColorValue(normalized)) {
        delete out.background
        out.backgroundColor = normalized
      }
    }
    return
  }

  // 11. 文本（自动区分字号与颜色）
  if (token.startsWith('text-')) {
    const rest = token.slice(5)
    if (FONT_SIZE_SCALE[rest]) {
      out.fontSize = FONT_SIZE_SCALE[rest]
      return
    }
    if (COLOR_TOKENS[rest]) {
      out.color = COLOR_TOKENS[rest]
      return
    }
    const bracket = extractBracketValue(rest)
    if (bracket !== null) {
      const normalized = bracket.replace(/_/g, ' ')
      if (isColorValue(normalized)) {
        out.color = normalized
      } else if (isLengthValue(normalized)) {
        out.fontSize = normalized
      }
    }
    return
  }

  // 12. 字重
  if (token.startsWith('font-')) {
    const rest = token.slice(5)
    if (FONT_WEIGHT_SCALE[rest] !== undefined) {
      out.fontWeight = FONT_WEIGHT_SCALE[rest]
    }
    return
  }

  // 13. 行高
  if (token.startsWith('leading-')) {
    const rest = token.slice(8)
    if (LEADING_SCALE[rest] !== undefined) {
      out.lineHeight = LEADING_SCALE[rest]
      return
    }
    const bracket = extractBracketValue(rest)
    if (bracket !== null && isLengthValue(bracket, true)) {
      out.lineHeight = /^\d+(\.\d+)?$/.test(bracket) ? Number(bracket) : bracket
    }
    return
  }

  // 14. 字距
  if (token.startsWith('tracking-')) {
    const rest = token.slice(9)
    if (TRACKING_SCALE[rest] !== undefined) {
      out.letterSpacing = TRACKING_SCALE[rest]
      return
    }
    const bracket = extractBracketValue(rest)
    if (bracket !== null && isLengthValue(bracket)) {
      out.letterSpacing = bracket
    }
    return
  }

  // 15. 圆角（支持全角及 t/b/l/r 单侧，校验任意值白名单并清理简写/分属性冲突）
  if (token === 'rounded') {
    clearBorderRadiusCorners(out)
    out.borderRadius = RADIUS_SCALE.DEFAULT
    return
  }
  const roundedMatch = token.match(/^rounded(?:-(t|b|l|r))?-(.+)$/)
  if (roundedMatch) {
    const [, side, raw] = roundedMatch
    const bracket = extractBracketValue(raw)
    let v: string | undefined
    if (bracket !== null) {
      const normalized = bracket.replace(/_/g, ' ')
      if (isSafeMultiLength(normalized)) {
        v = normalized
      }
    } else {
      v = RADIUS_SCALE[raw]
    }
    if (v !== undefined) {
      if (!side) {
        clearBorderRadiusCorners(out)
        out.borderRadius = v
      } else if (side === 't') {
        expandBorderRadius(out)
        out.borderTopLeftRadius = v
        out.borderTopRightRadius = v
      } else if (side === 'b') {
        expandBorderRadius(out)
        out.borderBottomLeftRadius = v
        out.borderBottomRightRadius = v
      } else if (side === 'l') {
        expandBorderRadius(out)
        out.borderTopLeftRadius = v
        out.borderBottomLeftRadius = v
      } else if (side === 'r') {
        expandBorderRadius(out)
        out.borderTopRightRadius = v
        out.borderBottomRightRadius = v
      }
    }
    return
  }

  // 16. 边框（全边与单边）
  if (token === 'border') {
    applyBorder(out, '', '')
    return
  }
  const borderSideMatch = token.match(/^border-(t|b|l|r)(?:-(.+))?$/)
  if (borderSideMatch) {
    const [, sideKey, rest] = borderSideMatch
    const sideMap: Record<string, 'Top' | 'Bottom' | 'Left' | 'Right'> = {
      t: 'Top',
      b: 'Bottom',
      l: 'Left',
      r: 'Right'
    }
    applyBorder(out, sideMap[sideKey], rest || '')
    return
  }
  if (token.startsWith('border-')) {
    applyBorder(out, '', token.slice(7))
    return
  }

  // 17. 阴影
  if (token === 'shadow') {
    out.boxShadow = SHADOW_SCALE.DEFAULT
    return
  }
  if (token.startsWith('shadow-')) {
    const rest = token.slice(7)
    if (SHADOW_SCALE[rest] !== undefined) {
      out.boxShadow = SHADOW_SCALE[rest]
      return
    }
    const bracket = extractBracketValue(rest)
    if (bracket !== null) {
      const normalized = bracket.replace(/_/g, ' ')
      if (isSafeBoxShadowValue(normalized)) {
        out.boxShadow = normalized
      }
    }
    return
  }

  // 18. 透明度
  if (token.startsWith('opacity-')) {
    const rest = token.slice(8)
    const bracket = extractBracketValue(rest)
    if (bracket !== null && /^\d+(\.\d+)?$/.test(bracket)) {
      const num = Number(bracket)
      if (num >= 0 && num <= 1) out.opacity = num
    } else if (/^\d+$/.test(rest)) {
      const num = Number(rest)
      if (num >= 0 && num <= 100) out.opacity = num / 100
    }
    return
  }

  // 19. 多行截断 line-clamp-N
  const clampMatch = token.match(/^line-clamp-([1-6])$/)
  if (clampMatch) {
    out.display = '-webkit-box'
    out.WebkitBoxOrient = 'vertical'
    out.WebkitLineClamp = Number(clampMatch[1])
    out.overflow = 'hidden'
  }
}

/**
 * 将 Mini-Tailwind 类名字符串实时编译为小程序内联 style 对象（纯函数 + LRU 缓存 max 500）。
 */
export function twToStyle(tw?: string): Record<string, string | number> {
  if (!tw || typeof tw !== 'string') return {}
  const key = tw.trim()
  if (!key) return {}

  // LRU 命中：刷新至最新位置并返回浅拷贝，防止调用方修改污染缓存
  const cached = styleCache.get(key)
  if (cached) {
    styleCache.delete(key)
    styleCache.set(key, cached)
    return { ...cached }
  }

  const out: TWStyleMap = {}
  const transforms = new Map<string, string>()
  const tokens = key.split(/\s+/)
  for (let i = 0; i < tokens.length; i += 1) {
    parseToken(tokens[i], out, transforms)
  }
  if (transforms.size > 0) {
    out.transform = Array.from(transforms.values()).join(' ')
  }

  // 写入 LRU 缓存，超出上限淘汰最久未使用的条目
  if (styleCache.size >= LRU_MAX_SIZE) {
    const oldestKey = styleCache.keys().next().value
    if (oldestKey !== undefined) styleCache.delete(oldestKey)
  }
  styleCache.set(key, out)
  return { ...out }
}

/**
 * 合并节点的常态 tw、命中的 conditional_tw 以及按下态 active_tw，输出最终类名字符串。
 */
export function resolveConditionalTW(
  block: BlockItem,
  evalCondition: (rule: any) => boolean,
  isActive?: boolean
): string {
  const parts: string[] = []
  if (block.tw && typeof block.tw === 'string') {
    const base = block.tw.trim()
    if (base) parts.push(base)
  }
  if (Array.isArray(block.conditional_tw)) {
    for (const item of block.conditional_tw) {
      if (!item || !item.tw) continue
      if (evalCondition(item.when)) {
        const matched = item.tw.trim()
        if (matched) parts.push(matched)
      }
    }
  }
  if (isActive && block.active_tw && typeof block.active_tw === 'string') {
    const active = block.active_tw.trim()
    if (active) parts.push(active)
  }
  return parts.join(' ')
}

/**
 * 一站式解析节点最终内联 style 对象（合并 tw + conditional_tw + active_tw 后编译）。
 */
export function resolveNodeStyle(
  block: BlockItem,
  evalCondition: (rule: any) => boolean,
  isActive?: boolean
): Record<string, string | number> {
  const merged = resolveConditionalTW(block, evalCondition, isActive)
  return twToStyle(merged)
}

/**
 * 判断 tw 类名串中是否精确包含指定 token。
 */
export function hasTWToken(tw: string | undefined, token: string): boolean {
  if (!tw || !token) return false
  return tw.trim().split(/\s+/).includes(token)
}

/** 清空内部 LRU 缓存（供单元测试使用）。 */
export function clearTWCache(): void {
  styleCache.clear()
}

/** 获取当前 LRU 缓存条目数（供单元测试使用）。 */
export function getTWCacheSize(): number {
  return styleCache.size
}
