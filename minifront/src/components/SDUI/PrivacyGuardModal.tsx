// minifront/src/components/SDUI/PrivacyGuardModal.tsx
import React, { useEffect, useState } from 'react'
import { Button, RootPortal, Text, View } from '@tarojs/components'
import Taro from '@tarojs/taro'

export type PrivacyResolveFn = (res: { buttonId?: string; event: 'agree' | 'disagree' }) => void

interface PrivacyModalInstance {
  id: number
  route: string
  setVisible: (visible: boolean) => void
}

// 模块级单例状态：统一管理挂起的隐私授权回调、激活态与当前存活的弹窗实例
let nextInstanceId = 1
const mountedInstances: PrivacyModalInstance[] = []
const pendingResolvers: PrivacyResolveFn[] = []
let privacyActive = false

// 获取当前页面栈顶路由（去除前导斜杠）
function getTopPageRoute(): string {
  try {
    const pages = Taro.getCurrentPages()
    if (Array.isArray(pages) && pages.length > 0) {
      const top = pages[pages.length - 1] as any
      return String(top?.route || '').replace(/^\//, '')
    }
  } catch {
    // ignore
  }
  return ''
}

// 选出唯一应展示弹窗的实例：优先匹配当前栈顶路由的最新挂载实例，兜底取最新挂载存活实例
function pickActiveInstance(): PrivacyModalInstance | null {
  if (mountedInstances.length === 0) return null
  const topRoute = getTopPageRoute()
  if (topRoute) {
    for (let i = mountedInstances.length - 1; i >= 0; i--) {
      if (mountedInstances[i].route === topRoute) {
        return mountedInstances[i]
      }
    }
  }
  return mountedInstances[mountedInstances.length - 1]
}

// 同步所有已挂载实例的显示状态，确保同一时刻最多只有栈顶页面实例展示弹窗
function syncInstancesVisibility(): void {
  if (!privacyActive || pendingResolvers.length === 0) {
    mountedInstances.forEach((inst) => inst.setVisible(false))
    return
  }
  const target = pickActiveInstance()
  mountedInstances.forEach((inst) => {
    inst.setVisible(inst === target)
  })
}

// 统一消费全部挂起 resolvers 并广播关闭所有已挂载实例
function flushPendingResolvers(event: 'agree' | 'disagree', buttonId?: string): void {
  privacyActive = false
  const queued = pendingResolvers.splice(0, pendingResolvers.length)
  mountedInstances.forEach((inst) => inst.setVisible(false))
  queued.forEach((fn) => {
    try {
      fn(event === 'agree' ? { buttonId: buttonId || 'agree-privacy-btn', event: 'agree' } : { event: 'disagree' })
    } catch {
      // ignore
    }
  })
}

/**
 * 触发隐私授权弹窗：将微信挂起回调收入模块级队列，仅由栈顶存活实例展示。
 */
export function triggerPrivacyGuard(resolve: PrivacyResolveFn): void {
  pendingResolvers.push(resolve)
  privacyActive = true
  syncInstancesVisibility()
}

/**
 * 供外部按钮（如 ButtonPrimitive 的 agreePrivacyAuthorization）主动消费全部挂起隐私授权。
 */
export function resolvePendingPrivacy(buttonId?: string): void {
  flushPendingResolvers('agree', buttonId)
}

/**
 * 微信小程序隐私保护指引授权弹窗（苹果风格）。
 * 配合 app.config.ts 中 __usePrivacyCheck__: true 与 app.ts 中 wx.onNeedPrivacyAuthorization 使用。
 */
export const PrivacyGuardModal: React.FC = () => {
  const [visible, setVisible] = useState(false)

  useEffect(() => {
    const instance: PrivacyModalInstance = {
      id: nextInstanceId++,
      route: getTopPageRoute(),
      setVisible
    }
    mountedInstances.push(instance)

    // 挂载时若存在挂起的隐私授权请求，立即同步展示给栈顶实例
    if (privacyActive && pendingResolvers.length > 0) {
      syncInstancesVisibility()
    }

    return () => {
      const idx = mountedInstances.indexOf(instance)
      if (idx !== -1) {
        mountedInstances.splice(idx, 1)
      }
      // 当最后一个存活实例卸载且队列仍有未决 resolve 时，统一 disagree 释放微信挂起队列
      if (mountedInstances.length === 0 && pendingResolvers.length > 0) {
        flushPendingResolvers('disagree')
        return
      }
      if (privacyActive && pendingResolvers.length > 0) {
        syncInstancesVisibility()
      }
    }
  }, [])

  if (!visible) return null

  const handleOpenContract = () => {
    const openContract = (Taro as any).openPrivacyContract || (typeof wx !== 'undefined' ? (wx as any).openPrivacyContract : null)
    if (typeof openContract === 'function') {
      openContract({
        fail: () => {
          Taro.showToast({ title: '暂时无法打开隐私协议', icon: 'none' })
        }
      })
    }
  }

  const modalContent = (
    <View
      catchMove
      style={{
        position: 'fixed',
        top: 0,
        right: 0,
        bottom: 0,
        left: 0,
        zIndex: 9999,
        backgroundColor: 'rgba(0, 0, 0, 0.56)',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: '0 48rpx'
      }}
    >
      <View
        style={{
          width: '100%',
          maxWidth: '600rpx',
          backgroundColor: '#FFFFFF',
          borderRadius: '28rpx',
          padding: '44rpx 40rpx 36rpx',
          boxSizing: 'border-box',
          boxShadow: '0 24rpx 64rpx rgba(0, 0, 0, 0.24)'
        }}
      >
        <Text
          style={{
            display: 'block',
            fontSize: '34rpx',
            fontWeight: 600,
            color: '#1D1D1F',
            textAlign: 'center',
            marginBottom: '20rpx'
          }}
        >
          用户隐私保护提示
        </Text>
        <Text
          style={{
            display: 'block',
            fontSize: '28rpx',
            lineHeight: 1.6,
            color: '#48484A',
            marginBottom: '20rpx'
          }}
        >
          在您使用相关功能前，请仔细阅读隐私保护指引。如您同意相关内容，请点击“同意并继续”以正常使用服务。
        </Text>
        <View
          onClick={handleOpenContract}
          style={{
            marginBottom: '36rpx',
            textAlign: 'center'
          }}
        >
          <Text
            style={{
              fontSize: '26rpx',
              color: '#007AFF',
              fontWeight: 500
            }}
          >
            查看隐私协议
          </Text>
        </View>
        <Button
          id='agree-privacy-btn'
          openType='agreePrivacyAuthorization'
          onAgreePrivacyAuthorization={() => flushPendingResolvers('agree', 'agree-privacy-btn')}
          style={{
            width: '100%',
            height: '88rpx',
            lineHeight: '88rpx',
            borderRadius: '44rpx',
            backgroundColor: '#007AFF',
            color: '#FFFFFF',
            fontSize: '30rpx',
            fontWeight: 600,
            border: 'none',
            marginBottom: '16rpx'
          }}
        >
          同意并继续
        </Button>
        <View
          onClick={() => flushPendingResolvers('disagree')}
          style={{
            width: '100%',
            height: '76rpx',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center'
          }}
        >
          <Text
            style={{
              fontSize: '28rpx',
              color: '#8E8E93'
            }}
          >
            暂不同意
          </Text>
        </View>
      </View>
    </View>
  )

  const canUseRootPortal = typeof Taro.canIUse === 'function' && Taro.canIUse('root-portal')
  if (canUseRootPortal && RootPortal) {
    return <RootPortal>{modalContent}</RootPortal>
  }
  return modalContent
}

export default PrivacyGuardModal
