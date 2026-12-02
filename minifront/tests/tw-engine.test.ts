// tw-engine.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  twToStyle,
  resolveConditionalTW,
  resolveNodeStyle,
  hasTWToken,
  clearTWCache,
  getTWCacheSize
} from '../src/components/SDUI/twEngine.ts'
import { evaluateCondition } from '../src/utils/condition.ts'
import type { BlockItem } from '../src/types/sdui.ts'

test('标准布局、Flex、Grid 与对齐档位编译', () => {
  const flexStyle = twToStyle('flex flex-col flex-wrap flex-1 shrink-0 items-center justify-between')
  assert.deepEqual(flexStyle, {
    display: 'flex',
    flexDirection: 'column',
    flexWrap: 'wrap',
    flex: '1 1 0%',
    flexShrink: 0,
    alignItems: 'center',
    justifyContent: 'space-between'
  })

  assert.deepEqual(twToStyle('grid grid-cols-3 gap-2'), {
    display: 'grid',
    gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
    gap: '16rpx'
  })

  assert.deepEqual(twToStyle('grid grid-cols-[108rpx_1fr_104rpx] gap-x-3 gap-y-[10rpx]'), {
    display: 'grid',
    gridTemplateColumns: '108rpx 1fr 104rpx',
    columnGap: '24rpx',
    rowGap: '10rpx'
  })
})

test('定位、偏移、z-index 与 transform 组合编译', () => {
  const style = twToStyle('absolute left-[0] top-[50%] -translate-y-1/2 -translate-x-1/2 z-[10]')
  assert.deepEqual(style, {
    position: 'absolute',
    left: '0',
    top: '50%',
    transform: 'translateY(-50%) translateX(-50%)',
    zIndex: 10
  })

  assert.deepEqual(twToStyle('fixed inset-0 z-20'), {
    position: 'fixed',
    top: '0',
    right: '0',
    bottom: '0',
    left: '0',
    zIndex: 20
  })
})

test('尺寸、内外边距与任意值语法编译', () => {
  const style = twToStyle('w-full h-[64rpx] min-h-[52rpx] max-w-[680rpx] p-4 px-[20rpx] py-[8rpx] mx-auto mt-[8rpx] mb-2')
  assert.deepEqual(style, {
    width: '100%',
    height: '64rpx',
    minHeight: '52rpx',
    maxWidth: '680rpx',
    paddingLeft: '20rpx',
    paddingRight: '20rpx',
    paddingTop: '8rpx',
    paddingBottom: '8rpx',
    marginLeft: 'auto',
    marginRight: 'auto',
    marginTop: '8rpx',
    marginBottom: '16rpx'
  })
})

test('背景色、线性渐变（下划线转空格）与文本字号/颜色自动分流', () => {
  const gradStyle = twToStyle('bg-[linear-gradient(135deg,_#667eea_0%,_#764ba2_100%)] text-[24rpx] text-[#ffffff] font-bold leading-[1.25] tracking-wide')
  assert.deepEqual(gradStyle, {
    background: 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)',
    fontSize: '24rpx',
    color: '#ffffff',
    fontWeight: 700,
    lineHeight: 1.25,
    letterSpacing: '0.025em'
  })

  assert.deepEqual(twToStyle('bg-[#f5f5f7] text-sm text-primary text-center truncate'), {
    backgroundColor: '#f5f5f7',
    fontSize: '24rpx',
    color: '#1d1d1f',
    textAlign: 'center',
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap'
  })
})

test('边框、圆角、阴影、透明度与溢出控制', () => {
  const style = twToStyle('border border-[#eceff5] border-b-[4rpx] border-b-[#07c160] rounded-[32rpx] shadow-md opacity-80 overflow-hidden whitespace-nowrap')
  assert.deepEqual(style, {
    borderTopWidth: '1rpx',
    borderRightWidth: '1rpx',
    borderBottomWidth: '4rpx',
    borderLeftWidth: '1rpx',
    borderTopStyle: 'solid',
    borderRightStyle: 'solid',
    borderBottomStyle: 'solid',
    borderLeftStyle: 'solid',
    borderTopColor: '#eceff5',
    borderRightColor: '#eceff5',
    borderBottomColor: '#07c160',
    borderLeftColor: '#eceff5',
    borderRadius: '32rpx',
    boxShadow: '0 10rpx 24rpx rgba(0, 0, 0, 0.10)',
    opacity: 0.8,
    overflow: 'hidden',
    whiteSpace: 'nowrap'
  })

  assert.deepEqual(twToStyle('border-0 rounded-full shadow-none'), {
    borderWidth: '0',
    borderRadius: '9999rpx',
    boxShadow: 'none'
  })
})

test('P1 回归：text/border 下划线还原、gap 简写展开与清理、渐变拒绝连续空逗号', () => {
  assert.deepEqual(
    twToStyle('text-[rgba(255,_255,_255,_0.8)] border-[rgba(0,_0,_0,_0.2)]'),
    {
      color: 'rgba(255, 255, 255, 0.8)',
      borderColor: 'rgba(0, 0, 0, 0.2)'
    }
  )
  assert.deepEqual(twToStyle('gap-4 gap-x-2'), {
    rowGap: '32rpx',
    columnGap: '16rpx'
  })
  assert.deepEqual(twToStyle('gap-x-2 gap-y-3 gap-6'), {
    gap: '48rpx'
  })
  assert.deepEqual(twToStyle('bg-[linear-gradient(90deg,red,,blue)]'), {})
  assert.deepEqual(twToStyle('bg-[linear-gradient(,red,blue)]'), {})
  assert.deepEqual(twToStyle('bg-[linear-gradient(red,blue,)]'), {})
})

test('安全红线：严格拦截非法 CSS 注入向量与任意值白名单校验', () => {
  const malicious = [
    'bg-[url(https://evil.com/x.png)]',
    'bg-[image-set(a.png_1x)]',
    'bg-[expression(alert(1))]',
    'bg-[@import_url(a.css)]',
    'bg-[@keyframes_x]',
    'bg-[javascript:alert(1)]',
    'bg-[data:text/html,1]',
    'bg-[\\75rl(x)]',
    'bg-[red\u0000]',
    'bg-[#fff/*comment*/]',
    'bg-[var(--evil-token)]',
    'bg-[not-a-color]',
    'w-[100rpx;color:red]',
    'w-[100rpx{color:red}]',
    'w-[123]',
    'w-[evil()]',
    'rounded-[evil()]',
    'grid-cols-[evil(1fr)]',
    'flex-[evil()]',
    'shadow-[0_4rpx_12rpx_evil()]',
    'p-4'
  ].join(' ')

  const style = twToStyle(malicious)
  assert.deepEqual(style, { padding: '32rpx' })

  // 合法任意值白名单应正常放行
  assert.deepEqual(
    twToStyle('bg-[var(--sdui-accent)] text-[var(--sdui-text,#1d1d1f)] flex-[0_0_120rpx] shadow-[0_8rpx_20rpx_rgba(0,0,0,0.08)] leading-[1.4]'),
    {
      backgroundColor: 'var(--sdui-accent)',
      color: 'var(--sdui-text,#1d1d1f)',
      flex: '0 0 120rpx',
      boxShadow: '0 8rpx 20rpx rgba(0,0,0,0.08)',
      lineHeight: 1.4
    }
  )
})

test('定位偏移支持分数百分比与 full，以及简写展开与分属性覆写', () => {
  assert.deepEqual(twToStyle('absolute top-1/2 left-1/2 -top-1/4 right-full'), {
    position: 'absolute',
    top: '-25%',
    left: '50%',
    right: '100%'
  })

  // 后写的简写清理先前分属性
  assert.deepEqual(twToStyle('px-2 py-3 p-4'), { padding: '32rpx' })
  assert.deepEqual(twToStyle('mt-2 mb-4 m-1'), { margin: '8rpx' })
  assert.deepEqual(twToStyle('rounded-t-xl rounded-md'), { borderRadius: '12rpx' })
  assert.deepEqual(twToStyle('border-b-[#07c160] border-white'), { borderColor: '#ffffff' })

  // 后写的分属性先展开先前简写，再覆写目标边/角
  assert.deepEqual(twToStyle('p-4 pb-8'), {
    paddingTop: '32rpx',
    paddingRight: '32rpx',
    paddingBottom: '64rpx',
    paddingLeft: '32rpx'
  })
  assert.deepEqual(twToStyle('rounded-xl rounded-b-none'), {
    borderTopLeftRadius: '24rpx',
    borderTopRightRadius: '24rpx',
    borderBottomLeftRadius: '0',
    borderBottomRightRadius: '0'
  })
  assert.deepEqual(twToStyle('bg-[linear-gradient(90deg,_#111_0%,_#222_100%)] bg-white'), {
    backgroundColor: '#ffffff'
  })
  assert.deepEqual(twToStyle('bg-white bg-[linear-gradient(90deg,_#111_0%,_#222_100%)]'), {
    background: 'linear-gradient(90deg, #111 0%, #222 100%)'
  })
})

test('LRU 缓存上限 500 条且返回浅拷贝防状态污染', () => {
  clearTWCache()
  for (let i = 0; i < 550; i += 1) {
    twToStyle(`w-[${i}rpx]`)
  }
  assert.equal(getTWCacheSize(), 500)

  const a = twToStyle('p-4')
  a.padding = '999rpx'
  const b = twToStyle('p-4')
  assert.equal(b.padding, '32rpx')
})

test('resolveConditionalTW、resolveNodeStyle 与 hasTWToken 联动', () => {
  const block: BlockItem = {
    id: 'tab_rankings',
    type: 'view',
    tw: 'px-[16rpx] py-[8rpx] border-b-[4rpx] border-transparent text-[#666666]',
    active_tw: 'opacity-80',
    conditional_tw: [
      {
        when: { path: '$state.active_tab', eq: 'rankings' },
        tw: 'border-b-[#07c160] text-[#07c160] font-bold'
      }
    ]
  }

  const ctx = { state: { active_tab: 'rankings' } }
  const evalFn = (rule: any) => evaluateCondition(rule, ctx)

  const mergedNormal = resolveConditionalTW(block, evalFn, false)
  assert.ok(hasTWToken(mergedNormal, 'border-b-[#07c160]'))
  assert.ok(hasTWToken(mergedNormal, 'font-bold'))
  assert.equal(hasTWToken(mergedNormal, 'opacity-80'), false)

  const styleActive = resolveNodeStyle(block, evalFn, true)
  assert.equal(styleActive.borderBottomColor, '#07c160')
  assert.equal(styleActive.color, '#07c160')
  assert.equal(styleActive.fontWeight, 700)
  assert.equal(styleActive.opacity, 0.8)

  const inactiveCtx = { state: { active_tab: 'home' } }
  const styleInactive = resolveNodeStyle(block, (rule: any) => evaluateCondition(rule, inactiveCtx), false)
  assert.equal(styleInactive.borderColor, 'transparent')
  assert.equal(styleInactive.color, '#666666')
  assert.equal(styleInactive.fontWeight, undefined)
})

test('SDUI 2.0 封板高频工具类：安全区、毛玻璃、缩放旋转、过渡动画、排版、比例、边框样式与嵌套阴影', () => {
  assert.deepEqual(twToStyle('pb-safe pt-safe mb-safe'), {
    paddingBottom: 'env(safe-area-inset-bottom)',
    paddingTop: 'env(safe-area-inset-top)',
    marginBottom: 'env(safe-area-inset-bottom)'
  })

  assert.deepEqual(twToStyle('backdrop-blur-md'), {
    backdropFilter: 'blur(12px)',
    '-webkit-backdrop-filter': 'blur(12px)'
  })
  assert.deepEqual(twToStyle('backdrop-blur-[20px]'), {
    backdropFilter: 'blur(20px)',
    '-webkit-backdrop-filter': 'blur(20px)'
  })

  // 同名 transform 函数后者覆盖前者（消除跨态叠乘失真）
  assert.deepEqual(twToStyle('translate-x-full -translate-y-full scale-100 scale-95 rotate-45 -rotate-90'), {
    transform: 'translateX(100%) translateY(-100%) scale(0.95) rotate(-90deg)'
  })

  // pb-safe / pt-safe / mb-safe 先展开简写再覆写目标边，避免与 p-*/m-* 简写冲突
  assert.deepEqual(twToStyle('p-4 pb-safe'), {
    paddingTop: '32rpx',
    paddingRight: '32rpx',
    paddingBottom: 'env(safe-area-inset-bottom)',
    paddingLeft: '32rpx'
  })
  assert.deepEqual(twToStyle('p-4 pt-safe'), {
    paddingTop: 'env(safe-area-inset-top)',
    paddingRight: '32rpx',
    paddingBottom: '32rpx',
    paddingLeft: '32rpx'
  })
  assert.deepEqual(twToStyle('m-2 mb-safe'), {
    marginTop: '16rpx',
    marginRight: '16rpx',
    marginBottom: 'env(safe-area-inset-bottom)',
    marginLeft: '16rpx'
  })

  const transStyle = twToStyle('transition-all duration-300 animate-pulse')
  assert.equal(transStyle.transitionProperty, 'all')
  assert.equal(transStyle.transitionDuration, '300ms')
  assert.match(String(transStyle.animation), /sdui-pulse/)

  assert.deepEqual(twToStyle('break-all underline tabular-nums aspect-video object-cover border-dashed pointer-events-none col-span-2'), {
    wordBreak: 'break-all',
    textDecoration: 'underline',
    fontVariantNumeric: 'tabular-nums',
    aspectRatio: '16 / 9',
    objectFit: 'cover',
    borderStyle: 'dashed',
    pointerEvents: 'none',
    gridColumn: 'span 2 / span 2'
  })

  assert.deepEqual(twToStyle('aspect-[4/3] col-span-full border-dotted pointer-events-auto object-contain line-through break-words'), {
    aspectRatio: '4/3',
    gridColumn: '1 / -1',
    borderStyle: 'dotted',
    pointerEvents: 'auto',
    objectFit: 'contain',
    textDecoration: 'line-through',
    overflowWrap: 'break-word',
    wordBreak: 'break-word'
  })

  // 嵌套括号 box-shadow（如 var(--sdui-shadow, rgba(0, 0, 0, 0.1))）应安全放行
  assert.deepEqual(
    twToStyle('shadow-[0_8rpx_24rpx_var(--sdui-shadow,_rgba(0,_0,_0,_0.12))]'),
    {
      boxShadow: '0 8rpx 24rpx var(--sdui-shadow, rgba(0, 0, 0, 0.12))'
    }
  )
})
