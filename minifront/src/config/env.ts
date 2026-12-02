// minifront/src/config/env.ts
import Taro from '@tarojs/taro'

/**
 * 统一线上接口地址。
 * 默认指向生产域名，支持构建期通过 TARO_APP_API_BASE_URL 注入本地验收地址。
 */
export const API_BASE_URL = (process.env.TARO_APP_API_BASE_URL || 'https://wx.a0free.com').replace(/\/+$/, '')

/** 生产环境接口主域名 */
export const PRODUCTION_API_URL = API_BASE_URL

/** 体验版接口主域名，与正式版保持一致 */
export const TRIAL_API_URL = API_BASE_URL

/** 本地开发默认地址，已统一指向线上服务 */
export const LOCAL_DEV_URL = API_BASE_URL

/**
 * 获取当前小程序运行环境。
 * develop: 微信开发者工具或真机开发版
 * trial: 体验版
 * release: 正式发布线上版
 */
export function getMiniProgramEnv(): 'develop' | 'trial' | 'release' {
  try {
    const accountInfo = Taro.getAccountInfoSync?.()
    if (accountInfo?.miniProgram?.envVersion) {
      return accountInfo.miniProgram.envVersion as 'develop' | 'trial' | 'release'
    }
  } catch (e) {
    // 降级兜底
  }
  return 'develop'
}

/** 统一获取 API 基础请求地址，固定为线上域名。 */
export function getBaseUrl(): string {
  return API_BASE_URL
}

/** resolveRemoteUrl 将协议中的同源相对媒体地址解析到当前 API 服务。 */
export function resolveRemoteUrl(value: unknown): string {
  const url = String(value || '')
  return url.startsWith('/') && !url.startsWith('//') ? `${getBaseUrl()}${url}` : url
}