// minifront/src/utils/request.ts
import Taro from '@tarojs/taro'
import { getStoredSession, refreshSession, loginWithWechat, isAccessTokenExpiringSoon } from './auth'
import { getBaseUrl } from '../config/env'

export { getBaseUrl }

/**
 * 获取当前小程序运行时的真实 AppID (支持真机运行时自适应与本地调试兜底)
 */
export function getCurrentAppId(): string {
  try {
    const accountInfo = Taro.getAccountInfoSync?.()
    if (accountInfo?.miniProgram?.appId) {
      return accountInfo.miniProgram.appId
    }
  } catch (e) {
    // ignore
  }
  try {
    const customAppId = Taro.getStorageSync('custom_app_id')
    if (customAppId && typeof customAppId === 'string') {
      return customAppId
    }
  } catch (e) {
    // ignore
  }
  return ''
}

// 请求错误扩展类型（保留后端业务 error_code 与原始响应）
export interface RequestError extends Error {
  errorCode?: string
  statusCode?: number
  raw?: any
}

/** 构造带 errorCode 与 raw 的标准化请求异常 */
function createRequestError(message: string, raw?: any, statusCode?: number): RequestError {
  const err = new Error(message) as RequestError
  const code = raw?.error_code ?? raw?.errorCode
  if (typeof code === 'string' && code.trim()) {
    err.errorCode = code.trim()
  }
  if (typeof statusCode === 'number') {
    err.statusCode = statusCode
  }
  if (raw !== undefined) {
    err.raw = raw
  }
  return err
}

// 请求参数配置接口
export interface RequestOptions {
  url: string
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  data?: any
  header?: Record<string, string>
  // 请求超时时间(毫秒)
  timeout?: number
  // 静默模式：为 true 时不向控制台输出 console.error（供 optional 探测数据源使用）
  silent?: boolean
  // 内部标记：是否为 401 重试请求 (严格限制单次重试防死循环)
  _isRetry?: boolean
}

/**
 * 封装企业级网络请求层
 * 支持多租户请求头自动注入、双 Token 无感预刷新、401 并发刷新合并与单次自动重发
 */
export async function request<T>(options: RequestOptions): Promise<T> {
  const { url, method = 'GET', data, header = {}, timeout, silent = false, _isRetry = false } = options
  const baseUrl = getBaseUrl()

  // 判断是否为同源受信任地址 (相对路径或与当前 baseUrl 严格同源，拒绝 userinfo @ 伪造)
  const isRelative = url.startsWith('/') && !url.startsWith('//')
  const hasUserInfo = /^https?:\/\/[^/?#]*@/i.test(url)
  const isSameOrigin =
    !hasUserInfo &&
    Boolean(baseUrl) &&
    (url === baseUrl ||
      url.startsWith(`${baseUrl}/`) ||
      url.startsWith(`${baseUrl}?`) ||
      url.startsWith(`${baseUrl}#`))
  const normalizedPath = isRelative ? url : (isSameOrigin ? url.slice(baseUrl.length) : '')
  const normalizedPathname = normalizedPath.split(/[?#]/)[0]
  // 精确限定登录/刷新/登出端点，避免误排除 /api/v1/auth/bind-phone 等需要登录态与 401 刷新的接口
  const isAuthEndpoint =
    normalizedPathname === '/api/v1/auth/wechat-login' ||
    normalizedPathname === '/api/v1/auth/refresh' ||
    normalizedPathname === '/api/v1/auth/logout'

  // 1. 无感预刷新检查 (仅对同源受信任且非 auth 接口生效)
  if ((isRelative || isSameOrigin) && !isAuthEndpoint) {
    const session = getStoredSession()
    if (session && isAccessTokenExpiringSoon(session)) {
      await refreshSession()
    }
  }

  // 2. 组装请求头：严格执行凭证防泄露边界拦截与租户识别注入
  const session = getStoredSession()
  const requestHeaders: Record<string, string> = {
    'content-type': 'application/json',
    ...header
  }

  // 按大小写无关方式删除指定 Header 集合，杜绝调用方通过大小写变体覆写受保护头
  const deleteHeadersCaseInsensitive = (target: Record<string, string>, names: Set<string>) => {
    for (const key of Object.keys(target)) {
      if (names.has(key.toLowerCase())) {
        delete target[key]
      }
    }
  }

  // 严密安全门禁: 仅向同源或受信任白名单后端地址发送 SDUI 协议头、多租户与用户 Authorization Token，杜绝凭证泄露
  if (isRelative || isSameOrigin) {
    // 先按大小写无关清除所有受保护头，再由请求层强制覆写，杜绝调用方伪造或降级协议头与凭证
    deleteHeadersCaseInsensitive(
      requestHeaders,
      new Set([
        'authorization',
        'cookie',
        'x-wx-appid',
        'x-app-id',
        'x-sdui-version',
        'x-client-version',
        'x-client-capabilities',
        'x-admin-token',
        'x-mcp-token'
      ])
    )
    requestHeaders['X-SDUI-Version'] = '2.0'
    requestHeaders['X-Client-Version'] = '2.0.0'
    requestHeaders['X-Client-Capabilities'] =
      'view,text,image,scroll,for,for_virtual,input,textarea,switch,slider,swiper,video,picker,button,icon,modal,chart,webview,canvas_stage,markdown,form,field,masonry,sticky_group,date_range,sortable,progress,clipboard,request_payment,subscribe_message,media_upload,wechat_customer_service,upstream,charts,audio,set_app_state,download_file,bind_phone,audio_play,audio_control,audio_queue,storage_get,remove_list_item,update_list_item,prepend_list,reorder_list,form_submit,page_scroll_to,set_navigation_bar,delay,show_loading,hide_loading'
    const currentAppId = getCurrentAppId()
    if (currentAppId) {
      requestHeaders['X-WX-AppID'] = currentAppId
    }
    if (session?.access_token) {
      requestHeaders['Authorization'] = `Bearer ${session.access_token}`
    }
  } else {
    // 跨域或非同源第三方外部请求，按大小写无关方式清除敏感认证与 SDUI 内部 Header
    deleteHeadersCaseInsensitive(
      requestHeaders,
      new Set([
        'authorization',
        'cookie',
        'x-wx-appid',
        'x-app-id',
        'x-sdui-version',
        'x-client-version',
        'x-client-capabilities',
        'x-admin-token',
        'x-mcp-token'
      ])
    )
  }

  try {
    const fullUrl = url.startsWith('http://') || url.startsWith('https://') ? url : `${baseUrl}${url}`
    const res = await Taro.request<any>({
      url: fullUrl,
      method,
      data,
      header: requestHeaders,
      timeout: timeout || 15000
    })

    // 3. 处理 401 Unauthorized 身份失效拦截（仅限同源受信任且非 auth 端点）
    if (res.statusCode === 401 && !_isRetry && (isRelative || isSameOrigin) && !isAuthEndpoint) {
      console.warn(`请求 ${url} 触发 401 拦截，尝试无感刷新令牌并单次重试...`)
      const refreshed = await refreshSession()
      if (refreshed) {
        return request<T>({
          ...options,
          _isRetry: true
        })
      }

      // 刷新失败，回退尝试一次静默微信登录
      const reLogin = await loginWithWechat()
      if (reLogin) {
        return request<T>({
          ...options,
          _isRetry: true
        })
      }

      throw createRequestError('用户登录态已失效，请重新授权', res.data, 401)
    }

    // 4. 处理 2xx 正常响应 (兼容 SDUI 统一响应信封与旧版 ApiResponse)
    if (res.statusCode >= 200 && res.statusCode < 300) {
      // 若为 SDUI 统一响应信封结构 (包含 protocol_version 与 page)
      if (res.data && res.data.protocol_version && res.data.page) {
        return res.data as T
      }

      // 若为标准业务信封结构 { code: 0, data: ... }
      if (res.data && typeof res.data.code === 'number') {
        if (res.data.code === 0) {
          return res.data.data as T
        }
        throw createRequestError(res.data.msg || '业务请求返回异常', res.data, res.statusCode)
      }

      // 其他直接返回 JSON
      return res.data as T
    }

    // 5. 非 2xx 异常（保留后端 error_code 与原始响应）
    throw createRequestError(res.data?.msg || `网络响应异常: ${res.statusCode}`, res.data, res.statusCode)
  } catch (err: any) {
    if (!silent) {
      console.error(`Request Error [${method} ${url}]:`, err)
    }
    throw err
  }
}
