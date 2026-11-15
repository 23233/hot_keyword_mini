// index.tsx
import React, { useMemo } from 'react'
import { View, Text } from '@tarojs/components'
import Taro from '@tarojs/taro'
import './index.scss'

interface AppleNavbarProps {
  title?: string
  subtitle?: string
  theme?: string
  /** 微信字体大小换算后的缩放倍率，默认 1。 */
  fontScale?: number
  /** 胶囊行下方额外留白，单位 px；由页面布局配置下发。 */
  bottomGap?: number
  /** 左侧导航按钮模式：auto 按页面栈，show 始终显示，hide 始终隐藏。 */
  backMode?: 'auto' | 'show' | 'hide'
}

// 胶囊行下方默认额外留白，避免标题与胶囊贴住导航栏底部分割线。
const DEFAULT_NAV_BOTTOM_GAP = 8

export const AppleNavbar: React.FC<AppleNavbarProps> = ({
  title = '热点精选',
  subtitle = '',
  theme = 'dark_glass',
  fontScale = 1,
  bottomGap = DEFAULT_NAV_BOTTOM_GAP,
  backMode = 'auto'
}) => {
  // 精确获取微信官方胶囊按钮和系统状态栏信息
  const { navBarHeight, statusBarHeight } = useMemo(() => {
    try {
      const menu = Taro.getMenuButtonBoundingClientRect()
      const sys = Taro.getSystemInfoSync()
      const statusHeight = Number(sys.statusBarHeight) > 0 ? Number(sys.statusBarHeight) : 20

      // 微信官方推荐导航栏总高度公式: (胶囊top - 状态栏height)*2 + 胶囊height + 状态栏height
      let navHeight = 88
      if (menu && Number(menu.top) >= statusHeight && Number(menu.height) > 0) {
        navHeight = (Number(menu.top) - statusHeight) * 2 + Number(menu.height) + statusHeight
      } else {
        navHeight = statusHeight + 44
      }

      return {
        navBarHeight: Math.max(navHeight, 64),
        statusBarHeight: statusHeight
      }
    } catch {
      return {
        navBarHeight: 64,
        statusBarHeight: 20
      }
    }
  }, [])

  // 读取页面栈决定左侧按钮：首页不显示；有上一页显示返回；分享/扫码直达显示回首页。
  const navState = useMemo(() => {
    try {
      const pages = Taro.getCurrentPages()
      const current = pages[pages.length - 1] as any
      // 部分基础库的 route 会带前导斜杠，统一去掉后再判断首页。
      const route = String(current?.route || '').replace(/^\//, '')
      const isHome = route === 'pages/index/index'
      const canGoBack = pages.length > 1
      const visible = backMode === 'hide' ? false : backMode === 'show' ? true : (canGoBack || !isHome)
      return { visible, canGoBack }
    } catch {
      return { visible: false, canGoBack: false }
    }
  }, [backMode])

  // 有上一页时正常返回；无页面栈（分享或扫码直接打开）时回到首页。
  const handleBack = () => {
    if (navState.canGoBack) {
      Taro.navigateBack({ delta: 1 })
      return
    }
    Taro.reLaunch({ url: '/pages/index/index' })
  }

  return (
    <>
      {/* 固定在顶部的导航栏 */}
      <View className={`apple-navbar-container theme-${theme}`} style={{ height: `${navBarHeight + bottomGap}px`, ['--sdui-font-scale' as any]: String(fontScale) }}>
        <View
          className='apple-navbar-content'
          style={{
            // 容器使用 border-box：高度取导航栏总高，padding-top 占掉状态栏后，
            // 剩余内容区正好是一行胶囊高度，标题与胶囊垂直居中对齐。
            paddingTop: `${statusBarHeight}px`,
            height: `${navBarHeight}px`
          }}
        >
          {navState.visible && (
            <View className='nav-back' hoverClass='nav-back-hover' onClick={handleBack}>
              {navState.canGoBack
                ? <View className='nav-back-chevron' />
                : <Text className='nav-back-home'>首页</Text>}
            </View>
          )}
          <View className='nav-title-group'>
            <Text className='nav-title'>{title}</Text>
            {subtitle && <Text className='nav-subtitle'>{subtitle}</Text>}
          </View>
        </View>
      </View>
      {/* 真实文档流占位块，确保下方任何内容绝不被胶囊和导航栏遮挡 */}
      <View className='apple-navbar-placeholder' style={{ height: `${navBarHeight + bottomGap}px` }} />
    </>
  )
}