// minifront/src/utils/action.ts
import Taro from '@tarojs/taro'
import { BlockAction, ResponseInterceptor } from '../types/sdui'
import { ensureSession, getStoredSession, getValidAccessToken, loginWithWechat, refreshSession } from './auth'
import { request, getCurrentAppId } from './request'
import { evaluateCondition, isKnownScopedPath } from './condition'
import { getBaseUrl, resolveRemoteUrl } from '../config/env'
import { applyPipes, evaluatePipeExpression } from './pipes'
import { appStore } from './appStore'
import { audioPlayer } from './audioPlayer'
import { getStatePath, isUnsafeStatePath, setStatePath, setStatePaths, splitStatePath } from './statePath'
import { getFormValue, normalizeFieldRules, validateFormFields } from './formRules'
import { moveItem } from './sortable'

// 全局 Loading 引用计数：防止并发 hideLoading 误杀 Taro.showToast
let activeLoadingCount = 0

/** 引用计数安全展示加载态 */
export function showSafeLoading(options?: { title?: string; mask?: boolean }): void {
  activeLoadingCount += 1
  Taro.showLoading({
    title: options?.title || '加载中...',
    mask: options?.mask !== false
  })
}

/** 引用计数安全关闭加载态：仅在计数归零时调用 Taro.hideLoading，避免误杀 showToast */
export function hideSafeLoading(): void {
  if (activeLoadingCount <= 0) {
    activeLoadingCount = 0
    return
  }
  activeLoadingCount -= 1
  if (activeLoadingCount === 0) {
    Taro.hideLoading()
  }
}

/** 重置 Loading 引用计数（仅供单测清理状态使用） */
export function resetSafeLoadingCount(): void {
  activeLoadingCount = 0
}

// 通用路由首击节流锁（Leading-Edge Throttle）：
// 第 1 次点击 0ms 即时响应；路由过渡期内及 300ms 冷却窗内的后续连点直接丢弃（不排队补跳），杜绝二次闪跳与真机 WebView 撕裂
const NAV_THROTTLE_MS = 300
let navInFlight = false
let navUnlockTimer: ReturnType<typeof setTimeout> | null = null
let lastAsyncNavAt = 0

/** 将小程序路由路径及查询参数规范化为可比对字符串（忽略参数顺序差异） */
function normalizeMiniRoute(rawUrl: string): string {
  const trimmed = String(rawUrl || '').trim()
  if (!trimmed) return ''
  const [rawPath, rawQuery = ''] = trimmed.split('?')
  const path = rawPath.startsWith('/') ? rawPath : `/${rawPath}`
  if (!rawQuery) return path
  const pairs = rawQuery
    .split('&')
    .filter(Boolean)
    .map((part) => {
      const idx = part.indexOf('=')
      if (idx < 0) return [part, '']
      const k = part.slice(0, idx)
      const v = part.slice(idx + 1)
      try {
        return [decodeURIComponent(k), decodeURIComponent(v)]
      } catch {
        return [k, v]
      }
    })
    .sort((a, b) => (a[0] === b[0] ? a[1].localeCompare(b[1]) : a[0].localeCompare(b[0])))
  return pairs.length > 0
    ? `${path}?${pairs.map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`).join('&')}`
    : path
}

/** 读取当前栈顶页面规范化路由；单测或异常场景下安全返回空串 */
function getCurrentNormalizedRoute(): string {
  try {
    if (typeof Taro.getCurrentPages !== 'function') return ''
    const pages = Taro.getCurrentPages()
    if (!Array.isArray(pages) || pages.length === 0) return ''
    const top: any = pages[pages.length - 1]
    const route = String(top?.route || top?.$taroPath || '').trim()
    if (!route) return ''
    const [basePath, existingQuery] = route.split('?')
    if (existingQuery) {
      return normalizeMiniRoute(`/${basePath.replace(/^\/+/, '')}?${existingQuery}`)
    }
    const opts = top?.options && typeof top.options === 'object' ? top.options : null
    const entries = opts
      ? Object.entries(opts).filter(([k, v]) => k !== '$taroTimestamp' && v !== undefined && v !== null)
      : []
    const qs = entries
      .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
      .join('&')
    return normalizeMiniRoute(`/${basePath.replace(/^\/+/, '')}${qs ? `?${qs}` : ''}`)
  } catch {
    return ''
  }
}

/**
 * 通用安全路由跳转（首击即时响应原则）：
 * 1) redirect/reLaunch 目标与当前栈顶页面完全一致时直接忽略，零重建零闪烁；
 * 2) 第 1 次点击 0ms 立即发起跳转；路由执行中或 300ms 冷却窗内的后续连点直接丢弃，不排队补跳。
 */
function safeMiniProgramNavigate(
  openType: 'reLaunch' | 'redirect' | 'navigate',
  targetUrl: string,
  fallbackLabel = '页面'
): void {
  const normalizedTarget = normalizeMiniRoute(targetUrl)
  const currentRoute = getCurrentNormalizedRoute()
  // 同页点击（例如点击当前已高亮的底部 Tab）直接忽略
  if ((openType === 'redirect' || openType === 'reLaunch') && currentRoute && normalizedTarget === currentRoute) {
    return
  }

  const now = Date.now()
  if (navInFlight || (lastAsyncNavAt > 0 && now - lastAsyncNavAt < NAV_THROTTLE_MS)) {
    // 路由过渡期或防连点冷却窗内：直接丢弃后续连点，保持首击即时响应手感
    return
  }

  // 先置飞行锁再调用微信路由，避免 complete 同步触发造成竞态
  navInFlight = true
  let released = false
  const releaseLock = () => {
    if (released) return
    released = true
    if (navUnlockTimer) {
      if (typeof clearTimeout === 'function') {
        clearTimeout(navUnlockTimer)
      }
      navUnlockTimer = null
    }
    navInFlight = false
  }

  let maybePromise: any
  try {
    if (openType === 'reLaunch') {
      maybePromise = Taro.reLaunch({
        url: targetUrl,
        complete: releaseLock
      })
    } else if (openType === 'redirect') {
      maybePromise = Taro.redirectTo({
        url: targetUrl,
        complete: releaseLock
      })
    } else {
      maybePromise = Taro.navigateTo({
        url: targetUrl,
        fail: (err) => {
          console.warn(`${fallbackLabel} navigateTo 失败，尝试以 redirectTo 打开:`, err)
          Taro.redirectTo({
            url: targetUrl,
            fail: (reErr) => {
              console.error(`${fallbackLabel} redirectTo 亦失败:`, reErr)
            },
            complete: releaseLock
          })
        },
        success: releaseLock
      })
    }
  } catch (err) {
    releaseLock()
    console.error(`${fallbackLabel}路由调用异常:`, err)
    return
  }

  // 非 Promise（同步单测桩）直接释放不设冷却；真机异步路由记录时间戳并设 300ms 兜底解锁
  if (!maybePromise || typeof maybePromise.then !== 'function') {
    releaseLock()
    return
  }
  lastAsyncNavAt = now
  if (!released) {
    if (typeof setTimeout === 'function') {
      navUnlockTimer = setTimeout(releaseLock, NAV_THROTTLE_MS)
    }
    Promise.resolve(maybePromise).then(releaseLock, releaseLock)
  }
}

/**
 * 统一万能交互动作执行上下文
 */
export interface ActionContext {
  // 页面刷新回调句柄
  refresh?: () => void
  // 当前动态绑定的实体数据
  entity?: any
  // URL Query 参数
  query?: Record<string, any>
  // 列表循环项数据
  item?: any
  // 页面内部状态
  state?: Record<string, any>
  // 响应式状态更新回调 (触发 React 页面重新渲染)
  updateState?: (key: string, value: any) => void
  // 嵌套状态路径更新回调（表单/日期区间等 `a.b.c` 绑定使用），缺失时回落到 updateState
  updateStatePath?: (path: string, value: any) => void
  // 页面声明式数据源原地更新回调 ($data.* 刷新)
  updateDataSource?: (key: string, value: any) => void
  // 请求动作关联 block 的状态切换
  blockStates?: Record<string, string>
  setBlockState?: (blockId: string, state: string) => void
  // 上一步执行结果
  result?: any
  // 页面与租户公开上下文
  props?: Record<string, any>
  page?: any
  session?: any
  tenant?: any
  // 页面依赖的客户端能力声明
  capabilities?: string[]
  // 访问者与租户能力摘要；包含已启用的公共能力键
  viewer?: Record<string, any>
  // 页面声明式数据源结果集合 ($data.*)
  data?: Record<string, any>
  // 跨页全局响应式状态快照 ($app.*)
  app?: Record<string, any>
  // 运行时环境信息 ($env.*)
  env?: Record<string, any>
  $env?: Record<string, any>
  // 租户本地存储快照 ($storage.*)
  storage?: Record<string, any>
  $storage?: Record<string, any>
  // 异常上下文对象 ($error)
  error?: any
  $error?: any
  // 声明式错误码拦截器列表
  responseInterceptors?: ResponseInterceptor[]
}

const isHTTPSURL = (value: unknown): boolean => /^https:\/\/[^/\s?#@]+(?:[/?#]\S*)?$/i.test(String(value || ''))
const isEndpointName = (value: unknown): boolean => /^[a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*)+$/.test(String(value || ''))

// request 动作无 endpoint 时允许命中的同源业务路由前缀白名单（放行 /api/v1/ 并配合严格黑名单）
const ALLOWED_RELATIVE_API_PREFIXES = [
  '/api/v1/'
]

// 无论白名单如何演化都禁止命中的敏感内部路由前缀
const DENIED_RELATIVE_API_PREFIXES = [
  '/api/v1/admin',
  '/api/v1/mcp',
  '/api/v1/payment/notify',
  '/api/v1/payment/sandbox',
  '/api/v1/webview/ticket',
  '/api/v1/content-audit',
  '/api/v1/code'
]

// 原型污染危险键：协议数据中禁止作为对象键写入或读取
const UNSAFE_PROTO_KEYS = new Set(['__proto__', 'constructor', 'prototype'])

// 合法页面标识与本地存储键格式
const SAFE_PAGE_ID_RE = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$/
const SAFE_STORAGE_KEY_RE = /^[a-zA-Z0-9_.:-]{1,64}$/

// audio_play 防快速连点回切竞态的模块级递增纪元
let audioPlayEpoch = 0

// 按租户隔离的轻量本地存储内存缓存与订阅者集合
const tenantStorageCache = new Map<string, Record<string, any>>()
const tenantStorageListeners = new Set<() => void>()

/** 订阅租户本地存储变更（storage_set / storage_remove 时触发） */
export function subscribeTenantStorage(listener: () => void): () => void {
  if (typeof listener !== 'function') return () => {}
  tenantStorageListeners.add(listener)
  return () => {
    tenantStorageListeners.delete(listener)
  }
}

/** 通知所有租户本地存储订阅者 */
function notifyTenantStorageListeners(): void {
  tenantStorageListeners.forEach((listener) => {
    try {
      listener()
    } catch {
      // 忽略单个订阅者异常，避免阻断其他订阅者更新
    }
  })
}

/** 按租户懒加载内存缓存 */
function loadTenantStorageCache(appId: string): Record<string, any> {
  const existing = tenantStorageCache.get(appId)
  if (existing) return existing
  const snapshot: Record<string, any> = {}
  const prefix = `sdui_kv_${appId}_`
  try {
    const info = typeof Taro.getStorageInfoSync === 'function' ? Taro.getStorageInfoSync() : null
    const keys: string[] = Array.isArray(info?.keys) ? info.keys : []
    for (const fullKey of keys) {
      if (typeof fullKey !== 'string' || !fullKey.startsWith(prefix)) continue
      const rawKey = fullKey.slice(prefix.length)
      if (!rawKey || UNSAFE_PROTO_KEYS.has(rawKey)) continue
      try {
        snapshot[rawKey] = Taro.getStorageSync(fullKey)
      } catch {
        // 忽略单个键读取异常
      }
    }
  } catch {
    // 忽略非小程序环境或存储信息不可用异常
  }
  tenantStorageCache.set(appId, snapshot)
  return snapshot
}

/**
 * 读取当前租户隔离的本地持久化快照，供页面容器注入 $storage 作用域
 */
export function getTenantStorageSnapshot(): Record<string, any> {
  const appId = getCurrentAppId() || 'default'
  return { ...loadTenantStorageCache(appId) }
}

/** 判断路径是否按 / 边界命中前缀 */
function matchesPathPrefix(pathname: string, prefix: string): boolean {
  if (prefix.endsWith('/')) {
    return pathname.startsWith(prefix)
  }
  return pathname === prefix || pathname.startsWith(`${prefix}/`)
}

/** 判断相对请求地址是否落在受控业务路由白名单内 */
function isAllowedRelativeAPI(targetUrl: string): boolean {
  if (!targetUrl || typeof targetUrl !== 'string') return false
  if (!targetUrl.startsWith('/') || targetUrl.startsWith('//')) return false
  // 提取纯 pathname（去除 query 与 hash）
  const cutIdx = targetUrl.search(/[?#]/)
  const pathname = cutIdx >= 0 ? targetUrl.slice(0, cutIdx) : targetUrl
  // 拒绝路径穿越、反斜杠、双斜杠、编码穿越与控制字符
  if (
    /[\x00-\x1f\x7f]/.test(pathname) ||
    pathname.includes('..') ||
    pathname.includes('\\') ||
    pathname.includes('//') ||
    /%2e/i.test(pathname) ||
    /%2f/i.test(pathname)
  ) {
    return false
  }
  if (DENIED_RELATIVE_API_PREFIXES.some((prefix) => matchesPathPrefix(pathname, prefix))) {
    return false
  }
  return ALLOWED_RELATIVE_API_PREFIXES.some((prefix) => matchesPathPrefix(pathname, prefix))
}

// 动态请求头严格黑名单（小写匹配）：拦截凭证、租户、代理、传输控制与 SDUI 内部协议头
const BLOCKED_REQUEST_HEADERS = new Set([
  'authorization',
  'cookie',
  'x-wx-appid',
  'x-app-id',
  'host',
  'x-forwarded-for',
  'x-real-ip',
  'x-forwarded-host',
  'origin',
  'referer',
  'content-length',
  'transfer-encoding',
  'connection',
  'proxy-authorization',
  'content-type',
  'x-sdui-version',
  'x-client-version',
  'x-client-capabilities',
  'x-admin-token',
  'x-mcp-token'
])

const SAFE_HEADER_KEY_RE = /^[a-zA-Z0-9-]+$/
const UNSAFE_HEADER_VALUE_RE = /[\r\n\x00-\x1f\x7f]/
const MAX_HEADER_VALUE_LEN = 2048

/** 严格净化动态自定义请求头：校验键名字符集、拦截黑名单头、拒绝控制字符与超长值 */
export function sanitizeRequestHeaders(
  value: unknown,
  options?: { allowContentType?: boolean }
): Record<string, string> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  const allowContentType = options?.allowContentType === true
  const headers: Record<string, string> = {}
  Object.entries(value as Record<string, unknown>).forEach(([rawKey, item]) => {
    const key = String(rawKey || '').trim()
    if (!key || !SAFE_HEADER_KEY_RE.test(key)) return
    const lowerKey = key.toLowerCase()
    if (BLOCKED_REQUEST_HEADERS.has(lowerKey) && !(allowContentType && lowerKey === 'content-type')) return
    if (typeof item !== 'string' && typeof item !== 'number') return
    const strVal = String(item)
    if (strVal.length > MAX_HEADER_VALUE_LEN || UNSAFE_HEADER_VALUE_RE.test(strVal)) return
    headers[key] = strVal
  })
  return headers
}

/**
 * 安全深度读取对象属性
 */
function getByPath(obj: any, path: string): any {
  if (obj === undefined || obj === null) return undefined
  if (!path) return obj
  const parts = path.split('.')
  let curr = obj
  for (const p of parts) {
    // 阻断原型链危险键读取，避免绑定表达式越界访问内部原型
    if (UNSAFE_PROTO_KEYS.has(p)) return undefined
    if (curr == null || typeof curr !== 'object') return undefined
    if (!Object.prototype.hasOwnProperty.call(curr, p)) return undefined
    curr = curr[p]
  }
  return curr
}

/**
 * 判断对象是否为受控绑定描述（仅允许 { path: "$scope.xxx", pipes?: [...] }，避免把含 path 字段的普通业务对象如 /api/v1/data/query 请求体误判为绑定）
 */
function isBindingDescriptor(val: any): boolean {
  if (!val || typeof val !== 'object' || Array.isArray(val)) return false
  if (typeof val.path !== 'string' || !isKnownScopedPath(val.path)) return false
  return Object.keys(val).every((k) => k === 'path' || k === 'pipes')
}

/**
 * 受控绑定路径求值辅助函数
 * 支持解析 $entity.*, $data.*, $app.*, $query.*, $item.*, $state.*, $result.* 及受控 Safe Pipes
 */
export function resolveBindingValue(val: any, context?: ActionContext): any {
  if (val == null) return val

  // 1. 处理显式对象路径形式: { path: "$entity.title", pipes?: [...] }
  if (isBindingDescriptor(val)) {
    const baseVal = resolvePathString(val.path, context)
    if (Array.isArray(val.pipes) && val.pipes.length > 0) {
      return applyPipes(baseVal, val.pipes, (p) => resolvePathString(p, context))
    }
    return baseVal
  }

  // 2. 处理直接字符串路径形式: "$entity.title", "{{$data.x | format_wan}}" 或内嵌插值文本
  if (typeof val === 'string') {
    if (val.startsWith('$') && isKnownScopedPath(val.split('|')[0].trim())) {
      if (val.includes('|')) {
        return evaluatePipeExpression(val, (p) => resolvePathString(p, context))
      }
      return resolvePathString(val, context)
    }
    if (val.startsWith('{{') && val.endsWith('}}') && !val.slice(2, -2).includes('{{')) {
      const expr = val.slice(2, -2).trim()
      if (expr.includes('|')) {
        return evaluatePipeExpression(expr, (p) => resolvePathString(p, context))
      }
      return resolvePathString(expr, context)
    }
    if (val.includes('{{') && val.includes('}}')) {
      return val.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_match, rawExpr) => {
        const expr = String(rawExpr || '').trim()
        const resolved = expr.includes('|')
          ? evaluatePipeExpression(expr, (p) => resolvePathString(p, context))
          : resolvePathString(expr, context)
        if (resolved !== undefined && resolved !== null) return String(resolved)
        return ''
      })
    }
  }

  return val
}

function resolvePathString(path: string, context?: ActionContext): any {
  if (!path || !path.startsWith('$')) return undefined
  const segments = path.split('.')
  const root = segments[0]
  const rawRoot = root.slice(1)
  if (!rawRoot || UNSAFE_PROTO_KEYS.has(rawRoot) || UNSAFE_PROTO_KEYS.has(root)) return undefined
  const ctx = context as Record<string, any> | undefined
  if (!ctx) return undefined

  // 支持 context 中以 $xxx 或无 $ 存储的顶层作用域对象，阻断原型链穿透
  const scopeVal = Object.prototype.hasOwnProperty.call(ctx, root)
    ? ctx[root]
    : Object.prototype.hasOwnProperty.call(ctx, rawRoot)
      ? ctx[rawRoot]
      : undefined
  if (scopeVal === undefined || scopeVal === null) return undefined
  return getByPath(scopeVal, path.slice(root.length + 1))
}

/**
 * 递归解析对象/数组中的所有绑定值
 */
export function resolveObjectBindings(target: any, context?: ActionContext): any {
  if (target == null) return target

  // 若自身是绑定描述
  if (isBindingDescriptor(target)) {
    return resolveBindingValue(target, context)
  }

  if (typeof target === 'string') {
    return resolveBindingValue(target, context)
  }

  if (Array.isArray(target)) {
    return target.map((item) => resolveObjectBindings(item, context))
  }

  if (typeof target === 'object') {
    const result: Record<string, any> = {}
    for (const k of Object.keys(target)) {
      // 阻断原型污染：危险键直接丢弃，不做普通赋值
      if (UNSAFE_PROTO_KEYS.has(k)) continue
      result[k] = resolveObjectBindings(target[k], context)
    }
    return result
  }

  return target
}

/** 解析当前动作载荷，保留级联动作到实际执行时再按最新结果求值。 */
function resolveActionPayload(payload: Record<string, any>, context?: ActionContext): Record<string, any> {
  const resolved: Record<string, any> = {}
  Object.keys(payload || {}).forEach((key) => {
    // 阻断原型污染：危险键直接丢弃
    if (UNSAFE_PROTO_KEYS.has(key)) return
    resolved[key] = key === 'on_success' || key === 'on_error' || key === 'on_accept' || key === 'on_reject' || key === 'on_complete' || key === 'on_valid' || key === 'on_invalid' || key === 'fallback_action' || key === 'endpoint'
      ? payload[key]
      : resolveObjectBindings(payload[key], context)
  })
  return resolved
}

/**
 * 统一写入页面状态并同步动作上下文
 * 嵌套路径（如 form.user.name）优先走 updateStatePath，避免顶层 updateState 覆盖父对象；
 * 返回值是最新状态快照，供级联动作立即读取。
 */
function writeActionState(context: ActionContext | undefined, key: string, value: any): Record<string, any> {
  const segments = splitStatePath(key)
  if (segments.length === 0) return context?.state || {}
  const nextState = setStatePath(context?.state || {}, key, value)
  if (context) context.state = nextState
  if (segments.length > 1 && context?.updateStatePath) {
    context.updateStatePath(key, value)
  } else {
    context?.updateState?.(key, value)
  }
  return nextState
}

// 属于嵌套子积木/插槽/动作的结构键：跳过提前绑定求值，交由子积木或触发时解析
const STRUCTURAL_PROP_KEYS = new Set([
  'children',
  'blocks',
  'template',
  'empty_node',
  // 模板型 props：内部绑定必须在各自循环/字段作用域内求值，父容器不得提前消费
  'start_template',
  'end_template',
  'header_template',
  'item_template',
  'label_template',
  'loading',
  'empty',
  'error',
  'fallback',
  'slots',
  'action',
  'change_action',
  'confirm_action',
  'close_action',
  'longpress_action',
  'scroll_to_lower_action',
  'scroll_to_upper_action',
  'refresher_action',
  'load_more_action',
  'blur_action',
  'focus_action',
  'column_change_action',
  'changing_action'
])

/**
 * 解析 block 属性但保留嵌套子 block 与动作结构键，避免父容器提前消费子项的 $item/$state 绑定。
 */
export function resolveBlockPropsBindings(props: Record<string, any>, context: ActionContext | undefined, _blockType?: string): Record<string, any> {
  const resolve = (value: any): any => {
    if (value == null) return value
    if (Array.isArray(value)) return value.map(item => resolve(item))
    if (typeof value === 'object') {
      if (isBindingDescriptor(value)) {
        return resolveBindingValue(value, context)
      }
      const result: Record<string, any> = {}
      Object.keys(value).forEach((key) => {
        // 阻断原型污染：危险键直接丢弃
        if (UNSAFE_PROTO_KEYS.has(key)) return
        // 跳过明确的子积木/插槽/动作结构键及任意 *_action 后缀键，保留原始定义
        if (STRUCTURAL_PROP_KEYS.has(key) || /_action$/.test(key)) {
          result[key] = value[key]
          return
        }
        result[key] = resolve(value[key])
      })
      return result
    }
    return resolveObjectBindings(value, context)
  }
  return resolve(props) || {}
}

// 单个 repeat 积木默认最大展开项数；服务端发布门禁限制 repeat.items，这里兜住 $entity 等动态路径的超大数组
export const MAX_REPEAT_ITEMS = 200
// 单个 repeat 积木显式声明 max_items 时允许的绝对上限，防止极端数据拖垮小程序
export const MAX_REPEAT_ITEMS_HARD_CAP = 1000

/** 解析循环渲染条数上限：默认 200，显式传入正整数 max_items 时最高放宽至 1000。 */
export function resolveRepeatMaxItems(rawMax: unknown): number {
  const parsed = Number(rawMax)
  if (!Number.isFinite(parsed) || parsed <= 0) {
    return MAX_REPEAT_ITEMS
  }
  return Math.min(Math.floor(parsed), MAX_REPEAT_ITEMS_HARD_CAP)
}

/** 截断 repeat 展开列表，避免超大动态数组一次渲染拖垮小程序。 */
export function capRepeatItems<T>(items: T[], max = MAX_REPEAT_ITEMS): T[] {
  const safeMax = resolveRepeatMaxItems(max)
  return Array.isArray(items) && items.length > safeMax ? items.slice(0, safeMax) : items
}

/**
 * 解析协议里的真假标志（has_more / show_footer 等）。
 * 模板绑定可能产出布尔、数字或字符串，直接 Boolean() 会把 "false" 误判为真，
 * 因此只认白名单里的真值写法，其余按 fallback 处理。
 */
export function resolveBooleanFlag(value: unknown, fallback = false): boolean {
  if (value === undefined || value === null) return fallback
  if (typeof value === 'boolean') return value
  if (typeof value === 'number') return Number.isFinite(value) ? value !== 0 : fallback
  if (typeof value === 'string') {
    const normalized = value.trim().toLowerCase()
    if (!normalized) return fallback
    if (normalized === 'true' || normalized === '1' || normalized === 'yes' || normalized === 'on') return true
    if (normalized === 'false' || normalized === '0' || normalized === 'no' || normalized === 'off') return false
    return fallback
  }
  return Boolean(value)
}

/** 合并分页追加列表；当提供 dedupeKey 时按该字段去重并保持原有顺序。 */
export function mergeAppendedItems<T>(prevArr: T[], nextArr: T[], dedupeKey?: string): T[] {
  const safePrev = Array.isArray(prevArr) ? prevArr : []
  const safeNext = Array.isArray(nextArr) ? nextArr : []
  const key = typeof dedupeKey === 'string' ? dedupeKey.trim() : ''
  if (!key || UNSAFE_PROTO_KEYS.has(key)) {
    return [...safePrev, ...safeNext]
  }
  const seen = new Set<string>()
  const merged: T[] = []
  const pushWithDedupe = (item: T) => {
    if (item && typeof item === 'object' && !Array.isArray(item)) {
      const rawVal = (item as Record<string, any>)[key]
      if (rawVal !== undefined && rawVal !== null && String(rawVal) !== '') {
        const idStr = String(rawVal)
        if (seen.has(idStr)) return
        seen.add(idStr)
      }
    }
    merged.push(item)
  }
  safePrev.forEach(pushWithDedupe)
  safeNext.forEach(pushWithDedupe)
  return merged
}

// 块级动作互斥锁：同一积木的同类请求在途时拒绝重复触发，避免双击生成重复订单
const inFlightActions = new Set<string>()

/** 尝试获取块级动作锁；无块上下文时不加锁，重复触发返回 busy。 */
function tryAcquireActionLock(context: ActionContext | undefined, key: string): { key: string; busy: boolean } {
  const blockId = String((context as any)?.__block_id || '')
  if (!blockId) return { key: '', busy: false }
  const lockKey = `${blockId}:${key}`
  if (inFlightActions.has(lockKey)) return { key: '', busy: true }
  inFlightActions.add(lockKey)
  return { key: lockKey, busy: false }
}

/** 创建支付订单、调起微信支付并轮询确认后端状态；data 为 sku 或购物车 items。 */
async function runPaymentFlow(data: Record<string, any>, idempotencyKey: string): Promise<{ result: any; orderStatus: string }> {
  const result = await request<any>({ url: '/api/v1/payment/orders', method: 'POST', data: { ...data, idempotency_key: idempotencyKey } })
  const payment = result?.payment || result
  if (!payment || !['timeStamp', 'nonceStr', 'package', 'paySign'].every((key) =>
    (typeof payment[key] === 'string' || (key === 'timeStamp' && typeof payment[key] === 'number')) && String(payment[key]).trim() !== ''
  )) {
    throw new Error('服务端返回的支付参数不完整')
  }
  await Taro.requestPayment({
    timeStamp: String(payment.timeStamp),
    nonceStr: String(payment.nonceStr),
    package: String(payment.package),
    signType: payment.signType || 'RSA',
    paySign: String(payment.paySign)
  } as any)
  const outTradeNo = String(result?.order?.out_trade_no || '')
  let orderStatus = 'pending'
  if (outTradeNo) {
    // 支付回调是异步的，短暂轮询后端状态，避免只相信客户端回调。
    for (let attempt = 0; attempt < 4; attempt += 1) {
      if (attempt > 0) await new Promise((resolve) => setTimeout(resolve, 500))
      try {
        const order = await request<any>({ url: `/api/v1/payment/orders/${encodeURIComponent(outTradeNo)}` })
        orderStatus = String(order?.status || 'pending')
        if (orderStatus === 'paid') break
      } catch (_) {
        // 支付成功后查询失败不应覆盖微信支付结果，下一次尝试继续确认。
      }
    }
  }
  return { result, orderStatus }
}

// 动作级联链最大执行深度熔断阈值，防止协议配置出环或超深导致死循环
const MAX_ACTION_CHAIN_DEPTH = 32

// 允许位于 subscribe_message 之前的纯同步动作白名单（不含任何 await）
const SYNC_SAFE_ACTION_TYPES = new Set([
  'set_state',
  'toggle_state',
  'reset_state',
  'batch_state',
  'append_list',
  'prepend_list',
  'remove_list_item',
  'update_list_item',
  'storage_set',
  'storage_get',
  'storage_remove',
  'set_app_state',
  'toast',
  'vibrate',
  'show_loading',
  'hide_loading',
  'show_error_state',
  'show_empty_state',
  'show_loading_state',
  'reset_block_state',
  'refresh'
])

/** 同步首拍发起的订阅请求句柄 */
interface PrestartedSubscribe {
  skipped: boolean
  payload: Record<string, any>
  tmplIds: string[]
  isWeapp: boolean
  subscribePromise: Promise<Record<string, any>> | null
}

/**
 * 批量分发积木事件动作列表 (支持 events.tap 动作序列按序执行、前置失败安全阻断与上下文流转管道)
 */
export async function dispatchEvents(events?: Record<string, BlockAction[] | BlockAction>, eventName = 'tap', context?: ActionContext): Promise<any> {
  if (!events) return undefined
  const target = events[eventName]
  if (!target) return undefined

  // 深度熔断：级联链超过上限时安全阻断后续执行，避免死循环或未捕获异常
  const chainDepth = Number((context as any)?.__chain_depth) || 0
  if (chainDepth >= MAX_ACTION_CHAIN_DEPTH) {
    console.error('[SDUI 动作熔断] 级联链嵌套超过上限，已停止执行后续动作')
    return false
  }

  let currentContext: ActionContext = { ...context, __chain_depth: chainDepth } as ActionContext
  let lastResult: any = currentContext.result

  if (Array.isArray(target)) {
    // 同步 TAP 手势保护：先识别首位（或纯同步动作之后）的至多 1 个 subscribe_message，
    // 同步执行前置纯同步动作更新上下文后，再在首拍同步触发 requestSubscribeMessage
    let prestartedIndex = -1
    let prestartedSub: PrestartedSubscribe | null = null
    let syncExecutedEnd = 0
    let allPrecedingSync = true
    for (let i = 0; i < target.length; i++) {
      const act = target[i]
      if (!act) continue
      if (act.type === 'subscribe_message') {
        if (allPrecedingSync && !act.confirm && !act.require_auth) {
          // 同步执行前置纯同步动作（如 set_state / set_app_state），仅当全部前置动作均可同步预执行完毕才预启订阅
          let allPreExecuted = true
          for (let j = 0; j < i; j++) {
            const preAct = target[j]
            if (!preAct) continue
            const preCondition = (preAct as any).when ?? (preAct as any).condition
            if (preCondition && !evaluateCondition(preCondition, currentContext)) {
              syncExecutedEnd = j + 1
              continue
            }
            const prePayload = resolveObjectBindings(preAct.payload || {}, currentContext)
            const preType = String(preAct.type)
            if (preType === 'set_state') {
              const key = String(prePayload.key || prePayload.name || prePayload.target || '').trim()
              const val = prePayload.value !== undefined ? prePayload.value : prePayload.val
              if (key && !UNSAFE_PROTO_KEYS.has(key)) {
                currentContext.updateState?.(key, val)
                currentContext = {
                  ...currentContext,
                  state: { ...(currentContext.state || {}), [key]: val }
                }
              }
            } else if (preType === 'set_app_state') {
              const statePath = String(prePayload.path || prePayload.key || prePayload.name || '').trim()
              const stateVal = prePayload.value !== undefined ? prePayload.value : prePayload.val
              if (statePath) {
                appStore.set(statePath, stateVal)
                currentContext = {
                  ...currentContext,
                  app: appStore.getSnapshot()
                }
              }
            } else {
              // 遇到未支持同步预执行的动作，放弃预启订阅，留待主循环按序执行
              allPreExecuted = false
              break
            }
            syncExecutedEnd = j + 1
          }
          if (allPreExecuted) {
            prestartedIndex = i
            prestartedSub = startSubscribeRequest(act, currentContext)
            // 防止前置动作阻断时未消费的 subscribePromise 产生 unhandledRejection
            prestartedSub.subscribePromise?.catch(() => {})
          }
        }
        break
      }
      if (act.confirm || act.require_auth || !SYNC_SAFE_ACTION_TYPES.has(String(act.type))) {
        allPrecedingSync = false
        break
      }
    }

    for (let i = syncExecutedEnd; i < target.length; i++) {
      const action = target[i]
      const actResult =
        i === prestartedIndex && prestartedSub
          ? await consumeSubscribeRequest(action, prestartedSub, currentContext)
          : await dispatchAction(action, currentContext)
      // 若关键动作执行失败或用户取消，阻断后续强依赖的动作序列（包括未消费的订阅回调链）
      if (actResult === false) {
        return false
      }
      if (actResult !== undefined) {
        lastResult = actResult
        currentContext = {
          ...currentContext,
          result: actResult
        }
      }
    }
  } else {
    lastResult = await dispatchAction(target, currentContext)
  }
  return lastResult
}

/** 将单个动作对象或动作数组规整为标准动作列表 */
function normalizeActionList(raw: any): BlockAction[] {
  if (Array.isArray(raw)) return raw.filter((item) => item && typeof item === 'object' && item.type)
  if (raw && typeof raw === 'object' && raw.type) return [raw as BlockAction]
  return []
}

/** 同步提取订阅消息模板 ID 列表（兼容字符串与字符串数组，去重并限制最多 3 个） */
function extractSubscribeTemplateIds(payload: Record<string, any>): string[] {
  const candidates = [
    payload.tmpl_ids,
    payload.template_ids,
    payload.template_id,
    payload.tmpl_id,
    payload.tmplId
  ]
  for (const raw of candidates) {
    if (Array.isArray(raw)) {
      const list = Array.from(new Set(raw.map((id) => String(id || '').trim()).filter(Boolean))).slice(0, 3)
      if (list.length > 0) return list
    } else if (typeof raw === 'string' && raw.trim()) {
      return [raw.trim()]
    }
  }
  return []
}

/**
 * 同步首拍发起微信订阅消息请求（绝不在此前 await，且不执行任何回调链）
 */
function startSubscribeRequest(action: BlockAction, context?: ActionContext): PrestartedSubscribe {
  const subscribeCond = action.when ?? action.condition
  if (subscribeCond && !evaluateCondition(subscribeCond, context || {})) {
    return { skipped: true, payload: {}, tmplIds: [], isWeapp: false, subscribePromise: null }
  }

  const payload = resolveActionPayload(action.payload || {}, context)
  const tmplIds = extractSubscribeTemplateIds(payload)
  const isWeapp = Taro.getEnv() === Taro.ENV_TYPE.WEAPP

  let subscribePromise: Promise<Record<string, any>> | null = null
  if (tmplIds.length > 0 && isWeapp) {
    subscribePromise = new Promise<Record<string, any>>((resolve, reject) => {
      try {
        const maybePromise = Taro.requestSubscribeMessage({
          tmplIds,
          success: (res: any) => resolve(res || {}),
          fail: (err: any) => reject(err)
        } as any)
        if (maybePromise && typeof (maybePromise as any).then === 'function') {
          ;(maybePromise as Promise<any>).then(
            (res) => resolve(res || {}),
            (err) => reject(err)
          )
        }
      } catch (syncErr) {
        reject(syncErr)
      }
    })
  }

  return { skipped: false, payload, tmplIds, isWeapp, subscribePromise }
}

/**
 * 使用最新上下文消费订阅消息结果并按序派发 on_accept / on_reject / on_complete 回调链
 */
async function consumeSubscribeRequest(
  action: BlockAction,
  started: PrestartedSubscribe,
  context?: ActionContext
): Promise<any> {
  if (started.skipped) {
    return undefined
  }

  const { payload, tmplIds, isWeapp, subscribePromise } = started
  const onAcceptActions = normalizeActionList(action.on_accept ?? payload.on_accept)
  const onRejectActions = normalizeActionList(action.on_reject ?? payload.on_reject)
  const onSuccessActions = normalizeActionList(action.on_success ?? payload.on_success)
  const onErrorActions = normalizeActionList(action.on_error ?? payload.on_error)
  const onCompleteActions = normalizeActionList(action.on_complete ?? payload.on_complete)
  const isSilent = payload.silent === true

  if (tmplIds.length === 0) {
    console.warn('subscribe_message 缺少模板 ID (template_id / tmpl_ids)')
    if (onCompleteActions.length > 0) {
      await dispatchEvents({ tap: onCompleteActions }, 'tap', context)
    }
    return false
  }

  if (!isWeapp || !subscribePromise) {
    if (!isSilent && onCompleteActions.length === 0) {
      Taro.showToast({
        title: payload.unsupported_toast || '请在微信客户端内完成消息订阅',
        icon: 'none'
      })
    }
    if (onCompleteActions.length > 0) {
      await dispatchEvents({ tap: onCompleteActions }, 'tap', context)
    }
    return context?.result
  }

  let actionSuccess = true
  let actionResult: any = undefined
  let finalContext: ActionContext = { ...context }

  try {
    const res = await subscribePromise
    actionResult = res
    const acceptedIds = tmplIds.filter((id) => res && res[id] === 'accept')
    const rejectedIds = tmplIds.filter((id) => !res || res[id] !== 'accept')
    const acceptedCount = acceptedIds.length

    finalContext = {
      ...context,
      state: { ...(context?.state || {}) },
      updateState: (key: string, value: any) => {
        finalContext.state = { ...(finalContext.state || {}), [key]: value }
        context?.updateState?.(key, value)
      },
      result: res,
      $accepted_template_ids: acceptedIds,
      accepted_template_ids: acceptedIds,
      $accepted_count: acceptedCount,
      accepted_count: acceptedCount,
      $rejected_template_ids: rejectedIds,
      rejected_template_ids: rejectedIds,
      $subscribe_result: res,
      subscribe_result: res
    } as ActionContext

    if (acceptedCount > 0) {
      if (onAcceptActions.length > 0) {
        if (isSilent && onCompleteActions.length > 0) {
          // 搭便车静默累次模式：不让后台 HTTP 累次上报阻塞主业务跳转，彻底消除点击后停留 1~2 秒才翻页的卡顿
          void dispatchEvents({ tap: onAcceptActions }, 'tap', finalContext).catch(() => {})
        } else if ((await dispatchEvents({ tap: onAcceptActions }, 'tap', finalContext)) === false) {
          actionSuccess = false
        }
      } else if (onSuccessActions.length > 0) {
        if ((await dispatchEvents({ tap: onSuccessActions }, 'tap', finalContext)) === false) {
          actionSuccess = false
        }
      } else if (!isSilent && onCompleteActions.length === 0) {
        Taro.showToast({
          title: payload.toast || '订阅完成',
          icon: 'success'
        })
      }
    } else {
      if (onRejectActions.length > 0) {
        if ((await dispatchEvents({ tap: onRejectActions }, 'tap', finalContext)) === false) {
          actionSuccess = false
        }
      } else if (onSuccessActions.length > 0) {
        // 兼容旧协议：未配置 on_reject 但配置了 on_success 时继续执行 on_success
        if ((await dispatchEvents({ tap: onSuccessActions }, 'tap', finalContext)) === false) {
          actionSuccess = false
        }
      }
    }
  } catch (err: any) {
    actionSuccess = false
    finalContext = {
      ...context,
      error: err,
      $accepted_template_ids: [],
      accepted_template_ids: [],
      $accepted_count: 0,
      accepted_count: 0,
      $rejected_template_ids: tmplIds,
      rejected_template_ids: tmplIds,
      $subscribe_result: err,
      subscribe_result: err
    } as ActionContext

    if (onErrorActions.length > 0) {
      await dispatchEvents({ tap: onErrorActions }, 'tap', finalContext)
    } else if (!isSilent) {
      console.error('订阅消息失败:', err)
      Taro.showToast({
        title: '已取消订阅或订阅未成功',
        icon: 'none'
      })
    }
  }

  // 搭便车不阻断核心保障：无论接受、拒绝还是 API 报错，均执行 on_complete 主业务链
  if (onCompleteActions.length > 0) {
    if ((await dispatchEvents({ tap: onCompleteActions }, 'tap', finalContext)) === false) {
      return false
    }
    return actionResult !== undefined ? actionResult : true
  }

  return actionSuccess ? (actionResult !== undefined ? actionResult : context?.result) : false
}

/**
 * 同步 TAP 手势订阅消息引擎：
 * 微信硬规则要求 requestSubscribeMessage 必须在 tap 事件同步调用栈（任何 await 之前）直接发起。
 */
function runSubscribeMessageAction(action: BlockAction, context?: ActionContext): Promise<any> {
  const started = startSubscribeRequest(action, context)
  return consumeSubscribeRequest(action, started, context)
}

/** 解析非负整数索引（兼容数字与非负整数字符串） */
function parseNonNegativeIntIndex(value: unknown): number | undefined {
  if (typeof value === 'number' && Number.isInteger(value) && value >= 0) {
    return value
  }
  if (typeof value === 'string') {
    const trimmed = value.trim()
    if (/^\d+$/.test(trimmed)) {
      const parsed = Number(trimmed)
      if (Number.isSafeInteger(parsed) && parsed >= 0) return parsed
    }
  }
  return undefined
}

/**
 * 万能原子交互动作分发器 (Action Dispatcher)
 * 支持登录拦截、跨小程序矩阵互跳、微信视频号原生拉起、剪贴板震动与多页面路由流转
 */
export async function dispatchAction(action?: BlockAction | BlockAction[], context?: ActionContext): Promise<any> {
  if (!action) return undefined
  if (Array.isArray(action)) {
    return dispatchEvents({ tap: action }, 'tap', context)
  }
  if (!action.type) return undefined

  // 统一递归深度熔断守卫：覆盖所有动作分发、fallback_action、响应拦截器与级联回调链
  const chainDepth = Number((context as any)?.__chain_depth) || 0
  if (chainDepth >= MAX_ACTION_CHAIN_DEPTH) {
    console.error('[SDUI 动作熔断] 级联链嵌套超过上限，已停止执行后续动作')
    return false
  }
  const nextChainDepth = chainDepth + 1
  const nextDepthContext = (extra?: Partial<ActionContext> & Record<string, any>): ActionContext =>
    ({ ...context, ...extra, __chain_depth: nextChainDepth } as ActionContext)

  // 同步 TAP 手势保护：无 confirm/require_auth 时禁止插入任何 await，直接同步发起 Taro.requestSubscribeMessage
  if (action.type === 'subscribe_message' && !action.confirm && !action.require_auth) {
    return runSubscribeMessageAction(action, nextDepthContext())
  }

  // 1. 动作执行前置受控条件求值 (同时支持 when 与 condition)
  const actionCond = action.when ?? action.condition
  if (actionCond) {
    const isMet = evaluateCondition(actionCond, context || {})
    if (!isMet) {
      return undefined
    }
  }

  // 2. 交互前置二次确认弹窗 (confirm)
  if (action.confirm) {
    const title = action.confirm.title || '操作提示'
    const content = action.confirm.message || action.confirm.content || '确认执行此操作？'
    const confirmText = action.confirm.confirm_text || '确定'
    const cancelText = action.confirm.cancel_text || '取消'
    const modalRes = await Taro.showModal({
      title,
      content,
      confirmText,
      cancelText
    })
    if (!modalRes.confirm) {
      return false
    }
  }

  // 3. 拦截动作级登录鉴权 (未登录时先走免密登录闭环)
  if (action.require_auth) {
    const isAuthed = await ensureSession()
    if (!isAuthed) {
      Taro.showToast({
        title: '请先完成微信授权登录',
        icon: 'none'
      })
      return false
    }
  }

  // 配置了 confirm/require_auth 前置门控的 subscribe_message 在门控通过后执行
  if (action.type === 'subscribe_message') {
    return runSubscribeMessageAction(action, nextDepthContext())
  }

  const payload = resolveActionPayload(action.payload || {}, context)
  let actionSuccess = true
  let successChainHandled = false
  let actionResult: any = undefined

  try {
    // 5. 根据标准动作类型执行对应业务逻辑（强转 string 以兼容扩展音频快捷动作类型）
    const actionType = String(action.type)
    switch (actionType) {
      // 强制触发登录授权（纯 SDUI 2.0 标准名）
      case 'wechat_login': {
        if (!(await ensureSession())) throw new Error('微信登录授权未完成')
        break
      }

    // 复制内容至系统剪贴板 (带震动反馈与 Toast 引导)
    case 'copy_text': {
      let textToCopy = payload.text || payload.content || payload.path || ''

      // 智能兜底: 若未显式提取出文本，但上下文中存在执行结果兑换码，则自动提取该兑换码
      if (!textToCopy && context?.result) {
        if (typeof context.result === 'object' && context.result.code) {
          textToCopy = context.result.code
        } else if (typeof context.result === 'string') {
          textToCopy = context.result
        }
      }

      if (!textToCopy) {
        Taro.showToast({ title: '暂无可复制内容', icon: 'none' })
        actionSuccess = false
        break
      }

      actionResult = textToCopy
      await Taro.setClipboardData({ data: String(textToCopy) })
      Taro.vibrateShort({ type: 'medium' })
      const toastText = payload.toast || `已成功复制: ${textToCopy}`
      Taro.showToast({ title: toastText, icon: 'none', duration: 2500 })
      break
    }

    // 页面内轻提示 (Toast)
    case 'toast': {
      const msg = payload.text || payload.message || payload.title || '操作已执行'
      actionResult = msg
      Taro.showToast({
        title: String(msg),
        icon: payload.icon || 'none',
        duration: payload.duration || 2000
      })
      break
    }

    // 刷新当前页面协议与数据 (支持文档 3.8 节按 target 局部重置积木状态，无 target 时触发全页刷新)
    case 'refresh': {
      const target = payload.target
      if (target && context?.setBlockState) {
        context.setBlockState(target, 'normal')
        actionResult = { target, state: 'normal' }
      } else if (context?.refresh) {
        context.refresh()
      }
      break
    }

    // 页面响应式状态设置，原地同步消除时序竞争
    case 'set_state': {
      const stateKey = String(payload.key || payload.name || payload.target || '').trim()
      const stateVal = payload.value !== undefined ? payload.value : payload.val
      const segments = splitStatePath(stateKey)
      if (segments.length > 0) {
        if (context) {
          context.state = setStatePath(context.state || {}, stateKey, stateVal)
        }
        // 嵌套路径必须整体回写父对象，避免顶层 updateState 覆盖同级字段
        if (context?.updateStatePath && segments.length > 1) {
          context.updateStatePath(stateKey, stateVal)
        } else if (context?.updateState) {
          context.updateState(stateKey, stateVal)
        }
        actionResult = { key: stateKey, value: stateVal }
      }
      break
    }

    // 页面响应式状态反转/折叠切换
    case 'toggle_state': {
      const stateKey = String(payload.key || payload.name || payload.target || '').trim()
      const segments = splitStatePath(stateKey)
      if (segments.length > 0) {
        const curr = getStatePath(context?.state, stateKey)
        const toggled = !curr
        if (context) {
          context.state = setStatePath(context.state || {}, stateKey, toggled)
        }
        if (context?.updateStatePath && segments.length > 1) {
          context.updateStatePath(stateKey, toggled)
        } else if (context?.updateState) {
          context.updateState(stateKey, toggled)
        }
        actionResult = { key: stateKey, value: toggled }
      }
      break
    }

    // 页面响应式状态重置
    case 'reset_state': {
      const stateKey = String(payload.key || payload.name || payload.target || '').trim()
      if (stateKey && UNSAFE_PROTO_KEYS.has(stateKey)) {
        break
      }
      const resetKeys = stateKey ? [stateKey] : Object.keys(context?.state || {}).filter((k) => !UNSAFE_PROTO_KEYS.has(k))
      if (context) {
        if (stateKey) {
          context.state = { ...(context.state || {}), [stateKey]: undefined }
        } else {
          context.state = {}
        }
      }
      if (context?.updateState) {
        resetKeys.forEach((key) => context.updateState!(key, undefined))
      }
      actionResult = { reset: true }
      break
    }

    // 块级局部状态切换 (支持文档 3.8 节 show_error_state / show_empty_state / show_loading_state / reset_block_state)
    case 'show_error_state': {
      const target = payload.target
      if (target && context?.setBlockState) {
        context.setBlockState(target, 'error')
        actionResult = { target, state: 'error' }
      }
      break
    }
    case 'show_empty_state': {
      const target = payload.target
      if (target && context?.setBlockState) {
        context.setBlockState(target, 'empty')
        actionResult = { target, state: 'empty' }
      }
      break
    }
    case 'show_loading_state': {
      const target = payload.target
      if (target && context?.setBlockState) {
        context.setBlockState(target, 'loading')
        actionResult = { target, state: 'loading' }
      }
      break
    }
    case 'reset_block_state': {
      const target = payload.target
      if (target && context?.setBlockState) {
        context.setBlockState(target, 'normal')
        actionResult = { target, state: 'normal' }
      }
      break
    }

    // 批量设置多个页面响应式状态
    case 'batch_state': {
      const updates = payload.states || payload.values || payload.updates || {}
      if (updates && typeof updates === 'object' && !Array.isArray(updates)) {
        const safeUpdates: Record<string, any> = {}
        for (const [k, val] of Object.entries(updates)) {
          if (!k || isUnsafeStatePath(k)) continue
          safeUpdates[k] = val
        }
        if (Object.keys(safeUpdates).length > 0) {
          const nextState = setStatePaths(context?.state || {}, safeUpdates)
          for (const [k, val] of Object.entries(safeUpdates)) {
            const nested = splitStatePath(k).length > 1
            if (nested && context?.updateStatePath) context.updateStatePath(k, val)
            else context?.updateState?.(k, val)
          }
          if (context) context.state = nextState
          actionResult = safeUpdates
        }
      }
      break
    }

    // 向指定状态数组追加列表项（用于分页加载更多）
    case 'append_list': {
      const listKey = String(payload.key || payload.state_key || '').trim()
      const items = payload.items ?? payload.value
      if (listKey && !UNSAFE_PROTO_KEYS.has(listKey) && Array.isArray(items)) {
        const prev = Array.isArray(context?.state?.[listKey]) ? context!.state![listKey] : []
        const merged = [...prev, ...items]
        if (context) context.state = { ...(context.state || {}), [listKey]: merged }
        context?.updateState?.(listKey, merged)
        actionResult = { key: listKey, count: merged.length }
      }
      break
    }

    // 向指定状态数组头部插入列表项
    case 'prepend_list': {
      const listKey = String(payload.key || payload.state_key || '').trim()
      const rawItems = payload.items !== undefined ? payload.items : payload.value
      const items = Array.isArray(rawItems) ? rawItems : (rawItems != null ? [rawItems] : [])
      if (listKey && !UNSAFE_PROTO_KEYS.has(listKey) && items.length > 0) {
        const prev = Array.isArray(context?.state?.[listKey]) ? context!.state![listKey] : []
        const merged = [...items, ...prev]
        if (context) context.state = { ...(context.state || {}), [listKey]: merged }
        context?.updateState?.(listKey, merged)
        actionResult = { key: listKey, count: merged.length }
      }
      break
    }

    // 从指定状态数组中移除匹配项（支持 index 或 match_field/match_value 或 id）
    case 'remove_list_item': {
      const listKey = String(payload.key || payload.state_key || '').trim()
      if (listKey && !UNSAFE_PROTO_KEYS.has(listKey)) {
        const prev = Array.isArray(context?.state?.[listKey]) ? context!.state![listKey] : []
        let next = prev
        const targetIndex = parseNonNegativeIntIndex(payload.index)
        if (targetIndex !== undefined && targetIndex < prev.length) {
          next = prev.filter((_: any, i: number) => i !== targetIndex)
        } else {
          const matchField = String(payload.match_field || payload.field || (payload.id !== undefined ? 'id' : '')).trim()
          const matchValue = payload.match_value !== undefined ? payload.match_value : (payload.value !== undefined ? payload.value : payload.id)
          if (matchValue !== undefined && matchValue !== null) {
            if (matchField && !UNSAFE_PROTO_KEYS.has(matchField)) {
              next = prev.filter((item: any) => !(item && typeof item === 'object' && Object.prototype.hasOwnProperty.call(item, matchField) && String(item[matchField]) === String(matchValue)))
            } else if (!matchField) {
              next = prev.filter((item: any) => String(item) !== String(matchValue))
            }
          }
        }
        if (context) context.state = { ...(context.state || {}), [listKey]: next }
        context?.updateState?.(listKey, next)
        actionResult = { key: listKey, count: next.length }
      }
      break
    }

    // 更新指定状态数组中的匹配项（支持 index 或 match_field/match_value 或 id）
    case 'update_list_item': {
      const listKey = String(payload.key || payload.state_key || '').trim()
      const patch = payload.patch ?? payload.value
      if (listKey && !UNSAFE_PROTO_KEYS.has(listKey) && patch !== undefined) {
        const prev = Array.isArray(context?.state?.[listKey]) ? context!.state![listKey] : []
        const applyPatch = (item: any): any => {
          if (item && typeof item === 'object' && !Array.isArray(item) && patch && typeof patch === 'object' && !Array.isArray(patch)) {
            const safePatch: Record<string, any> = {}
            for (const [k, v] of Object.entries(patch)) {
              if (!UNSAFE_PROTO_KEYS.has(k)) safePatch[k] = v
            }
            return { ...item, ...safePatch }
          }
          return patch
        }
        let next = prev
        const targetIndex = parseNonNegativeIntIndex(payload.index)
        if (targetIndex !== undefined && targetIndex < prev.length) {
          next = prev.map((item: any, i: number) => (i === targetIndex ? applyPatch(item) : item))
        } else {
          const matchField = String(payload.match_field || payload.field || (payload.id !== undefined ? 'id' : '')).trim()
          const matchValue = payload.match_value !== undefined ? payload.match_value : payload.id
          if (matchField && !UNSAFE_PROTO_KEYS.has(matchField) && matchValue !== undefined && matchValue !== null) {
            next = prev.map((item: any) =>
              item && typeof item === 'object' && Object.prototype.hasOwnProperty.call(item, matchField) && String(item[matchField]) === String(matchValue)
                ? applyPatch(item)
                : item
            )
          }
        }
        if (context) context.state = { ...(context.state || {}), [listKey]: next }
        context?.updateState?.(listKey, next)
        actionResult = { key: listKey, count: next.length }
      }
      break
    }

    // 状态数组重排：拖拽排序与上下移动共用，from/to 越界自动收敛，不改入参
    case 'reorder_list': {
      const listKey = String(payload.key || payload.state_key || '').trim()
      const source = getStatePath(context?.state, listKey)
      if (listKey && Array.isArray(source)) {
        const from = Number(payload.from)
        const to = Number(payload.to)
        const next = moveItem(source, from, to)
        writeActionState(context, listKey, next)
        actionResult = { key: listKey, from, to, count: next.length, changed: next !== source }
      }
      break
    }

    // 表单校验：读取 $state 中的表单模型，写回错误字典与有效标记，再按结果派发后续动作
    case 'form_submit': {
      const stateKey = String(payload.state_key || payload.source || 'form').trim()
      const rules = normalizeFieldRules(payload.rules)
      const model = getFormValue(context?.state || {}, stateKey)
      const values = model && typeof model === 'object' && !Array.isArray(model) ? model : {}
      const validation = validateFormFields(rules, values)
      const errorsKey = String(payload.errors_key || `${stateKey.replace(/\./g, '_')}_errors`)
      const validKey = String(payload.valid_key || `${stateKey.replace(/\./g, '_')}_valid`)
      const nextState = setStatePaths(context?.state || {}, {
        [errorsKey]: validation.errors,
        [validKey]: validation.valid
      })
      if (context) context.state = nextState
      if (context?.updateStatePath) {
        context.updateStatePath(errorsKey, validation.errors)
        context.updateStatePath(validKey, validation.valid)
      } else {
        context?.updateState?.(errorsKey, validation.errors)
        context?.updateState?.(validKey, validation.valid)
      }
      actionResult = {
        valid: validation.valid,
        errors: validation.errors,
        list: validation.list,
        values,
        state_key: stateKey
      }
      const chainAction = validation.valid ? payload.on_valid : payload.on_invalid
      if (chainAction) {
        await dispatchAction(chainAction, nextDepthContext({ result: actionResult }))
      }
      break
    }

    // 本地持久化读取、写入与删除（强制按租户 AppID 命名空间隔离并校验键格式）
    case 'storage_get': {
      const sKey = String(payload.key || '').trim()
      if (!sKey || !SAFE_STORAGE_KEY_RE.test(sKey) || UNSAFE_PROTO_KEYS.has(sKey)) {
        actionSuccess = false
        break
      }
      const appId = getCurrentAppId() || 'default'
      const namespacedKey = `sdui_kv_${appId}_${sKey}`
      let sVal: any = undefined
      try {
        sVal = Taro.getStorageSync(namespacedKey)
      } catch {
        sVal = undefined
      }
      if ((sVal === '' || sVal === undefined || sVal === null) && payload.default !== undefined) {
        sVal = payload.default
      }
      const saveAs = String(payload.save_as || '').trim()
      if (saveAs && !UNSAFE_PROTO_KEYS.has(saveAs)) {
        if (context) context.state = { ...(context.state || {}), [saveAs]: sVal }
        context?.updateState?.(saveAs, sVal)
      }
      actionResult = { key: sKey, storage_key: namespacedKey, value: sVal }
      break
    }
    case 'storage_set': {
      const sKey = String(payload.key || '').trim()
      if (!sKey || !SAFE_STORAGE_KEY_RE.test(sKey) || UNSAFE_PROTO_KEYS.has(sKey)) {
        actionSuccess = false
        break
      }
      const appId = getCurrentAppId() || 'default'
      const namespacedKey = `sdui_kv_${appId}_${sKey}`
      const sVal = payload.value
      Taro.setStorageSync(namespacedKey, sVal)
      const cache = loadTenantStorageCache(appId)
      cache[sKey] = sVal
      const snapshot = { ...cache }
      if (context) {
        context.storage = snapshot
        context.$storage = snapshot
      }
      notifyTenantStorageListeners()
      actionResult = { key: sKey, storage_key: namespacedKey, value: sVal }
      break
    }
    case 'storage_remove': {
      const sKey = String(payload.key || '').trim()
      if (!sKey || !SAFE_STORAGE_KEY_RE.test(sKey) || UNSAFE_PROTO_KEYS.has(sKey)) {
        actionSuccess = false
        break
      }
      const appId = getCurrentAppId() || 'default'
      const namespacedKey = `sdui_kv_${appId}_${sKey}`
      Taro.removeStorageSync(namespacedKey)
      const cache = loadTenantStorageCache(appId)
      delete cache[sKey]
      const snapshot = { ...cache }
      if (context) {
        context.storage = snapshot
        context.$storage = snapshot
      }
      notifyTenantStorageListeners()
      actionResult = { key: sKey, storage_key: namespacedKey, removed: true }
      break
    }

    // 系统交互：确认框 / 底部操作菜单 / 震动 / 扫码 / 拨打电话
    case 'confirm': {
      const modalRes = await Taro.showModal({
        title: String(payload.title || '提示'),
        content: String(payload.content || payload.message || ''),
        confirmText: String(payload.confirm_text || '确定'),
        cancelText: String(payload.cancel_text || '取消')
      })
      actionResult = { confirm: modalRes.confirm }
      if (!modalRes.confirm) actionSuccess = false
      break
    }
    case 'action_sheet': {
      const itemList = Array.isArray(payload.items)
        ? payload.items.map((x: any) => String(typeof x === 'object' ? (x.label || x.title || '') : x))
        : (Array.isArray(payload.item_list) ? payload.item_list.map(String) : [])
      if (itemList.length > 0) {
        const res = await Taro.showActionSheet({ itemList })
        actionResult = { tapIndex: res.tapIndex, item: payload.items?.[res.tapIndex] ?? itemList[res.tapIndex] }
      }
      break
    }
    case 'vibrate': {
      if (payload.long) {
        Taro.vibrateLong()
      } else {
        Taro.vibrateShort({ type: payload.type || 'medium' })
      }
      break
    }
    case 'scan_code': {
      const scanRes = await Taro.scanCode({ onlyFromCamera: Boolean(payload.only_from_camera) })
      actionResult = { result: scanRes.result, scanType: scanRes.scanType }
      const saveAsKey = String(payload.save_as || '').trim()
      if (saveAsKey && !UNSAFE_PROTO_KEYS.has(saveAsKey)) {
        if (context) context.state = { ...(context.state || {}), [saveAsKey]: scanRes.result }
        context?.updateState?.(saveAsKey, scanRes.result)
      }
      break
    }
    case 'make_phone_call': {
      const phoneNumber = String(payload.phone_number || payload.phone || '').trim()
      if (!phoneNumber) {
        actionSuccess = false
        break
      }
      await Taro.makePhoneCall({ phoneNumber })
      break
    }

    // 页面滚动、动态导航栏、延时与加载态控制
    case 'page_scroll_to': {
      const scrollOpts: Record<string, any> = {
        duration: Number.isFinite(Number(payload.duration)) ? Math.max(0, Number(payload.duration)) : 300
      }
      if (payload.selector && typeof payload.selector === 'string') {
        scrollOpts.selector = payload.selector
      } else {
        scrollOpts.scrollTop = Number.isFinite(Number(payload.scroll_top ?? payload.scrollTop ?? 0))
          ? Math.max(0, Number(payload.scroll_top ?? payload.scrollTop ?? 0))
          : 0
      }
      if (typeof Taro.pageScrollTo === 'function') {
        await Taro.pageScrollTo(scrollOpts as any)
      }
      actionResult = scrollOpts
      break
    }
    case 'set_navigation_bar': {
      if (payload.title && typeof Taro.setNavigationBarTitle === 'function') {
        await Taro.setNavigationBarTitle({ title: String(payload.title) })
      }
      const rawFront = String(payload.front_color || payload.frontColor || '').trim().toLowerCase()
      const rawBg = String(payload.background_color || payload.backgroundColor || '').trim().toLowerCase()
      // 微信小程序严格要求 frontColor 仅支持 #ffffff / #000000，backgroundColor 必须为 6 位 #rrggbb
      const frontColor = (rawFront === '#ffffff' || rawFront === '#fff' || rawFront === 'white')
        ? '#ffffff'
        : ((rawFront === '#000000' || rawFront === '#000' || rawFront === 'black') ? '#000000' : '')
      const expandHex = (hex: string): string => {
        if (/^#[0-9a-f]{6}$/.test(hex)) return hex
        if (/^#[0-9a-f]{3}$/.test(hex)) {
          return `#${hex[1]}${hex[1]}${hex[2]}${hex[2]}${hex[3]}${hex[3]}`
        }
        return ''
      }
      const backgroundColor = expandHex(rawBg)
      if (frontColor && backgroundColor && typeof Taro.setNavigationBarColor === 'function') {
        await Taro.setNavigationBarColor({
          frontColor,
          backgroundColor,
          animation: payload.animation
        } as any)
      }
      actionResult = { title: payload.title, frontColor, backgroundColor }
      break
    }
    case 'delay': {
      const rawMs = Number(payload.ms ?? payload.duration ?? 0)
      const ms = Number.isFinite(rawMs) ? Math.max(0, Math.min(30000, Math.floor(rawMs))) : 0
      if (ms > 0) {
        await new Promise((resolve) => setTimeout(resolve, ms))
      }
      actionResult = { delayed_ms: ms }
      break
    }
    case 'show_loading': {
      showSafeLoading({
        title: String(payload.title || payload.text || '加载中...'),
        mask: payload.mask !== false
      })
      actionResult = { loading: true }
      break
    }
    case 'hide_loading': {
      hideSafeLoading()
      actionResult = { loading: false }
      break
    }

    // 微信小程序多页面路由流转 (万能动态承载页，支持 navigate / navigate_back / redirect / relaunch / back 与 /subgames/ 原生分包路径)
    case 'navigate':
    case 'navigate_back':
    case 'redirect':
    case 'relaunch':
    case 'back': {
      const openType = actionType === 'back' || actionType === 'navigate_back'
        ? 'back'
        : actionType === 'redirect'
          ? 'redirect'
          : actionType === 'relaunch'
            ? 'reLaunch'
            : (payload.open_type || payload.type)
      if (openType === 'back' || payload.delta) {
        const pages = typeof Taro.getCurrentPages === 'function' ? Taro.getCurrentPages() : null
        if (Array.isArray(pages) && pages.length <= 1) {
          Taro.reLaunch({ url: '/pages/index/index' })
        } else {
          Taro.navigateBack({ delta: Number(payload.delta) || 1 })
        }
        break
      }

      // 放行 /subgames/ 原生分包路径（拒绝路径穿越与控制字符）
      const rawSubgameUrl = String(payload.url || payload.path || '').trim()
      if (rawSubgameUrl.startsWith('/subgames/')) {
        if (rawSubgameUrl.includes('..') || rawSubgameUrl.includes('\\') || /[\x00-\x1f\x7f]/.test(rawSubgameUrl)) {
          console.error(`[安全拦截] navigate 拒绝非法分包路径: ${rawSubgameUrl}`)
          Taro.showToast({ title: '目标页面路径无效', icon: 'none' })
          actionSuccess = false
          break
        }
        let targetUrl = rawSubgameUrl
        if (payload.query && typeof payload.query === 'object') {
          const extraParts: string[] = []
          Object.entries(payload.query).forEach(([k, v]) => {
            if (v !== undefined && v !== null) {
              extraParts.push(`${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
            }
          })
          if (extraParts.length > 0) {
            targetUrl += (targetUrl.includes('?') ? '&' : '?') + extraParts.join('&')
          }
        }
        if (openType === 'reLaunch') {
          safeMiniProgramNavigate('reLaunch', targetUrl, '分包页面')
        } else if (openType === 'redirect') {
          safeMiniProgramNavigate('redirect', targetUrl, '分包页面')
        } else {
          safeMiniProgramNavigate('navigate', targetUrl, '分包页面')
        }
        break
      }

      // 支持 route_map + route_key 条件分流路由，优先按映射决定目标 page_id
      let targetPageId = String(payload.page_id || 'home').trim()
      if (payload.route_map && typeof payload.route_map === 'object' && !Array.isArray(payload.route_map)) {
        const rawRouteKey = payload.route_key !== undefined ? payload.route_key : ''
        const routeKey = String(rawRouteKey ?? '').trim()
        const mappedPageId = routeKey && !UNSAFE_PROTO_KEYS.has(routeKey) && Object.prototype.hasOwnProperty.call(payload.route_map, routeKey)
          ? payload.route_map[routeKey]
          : undefined
        if (typeof mappedPageId === 'string' && mappedPageId.trim()) {
          targetPageId = mappedPageId.trim()
        }
      }
      if (!SAFE_PAGE_ID_RE.test(targetPageId)) {
        console.error(`[安全拦截] navigate_page 拒绝非法 page_id: ${targetPageId}`)
        Taro.showToast({ title: '目标页面标识无效', icon: 'none' })
        actionSuccess = false
        break
      }
      const queryParts: string[] = [`page_id=${encodeURIComponent(targetPageId)}`]

      if (payload.id) {
        queryParts.push(`id=${encodeURIComponent(String(payload.id))}`)
      }
      if (payload.query && typeof payload.query === 'object') {
        Object.entries(payload.query).forEach(([k, v]) => {
          if (v !== undefined && v !== null) {
            queryParts.push(`${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
          }
        })
      }

      const targetUrl = targetPageId === 'home' && queryParts.length === 1
        ? '/pages/index/index'
        : `/pages/dynamic/index?${queryParts.join('&')}`

      if (openType === 'reLaunch') {
        safeMiniProgramNavigate('reLaunch', targetUrl, '动态页面')
      } else if (openType === 'redirect') {
        safeMiniProgramNavigate('redirect', targetUrl, '动态页面')
      } else {
        safeMiniProgramNavigate('navigate', targetUrl, '动态页面')
      }
      break
    }

    // 跨小程序矩阵跳转 (流量互导与分流承接)
    case 'open_miniprogram': {
      const targetAppId = String(payload.target_app_id || payload.app_id || payload.appId || '')
      if (!targetAppId) {
        Taro.showToast({ title: '目标小程序 AppID 未指定', icon: 'none' })
        actionSuccess = false
        break
      }

      const isWeapp = Taro.getEnv() === Taro.ENV_TYPE.WEAPP
      if (isWeapp) {
        await Taro.navigateToMiniProgram({
          appId: targetAppId,
          path: payload.target_path || payload.path || '',
          extraData: payload.extra_data || {},
          envVersion: payload.env_version || 'release'
        })
      } else {
        throw new Error('当前环境不支持跨小程序跳转')
      }
      break
    }

    // 网页 WebView H5 直达打开：客户端只传 url_key，由 WebView 页面向服务端解析受控地址，并透传 query / params。
    case 'open_webview': {
      const urlKey = String(payload.url_key || '')
      if (!urlKey) {
        Taro.showToast({ title: 'WebView 入口未配置', icon: 'none' })
        actionSuccess = false
        break
      }
      const authFlag = action.require_auth ? '1' : '0'
      const pageTheme = String((context?.page as any)?.theme || '')
      const webviewQuery: string[] = [
        `url_key=${encodeURIComponent(urlKey)}`,
        `title=${encodeURIComponent(payload.title || '')}`,
        `auth=${authFlag}`,
        `theme=${encodeURIComponent(pageTheme)}`
      ]
      const reservedWebviewKeys = new Set(['url_key', 'title', 'auth', 'theme'])
      const extraQueryObj = {
        ...(payload.params && typeof payload.params === 'object' && !Array.isArray(payload.params) ? payload.params : {}),
        ...(payload.query && typeof payload.query === 'object' && !Array.isArray(payload.query) ? payload.query : {})
      }
      Object.entries(extraQueryObj).forEach(([k, v]) => {
        if (!k || reservedWebviewKeys.has(k) || UNSAFE_PROTO_KEYS.has(k) || v === undefined || v === null) return
        webviewQuery.push(`${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
      })
      Taro.navigateTo({
        url: `/pages/webview/index?${webviewQuery.join('&')}`
      })
      break
    }

    // 全屏大图预览
    case 'preview_image': {
      const current = resolveRemoteUrl(payload.current || payload.url)
      const urls: string[] = (Array.isArray(payload.urls) ? payload.urls : (current ? [current] : [])).map(resolveRemoteUrl)
      if (urls.length === 0) {
        actionSuccess = false
        break
      }

      Taro.previewImage({
        current,
        urls
      })
      break
    }

    // 异步受控业务数据请求与事务触发 (支持 path_params / query / body / response / timeout / on_error 完整规范)
    case 'request': {
      const endpoint = payload.endpoint || action.endpoint || (action as any).endpoint || ''
      let targetUrl = payload.url || action.url || (action as any).url || '/api/v1/action/execute'
      const method = endpoint ? 'POST' : (payload.method || 'POST').toUpperCase()
      const idempotencyKey = payload.idempotency_key || `idem_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`
      const timeoutMs = Number(payload.timeout_ms || payload.timeout || 15000)
      const stateTarget = typeof payload.target === 'string' ? payload.target : ''
      const requestLock = tryAcquireActionLock(context, `request:${endpoint || targetUrl}`)
      if (requestLock.busy) {
        if (!Boolean(payload.silent_busy)) {
          Taro.showToast({ title: '请求处理中，请稍候', icon: 'none' })
        }
        actionSuccess = false
        break
      }
      let loadingShown = false
      try {
        if (stateTarget && context?.setBlockState) context.setBlockState(stateTarget, 'loading')

        // 1. 严格端点安全白名单门禁: endpoint 优先；若为自定义 url 必须为同源且命中受控业务路由白名单
        if (endpoint) {
          targetUrl = '/api/v1/action/execute'
        } else {
          const isRelative = targetUrl.startsWith('/') && !targetUrl.startsWith('//')
          if (!isRelative || !isAllowedRelativeAPI(targetUrl)) {
            console.error(`[安全拦截] request_data 拒绝未授权的请求地址: ${targetUrl}`)
            Taro.showToast({ title: '非法请求端点被拦截', icon: 'none' })
            if (stateTarget && context?.setBlockState) context.setBlockState(stateTarget, 'error')
            actionSuccess = false
            break
          }
        }

        // 2. 提取已解析的 path_params、query 与 body（payload 已在入口统一解析，不再二次求值）
        const resolvedPathParams = payload.path_params || {}
        const resolvedQuery = payload.query || {}

        // 智能提取请求体: 优先读取 payload.body、payload.payload 或 payload.data; 若未显式包裹，则提取 payload 顶层业务参数
        let rawBody = payload.body ?? payload.payload ?? payload.data
        if (!rawBody || (typeof rawBody === 'object' && Object.keys(rawBody).length === 0)) {
          // max_items 是纯客户端分页控制键（append 累积上限），不参与业务请求体透传：
          // 若确实需要向后端发送同名字段，请显式写入 payload.body —— 隐式透传会把控制键误发给服务端。
          const reservedKeys = new Set([
            'endpoint', 'url', 'method', 'idempotency_key', 'timeout_ms', 'timeout',
            'target', 'response', 'on_success', 'on_error', 'path_params', 'query', 'headers',
            'body', 'payload', 'data', 'require_auth', 'save_as', 'save_to_data', 'data_path', 'silent', 'silent_busy',
            'append', 'append_field', 'dedupe_key', 'max_items'
          ])
          const extracted: Record<string, any> = {}
          for (const [k, v] of Object.entries(payload)) {
            if (!reservedKeys.has(k)) {
              extracted[k] = v
            }
          }
          if (Object.keys(extracted).length > 0) {
            rawBody = extracted
          }
        }

        let resolvedBody = rawBody || {}
        if (typeof resolvedBody !== 'object' || resolvedBody === null) {
          resolvedBody = {}
        }

        // 3. 处理 URL 路径参数替换 (如 /api/v1/actions/game/{game_id}/redeem)；使用字符串替换避免键名注入正则元字符
        if (resolvedPathParams && typeof resolvedPathParams === 'object') {
          for (const [k, v] of Object.entries(resolvedPathParams)) {
            if (!k || UNSAFE_PROTO_KEYS.has(k)) continue
            targetUrl = targetUrl.split(`{${k}}`).join(encodeURIComponent(String(v)))
          }
        }

        // 替换 path_params 后执行二次白名单与路径穿越校验
        if (!endpoint && !isAllowedRelativeAPI(targetUrl)) {
          console.error(`[安全拦截] request_data 路径参数替换后触发非法地址拦截: ${targetUrl}`)
          Taro.showToast({ title: '非法请求端点被拦截', icon: 'none' })
          if (stateTarget && context?.setBlockState) context.setBlockState(stateTarget, 'error')
          actionSuccess = false
          break
        }

        // 4. 拼接 Query 参数
        if (resolvedQuery && Object.keys(resolvedQuery).length > 0) {
          const queryParts = Object.entries(resolvedQuery).map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
          targetUrl += (targetUrl.includes('?') ? '&' : '?') + queryParts.join('&')
        }

        // 5. 仅对协议明确声明 require_auth 的动作执行登录门禁；游戏兑换首发允许匿名领取
        if (action.require_auth) {
          const session = await ensureSession()
          if (!session) {
            Taro.showToast({ title: '请先完成微信授权登录', icon: 'none' })
            if (stateTarget && context?.setBlockState) context.setBlockState(stateTarget, 'error')
            actionSuccess = false
            break
          }
        }

        if (!payload.silent) {
          showSafeLoading({ title: '正在处理...', mask: true })
          loadingShown = true
        }
        try {
          let requestData: any = resolvedBody
          if (targetUrl.startsWith('/api/v1/action/execute')) {
            if (!endpoint) {
              throw new Error('缺少受控动作端点 (endpoint)')
            }
            requestData = {
              endpoint,
              payload: resolvedBody,
              idempotency_key: idempotencyKey
            }
          }

          // 提取安全动态自定义请求头（过滤认证、租户与底层保留头）
          const safeDynamicHeaders = sanitizeRequestHeaders(payload.headers)
          const res = await request<any>({
            url: targetUrl,
            method: method as any,
            data: requestData,
            ...(Object.keys(safeDynamicHeaders).length > 0 ? { header: safeDynamicHeaders } : {}),
            timeout: timeoutMs
          })
          // 当前 HTTP 请求已完成，先释放同块互斥锁，避免 on_success 中复用同一路由（如 /api/v1/data/query）触发自锁
          if (requestLock.key) {
            inFlightActions.delete(requestLock.key)
            requestLock.key = ''
          }
          if (loadingShown) {
            hideSafeLoading()
            loadingShown = false
          }
          if (stateTarget && context?.setBlockState) context.setBlockState(stateTarget, 'normal')

          // 契约对齐: request 层已解包返回 data，直接消费 res；若为未解包原始业务信封 ({ code: 0, data: ... }) 则消费 res.data
          const resultData = (res && typeof res === 'object' && typeof res.code === 'number' && res.data !== undefined) ? res.data : res

          // 6. response 状态持久化映射 (save_as / save_to_data / data_path，兼容 response 子对象与顶层写法) 并触发 React 响应式渲染
          let extractedData = resultData
          const dataPath = payload.response?.data_path || payload.data_path
          const saveAs = String(payload.response?.save_as || payload.save_as || '').trim()
          const saveToData = String(payload.response?.save_to_data || payload.save_to_data || '').trim()
          if (dataPath) {
            extractedData = getByPath(resultData, dataPath) ?? resultData
          }
          if (saveAs && !UNSAFE_PROTO_KEYS.has(saveAs) && context) {
            context.state = { ...(context.state || {}), [saveAs]: extractedData }
            if (context.updateState) {
              context.updateState(saveAs, extractedData)
            }
          }
          if (saveToData && !UNSAFE_PROTO_KEYS.has(saveToData) && context) {
            const appendMode = Boolean(payload.response?.append ?? payload.append)
            const appendField = String(payload.response?.append_field || payload.append_field || '').trim()
            const dedupeKey = String(payload.response?.dedupe_key || payload.dedupe_key || '').trim()
            // 追加合并条数上限：无限翻页会把 $data 撑到小程序 setData 体积上限（硬上限 1MB），
            // 显式声明 max_items 时生效；未声明则保持原行为，渲染侧由 capRepeatItems 兜住
            const rawMaxItems = Number(payload.response?.max_items ?? payload.max_items)
            const maxItems = Number.isFinite(rawMaxItems) && rawMaxItems > 0 ? Math.floor(rawMaxItems) : 0
            let nextDataValue = extractedData
            if (appendMode) {
              const prevData = context.data?.[saveToData]
              if (appendField && !UNSAFE_PROTO_KEYS.has(appendField)) {
                if (extractedData && typeof extractedData === 'object' && !Array.isArray(extractedData)) {
                  const prevArr = Array.isArray(prevData?.[appendField]) ? prevData[appendField] : []
                  const nextArr = Array.isArray(extractedData[appendField]) ? extractedData[appendField] : []
                  const mergedArr = mergeAppendedItems(prevArr, nextArr, dedupeKey)
                  const cappedArr = maxItems > 0 ? mergedArr.slice(0, maxItems) : mergedArr
                  const hasLoadedCount = Object.prototype.hasOwnProperty.call(extractedData, 'loaded_count') ||
                    Boolean(prevData && typeof prevData === 'object' && Object.prototype.hasOwnProperty.call(prevData, 'loaded_count'))
                  nextDataValue = {
                    ...(prevData && typeof prevData === 'object' && !Array.isArray(prevData) ? prevData : {}),
                    ...extractedData,
                    [appendField]: cappedArr,
                    ...(hasLoadedCount ? { loaded_count: cappedArr.length } : {}),
                    // 达到累积上限后必须同步关闭 has_more：否则按钮仍显示「加载更多」，
                    // 点击追加又被截回同样长度，用户看到的是原地空转。
                    ...(maxItems > 0 && mergedArr.length > cappedArr.length ? { has_more: false } : {})
                  }
                }
              } else if (Array.isArray(extractedData)) {
                const prevArr = Array.isArray(prevData) ? prevData : []
                const mergedArr = mergeAppendedItems(prevArr, extractedData, dedupeKey)
                nextDataValue = maxItems > 0 ? mergedArr.slice(0, maxItems) : mergedArr
              }
            }
            context.data = { ...(context.data || {}), [saveToData]: nextDataValue }
            if (context.updateDataSource) {
              context.updateDataSource(saveToData, nextDataValue)
            }
          }
          actionResult = extractedData

          // 7. 执行级联成功动作链 (on_success，兼容单个对象与数组)
          const nextContext: ActionContext = nextDepthContext({
            state: context?.state,
            data: context?.data,
            result: extractedData
          })

          const successActions = normalizeActionList(action.on_success ?? payload.on_success)
          if (successActions.length > 0) {
            successChainHandled = true
            if ((await dispatchEvents({ tap: successActions }, 'tap', nextContext)) === false) actionSuccess = false
          } else if (!payload.silent) {
            // 默认成功反馈；静默拉数 (silent: true) 不弹提示
            Taro.showToast({
              title: extractedData?.msg || '操作成功',
              icon: 'success'
            })
          }
        } catch (err: any) {
          // 异常分支入口立即释放同块互斥锁，避免 on_error 或拦截器重试同一路由触发自锁
          if (requestLock.key) {
            inFlightActions.delete(requestLock.key)
            requestLock.key = ''
          }
          actionSuccess = false
          if (loadingShown) {
            hideSafeLoading()
            loadingShown = false
          }
          if (stateTarget && context?.setBlockState) context.setBlockState(stateTarget, 'error')
          // 8. 异常动作链调度：优先匹配声明式 responseInterceptors，其次执行 on_error（兼容单对象与数组），最后兜底 Toast
          const errorContext: ActionContext = nextDepthContext({
            error: err
          })
          const errCode = String(err?.errorCode || err?.raw?.error_code || '').trim()
          const matchedInterceptor = errCode && Array.isArray(context?.responseInterceptors)
            ? context.responseInterceptors.find((item) => item && item.error_code === errCode && item.action)
            : undefined
          if (matchedInterceptor) {
            await dispatchAction(matchedInterceptor.action, errorContext)
          } else {
            const errorActions = normalizeActionList(action.on_error ?? payload.on_error)
            if (errorActions.length > 0) {
              await dispatchEvents({ tap: errorActions }, 'tap', errorContext)
            } else {
              Taro.showToast({
                title: err.message || '操作未完成，请重试',
                icon: 'none'
              })
            }
          }
        }
      } finally {
        if (loadingShown) hideSafeLoading()
        if (requestLock.key) inFlightActions.delete(requestLock.key)
      }
      break
    }

    // 创建后台商品订单并调起微信小程序支付。
    case 'request_payment': {
      if (!(await ensureSession())) {
        Taro.showToast({ title: '请先完成微信授权登录', icon: 'none' })
        actionSuccess = false
        break
      }
      let sku = String(payload.sku || payload.product_sku || '')
      if (!sku) {
        // 智能从上下文 item 或 actionPayload 中兜底提取 sku
        const fallbackSku = (context as any)?.sku ?? (context?.item as any)?.sku ?? (context?.item as any)?.product_sku ?? (context?.item as any)?.id ?? (context as any)?.actionPayload?.sku ?? (context as any)?.actionPayload?.id
        if (fallbackSku) {
          sku = String(fallbackSku)
        }
      }
      if (!sku) {
        Taro.showToast({ title: '商品 SKU 不能为空', icon: 'none' })
        actionSuccess = false
        break
      }
      const paymentLock = tryAcquireActionLock(context, `pay:${sku}`)
      if (paymentLock.busy) {
        Taro.showToast({ title: '支付处理中，请稍候', icon: 'none' })
        actionSuccess = false
        break
      }
      const idem = String(payload.idempotency_key || `pay_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`)
      try {
        const couponID = String(payload.coupon_id || '').trim()
        const paymentData: Record<string, any> = { sku }
        if (couponID) paymentData.coupon_id = couponID
        const { result, orderStatus } = await runPaymentFlow(paymentData, idem)
        actionResult = result
        Taro.showToast({ title: orderStatus === 'paid' ? '支付成功' : '支付已提交', icon: orderStatus === 'paid' ? 'success' : 'none' })
      } finally {
        if (paymentLock.key) inFlightActions.delete(paymentLock.key)
      }
      break
    }

    // 选择图片或视频，统一返回 tempFiles 供后续上传动作绑定。
    case 'choose_media': {
      if (Taro.getEnv() !== Taro.ENV_TYPE.WEAPP) throw new Error('当前环境不支持媒体选择')
      const mediaType = Array.isArray(payload.media_type) ? payload.media_type.filter((item: unknown) => item === 'image' || item === 'video') : ['image']
      const sourceType = Array.isArray(payload.source_type) ? payload.source_type.filter((item: unknown) => item === 'album' || item === 'camera') : ['album', 'camera']
      if (mediaType.length === 0 || sourceType.length === 0) throw new Error('媒体类型或来源无效')
      const result = await Taro.chooseMedia({
        count: Math.max(1, Math.min(9, Number(payload.count || 9))),
        mediaType,
        sourceType
      } as any)
      actionResult = { temp_files: result.tempFiles || [] }
      break
    }

    // 文件上传：支持预签名 PUT 与标准 Taro.uploadFile multipart 上传
    case 'upload_file': {
      const filePath = String(payload.file_path || payload.temp_file_path || '')
      const presignedUrl = String(payload.presigned_url || '')
      const rawMultipartUrl = String(payload.url || '').trim()
      if (!filePath) throw new Error('上传文件或预签名地址无效')

      if (presignedUrl) {
        if (!isHTTPSURL(presignedUrl)) throw new Error('上传文件或预签名地址无效')
        const fileData = await new Promise<ArrayBuffer>((resolve, reject) => {
          const manager = Taro.getFileSystemManager()
          manager.readFile({ filePath, success: (result: any) => resolve(result.data as ArrayBuffer), fail: reject })
        })
        const result = await Taro.request({ url: presignedUrl, method: 'PUT', data: fileData, header: sanitizeRequestHeaders(payload.upload_headers, { allowContentType: true }) })
        if (result.statusCode < 200 || result.statusCode >= 300) throw new Error(`上传失败 (${result.statusCode})`)
        actionResult = { url: payload.final_url || payload.final_cos_file_url || '', status_code: result.statusCode }
        break
      }

      if (!rawMultipartUrl) throw new Error('上传文件或预签名地址无效')
      const isRelative = rawMultipartUrl.startsWith('/') && !rawMultipartUrl.startsWith('//')
      if (isRelative && !isAllowedRelativeAPI(rawMultipartUrl)) {
        throw new Error('非法上传端点被拦截')
      }
      const uploadUrl = isRelative ? resolveRemoteUrl(rawMultipartUrl) : rawMultipartUrl
      if (!isHTTPSURL(uploadUrl) && !isRelative) throw new Error('上传文件或预签名地址无效')
      const extractUploadOrigin = (u: string): string => {
        const m = u.match(/^(https?:\/\/[^/?#@]+)/i)
        return m ? m[1].toLowerCase() : ''
      }
      const isSameOriginUpload =
        isRelative ||
        (Boolean(extractUploadOrigin(uploadUrl)) && extractUploadOrigin(uploadUrl) === extractUploadOrigin(getBaseUrl()))

      const buildMultipartHeaders = async (): Promise<Record<string, string>> => {
        const h: Record<string, string> = sanitizeRequestHeaders(payload.headers || payload.upload_headers)
        if (isSameOriginUpload) {
          const appId = getCurrentAppId()
          if (appId) h['X-WX-AppID'] = appId
          const token = (await getValidAccessToken()) || getStoredSession()?.access_token || ''
          if (token) h['Authorization'] = `Bearer ${token}`
        }
        return h
      }

      const uploadFieldName = String(payload.name || payload.field_name || 'file')
      const uploadFormData = payload.form_data && typeof payload.form_data === 'object' ? payload.form_data : undefined
      let headers = await buildMultipartHeaders()
      let uploadRes = await Taro.uploadFile({
        url: uploadUrl,
        filePath,
        name: uploadFieldName,
        formData: uploadFormData,
        header: headers
      })
      // 同源 401 时先刷新会话，失败则回退一次微信登录，再单次重试
      if (uploadRes.statusCode === 401 && isSameOriginUpload) {
        const refreshed = (await refreshSession()) || (await loginWithWechat())
        if (refreshed?.access_token) {
          headers = await buildMultipartHeaders()
          uploadRes = await Taro.uploadFile({
            url: uploadUrl,
            filePath,
            name: uploadFieldName,
            formData: uploadFormData,
            header: headers
          })
        }
      }
      if (uploadRes.statusCode < 200 || uploadRes.statusCode >= 300) {
        throw new Error(`上传失败 (${uploadRes.statusCode})`)
      }
      let parsedData: any = uploadRes.data
      if (typeof uploadRes.data === 'string') {
        try {
          parsedData = JSON.parse(uploadRes.data)
        } catch {
          // 保留原始文本
        }
      }
      if (parsedData && typeof parsedData === 'object' && typeof parsedData.code === 'number' && parsedData.code !== 0) {
        throw new Error(parsedData.msg || parsedData.message || `上传失败 (${parsedData.code})`)
      }
      const unwrapped = parsedData && typeof parsedData === 'object' && typeof parsedData.code === 'number' && parsedData.data !== undefined
        ? parsedData.data
        : parsedData
      actionResult = {
        url: unwrapped?.url || payload.final_url || '',
        data: unwrapped,
        status_code: uploadRes.statusCode
      }
      const saveAs = String(payload.save_as || payload.response?.save_as || '').trim()
      if (saveAs && !UNSAFE_PROTO_KEYS.has(saveAs) && context) {
        context.state = { ...(context.state || {}), [saveAs]: actionResult }
        context.updateState?.(saveAs, actionResult)
      }
      break
    }

    case 'open_location': {
      const latitude = Number(payload.latitude)
      const longitude = Number(payload.longitude)
      const scale = Number(payload.scale || 16)
      if (!Number.isFinite(latitude) || latitude < -90 || latitude > 90 || !Number.isFinite(longitude) || longitude < -180 || longitude > 180 || !Number.isFinite(scale) || scale < 3 || scale > 20) throw new Error('地图坐标或缩放级别无效')
      await Taro.openLocation({ latitude, longitude, name: String(payload.name || payload.title || ''), address: String(payload.address || ''), scale })
      break
    }

    // 非 open-type 入口可使用微信原生客服 API；默认客服按钮仍由组件 open-type=contact 承载。
    case 'open_customer_service': {
      const api = typeof wx !== 'undefined' ? (wx as any).openCustomerServiceChat : undefined
      if (typeof api !== 'function') throw new Error('当前微信版本不支持客服会话')
      const extInfo = payload.ext_info && typeof payload.ext_info === 'object' ? payload.ext_info : { url: payload.url || '' }
      const corpId = String(payload.corp_id || '')
      if (!corpId || !isHTTPSURL(extInfo.url)) throw new Error('企业微信客服参数无效')
      await new Promise<void>((resolve, reject) => api({
        extInfo,
        corpId,
        success: () => resolve(),
        fail: (error: any) => reject(new Error(error?.errMsg || '打开客服失败'))
      }))
      break
    }

    case 'save_image': {
      const url = String(payload.url || payload.image_url || '')
      if (!isHTTPSURL(url)) throw new Error('图片地址无效')
      const downloaded = await Taro.downloadFile({ url })
      if (downloaded.statusCode !== 200) throw new Error('图片下载失败')
      await Taro.saveImageToPhotosAlbum({ filePath: downloaded.tempFilePath })
      Taro.showToast({ title: payload.toast || '图片已保存', icon: 'success' })
      break
    }

    // 打开微信原生隐私协议；未提供原生能力时回退到已登记 WebView。
    case 'open_policy': {
      const privacyApi = (Taro as any).openPrivacyContract
        || (typeof wx !== 'undefined' ? (wx as any).openPrivacyContract : undefined)
      if (typeof privacyApi === 'function') {
        // 隐私协议是原生弹层，调用后立即返回；失败时仅提示，不阻断后续动作。
        privacyApi({
          fail: (error: any) => {
            Taro.showToast({ title: error?.errMsg || '打开隐私协议失败', icon: 'none' })
          }
        })
        break
      }
      const policyKey = String(payload.url_key || '')
      if (!policyKey) {
        Taro.showToast({ title: '隐私政策入口未配置', icon: 'none' })
        actionSuccess = false
        break
      }
      const pageTheme = String((context?.page as any)?.theme || '')
      Taro.navigateTo({
        url: `/pages/webview/index?url_key=${encodeURIComponent(policyKey)}&title=${encodeURIComponent(payload.title || '隐私政策')}&auth=0&theme=${encodeURIComponent(pageTheme)}`
      })
      break
    }

    // 写入跨页全局白名单状态 ($app.*)
    case 'set_app_state': {
      const statePath = String(payload.path || payload.key || payload.name || '').trim()
      const stateVal = payload.value !== undefined ? payload.value : payload.val
      if (!statePath) {
        actionSuccess = false
        break
      }
      const ok = appStore.set(statePath, stateVal)
      if (!ok) {
        console.warn(`[SDUI set_app_state] 拒绝写入非白名单或危险路径: ${statePath}`)
        actionSuccess = false
        break
      }
      if (context) {
        context.app = appStore.getSnapshot()
      }
      actionResult = { path: statePath, value: stateVal }
      break
    }

    // 受控文档下载与打开（支持相对路径解析、同源鉴权与 401 刷新+微信登录回退、fileType 推断白名单、.json 兼容）
    case 'download_file': {
      const rawFileUrl = String(payload.url || payload.file_url || '').trim()
      const fileUrl = rawFileUrl ? resolveRemoteUrl(rawFileUrl) : ''
      if (!isHTTPSURL(fileUrl)) {
        Taro.showToast({ title: '文件下载地址无效', icon: 'none' })
        actionSuccess = false
        break
      }
      const OPEN_DOC_WHITELIST = new Set(['doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'pdf'])
      const extractExt = (source?: string): string => {
        if (!source || typeof source !== 'string') return ''
        const clean = source.split(/[?#]/)[0].trim()
        const match = clean.match(/\.([a-zA-Z0-9]{1,8})$/)
        return match ? match[1].toLowerCase() : ''
      }
      const getHeaderValue = (headers: any, targetName: string): string => {
        if (!headers || typeof headers !== 'object') return ''
        const lower = targetName.toLowerCase()
        for (const [k, v] of Object.entries(headers)) {
          if (k.toLowerCase() === lower && v != null) return String(v)
        }
        return ''
      }
      const extractDispositionFilename = (disposition: string): string => {
        if (!disposition) return ''
        const utf8Match = disposition.match(/filename\*\s*=\s*(?:UTF-8''|utf-8'')?([^;\s]+)/i)
        if (utf8Match?.[1]) {
          try {
            return decodeURIComponent(utf8Match[1].replace(/^["']|["']$/g, ''))
          } catch {
            return utf8Match[1].replace(/^["']|["']$/g, '')
          }
        }
        const plainMatch = disposition.match(/filename\s*=\s*"?([^";]+)"?/i)
        return plainMatch?.[1] ? plainMatch[1].trim() : ''
      }

      const CONTENT_TYPE_EXT_MAP: Record<string, string> = {
        'application/pdf': 'pdf',
        'application/msword': 'doc',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document': 'docx',
        'application/vnd.ms-excel': 'xls',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': 'xlsx',
        'application/vnd.ms-powerpoint': 'ppt',
        'application/vnd.openxmlformats-officedocument.presentationml.presentation': 'pptx'
      }
      const mapContentTypeToExt = (ct: string): string => {
        if (!ct) return ''
        const mime = ct.split(';')[0].trim().toLowerCase()
        return CONTENT_TYPE_EXT_MAP[mime] || ''
      }

      const payloadFileType = payload.file_type ? String(payload.file_type).trim().toLowerCase().replace(/^\./, '') : ''
      const payloadFilename = payload.filename ? String(payload.filename).trim() : ''
      const extractOrigin = (u: string): string => {
        const match = u.match(/^(https?:\/\/[^/?#]+)/i)
        return match ? match[1].toLowerCase() : ''
      }
      const isSameOrigin = Boolean(extractOrigin(fileUrl)) && extractOrigin(fileUrl) === extractOrigin(getBaseUrl())

      if (Taro.getEnv() === Taro.ENV_TYPE.WEAPP && typeof Taro.downloadFile === 'function') {
        let loadingShown = false
        const safeHideLoading = () => {
          if (loadingShown) {
            hideSafeLoading()
            loadingShown = false
          }
        }
        try {
          const buildDownloadHeader = async (): Promise<Record<string, string>> => {
            if (!isSameOrigin) return {}
            const h: Record<string, string> = {}
            const appId = getCurrentAppId()
            if (appId) h['X-WX-AppID'] = appId
            const token = (await getValidAccessToken()) || getStoredSession()?.access_token || ''
            if (token) h['Authorization'] = `Bearer ${token}`
            return h
          }

          if (isSameOrigin) {
            await ensureSession()
          }
          showSafeLoading({ title: '正在下载...', mask: true })
          loadingShown = true
          let header = await buildDownloadHeader()
          let downloaded: any = await Taro.downloadFile({
            url: fileUrl,
            ...(Object.keys(header).length > 0 ? { header } : {})
          })
          // 同源 401 时先刷新会话，失败则回退一次微信登录，再单次重试
          if (downloaded.statusCode === 401 && isSameOrigin) {
            const refreshed = (await refreshSession()) || (await loginWithWechat())
            if (refreshed?.access_token) {
              header = await buildDownloadHeader()
              downloaded = await Taro.downloadFile({
                url: fileUrl,
                ...(Object.keys(header).length > 0 ? { header } : {})
              })
            }
          }
          safeHideLoading()
          if (downloaded.statusCode !== 200 || !downloaded.tempFilePath) {
            throw new Error(`文件下载失败(${downloaded.statusCode})`)
          }

          const contentDisposition = getHeaderValue(downloaded.header, 'content-disposition')
          const contentType = getHeaderValue(downloaded.header, 'content-type').toLowerCase()
          const dispositionFilename = extractDispositionFilename(contentDisposition)
          const resolvedFileType =
            payloadFileType ||
            extractExt(payloadFilename) ||
            extractExt(dispositionFilename) ||
            mapContentTypeToExt(contentType) ||
            extractExt(fileUrl)

          const isExplicitJson =
            resolvedFileType === 'json' ||
            /\.json$/i.test(payloadFilename) ||
            /\.json(?:[?#].*)?$/i.test(fileUrl)

          // 非显式 .json 文件但返回 application/json 时，检查是否为业务错误信封（code !== 0）
          if (!isExplicitJson && contentType.includes('application/json')) {
            let parsedErrBody: any = null
            try {
              const fs = typeof Taro.getFileSystemManager === 'function' ? Taro.getFileSystemManager() : null
              if (fs && typeof fs.readFileSync === 'function') {
                const rawText = fs.readFileSync(downloaded.tempFilePath, 'utf8')
                if (typeof rawText === 'string' && rawText.trim()) {
                  parsedErrBody = JSON.parse(rawText)
                }
              }
            } catch {
              // 非 JSON 或读取不可用时按普通 JSON 文件继续处理
            }
            if (parsedErrBody && typeof parsedErrBody === 'object' && typeof parsedErrBody.code === 'number' && parsedErrBody.code !== 0) {
              throw new Error(parsedErrBody.msg || parsedErrBody.message || `文件下载失败(${parsedErrBody.code})`)
            }
          }

          const isJsonFile = isExplicitJson || contentType.includes('application/json')

          if (isJsonFile) {
            Taro.showToast({ title: payload.toast || 'JSON 文件已下载', icon: 'success' })
            actionResult = { filePath: downloaded.tempFilePath, url: fileUrl, fileType: 'json' }
            break
          }
          if (typeof Taro.openDocument === 'function') {
            const openDocParams: Record<string, any> = {
              filePath: downloaded.tempFilePath,
              showMenu: payload.show_menu !== false
            }
            if (resolvedFileType && OPEN_DOC_WHITELIST.has(resolvedFileType)) {
              openDocParams.fileType = resolvedFileType
            }
            await Taro.openDocument(openDocParams as any)
          }
          actionResult = { filePath: downloaded.tempFilePath, url: fileUrl, fileType: resolvedFileType || undefined }
          break
        } catch (downloadErr) {
          safeHideLoading()
          console.warn('[SDUI download_file] 原生下载或打开失败:', downloadErr)
          // 同源受保护资源需携带 JWT，失败时不再误导用户复制 401 链接
          if (isSameOrigin) {
            Taro.showToast({ title: payload.error_toast || '文件下载失败，请稍后重试', icon: 'none' })
            actionSuccess = false
            break
          }
        }
      }
      // 非微信环境或非同源公开链接打开失败时降级复制下载链接
      await Taro.setClipboardData({ data: fileUrl })
      Taro.showToast({ title: payload.fallback_toast || '已复制下载链接', icon: 'none' })
      actionResult = { url: fileUrl, fallback: 'clipboard' }
      break
    }

    // 提交微信手机号授权 code 至受控后端端点
    case 'bind_phone': {
      const code = String(
        payload.code ||
        (context as any)?.actionPayload?.code ||
        ''
      ).trim()
      if (!code) {
        Taro.showToast({ title: '缺少微信手机号授权凭证', icon: 'none' })
        actionSuccess = false
        break
      }
      if (!(await ensureSession())) {
        Taro.showToast({ title: '请先完成微信授权登录', icon: 'none' })
        actionSuccess = false
        break
      }
      const endpoint = String(payload.endpoint || action.endpoint || '').trim()
      const targetUrl = endpoint && isEndpointName(endpoint) ? '/api/v1/action/execute' : '/api/v1/auth/bind-phone'
      const reqData = endpoint && isEndpointName(endpoint)
        ? { endpoint, payload: { code }, idempotency_key: payload.idempotency_key || `bind_phone_${Date.now()}` }
        : { code }
      const res = await request<any>({ url: targetUrl, method: 'POST', data: reqData })
      actionResult = res
      const boundPhone = res?.phone_number || res?.phone
      if (boundPhone) {
        appStore.set('user.phone', boundPhone)
        if (context) {
          context.app = appStore.getSnapshot()
        }
      }
      Taro.showToast({ title: payload.toast || '手机号绑定成功', icon: 'success' })
      break
    }

    // 播放指定音频作品并同步 $app.player（若缺 audio_url 且含 play_url_endpoint + play_url_upstream + work_id，先调 /api/v1/data/query 换取真实 play_url）
    case 'audio_play': {
      const myEpoch = ++audioPlayEpoch
      let work = payload.work && typeof payload.work === 'object' ? { ...payload.work } : { ...payload }
      const queue = Array.isArray(payload.queue) ? payload.queue : undefined
      const existingUrl = String(
        work.audio_url || work.play_url || work.preview_url || work.mp3_url || work.src || work.url || ''
      ).trim()
      const playUrlEndpoint = String(payload.play_url_endpoint || work.play_url_endpoint || '').trim()
      const playUrlUpstream = String(payload.play_url_upstream || work.play_url_upstream || '').trim()
      const workId = String(
        payload.work_id ||
        payload.song_id ||
        payload.track_id ||
        work.work_id ||
        work.song_id ||
        work.track_id ||
        work.id ||
        ''
      ).trim()
      if (workId && !work.id) {
        work.id = workId
      }
      let finalAudioUrl = existingUrl
      if (!finalAudioUrl && playUrlEndpoint && workId) {
        if (!playUrlUpstream) {
          console.warn('[SDUI audio_play] 缺少 play_url_upstream，跳过动态换链')
        } else {
          try {
            const res = await request<any>({
              url: '/api/v1/data/query',
              method: 'POST',
              data: {
                upstream: playUrlUpstream,
                path: playUrlEndpoint,
                method: 'GET',
                query: { work_id: workId }
              }
            })
            // 防快速连点回切：若期间已有更新的 audio_play 触发，丢弃过期结果
            if (myEpoch !== audioPlayEpoch) {
              break
            }
            const resolvedPlayUrl = String(
              res?.play_url || res?.audio_url || res?.url || res?.data?.play_url || res?.data?.audio_url || res?.data?.url || ''
            ).trim()
            if (resolvedPlayUrl) {
              finalAudioUrl = resolvedPlayUrl
              work = { ...work, audio_url: resolvedPlayUrl, play_url: resolvedPlayUrl }
            }
          } catch (playUrlErr) {
            if (myEpoch !== audioPlayEpoch) {
              break
            }
            console.warn('[SDUI audio_play] 动态换链失败:', playUrlErr)
          }
        }
      }
      if (myEpoch !== audioPlayEpoch) {
        break
      }
      if (!finalAudioUrl) {
        Taro.showToast({ title: payload.error_toast || '音频地址暂不可用', icon: 'none' })
        actionSuccess = false
        break
      }
      actionResult = audioPlayer.play(work, queue)
      break
    }

    // 控制全局音频播放器（play/resume/pause/toggle/stop/seek/next/prev）
    case 'audio_control': {
      const cmd = String(payload.command || payload.action || payload.op || 'toggle').toLowerCase()
      if (cmd === 'play' || cmd === 'resume') actionResult = audioPlayer.resume()
      else if (cmd === 'pause') actionResult = audioPlayer.pause()
      else if (cmd === 'toggle') actionResult = audioPlayer.toggle()
      else if (cmd === 'stop') actionResult = audioPlayer.stop()
      else if (cmd === 'next') actionResult = audioPlayer.next()
      else if (cmd === 'prev') actionResult = audioPlayer.prev()
      else if (cmd === 'seek') actionResult = audioPlayer.seek(Number(payload.seconds ?? payload.time ?? payload.position ?? 0))
      else {
        actionSuccess = false
      }
      break
    }

    // 独立音频快捷控制动作（audio_toggle / audio_next / audio_prev / audio_pause / audio_resume / audio_stop / audio_seek）
    case 'audio_toggle':
    case 'audio_next':
    case 'audio_prev':
    case 'audio_pause':
    case 'audio_resume':
    case 'audio_stop':
    case 'audio_seek': {
      if (actionType === 'audio_toggle') actionResult = audioPlayer.toggle()
      else if (actionType === 'audio_next') actionResult = audioPlayer.next()
      else if (actionType === 'audio_prev') actionResult = audioPlayer.prev()
      else if (actionType === 'audio_pause') actionResult = audioPlayer.pause()
      else if (actionType === 'audio_resume') actionResult = audioPlayer.resume()
      else if (actionType === 'audio_stop') actionResult = audioPlayer.stop()
      else if (actionType === 'audio_seek') actionResult = audioPlayer.seek(Number(payload.seconds ?? payload.time ?? payload.position ?? 0))
      break
    }

    // 将音频作品加入全局播放队列（纯 SDUI 2.0 标准名）
    case 'audio_queue': {
      const items = payload.items || payload.works || payload.work || payload
      actionResult = audioPlayer.enqueue(items, Boolean(payload.play_now))
      break
    }

    // 触发微信官方原生分享菜单
    case 'share': {
      if (Taro.getEnv() === Taro.ENV_TYPE.WEAPP) {
        try {
          Taro.showShareMenu({
            showShareItems: ['wechatFriends', 'wechatMoment']
          })
          Taro.showToast({
            title: payload.toast || '点击右上角【···】即可快速分享',
            icon: 'none',
            duration: 2500
          })
        } catch (e) {
          Taro.showToast({ title: payload.toast || '请点击右上角分享', icon: 'none' })
        }
      } else {
        Taro.showToast({
          title: payload.toast || '请使用右上角菜单分享',
          icon: 'none'
        })
      }
      break
    }

    // 打开微信小程序设置页（默认附带订阅消息设置）
    case 'open_setting': {
      const res = await Taro.openSetting({
        withSubscriptions: payload.with_subscriptions !== false
      } as any)
      actionResult = res
      break
    }

    default: {
      const fallbackAction = (action as any).fallback_action ?? payload?.fallback_action
      if (fallbackAction && fallbackAction !== action) {
        const fallbackResult = await dispatchAction(fallbackAction, nextDepthContext())
        if (fallbackResult === false) {
          actionSuccess = false
        } else {
          actionResult = fallbackResult
        }
        break
      }
      console.warn(`未识别或暂不支持的 SDUI 动作类型: ${action.type}`)
      if ((action as any).strict === true || payload?.strict === true) {
        actionSuccess = false
      } else {
        // 向前兼容：未知动作默认跳过返回 undefined，不阻断后续动作链
        return undefined
      }
      break
    }
    }
  } catch (err: any) {
    actionSuccess = false
    console.error(`动作 ${action.type} 执行异常:`, err)
    const fallbackErrorActions = normalizeActionList(action.on_error ?? payload?.on_error)
    if (fallbackErrorActions.length > 0) {
      await dispatchEvents({ tap: fallbackErrorActions }, 'tap', nextDepthContext({ result: err }))
    } else {
      Taro.showToast({ title: err?.message || '操作执行失败', icon: 'none' })
    }
  }

  // 6. 执行通用 on_success 动作链 (兼容单个对象与数组，以及 action.on_success 与 payload.on_success)
  const successActions = normalizeActionList(
    action.on_success ?? (action.type !== 'request' ? payload?.on_success : undefined)
  )

  if (actionSuccess && !successChainHandled && successActions.length > 0) {
    const successContext: ActionContext = nextDepthContext({
      state: context?.state,
      app: context?.app,
      data: context?.data,
      result: actionResult !== undefined ? actionResult : context?.result
    })
    if ((await dispatchEvents({ tap: successActions }, 'tap', successContext)) === false) return false
  }

  return actionSuccess ? (actionResult !== undefined ? actionResult : context?.result) : false
}
