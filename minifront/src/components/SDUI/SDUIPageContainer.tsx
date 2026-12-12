// SDUIPageContainer.tsx
import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { View, Text, PageMeta } from '@tarojs/components'
import Taro, { useRouter, useShareAppMessage, useShareTimeline, usePullDownRefresh, useReachBottom, usePageScroll, useDidShow, useDidHide } from '@tarojs/taro'
import { PageDataSource, PageResponseEnvelope, ResponseInterceptor } from '../../types/sdui'
import { request } from '../../utils/request'
import { dispatchAction, getTenantStorageSnapshot, resolveObjectBindings, subscribeTenantStorage } from '../../utils/action'
import { evaluateCondition } from '../../utils/condition'
import { ensureSession, getStoredSession } from '../../utils/auth'
import { appStore, AppStoreState } from '../../utils/appStore'
import { contentPaddingStyle, resolvePageLayout } from '../../utils/pageLayout'
import { setQueryStringParams, setUrlQueryParams } from '../../utils/url'
import { countBlockNodes, createPagePerfTracker, createSetDataProbe, defaultPerfLogger, estimateJsonBytes, installSetDataProbe } from '../../utils/perfTelemetry'
import { setStatePath } from '../../utils/statePath'
import { AppleNavbar } from '../AppleNavbar'
import { SafeBlockRenderer } from './BlockRenderer'
import { PrivacyGuardModal } from './PrivacyGuardModal'
import { hasTWToken } from './twEngine'
import './SDUIPageContainer.scss'

// 白名单校验：仅允许 --sdui-* 主题令牌键名与安全 CSS 值，杜绝任意样式注入
const SAFE_THEME_TOKEN_KEY = /^--sdui-[a-z0-9-]+$/i
const UNSAFE_THEME_TOKEN_VALUE = /[;{}<>]|url\s*\(|expression\s*\(|@import|javascript:/i
const UNSAFE_DATA_KEYS = new Set(['__proto__', 'constructor', 'prototype'])
// 页面 ID 安全白名单正则，防止路径穿越或异常路由注入
const SAFE_PAGE_ID_PATTERN = /^[a-zA-Z0-9_-]{1,64}$/

// 通用进程级 SWR 页面协议与数据源缓存：切 Tab 或回访页面 0ms 瞬开呈现完整内容，同时后台静默热更
const PAGE_PROTOCOL_CACHE_MAX = 60
const PAGE_PROTOCOL_CACHE_TTL_MS = 5 * 60 * 1000
const PAGE_DATA_CACHE_TTL_MS = 2 * 60 * 1000
const pageProtocolCache = new Map<string, { envelope: PageResponseEnvelope; cachedAt: number }>()
const pageDataCache = new Map<string, { values: Record<string, any>; cachedAt: number }>()
// 飞行中协议请求并发去重表：防止快速连点切页时重复并发拉取同一协议占满小程序连接池
const inFlightProtocolRequests = new Map<string, Promise<PageResponseEnvelope>>()
// 已完成本轮静默预热的同级页面集合，避免重复预热
const prefetchedProtocolKeys = new Set<string>()
// 记住当前租户最近主题（默认浅色 light_clean），加载期零黑屏闪烁且同样兼容深色租户
let lastKnownTenantTheme = 'light_clean'
// 页面渲染性能采集器（进程级共享）：按 页面#修订号 去重，默认 20% 稳定采样，
// 生产写入微信实时日志，后续据此评估 setData 规模与首屏渲染耗时。
const pagePerfTracker = createPagePerfTracker({ logger: defaultPerfLogger, sampleRate: 0.2 })

function getCachedPageData(cacheKey: string): Record<string, any> | null {
  const entry = pageDataCache.get(cacheKey)
  if (!entry) return null
  if (Date.now() - entry.cachedAt > PAGE_DATA_CACHE_TTL_MS) {
    pageDataCache.delete(cacheKey)
    return null
  }
  return entry.values
}

function setCachedPageData(cacheKey: string, key: string, value: any) {
  const prev = getCachedPageData(cacheKey) || {}
  if (pageDataCache.size >= PAGE_PROTOCOL_CACHE_MAX && !pageDataCache.has(cacheKey)) {
    const oldestKey = pageDataCache.keys().next().value
    if (oldestKey) pageDataCache.delete(oldestKey)
  }
  pageDataCache.set(cacheKey, {
    values: { ...prev, [key]: value },
    cachedAt: Date.now()
  })
}

/** 构造带会话隔离前缀的页面协议缓存键（防止切换登录态时跨账号串数据） */
function buildProtocolCacheKey(pageId: string, queryStr: string): string {
  const session = getStoredSession()
  const sessionScope = session?.user?.id
    ? `u${session.user.id}`
    : (session?.access_token ? `t${session.access_token.slice(-10)}` : 'anon')
  return `${sessionScope}:${pageId}${queryStr}`
}

function getCachedPageEnvelope(cacheKey: string): PageResponseEnvelope | null {
  const entry = pageProtocolCache.get(cacheKey)
  if (!entry) return null
  if (Date.now() - entry.cachedAt > PAGE_PROTOCOL_CACHE_TTL_MS) {
    pageProtocolCache.delete(cacheKey)
    return null
  }
  return entry.envelope
}

function setCachedPageEnvelope(cacheKey: string, env: PageResponseEnvelope) {
  if (!env?.page) return
  if (env.page.theme) {
    lastKnownTenantTheme = env.page.theme
  }
  if (pageProtocolCache.size >= PAGE_PROTOCOL_CACHE_MAX) {
    const oldestKey = pageProtocolCache.keys().next().value
    if (oldestKey) pageProtocolCache.delete(oldestKey)
  }
  pageProtocolCache.set(cacheKey, { envelope: env, cachedAt: Date.now() })
}

/** 并发去重拉取页面协议，同一 cacheKey 在飞行中复用同一 Promise，设置 8 秒超时防止真机长时间卡死 */
function fetchProtocolDedup(cacheKey: string, protocolUrl: string, silent: boolean): Promise<PageResponseEnvelope> {
  const existing = inFlightProtocolRequests.get(cacheKey)
  if (existing) return existing
  const clearInFlight = (p: Promise<PageResponseEnvelope>) => {
    if (inFlightProtocolRequests.get(cacheKey) === p) {
      inFlightProtocolRequests.delete(cacheKey)
    }
  }
  const reqPromise = request<PageResponseEnvelope>({
    url: protocolUrl,
    method: 'GET',
    timeout: 8000,
    silent
  })
  const trackedPromise = reqPromise.then(
    (res) => {
      clearInFlight(trackedPromise)
      return res
    },
    (err) => {
      clearInFlight(trackedPromise)
      throw err
    }
  )
  inFlightProtocolRequests.set(cacheKey, trackedPromise)
  return trackedPromise
}

/** 从通用固定底栏积木树中自动提取同级 redirect 目标 page_id（纯协议驱动，零业务硬编码） */
function extractSiblingRedirectPageIds(env: PageResponseEnvelope | null | undefined, currentPageId: string): string[] {
  const blocks = env?.page?.blocks
  if (!Array.isArray(blocks) || blocks.length === 0) return []
  const found = new Set<string>()
  const collectActions = (node: any) => {
    if (!node || typeof node !== 'object') return
    const actionCandidates: any[] = []
    if (node.action) actionCandidates.push(node.action)
    if (node.events && typeof node.events === 'object') {
      Object.values(node.events).forEach((ev: any) => {
        if (Array.isArray(ev)) actionCandidates.push(...ev)
        else if (ev) actionCandidates.push(ev)
      })
    }
    for (const act of actionCandidates) {
      if (!act || typeof act !== 'object') continue
      const t = String(act.type || '').toLowerCase()
      const openType = String(act.payload?.open_type || act.payload?.type || '').toLowerCase()
      if (t === 'redirect' || (t === 'navigate' && openType === 'redirect')) {
        const pid = String(act.payload?.page_id || '').trim()
        if (pid && pid !== currentPageId && SAFE_PAGE_ID_PATTERN.test(pid) && !act.payload?.query && !act.payload?.id) {
          found.add(pid)
        }
      }
    }
    const children = Array.isArray(node.children) ? node.children : (Array.isArray(node.props?.children) ? node.props.children : [])
    for (const child of children) {
      collectActions(child)
    }
  }
  for (const b of blocks) {
    const tw = String((b as any)?.tw || '')
    if (hasTWToken(tw, 'fixed') && hasTWToken(tw, 'bottom-0')) {
      collectActions(b)
    }
  }
  return Array.from(found).slice(0, 5)
}

/** 后台空闲静默预热同级 Tab 协议进内存缓存，使首次切 Tab 也能 0ms 首帧直出零骨架屏 */
function prefetchSiblingTabProtocols(env: PageResponseEnvelope | null | undefined, currentPageId: string): void {
  const targetIds = extractSiblingRedirectPageIds(env, currentPageId)
  if (targetIds.length === 0) return
  setTimeout(() => {
    targetIds.forEach((pid) => {
      const cacheKey = buildProtocolCacheKey(pid, '')
      if (getCachedPageEnvelope(cacheKey) || prefetchedProtocolKeys.has(cacheKey)) return
      prefetchedProtocolKeys.add(cacheKey)
      fetchProtocolDedup(cacheKey, `/api/v1/page/${encodeURIComponent(pid)}`, true)
        .then((res) => {
          if (res?.page && (!res.page.require_auth || (Array.isArray(res.page.blocks) && res.page.blocks.length > 0))) {
            setCachedPageEnvelope(cacheKey, res)
          }
        })
        .catch(() => {
          prefetchedProtocolKeys.delete(cacheKey)
        })
    })
  }, 800)
}

// 进程级只读 $env 缓存，优先使用新版拆分 API 替代已废弃的 getSystemInfoSync
interface ReadonlyEnvSnapshot {
  platform: string
  envVersion: string
  SDKVersion: string
  screenWidth: number
  safeAreaBottom: number
}
let cachedEnvSnapshot: Readonly<ReadonlyEnvSnapshot> | null = null

function getReadonlyEnvSnapshot(): Readonly<ReadonlyEnvSnapshot> {
  if (cachedEnvSnapshot) return cachedEnvSnapshot
  let platform = ''
  let envVersion = 'release'
  let SDKVersion = ''
  let screenWidth = 375
  let safeAreaBottom = 0
  try {
    const winInfo = (Taro as any).getWindowInfo?.()
    const deviceInfo = (Taro as any).getDeviceInfo?.()
    const appBaseInfo = (Taro as any).getAppBaseInfo?.()
    const accountInfo = Taro.getAccountInfoSync?.()
    const fallbackSys = (!winInfo || !deviceInfo || !appBaseInfo) ? Taro.getSystemInfoSync?.() : null

    platform = String(deviceInfo?.platform || fallbackSys?.platform || '')
    envVersion = String(accountInfo?.miniProgram?.envVersion || 'release')
    SDKVersion = String(appBaseInfo?.SDKVersion || fallbackSys?.SDKVersion || '')
    screenWidth = Number(winInfo?.screenWidth || fallbackSys?.screenWidth || 375)
    const screenHeight = Number(winInfo?.screenHeight || fallbackSys?.screenHeight || 0)
    const safeBottom = Number(winInfo?.safeArea?.bottom || fallbackSys?.safeArea?.bottom || 0)
    if (screenHeight > 0 && safeBottom > 0 && screenHeight >= safeBottom) {
      safeAreaBottom = screenHeight - safeBottom
    }
  } catch {
    // 非小程序环境静默使用安全默认值
  }
  cachedEnvSnapshot = Object.freeze({
    platform,
    envVersion,
    SDKVersion,
    screenWidth,
    safeAreaBottom
  })
  return cachedEnvSnapshot
}

/** 按安全白名单过滤 theme_tokens，仅返回可安全注入 style 的 CSS 变量键值对 */
export function filterSafeThemeTokens(tokens?: Record<string, string>): Record<string, string> {
  if (!tokens || typeof tokens !== 'object' || Array.isArray(tokens)) return {}
  const safe: Record<string, string> = {}
  for (const [key, rawVal] of Object.entries(tokens)) {
    if (!SAFE_THEME_TOKEN_KEY.test(key)) continue
    if (typeof rawVal !== 'string') continue
    const val = rawVal.trim()
    if (!val || val.length > 128 || UNSAFE_THEME_TOKEN_VALUE.test(val)) continue
    safe[key] = val
  }
  return safe
}

/** 安全按点路径提取响应字段（供 data_sources.response_path 使用） */
function extractByResponsePath(source: any, path?: string): any {
  if (!path || typeof path !== 'string') return source
  const segments = path.split('.').map((s) => s.trim()).filter(Boolean)
  let current = source
  for (const seg of segments) {
    if (UNSAFE_DATA_KEYS.has(seg) || current == null || typeof current !== 'object') return undefined
    current = current[seg]
  }
  return current
}

/** 安全解码小程序路由参数中的百分号编码（避免中文/符号参数变成 %E4%B8... 导致展示乱码或检索失效） */
export function decodeRouterParams(raw?: Record<string, any> | null): Record<string, any> {
  if (!raw || typeof raw !== 'object') return {}
  const decoded: Record<string, any> = {}
  for (const [k, v] of Object.entries(raw)) {
    if (typeof v === 'string' && v.includes('%')) {
      try {
        decoded[k] = decodeURIComponent(v)
      } catch {
        decoded[k] = v
      }
    } else {
      decoded[k] = v
    }
  }
  return decoded
}

/**
 * SDUI 万能动态承载页容器 (Universal Dynamic Page Container)
 * 纯粹由后端下发的 JSON 协议完全驱动排版、积木组件与交互动作
 */
interface SDUIPageContainerProps {
  // 覆盖路由中的 page_id；首页固定为 home。
  pageId?: string
  // 页面协议未下发标题时的兜底标题。
  defaultTitle?: string
  // 分享路径前缀；默认当前动态页。
  shareBasePath?: string
  // 朋友圈默认 query；默认携带 page_id。
  defaultTimelineQuery?: string
  // 离线静态协议信封：开发者工具验收或本地预览注入后不再发起网络请求。
  staticEnvelope?: PageResponseEnvelope
  // 静态信封配套的页面初始 $state（仅本地预览使用，不影响线上协议）。
  staticState?: Record<string, any>
}

export default function SDUIPageContainer({
  pageId: pageIdOverride,
  defaultTitle = '',
  shareBasePath,
  defaultTimelineQuery,
  staticEnvelope,
  staticState
}: SDUIPageContainerProps) {
  // 静态信封以 ref 恒定保存：供拉取函数与副作用判断，不参与依赖数组
  const staticEnvelopeRef = useRef<PageResponseEnvelope | undefined>(staticEnvelope)
  staticEnvelopeRef.current = staticEnvelope
  // 首次挂载提前锁定当前页路由参数（自动安全解码 URL 百分号编码），用于首帧同步命中 SWR 缓存消除骨架屏闪烁
  const router = useRouter()
  const lockedRouterParamsRef = useRef<Record<string, any> | null>(null)
  if (lockedRouterParamsRef.current === null) {
    lockedRouterParamsRef.current = decodeRouterParams(router?.params || Taro.getCurrentInstance().router?.params || {})
  }
  const routerParams = lockedRouterParamsRef.current
  const rawPageId = String(pageIdOverride || routerParams.page_id || 'home').trim()
  const pageId = SAFE_PAGE_ID_PATTERN.test(rawPageId) ? rawPageId : 'home'
  const initialQueryStr = useMemo(() => {
    const entries = Object.entries(routerParams)
      .filter(([k]) => k !== 'page_id')
      .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
    return entries.length > 0 ? `?${entries.join('&')}` : ''
  }, [routerParams])
  const initialCacheKey = buildProtocolCacheKey(pageId, initialQueryStr)
  const initialCachedRef = useRef<PageResponseEnvelope | null | undefined>(undefined)
  const initialCachedDataRef = useRef<Record<string, any> | undefined>(undefined)
  if (initialCachedRef.current === undefined) {
    const rawCached = getCachedPageEnvelope(initialCacheKey)
    initialCachedRef.current = staticEnvelopeRef.current || (
      rawCached && (!rawCached.page?.require_auth || Boolean(getStoredSession()?.access_token))
        ? rawCached
        : null
    )
    initialCachedDataRef.current = initialCachedRef.current
      ? (staticEnvelopeRef.current ? {} : (getCachedPageData(initialCacheKey) || {}))
      : {}
  }
  // 标记首帧是否已同步完成缓存水合，避免首次 useEffect 重复触发全页 setData 重绘
  const hydratedFirstFrameRef = useRef<boolean>(Boolean(initialCachedRef.current))
  // 协议加载计时锚点：用于采样网络耗时与是否命中进程缓存
  const protocolFromCacheRef = useRef<boolean>(Boolean(initialCachedRef.current))
  const protocolNetworkMsRef = useRef<number>(0)
  // 数据源批量拉取计时锚点
  const dataSourceStartedAtRef = useRef<number>(0)

  // 当前动态承载页统一响应信封（命中进程缓存时首帧 0ms 同步渲染真实内容与 TabBar）
  const [envelope, setEnvelope] = useState<PageResponseEnvelope | null>(initialCachedRef.current)
  // 本次协议渲染起点：随 envelope / 页面变化重新计时，供提交耗时采样使用（避免在渲染期写 ref）
  const renderStartedAt = useMemo(() => Date.now(), [envelope, pageId])
  // 加载中状态
  const [loading, setLoading] = useState<boolean>(!initialCachedRef.current)
  // 错误提示文案
  const [errorMsg, setErrorMsg] = useState<string>('')
  // 是否需要登录授权阻断
  const [authRequired, setAuthRequired] = useState<boolean>(false)
  // 页面响应式状态空间 ($state.* 真实闭环)；静态信封可注入初始状态用于本地预览
  const [pageState, setPageState] = useState<Record<string, any>>(() =>
    staticEnvelopeRef.current ? { ...(staticState || {}) } : {}
  )
  // 页面声明式数据源结果空间 ($data.*)，命中缓存时首帧直出历史数据消除布局跳动
  const [dataSourceValues, setDataSourceValues] = useState<Record<string, any>>(initialCachedDataRef.current || {})
  // 跨页全局响应式状态快照 ($app.*)
  const [appState, setAppState] = useState<AppStoreState>(() => appStore.getSnapshot())
  // 租户本地存储版本号（由 storage_set / storage_remove 变更驱动，避免高频状态变化触发同步扫盘）
  const [storageVersion, setStorageVersion] = useState<number>(0)
  const [blockStates, setBlockStates] = useState<Record<string, string>>({})
  // 活跃弹窗 ID 集合，支持多弹窗并发锁滚动
  const [activeOverlayIds, setActiveOverlayIds] = useState<Set<string>>(() => new Set())
  const overlayOpen = activeOverlayIds.size > 0
  // 防止旧一轮并行拉数回写覆盖新一轮刷新结果
  const dataFetchEpochRef = useRef<number>(0)
  // 防止旧一轮协议拉取覆盖新一轮协议
  const protocolEpochRef = useRef<number>(0)
  // 组件卸载守卫，避免异步回调在卸载后 setState
  const unmountedRef = useRef<boolean>(false)
  // 页面可见性守卫：切入后台时暂停响应 $app 高频推送，切回前台时立即同步最新快照
  const isPageVisibleRef = useRef<boolean>(true)
  // 最新渲染态引用，供 useDidShow 极端竞态自愈检查使用
  const renderStateRef = useRef({ hasEnvelope: Boolean(initialCachedRef.current), loading: !initialCachedRef.current, hasError: false, authRequired: false })
  renderStateRef.current = {
    hasEnvelope: Boolean(envelope),
    loading,
    hasError: Boolean(errorMsg),
    authRequired
  }

  useEffect(() => {
    unmountedRef.current = false
    return () => {
      unmountedRef.current = true
    }
  }, [])

  useDidHide(() => {
    isPageVisibleRef.current = false
  })

  useDidShow(() => {
    isPageVisibleRef.current = true
    setAppState(appStore.getSnapshot())
    // 极端快速切页竞态自愈：若页面可见但协议为空且未处于加载/报错/鉴权阻断态，自动补拉协议
    const st = renderStateRef.current
    if (!st.hasEnvelope && !st.loading && !st.hasError && !st.authRequired) {
      void fetchPageProtocolRef.current?.()
    }
  })

  // 订阅跨页全局状态中心 ($app)，仅前台可见页响应高频推送
  useEffect(() => {
    setAppState(appStore.getSnapshot())
    return appStore.subscribe((snapshot) => {
      if (isPageVisibleRef.current) {
        setAppState(snapshot)
      }
    })
  }, [])

  // 订阅租户隔离本地存储变更 ($storage)
  useEffect(() => {
    if (typeof subscribeTenantStorage !== 'function') return undefined
    return subscribeTenantStorage(() => {
      setStorageVersion((v) => v + 1)
    })
  }, [])

  // 状态原子更新方法 (支持 actions.save_as 触发 React 重新渲染)
  const updateState = useCallback((key: string, value: any) => {
    setPageState((prev) => ({
      ...prev,
      [key]: value
    }))
  }, [])

  // 嵌套状态路径更新方法（表单/日期区间等 a.b.c 绑定）
  // 走函数式更新，保证同帧内连续写两个字段时不会互相覆盖。
  const updateStatePath = useCallback((path: string, value: any) => {
    setPageState((prev) => setStatePath(prev, path, value))
  }, [])

  // 页面声明式数据源原地更新方法 (支持 request_data save_to_data 刷新 $data.*)
  const updateDataSource = useCallback((key: string, value: any) => {
    setDataSourceValues((prev) => ({
      ...prev,
      [key]: value
    }))
  }, [])

  // 稳定积木局部状态更新回调
  const setBlockState = useCallback((blockId: string, state: string) => {
    setBlockStates((prev) => ({ ...prev, [blockId]: state }))
  }, [])

  // 多弹窗并发滚动锁管理回调
  const setOverlayOpen = useCallback((open: boolean, modalId = 'default') => {
    setActiveOverlayIds((prev) => {
      const hasId = prev.has(modalId)
      if (open && hasId) return prev
      if (!open && !hasId) return prev
      const next = new Set(prev)
      if (open) next.add(modalId)
      else next.delete(modalId)
      return next
    })
  }, [])

  const fetchPageProtocolRef = useRef<(() => Promise<void>) | null>(null)
  const pageStateRef = useRef<Record<string, any>>(pageState)
  pageStateRef.current = pageState
  const blockStatesRef = useRef<Record<string, string>>(blockStates)
  blockStatesRef.current = blockStates
  const mergedPageDataRef = useRef<Record<string, any>>({})
  // 最新协议引用：供动作派发读取，保证 handleBlockAction 引用稳定（memo 化积木不再因它重渲染）
  const envelopeRef = useRef<PageResponseEnvelope | null>(envelope)
  envelopeRef.current = envelope

  // 只读运行环境快照 ($env)
  const envSnapshot = useMemo(() => getReadonlyEnvSnapshot(), [])
  // 租户隔离本地存储快照 ($storage)
  const storageSnapshot = useMemo(() => {
    try {
      return typeof getTenantStorageSnapshot === 'function' ? getTenantStorageSnapshot() : {}
    } catch {
      return {}
    }
  }, [storageVersion])
  const storageSnapshotRef = useRef<Record<string, any>>(storageSnapshot)
  storageSnapshotRef.current = storageSnapshot

  // 并行拉取页面声明式外部数据源 (trigger !== 'manual')，维护 target_blocks 状态并触发 response_interceptors
  const fetchOnLoadDataSources = useCallback(async (env: PageResponseEnvelope) => {
    const sources: PageDataSource[] = Array.isArray(env?.page?.data_sources)
      ? env.page.data_sources.filter((ds) => ds && ds.key && ds.upstream && ds.path && ds.trigger !== 'manual')
      : []
    if (sources.length === 0) return

    const epoch = ++dataFetchEpochRef.current
    // 性能采样：记录本批数据源拉取起点
    dataSourceStartedAtRef.current = Date.now()
    const interceptors: ResponseInterceptor[] = Array.isArray(env?.response_interceptors)
      ? env.response_interceptors
      : []

    const batchSetBlocks = (ids: string[] | undefined, state: string) => {
      if (!Array.isArray(ids) || ids.length === 0) return
      setBlockStates((prev) => {
        const next = { ...prev }
        ids.forEach((id) => {
          if (id) next[id] = state
        })
        return next
      })
    }

    const bindCtx = {
      entity: env?.data,
      data: { ...(env?.data || {}), ...mergedPageDataRef.current },
      page: env?.page,
      query: routerParams,
      state: pageStateRef.current,
      app: appStore.getSnapshot(),
      env: envSnapshot,
      $env: envSnapshot,
      storage: storageSnapshotRef.current,
      $storage: storageSnapshotRef.current
    }

    const wave1Data: Record<string, any> = {}
    const dsCacheKey = buildProtocolCacheKey(pageId, initialQueryStr)
    const cachedDataSnapshot = getCachedPageData(dsCacheKey) || {}
    const runSingleSource = async (ds: PageDataSource, currentCtx: typeof bindCtx) => {
      if (UNSAFE_DATA_KEYS.has(ds.key)) return
      const hasCachedForKey = Object.prototype.hasOwnProperty.call(cachedDataSnapshot, ds.key)
      if (!hasCachedForKey) {
        batchSetBlocks(ds.target_blocks, 'loading')
      }
      try {
        if (ds.require_auth) {
          const authed = await ensureSession()
          if (!authed) {
            if (!hasCachedForKey) batchSetBlocks(ds.target_blocks, 'error')
            return
          }
        }
        const resolvedQuery = ds.query ? resolveObjectBindings(ds.query, currentCtx) : undefined
        const resolvedBody = ds.body ? resolveObjectBindings(ds.body, currentCtx) : undefined
        const res = await request<any>({
          url: '/api/v1/data/query',
          method: 'POST',
          silent: Boolean(ds.optional) || hasCachedForKey,
          data: {
            upstream: ds.upstream,
            path: ds.path,
            method: (ds.method || 'GET').toUpperCase(),
            ...(resolvedQuery ? { query: resolvedQuery } : {}),
            ...(resolvedBody ? { body: resolvedBody } : {})
          }
        })
        if (unmountedRef.current || dataFetchEpochRef.current !== epoch) return
        const extracted = ds.response_path ? extractByResponsePath(res, ds.response_path) : res
        wave1Data[ds.key] = extracted
        setCachedPageData(dsCacheKey, ds.key, extracted)
        setDataSourceValues((prev) => ({
          ...prev,
          [ds.key]: extracted
        }))
        batchSetBlocks(ds.target_blocks, 'normal')
      } catch (err: any) {
        if (unmountedRef.current || dataFetchEpochRef.current !== epoch) return
        if (!hasCachedForKey) {
          batchSetBlocks(ds.target_blocks, 'error')
        }
        const errCode = String(err?.errorCode || err?.raw?.error_code || '').trim()
        const matched = errCode
          ? interceptors.find((item) => item && item.error_code === errCode && item.action)
          : undefined
        if (matched) {
          dispatchAction(matched.action, {
            refresh: () => {
              void fetchPageProtocolRef.current?.()
            },
            entity: env?.data,
            data: mergedPageDataRef.current,
            page: env?.page,
            query: routerParams,
            app: appStore.getSnapshot(),
            env: envSnapshot,
            $env: envSnapshot,
            storage: storageSnapshotRef.current,
            $storage: storageSnapshotRef.current,
            state: pageStateRef.current,
            updateState,
            updateDataSource,
            blockStates: blockStatesRef.current,
            capabilities: env?.capabilities_required || [],
            viewer: env?.viewer || {},
            responseInterceptors: interceptors,
            setBlockState,
            error: err,
            result: err
          })
        }
      }
    }

    const baseSources = sources.filter((ds) => !ds.when)
    const gatedSources = sources.filter((ds) => Boolean(ds.when))

    await Promise.all(baseSources.map((ds) => runSingleSource(ds, bindCtx)))

    if (gatedSources.length > 0 && !unmountedRef.current && dataFetchEpochRef.current === epoch) {
      const wave2Ctx = {
        ...bindCtx,
        data: { ...bindCtx.data, ...wave1Data }
      }
      const allowedGated = gatedSources.filter((ds) => evaluateCondition(ds.when, wave2Ctx))
      if (allowedGated.length > 0) {
        await Promise.all(allowedGated.map((ds) => runSingleSource(ds, wave2Ctx)))
      }
    }

    // 性能采样：本批数据源回写规模与总耗时（含门控二波），用于评估 setData 压力。
    // 先判定是否采样，命中后才做数据体序列化，避免未采样页面白付序列化成本。
    if (!unmountedRef.current && dataFetchEpochRef.current === epoch) {
      const revision = Number(env?.page?.revision) || 0
      if (pagePerfTracker.shouldReportDataSources(pageId, revision)) {
        pagePerfTracker.reportDataSources({
          pageId,
          revision,
          sourceCount: sources.length,
          payloadBytes: estimateJsonBytes(wave1Data),
          totalMs: Math.max(0, Date.now() - dataSourceStartedAtRef.current)
        })
      }
    }
  }, [envSnapshot, pageId, routerParams, setBlockState, updateDataSource, updateState])

  // 拉取服务端动态页面协议（支持 SWR 进程缓存瞬开 + 后台无感热更）
  const fetchPageProtocol = useCallback(async (forceRefresh = false) => {
    // 静态信封（本地预览/验收）不发起任何网络请求，交互仍由完整运行时处理
    if (staticEnvelopeRef.current) return
    const protocolEpoch = ++protocolEpochRef.current
    // 性能采样：记录本次协议加载起点
    const perfStartedAt = Date.now()
    // 重拉协议前递增数据源世代号，避免旧请求回写污染
    dataFetchEpochRef.current += 1
    const isInitialHydratedSWR = !forceRefresh && hydratedFirstFrameRef.current
    hydratedFirstFrameRef.current = false
    if (!isInitialHydratedSWR) {
      setPageState({})
      setBlockStates({})
    }

    const queryStr = initialQueryStr
    const protocolUrl = `/api/v1/page/${encodeURIComponent(pageId)}${queryStr}`
    const cacheKey = buildProtocolCacheKey(pageId, queryStr)
    const cachedEnv = !forceRefresh ? getCachedPageEnvelope(cacheKey) : null

    const applyNavBarFromEnvelope = (env: PageResponseEnvelope) => {
      if (env?.page?.title) {
        Promise.resolve(Taro.setNavigationBarTitle({ title: env.page.title })).catch(() => {})
      }
      try {
        const isLightTheme = (env?.page?.theme || lastKnownTenantTheme) === 'light_clean'
        Promise.resolve(
          Taro.setNavigationBarColor({
            frontColor: isLightTheme ? '#000000' : '#ffffff',
            backgroundColor: isLightTheme ? '#ffffff' : '#0b0b0e'
          })
        ).catch(() => {})
      } catch {
        // 个别运行端不支持动态修改状态栏前景色时静默降级
      }
    }

    let servedFromCache = false
    const canServeCached = Boolean(cachedEnv) && (!cachedEnv?.page?.require_auth || Boolean(getStoredSession()?.access_token))
    protocolFromCacheRef.current = canServeCached
    if (canServeCached && cachedEnv) {
      // 命中有效协议缓存：0ms 保持首帧已呈现内容不重绘，静默在后台刷新最新数据源与协议版本
      servedFromCache = true
      if (!isInitialHydratedSWR) {
        setEnvelope(cachedEnv)
        setDataSourceValues(getCachedPageData(cacheKey) || {})
        setErrorMsg('')
        setAuthRequired(false)
        setLoading(false)
      }
      applyNavBarFromEnvelope(cachedEnv)
      void fetchOnLoadDataSources(cachedEnv)
      prefetchSiblingTabProtocols(cachedEnv, pageId)
    }

    try {
      if (!servedFromCache) {
        setLoading(true)
        setErrorMsg('')
        setAuthRequired(false)
      }

      const beforeToken = getStoredSession()?.access_token || ''
      let res = await fetchProtocolDedup(cacheKey, protocolUrl, servedFromCache)
      if (unmountedRef.current || protocolEpochRef.current !== protocolEpoch) return

      // 若页面要求登录且尚未完成认证，先触发会话校验；静默登录成功后带新 Token 自动重拉一次协议（单次防递归）
      if (res?.page?.require_auth) {
        const blocksEmpty = !Array.isArray(res?.page?.blocks) || res.page.blocks.length === 0
        const session = await ensureSession()
        if (unmountedRef.current || protocolEpochRef.current !== protocolEpoch) return
        if (!session) {
          setAuthRequired(true)
          // 该信封来自网络，采样标记必须同步为「非缓存」
          protocolFromCacheRef.current = false
          setEnvelope(res)
          return
        }
        const afterToken = getStoredSession()?.access_token || ''
        if (beforeToken !== afterToken || blocksEmpty) {
          const retriedRes = await request<PageResponseEnvelope>({
            url: protocolUrl,
            method: 'GET',
            timeout: 8000
          })
          if (unmountedRef.current || protocolEpochRef.current !== protocolEpoch) return
          res = retriedRes
        }
      }

      // 性能采样：协议网络往返耗时（含必要的登录态重试）
      protocolNetworkMsRef.current = Math.max(0, Date.now() - perfStartedAt)
      // 接下来要应用的协议来自网络：SWR 后台热更后不能再沿用「命中缓存」标记，否则采样统计会低估网络耗时
      protocolFromCacheRef.current = false
      const finalCacheKey = buildProtocolCacheKey(pageId, queryStr)
      setCachedPageEnvelope(finalCacheKey, res)
      prefetchSiblingTabProtocols(res, pageId)

      if (servedFromCache) {
        // 后台 SWR 校验：若协议版本或内容已更新则无感热更新，未变化时不打断正在展示的数据
        const cachedPageAny = cachedEnv?.page as any
        const nextPageAny = res?.page as any
        const sameRev =
          cachedPageAny?.revision !== undefined &&
          nextPageAny?.revision !== undefined &&
          cachedPageAny.revision === nextPageAny.revision &&
          cachedPageAny?.updated_at === nextPageAny?.updated_at &&
          JSON.stringify(cachedEnv?.page?.blocks || []) === JSON.stringify(res?.page?.blocks || [])
        if (!sameRev) {
          setEnvelope(res)
          applyNavBarFromEnvelope(res)
          void fetchOnLoadDataSources(res)
        }
        return
      }

      setEnvelope(res)
      setDataSourceValues({})
      applyNavBarFromEnvelope(res)

      // 页面协议加载完成后并行拉取 on_load 声明式数据源
      void fetchOnLoadDataSources(res)
    } catch (err: any) {
      if (unmountedRef.current || protocolEpochRef.current !== protocolEpoch) return
      if (servedFromCache) return
      console.error(`获取 SDUI 动态页面 ${pageId} 失败:`, err)
      if (err?.statusCode === 401 || (err?.message && String(err.message).includes('401'))) {
        setAuthRequired(true)
      } else {
        setErrorMsg(err?.message || '网络连接异常，未能加载内容')
      }
    } finally {
      if (!unmountedRef.current && protocolEpochRef.current === protocolEpoch) {
        setLoading(false)
      }
    }
  }, [fetchOnLoadDataSources, pageId, routerParams])

  useEffect(() => {
    if (staticEnvelopeRef.current) return
    fetchPageProtocol()
  }, [fetchPageProtocol])

  // 首帧渲染性能采样：协议版本变化时上报一次（采集器内部再按采样率与 页面#修订号 去重）。
  // 整树遍历与整包序列化放进 collect 惰性执行，未命中采样时不付出这部分首屏成本。
  useEffect(() => {
    if (!envelope?.page) return
    const pageMeta: any = envelope.page
    pagePerfTracker.reportPageLazy(
      {
        pageId,
        revision: Number(pageMeta.revision) || 0,
        fromCache: protocolFromCacheRef.current,
        networkMs: protocolNetworkMsRef.current,
        renderMs: Math.max(0, Date.now() - renderStartedAt)
      },
      () => ({
        blockCount: Array.isArray(pageMeta.blocks) ? pageMeta.blocks.length : 0,
        nodeCount: countBlockNodes(pageMeta.blocks),
        dataSourceCount: Array.isArray(pageMeta.data_sources) ? pageMeta.data_sources.length : 0,
        envelopeBytes: estimateJsonBytes(envelope)
      })
    )
  }, [envelope, pageId, renderStartedAt])

  // setData 桥接计量：探针自身按采样率决定是否启用，未命中采样的会话完全不包裹 setData，
  // 因此这里可以无条件安装。这是「长期性能分析机制」的核心指标——协议层再怎么优化，
  // 也看不到客户端提交后产生的 key 数与字节数；有了它，后端调整后能直接从线上日志验证收益。
  useEffect(() => {
    const revision = Number(envelope?.page?.revision) || 0
    if (!revision) return
    const currentPage: any = (Taro.getCurrentInstance() as any)?.page
    if (!currentPage) return
    const probe = createSetDataProbe({ logger: defaultPerfLogger, pageId, revision, sampleRate: 0.2 })
    const uninstall = installSetDataProbe(currentPage, probe)
    if (!probe.enabled) {
      uninstall()
      return
    }
    // 兜底定时上报：低频交互页面单次访问可能凑不满整个窗口，5 秒落一次避免数据丢失
    const timer = setInterval(() => probe.flush(), 5000)
    return () => {
      clearInterval(timer)
      probe.dispose()
      uninstall()
    }
  }, [envelope, pageId])

  // 微信好友分享配置 (从页面下发协议中动态读取)
  useShareAppMessage(() => {
    const friendConfig = envelope?.page?.share_config?.friend
    const accessMode = envelope?.page?.share_config?.access?.mode
    const shareUserId = (envelope?.viewer as any)?.user_id
    const extras: Record<string, string> = { from: 'share' }
    if (accessMode === 'owner' && shareUserId) extras.share_from = String(shareUserId)
    const target = friendConfig?.path || shareBasePath || `/pages/dynamic/index?page_id=${pageId}`
    return {
      title: friendConfig?.title || envelope?.page?.title || defaultTitle || '',
      path: setUrlQueryParams(target, extras),
      imageUrl: friendConfig?.image_url || envelope?.page?.share_config?.default_image_url
    }
  })

  // 微信朋友圈分享配置 (符合微信客户端规范，使用 query)
  useShareTimeline(() => {
    const timelineConfig = envelope?.page?.share_config?.timeline
    const accessMode = envelope?.page?.share_config?.access?.mode
    const shareUserId = (envelope?.viewer as any)?.user_id
    const extras: Record<string, string> = { from: 'timeline' }
    if (accessMode === 'owner' && shareUserId) extras.share_from = String(shareUserId)
    const target = timelineConfig?.query || defaultTimelineQuery || `page_id=${pageId}`
    return {
      title: timelineConfig?.title || envelope?.page?.title || defaultTitle || '',
      query: setQueryStringParams(target, extras),
      imageUrl: timelineConfig?.image_url || envelope?.page?.share_config?.default_image_url
    }
  })

  // 支持微信小程序原生下拉刷新
  usePullDownRefresh(async () => {
    try {
      await fetchPageProtocol(true)
    } finally {
      Taro.stopPullDownRefresh()
    }
  })

  // 页面滚动轻量级订阅通道：供虚拟滚动 for 原语按需监听，不触发整页 React state 重绘
  const pageScrollTopRef = useRef<number>(0)
  const pageScrollListenersRef = useRef<Set<(scrollTop: number) => void>>(new Set())
  const subscribePageScroll = useCallback((listener: (scrollTop: number) => void) => {
    pageScrollListenersRef.current.add(listener)
    return () => {
      pageScrollListenersRef.current.delete(listener)
    }
  }, [])
  const getPageScrollTop = useCallback(() => pageScrollTopRef.current, [])

  usePageScroll((res) => {
    const top = Number(res?.scrollTop || 0)
    pageScrollTopRef.current = Number.isFinite(top) ? top : 0
    if (pageScrollListenersRef.current.size === 0) return
    pageScrollListenersRef.current.forEach((fn) => {
      try {
        fn(pageScrollTopRef.current)
      } catch {
        // 忽略单个订阅者异常，防止中断滚动事件派发
      }
    })
  })

  // 支持微信小程序原生触底加载
  useReachBottom(() => {
    const pageEvents = (envelope?.page as any)?.events
    if (pageEvents?.reach_bottom) {
      handleBlockAction(pageEvents.reach_bottom, { __event: 'reach_bottom' })
    } else if (pageEvents?.load_more) {
      handleBlockAction(pageEvents.load_more, { __event: 'load_more' })
    }
  })

  // 合并页面初始 data 与并行拉取的声明式数据源结果，统一作为 $data 注入
  const mergedPageData = useMemo(
    () => ({ ...(envelope?.data || {}), ...dataSourceValues }),
    [envelope?.data, dataSourceValues]
  )
  mergedPageDataRef.current = mergedPageData

  // 微信字体大小设置（默认 16）不会自动缩放部分 WebView 文本，这里只对交互按钮做受控放大。
  const fontScale = useMemo(() => {
    try {
      const appBase = (Taro as any).getAppBaseInfo?.()
      const setting = Number(appBase?.fontSizeSetting || Taro.getSystemInfoSync?.()?.fontSizeSetting || 16)
      if (!Number.isFinite(setting)) return 1
      return Math.min(1.35, Math.max(1, setting / 16))
    } catch {
      return 1
    }
  }, [])

  // 受控白名单主题令牌样式（仅允许 --sdui-* 键与安全值），纳入 --sdui-font-scale 透传给 RootPortal
  const themeTokenStyle = useMemo(
    () => ({
      ...filterSafeThemeTokens(envelope?.theme_tokens),
      ['--sdui-font-scale' as any]: String(fontScale)
    }) as React.CSSProperties,
    [envelope?.theme_tokens, fontScale]
  )

  fetchPageProtocolRef.current = fetchPageProtocol

  // 处理积木交互点击 (通过 Ref 读取最新 pageState / blockStates / mergedPageData，消除异步过期闭包脏读)
  // 必须保持引用稳定：积木渲染器已 memo 化，本回调若每次重建会让所有积木重新 diff。
  const handleBlockAction = useCallback((action?: any, extraContext?: Record<string, any>) => {
    const currentEnvelope = envelopeRef.current
    dispatchAction(action, {
      refresh: () => fetchPageProtocol(true),
      entity: currentEnvelope?.data,
      data: mergedPageDataRef.current,
      app: appStore.getSnapshot(),
      env: envSnapshot,
      $env: envSnapshot,
      storage: storageSnapshotRef.current,
      $storage: storageSnapshotRef.current,
      page: currentEnvelope?.page,
      query: routerParams,
      state: pageStateRef.current,
      updateState,
      updateStatePath,
      updateDataSource,
      blockStates: blockStatesRef.current,
      capabilities: currentEnvelope?.capabilities_required || [],
      viewer: currentEnvelope?.viewer || {},
      responseInterceptors: currentEnvelope?.response_interceptors || [],
      setBlockState,
      ...extraContext
    })
  }, [envSnapshot, fetchPageProtocol, routerParams, setBlockState, updateDataSource, updateState, updateStatePath])

  // 触发登录重试
  const handleLoginRetry = async () => {
    const session = await ensureSession()
    if (session) {
      setAuthRequired(false)
      fetchPageProtocol()
    }
  }

  const activeTheme = envelope?.page?.theme || lastKnownTenantTheme || 'light_clean'
  const pageThemeClass = `theme-${activeTheme}`
  const themeClass = `dynamic-page-container ${pageThemeClass}`
  const pageTitle = envelope?.page?.title || defaultTitle

  // 判断顶层节点是否属于固定悬浮层（仅基于 SDUI 2.0 声明：props.fixed === true 或 tw 含 fixed）
  const isFixedLayerBlock = useCallback((b: any): boolean => {
    if (!b) return false
    if (b.props?.fixed === true) return true
    if (typeof b.tw === 'string' && hasTWToken(b.tw, 'fixed')) return true
    return false
  }, [])

  const boundaryResetKey = `${pageId}:${envelope?.page?.revision ?? 0}:${protocolEpochRef.current}`
  const cosCdnUrl = String(
    (envelope as any)?.app?.cos_cdn_url ||
    (envelope as any)?.cos_cdn_url ||
    process.env.TARO_APP_CDN_BASE_URL ||
    ''
  ).trim()
  const blockContext = useMemo(() => ({
    entity: envelope?.data,
    data: mergedPageData,
    app: appState,
    env: envSnapshot,
    $env: envSnapshot,
    storage: storageSnapshot,
    $storage: storageSnapshot,
    page: envelope?.page,
    query: routerParams,
    state: pageState,
    updateState,
    updateStatePath,
    updateDataSource,
    blockStates,
    responseInterceptors: envelope?.response_interceptors || [],
    cos_cdn_url: cosCdnUrl,
    setOverlayOpen,
    fontScale,
    setBlockState,
    themeClass: pageThemeClass,
    themeTokenStyle,
    subscribePageScroll,
    getPageScrollTop,
    __reset_key: boundaryResetKey
  }), [
    envelope,
    mergedPageData,
    appState,
    envSnapshot,
    storageSnapshot,
    routerParams,
    pageState,
    updateState,
    updateStatePath,
    updateDataSource,
    blockStates,
    cosCdnUrl,
    setOverlayOpen,
    fontScale,
    setBlockState,
    pageThemeClass,
    themeTokenStyle,
    subscribePageScroll,
    getPageScrollTop,
    boundaryResetKey
  ])

  // page.blocks 是小程序唯一的运行时渲染输入
  const effectiveBlocks = envelope?.page?.blocks || []
  // 拆分为文档流积木（ScrollView 内）与可见固定层积木（ScrollView 外），先过滤 visible_when 隐藏节点避免底部白缝
  const flowBlocks = useMemo(
    () => effectiveBlocks.filter((b) => !isFixedLayerBlock(b)),
    [effectiveBlocks, isFixedLayerBlock]
  )
  const fixedBlocks = useMemo(
    () => effectiveBlocks.filter((b) =>
      isFixedLayerBlock(b) && (b.visible_when === undefined || evaluateCondition(b.visible_when, blockContext))
    ),
    [effectiveBlocks, isFixedLayerBlock, blockContext]
  )
  const hasFixedBottomNav = useMemo(
    () => fixedBlocks.some((b: any) =>
      b.props?.is_bottom_nav === true ||
      b.props?.role === 'bottom_nav' ||
      (typeof b.tw === 'string' && hasTWToken(b.tw, 'fixed') && (hasTWToken(b.tw, 'bottom-0') || hasTWToken(b.tw, 'bottom-[0]')))
    ),
    [fixedBlocks]
  )
  const safeBottomPadding = hasFixedBottomNav
    ? '170rpx'
    : (fixedBlocks.length > 0 ? '140rpx' : undefined)
  // 页面布局由服务端补齐默认值；客户端再兜底一次，兼容旧缓存或旧服务端协议。
  const pageLayout = resolvePageLayout(envelope?.page?.layout_config)
  const shareGuard = (envelope?.viewer as any)?.share_guard as
    | { mode?: string; title?: string; message?: string; action?: string; action_text?: string; membership_page_id?: string }
    | undefined

  // 分享落地访问拦截：按服务端策略展示提示，不渲染原页面内容。
  const handleShareGuardAction = useCallback(() => {
    if (!shareGuard) return
    if (shareGuard.action === 'login') {
      handleLoginRetry()
      return
    }
    if (shareGuard.action === 'membership') {
      const membershipPageID = shareGuard.membership_page_id || 'membership'
      Taro.navigateTo({ url: `/pages/dynamic/index?page_id=${encodeURIComponent(membershipPageID)}` })
      return
    }
    Taro.reLaunch({ url: '/pages/index/index' })
  }, [shareGuard, handleLoginRetry])

  // 页面级状态占位：协议声明了就用协议积木，未声明才回落到内置占位。
  // 这样骨架的品牌样式、错误文案、空态引导都能由后端发布调整，不需要重新提审前端。
  const statusStates: any = (envelope?.page as any)?.states || null
  const renderStatusBlocks = useCallback((raw: unknown) => {
    if (!Array.isArray(raw) || raw.length === 0) return null
    return (
      <>
        {raw.map((item: any, idx: number) => (
          <SafeBlockRenderer
            key={item?.id || `status_${idx}`}
            block={item}
            onAction={handleBlockAction}
            context={blockContext}
            resetKey={boundaryResetKey}
          />
        ))}
      </>
    )
  }, [handleBlockAction, blockContext, boundaryResetKey])
  const loadingStateNode = renderStatusBlocks(statusStates?.loading)
  const errorStateNode = renderStatusBlocks(statusStates?.error)
  const emptyStateNode = renderStatusBlocks(statusStates?.empty)

  return (
    <View className={themeClass} style={{ ...themeTokenStyle, ['--sdui-font-scale' as any]: String(fontScale) }}>
      <PageMeta pageStyle={overlayOpen ? 'overflow: hidden;' : ''} />
      {/* 苹果原生毛玻璃胶囊对齐导航栏 */}
      <AppleNavbar
        title={pageTitle}
        subtitle={pageLayout.navbar.subtitle}
        bottomGap={pageLayout.navbar.bottomGap}
        backMode={pageLayout.navbar.backMode}
        isTabRoot={hasFixedBottomNav}
        loading={loading}
        theme={activeTheme}
        fontScale={fontScale}
      />

      {/* 页面内容文档流区域（由 PageMeta 负责弹窗期间原生滚动锁） */}
      <View
        className={`page-scroll-body ${overlayOpen ? 'is-overlay-locked' : ''}`.trim()}
        style={{
          padding: contentPaddingStyle(pageLayout.contentPadding),
          maxWidth: pageLayout.contentMaxWidth > 0 ? `${pageLayout.contentMaxWidth}px` : undefined,
          marginLeft: pageLayout.contentMaxWidth > 0 ? 'auto' : undefined,
          marginRight: pageLayout.contentMaxWidth > 0 ? 'auto' : undefined
        }}
      >
        {/* 1. 加载中占位：优先使用协议声明，未声明时回落到内置骨架 */}
        {loading && (
          loadingStateNode || (
            <View className="sdui-loading-skeleton">
              <View className="skeleton-hero" />
              <View className="skeleton-card" />
              <View className="skeleton-btn" />
            </View>
          )
        )}

        {/* 2. 分享落地访问拦截提示 */}
        {!loading && !errorMsg && shareGuard && (
          <View className="sdui-share-guard">
            <Text className="share-guard-emoji">🔐</Text>
            <Text className="share-guard-title">{String(shareGuard.title || '该分享暂不可查看')}</Text>
            <Text className="share-guard-desc">{String(shareGuard.message || '分享内容受访问权限保护')}</Text>
            <View className="share-guard-action" onClick={handleShareGuardAction}>
              <Text>{String(shareGuard.action_text || '返回首页')}</Text>
            </View>
          </View>
        )}

        {/* 3. 页面要求登录受保护态 */}
        {!loading && !shareGuard && authRequired && (
          <View className="sdui-error-panel auth-panel">
            <Text className="error-emoji">🔒</Text>
            <Text className="error-title">该内容需微信授权后查看</Text>
            <Text className="error-desc">请点击下方按钮完成快速微信授权登录</Text>
            <View className="retry-btn" onClick={handleLoginRetry}>
              <Text>微信一键快捷授权</Text>
            </View>
          </View>
        )}

        {/* 4. 网络错误提示与重试：优先使用协议声明，未声明时回落到内置面板 */}
        {!loading && !shareGuard && !authRequired && errorMsg && (
          errorStateNode || (
            <View className="sdui-error-panel">
              <Text className="error-emoji">⚠️</Text>
              <Text className="error-title">页面加载失败</Text>
              <Text className="error-desc">{errorMsg}</Text>
              <View className="retry-btn" onClick={() => fetchPageProtocol(true)}>
                <Text>重新加载</Text>
              </View>
            </View>
          )
        )}

        {/* 5. 文档流积木列表渲染 */}
        {!loading && !shareGuard && !authRequired && !errorMsg && effectiveBlocks.length > 0 && (
          <View className="blocks-container" style={safeBottomPadding ? { paddingBottom: safeBottomPadding } : undefined}>
            {flowBlocks.map((block) => (
              <SafeBlockRenderer
                key={block.id}
                block={block}
                onAction={handleBlockAction}
                context={blockContext}
                resetKey={boundaryResetKey}
              />
            ))}
          </View>
        )}

        {/* 6. 空态：优先使用协议声明，未声明时回落到内置面板 */}
        {!loading && !shareGuard && !authRequired && !errorMsg && effectiveBlocks.length === 0 && (
          emptyStateNode || (
            <View className="sdui-empty-panel">
              <Text className="empty-emoji">📭</Text>
              <Text className="empty-title">页面暂未配置内容</Text>
              <Text className="empty-desc">该页面暂无积木组件，请在管理后台进行配置</Text>
            </View>
          )
        )}
      </View>

      {/* 固定悬浮层：承载 bottom_nav / mini_player_bar / floating_action */}
      {!loading && !shareGuard && !authRequired && !errorMsg && fixedBlocks.length > 0 && (
        <View className="sdui-fixed-layer">
          {fixedBlocks.map((block) => (
            <SafeBlockRenderer
              key={block.id}
              block={block}
              onAction={handleBlockAction}
              context={blockContext}
              resetKey={boundaryResetKey}
            />
          ))}
        </View>
      )}

      {/* 微信隐私合规全局拦截弹窗 */}
      <PrivacyGuardModal />
    </View>
  )
}
