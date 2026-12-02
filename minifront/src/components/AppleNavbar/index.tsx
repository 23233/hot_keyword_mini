// index.tsx
import React, { useMemo, useRef } from 'react'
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
  /** 是否为带底部 TabBar 的一级根页（如 听歌/游戏/我的）；为 true 时在 auto 模式下隐藏左侧胶囊。 */
  isTabRoot?: boolean
  /** 页面协议加载态：为 true 且 backMode='auto' 时暂缓展示返回胶囊，避免闪烁。 */
  loading?: boolean
}

// 胶囊行下方默认额外留白，避免标题与胶囊贴住导航栏底部分割线。
const DEFAULT_NAV_BOTTOM_GAP = 8

export const AppleNavbar: React.FC<AppleNavbarProps> = ({
  title = '',
  subtitle = '',
  theme = 'dark_glass',
  fontScale = 1,
  bottomGap = DEFAULT_NAV_BOTTOM_GAP,
  backMode = 'auto',
  isTabRoot = false,
  loading = false
}) => {
  // 精确获取微信官方胶囊按钮位置与尺寸，使左侧胶囊/标题与右侧微信胶囊严格共享同一水平中线，并动态避让右侧胶囊
  const { menuTop, menuHeight, navTotalHeight, rightSafePadding } = useMemo(() => {
    try {
      const menu = Taro.getMenuButtonBoundingClientRect()
      const winInfo = typeof Taro.getWindowInfo === 'function' ? Taro.getWindowInfo() : Taro.getSystemInfoSync()
      const statusHeight = Number(winInfo?.statusBarHeight) > 0 ? Number(winInfo.statusBarHeight) : 20
      const top = menu && Number(menu.top) >= statusHeight ? Number(menu.top) : statusHeight + 6
      const height = menu && Number(menu.height) > 0 ? Number(menu.height) : 32
      const winW = Number(winInfo?.windowWidth)
      const menuLeft = Number(menu?.left)
      const safeRight = Number.isFinite(winW) && Number.isFinite(menuLeft) && menuLeft > 0 && winW > menuLeft
        ? Math.max(12, Math.round(winW - menuLeft + 12))
        : 98
      return {
        menuTop: top,
        menuHeight: height,
        navTotalHeight: Math.max(top + height + bottomGap, 64),
        rightSafePadding: safeRight
      }
    } catch {
      return {
        menuTop: 26,
        menuHeight: 32,
        navTotalHeight: 58 + bottomGap,
        rightSafePadding: 98
      }
    }
  }, [bottomGap])

  // 首帧锁定当前页路由与页面栈下标，防止切页后后台页重渲染误读栈顶页面而误显返回胶囊
  const lockedNavOriginRef = useRef<{ route: string; pageIndex: number } | null>(null)
  if (lockedNavOriginRef.current === null) {
    try {
      const pages = Taro.getCurrentPages()
      const pageIndex = Math.max(0, pages.length - 1)
      const current = pages[pageIndex] as any
      const route = String(current?.route || '').replace(/^\//, '')
      lockedNavOriginRef.current = { route, pageIndex }
    } catch {
      lockedNavOriginRef.current = { route: '', pageIndex: 0 }
    }
  }

  // 基于首帧锁定的页面栈下标与路由决定左侧按钮：
  // - 首页或一级 Tab 根页（auto 模式）：不显示左侧胶囊
  // - 加载态且 auto 模式：暂不渲染返回胶囊，避免首帧闪烁
  // - 非首页且有上一页历史栈：显示「< | ⌂」双图标原生胶囊
  // - 非首页且无历史栈（分享/reLaunch 直达）：显示单个「⌂」Home 图标胶囊
  const navState = useMemo(() => {
    const { route, pageIndex } = lockedNavOriginRef.current || { route: '', pageIndex: 0 }
    const isHome = route === 'pages/index/index'
    const canGoBack = pageIndex > 0
    let visible = false
    if (backMode === 'show') {
      visible = true
    } else if (backMode === 'hide') {
      visible = false
    } else {
      visible = !loading && !isHome && !isTabRoot
    }
    return { visible, canGoBack }
  }, [backMode, isTabRoot, loading])

  const handleGoBack = () => {
    if (navState.canGoBack) {
      Taro.navigateBack({
        delta: 1,
        fail: () => {
          Taro.reLaunch({ url: '/pages/index/index' })
        }
      })
      return
    }
    Taro.reLaunch({ url: '/pages/index/index' })
  }

  const handleGoHome = () => {
    Taro.reLaunch({ url: '/pages/index/index' })
  }

  return (
    <>
      {/* 固定在顶部的苹果/微信原生对齐导航栏 */}
      <View
        className={`apple-navbar-container theme-${theme}`}
        style={{
          height: `${navTotalHeight}px`,
          ['--sdui-font-scale' as any]: String(fontScale)
        }}
      >
        <View
          className='apple-navbar-content'
          style={{
            paddingTop: `${menuTop}px`,
            paddingRight: `${rightSafePadding}px`,
            height: `${menuTop + menuHeight}px`
          }}
        >
          {navState.visible && (
            <View
              className={`nav-capsule ${navState.canGoBack ? 'is-dual' : 'is-single'}`}
              style={{ height: `${menuHeight}px` }}
            >
              {navState.canGoBack && (
                <>
                  <View className='nav-capsule-btn' hoverClass='nav-capsule-btn-hover' onClick={handleGoBack}>
                    <View className='nav-icon-back' />
                  </View>
                  <View className='nav-capsule-divider' />
                </>
              )}
              <View className='nav-capsule-btn' hoverClass='nav-capsule-btn-hover' onClick={handleGoHome}>
                <View className='nav-icon-home'>
                  <View className='nav-icon-home-roof' />
                  <View className='nav-icon-home-body'>
                    <View className='nav-icon-home-door' />
                  </View>
                </View>
              </View>
            </View>
          )}
          <View className={`nav-title-group${subtitle ? ' has-subtitle' : ''}`}>
            <Text className='nav-title'>{title}</Text>
            {subtitle && <Text className='nav-subtitle'>{subtitle}</Text>}
          </View>
        </View>
      </View>
      {/* 真实文档流占位块，确保下方任何内容绝不被胶囊和导航栏遮挡 */}
      <View className='apple-navbar-placeholder' style={{ height: `${navTotalHeight}px` }} />
    </>
  )
}
