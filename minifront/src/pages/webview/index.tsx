// minifront/src/pages/webview/index.tsx
import { useEffect, useMemo, useRef, useState } from 'react'
import { View, Text, WebView } from '@tarojs/components'
import Taro, { useShareAppMessage, useShareTimeline } from '@tarojs/taro'
import { request } from '../../utils/request'
import { ensureSession, getStoredSession } from '../../utils/auth'
import { setQueryStringParams, setUrlQueryParams } from '../../utils/url'
import { buildWebViewDisplayURL } from '../../utils/webview'
import './index.scss'

// 安全解码路由参数；重复解码导致的异常直接回退原值。
const safeDecode = (value?: string): string => {
  if (!value) return ''
  try {
    return decodeURIComponent(value)
  } catch (error) {
    return value
  }
}

// 设置导航标题；标题为空时忽略。
const setTitle = (title?: string) => {
  if (!title) return
  Taro.setNavigationBarTitle({ title })
}

// 安全键名正则：仅允许 1-32 位字母、数字、下划线或连字符，杜绝非法参数注入
const SAFE_PASSTHROUGH_KEY_RE = /^[a-zA-Z0-9_-]{1,32}$/

// 禁止透传的保留键与敏感键（小写匹配）
const RESERVED_OR_SENSITIVE_KEYS = new Set([
  'url',
  'url_key',
  'auth',
  'title',
  'theme',
  'from',
  'token',
  'access_token',
  'refresh_token',
  'ticket',
  'code',
  'openid',
  'unionid',
  'session',
  'session_id',
  'session_key',
  'authorization',
  'cookie',
  'secret',
  'password',
  'passwd',
  'pwd'
])

/** 提取安全键名的非敏感路由参数，杜绝任意敏感字段或裸 URL 透传 */
export function extractWebViewPassthroughParams(params: Record<string, any>): Record<string, string> {
  const out: Record<string, string> = {}
  if (!params || typeof params !== 'object') return out
  for (const key of Object.keys(params)) {
    if (!SAFE_PASSTHROUGH_KEY_RE.test(key)) continue
    if (RESERVED_OR_SENSITIVE_KEYS.has(key.toLowerCase())) continue
    const raw = params[key]
    if (raw === undefined || raw === null || typeof raw === 'object') continue
    const val = safeDecode(String(raw)).trim()
    if (val && val.length <= 256) out[key] = val
  }
  return out
}

/** 强校验服务端返回的 WebView 地址必须为包含合法主机的 https:// URL */
export function assertSafeHttpsUrl(rawUrl: string | undefined, errMsg: string): string {
  const url = typeof rawUrl === 'string' ? rawUrl.trim() : ''
  if (!url || !/^https:\/\//i.test(url) || /[\s\u0000-\u001f\u007f]/.test(url)) {
    throw new Error(errMsg)
  }
  const hostMatch = url.match(/^https:\/\/([^/?#]+)/i)
  const authority = hostMatch ? hostMatch[1] : ''
  if (!authority || authority.includes('@')) {
    throw new Error(errMsg)
  }
  const hostname = authority.replace(/:\d+$/, '')
  // 合法主机名需为域名或 IPv4/IPv6 字面量，禁止空主机或非法字符
  if (!/^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+|localhost|\[[0-9a-f:]+\])$/i.test(hostname)) {
    throw new Error(errMsg)
  }
  return url
}

// 分享访问拦截提示。
interface WebViewGuard {
  title: string
  message: string
  action: 'login' | 'home'
  actionText: string
}

/**
 * 受控 WebView 页面：
 * - url_key：服务端按租户登记表解析地址；需要登录时换取一次性票据；
 * - 不接受裸 url 参数，避免外部路径注入任意网页；
 * - 把字体大小/缩放/主题作为 sdui_* 参数传给目标网页，并支持好友/朋友圈分享。
 */
export default function WebViewPage() {
  // 首帧锁定路由参数，防止切页或后台重渲染时读取到新栈顶页面参数
  const lockedRouterParamsRef = useRef<Record<string, any> | null>(null)
  if (lockedRouterParamsRef.current === null) {
    lockedRouterParamsRef.current = { ...(Taro.getCurrentInstance().router?.params || {}) }
  }
  const routerParams = lockedRouterParamsRef.current
  const urlKey = safeDecode(routerParams.url_key)
  const requiresAuth = routerParams.auth === '1'
  const theme = safeDecode(routerParams.theme).trim()
  const shared = routerParams.from === 'share' || routerParams.from === 'timeline'
  const baseShareTitle = safeDecode(routerParams.title) || '网页'
  const passthroughParams = useMemo(() => extractWebViewPassthroughParams(routerParams), [routerParams])

  // 使用 useRef 同步保存 H5 postMessage 回传的分享标题与扩展参数，解决 onShareAppMessage 竞态且不触发多余重渲染
  const dynamicShareTitleRef = useRef<string>('')
  const dynamicExtraParamsRef = useRef<Record<string, string>>({})

  const [targetUrl, setTargetUrl] = useState<string>('')
  const [loading, setLoading] = useState<boolean>(true)
  const [errorMsg, setErrorMsg] = useState<string>('')
  const [guard, setGuard] = useState<WebViewGuard | null>(null)
  const [reloadToken, setReloadToken] = useState<number>(0)

  // 微信字体大小（默认 16）与主题一起传给目标网页，由网页按需适配。
  const fontSizeSetting = useMemo(() => {
    try {
      const appBase: any = typeof Taro.getAppBaseInfo === 'function' ? Taro.getAppBaseInfo() : null
      const rawSetting = appBase?.fontSizeSetting ?? Taro.getSystemInfoSync()?.fontSizeSetting ?? 16
      const setting = Number(rawSetting)
      return Number.isFinite(setting) ? setting : 16
    } catch {
      return 16
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    setTargetUrl('')
    setLoading(true)
    setErrorMsg('')
    setGuard(null)
    setTitle(safeDecode(routerParams.title))

    const displayURL = (url: string) => buildWebViewDisplayURL(url, { fontSizeSetting, theme })
    const load = async () => {
      if (urlKey) {
        if (requiresAuth && shared && !getStoredSession()) {
          setGuard({
            title: '该网页分享需要登录',
            message: '为保护分享内容，请先完成微信授权后查看。',
            action: 'login',
            actionText: '微信授权登录'
          })
          return
        }
        if (requiresAuth) {
          const ticket = await request<{ url: string }>({
            url: '/api/v1/webview/ticket',
            method: 'POST',
            data: { url_key: urlKey, ...passthroughParams }
          })
          const safeUrl = assertSafeHttpsUrl(ticket?.url, '未能获取合法的 HTTPS WebView 地址')
          if (!cancelled) setTargetUrl(displayURL(safeUrl))
          return
        }
        const resolveQuery = setQueryStringParams('', { url_key: urlKey, ...passthroughParams })
        const resolved = await request<{ url: string; title?: string }>({
          url: `/api/v1/webview/resolve?${resolveQuery}`
        })
        const safeUrl = assertSafeHttpsUrl(resolved?.url, 'WebView 入口地址无效或非 HTTPS')
        if (!cancelled) {
          setTargetUrl(displayURL(safeUrl))
          if (!routerParams.title) setTitle(resolved.title)
        }
        return
      }

      throw new Error('请通过已登记的 WebView 入口打开网页')
    }

    const run = async () => {
      try {
        await load()
      } catch (error: any) {
        if (cancelled) return
        if (shared) {
          setGuard({
            title: '分享的网页暂时无法打开',
            message: error?.message || '链接可能已失效，请稍后重试。',
            action: requiresAuth ? 'login' : 'home',
            actionText: requiresAuth ? '微信授权登录' : '返回首页'
          })
          return
        }
        setErrorMsg(error?.message || '网页加载失败')
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void run()
    return () => {
      cancelled = true
    }
  }, [reloadToken, fontSizeSetting, theme, urlKey, requiresAuth, shared, passthroughParams])

  // 分享路径只携带受控 url_key 与安全透传参数，不暴露一次性票据或裸 URL；空 theme 不拼入查询串。
  const getShareTitle = () => dynamicShareTitleRef.current || baseShareTitle
  const shareParams = (from: 'share' | 'timeline'): Record<string, string> | null => {
    const title = getShareTitle()
    if (urlKey) {
      const next: Record<string, string> = {
        ...passthroughParams,
        ...dynamicExtraParamsRef.current,
        url_key: urlKey,
        auth: requiresAuth ? '1' : '0',
        title,
        from
      }
      if (theme) {
        next.theme = theme
      }
      return next
    }
    return null
  }

  // 监听 H5 通过 wx.miniProgram.postMessage 回传的动态分享标题与扩展参数（同步写入 ref 防竞态，不触发页面重渲染）
  const handleWebViewMessage = (e: any) => {
    const messages = Array.isArray(e?.detail?.data) ? e.detail.data : []
    if (messages.length === 0) return
    const latest = messages[messages.length - 1]
    if (!latest || typeof latest !== 'object') return
    if (typeof latest.title === 'string' && latest.title.trim()) {
      dynamicShareTitleRef.current = latest.title.trim()
    }
    const extraParams = extractWebViewPassthroughParams(latest.params || latest.query || latest)
    if (Object.keys(extraParams).length > 0) {
      dynamicExtraParamsRef.current = { ...dynamicExtraParamsRef.current, ...extraParams }
    }
  }

  useShareAppMessage(() => {
    const title = getShareTitle()
    const params = shareParams('share')
    if (!params) return { title, path: '/pages/index/index' }
    return { title, path: setUrlQueryParams('/pages/webview/index', params) }
  })

  useShareTimeline(() => {
    const title = getShareTitle()
    const params = shareParams('timeline')
    if (!params) return { title }
    return { title, query: setQueryStringParams('', params) }
  })

  // 返回首页
  const handleBackHome = () => {
    Taro.reLaunch({
      url: '/pages/index/index'
    })
  }

  // 登录后重试当前 WebView；其他情况返回首页。
  const handleGuardAction = async () => {
    if (guard?.action === 'login') {
      const session = await ensureSession()
      if (session) {
        setGuard(null)
        setReloadToken((value) => value + 1)
      }
      return
    }
    handleBackHome()
  }

  // 分享权限提示优先于 WebView 渲染。
  if (guard) {
    return (
      <View className='webview-error-container'>
        <View className='error-card apple-card'>
          <Text className='error-icon'>🔐</Text>
          <Text className='error-title'>{guard.title}</Text>
          <Text className='error-desc'>{guard.message}</Text>
          <View className='back-btn apple-pill-btn' onClick={handleGuardAction}>
            <Text className='btn-text'>{guard.actionText}</Text>
          </View>
        </View>
      </View>
    )
  }

  // 正常加载 WebView
  if (targetUrl) {
    return <WebView className='webview-component' src={targetUrl} onMessage={handleWebViewMessage} />
  }

  // 加载中状态（与错误态明确区分）
  if (loading && !errorMsg) {
    return (
      <View className='webview-error-container'>
        <View className='error-card apple-card'>
          <Text className='error-icon'>⏳</Text>
          <Text className='error-title'>正在加载网页</Text>
          <Text className='error-desc'>正在准备安全链接，请稍候...</Text>
        </View>
      </View>
    )
  }

  // 异常或空链接提示
  return (
    <View className='webview-error-container'>
      <View className='error-card apple-card'>
        <Text className='error-icon'>🌐</Text>
        <Text className='error-title'>网页链接无效</Text>
        <Text className='error-desc'>{errorMsg || '网页链接不可用'}</Text>
        <View className='back-btn apple-pill-btn' onClick={handleBackHome}>
          <Text className='btn-text'>返回小程序首页</Text>
        </View>
      </View>
    </View>
  )
}
