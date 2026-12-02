// minifront/src/app.ts
// 安全注入 process 垫片，防止微信小程序运行时因无 process 对象崩溃
if (typeof (globalThis as any).process === 'undefined') {
  ;(globalThis as any).process = { env: {} }
}

import { PropsWithChildren } from 'react'
import Taro, { useError, useLaunch, usePageNotFound } from '@tarojs/taro'
import { ensureSession } from './utils/auth'
import { triggerPrivacyGuard } from './components/SDUI/PrivacyGuardModal'
import './app.scss'

function App({ children }: PropsWithChildren) {
  useLaunch(() => {
    void ensureSession()

    // 1. 注册微信小程序隐私授权拦截，桥接到 PrivacyGuardModal
    const wxApi = typeof wx !== 'undefined' ? (wx as any) : null
    if (wxApi && typeof wxApi.onNeedPrivacyAuthorization === 'function') {
      wxApi.onNeedPrivacyAuthorization((resolve: any) => {
        triggerPrivacyGuard(resolve)
      })
    }

    // 2. 监听未捕获的 Promise Rejection，避免静默失败
    if (typeof Taro.onUnhandledRejection === 'function') {
      Taro.onUnhandledRejection((res) => {
        console.error('[App UnhandledRejection]', res?.reason)
      })
    }

    // 3. 新版本检测与提醒更新
    if (typeof Taro.getUpdateManager === 'function') {
      try {
        const updateManager = Taro.getUpdateManager()
        updateManager.onUpdateReady(() => {
          Taro.showModal({
            title: '更新提示',
            content: '新版本已经准备好，是否重启应用？',
            success: (res) => {
              if (res.confirm) {
                updateManager.applyUpdate()
              }
            }
          })
        })
      } catch {
        // ignore
      }
    }
  })

  // 全局脚本错误兜底上报
  useError((error) => {
    console.error('[App Error]', error)
  })

  // 页面不存在时自动兜底回到首页
  usePageNotFound(() => {
    Taro.reLaunch({ url: '/pages/index/index' })
  })

  return children
}

export default App
