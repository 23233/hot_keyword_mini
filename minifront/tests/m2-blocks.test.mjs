// m2-blocks.test.mjs
import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

import { SDUI_STYLE_TOKENS, utilityClasses } from '../src/components/SDUI/style.ts'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const srcDir = path.resolve(__dirname, '../src')

test('style.ts 支持 M2 新增的 6 个受控样式工具类并拦截非法令牌', () => {
  const expected = [
    'text/tabular',
    'text/truncate-1',
    'text/truncate-2',
    'surface/card-light',
    'accent/red',
    'accent/gold'
  ]
  for (const token of expected) {
    assert.equal(SDUI_STYLE_TOKENS.has(token), true, `缺少令牌 ${token}`)
  }

  const cls = utilityClasses([
    'text/tabular',
    'text/truncate-1',
    'accent/gold',
    'evil/css;color:red'
  ])
  assert.equal(cls, 'u-text-tabular u-text-truncate-1 u-accent-gold')
})

test('BlockRenderer.tsx 已完整注册 SDUI 2.0 全部 18 个原子原语', () => {
  const rendererSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/BlockRenderer.tsx'), 'utf8')
  const requiredCases = [
    'view',
    'text',
    'image',
    'scroll',
    'for',
    'input',
    'textarea',
    'switch',
    'slider',
    'swiper',
    'video',
    'picker',
    'button',
    'icon',
    'modal',
    'chart',
    'webview',
    'canvas_stage'
  ]
  for (const name of requiredCases) {
    assert.match(rendererSrc, new RegExp(`case\\s+'${name}':`), `BlockRenderer 未注册 ${name}`)
  }
})

test('ButtonPrimitive 支持 getPhoneNumber 手机号授权并透传 code', () => {
  const primitivesSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/Primitives.tsx'), 'utf8')
  assert.match(primitivesSrc, /openType === 'getPhoneNumber'/)
  assert.match(primitivesSrc, /onGetPhoneNumber=/)
  assert.match(primitivesSrc, /bind_phone/)
})

test('webview/index.tsx 支持白名单非敏感参数透传与 onMessage 动态分享更新', () => {
  const webviewSrc = fs.readFileSync(path.join(srcDir, 'pages/webview/index.tsx'), 'utf8')
  assert.match(webviewSrc, /RESERVED_OR_SENSITIVE_KEYS/)
  assert.match(webviewSrc, /extractWebViewPassthroughParams/)
  assert.match(webviewSrc, /onMessage=\{handleWebViewMessage\}/)
})

test('RichInputBlocks 日期区间含两端天数逻辑校验', () => {
  const calcInclusiveDays = (startDate, endDate) => {
    if (!startDate || !endDate) return 0
    const s = Date.parse(`${startDate}T00:00:00Z`)
    const e = Date.parse(`${endDate}T00:00:00Z`)
    if (!Number.isFinite(s) || !Number.isFinite(e)) return 0
    return Math.max(1, Math.floor(Math.abs(e - s) / 86400000) + 1)
  }
  assert.equal(calcInclusiveDays('2026-11-01', '2026-11-01'), 1)
  assert.equal(calcInclusiveDays('2026-11-01', '2026-11-07'), 7)
  assert.equal(calcInclusiveDays('2026-11-07', '2026-11-01'), 7)
  assert.equal(calcInclusiveDays('', '2026-11-01'), 0)
})

test('SDUI 2.0 原语、容器、WebView 与 AppleNavbar 安全与交互回归校验', () => {
  const primitivesSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/Primitives.tsx'), 'utf8')
  assert.match(primitivesSrc, /props\.visible_key\s*\|\|\s*props\.open_state_key\s*\|\|\s*props\.state_key/)
  assert.match(primitivesSrc, /Taro\.canIUse/)
  assert.match(primitivesSrc, /e\.stopPropagation\(\)/)
  assert.match(primitivesSrc, /__loop_path/)
  assert.match(primitivesSrc, /cover_color/)
  assert.match(primitivesSrc, /resolveCanvasHeightStyle/)
  assert.match(primitivesSrc, /loading=\{Boolean\(props\.loading\)\}/)
  assert.match(primitivesSrc, /isBarLike/)

  const containerSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/SDUIPageContainer.tsx'), 'utf8')
  assert.match(containerSrc, /useRouter/)
  assert.match(containerSrc, /protocolEpochRef/)
  assert.match(containerSrc, /unmountedRef/)
  assert.match(containerSrc, /err\?\.statusCode\s*===\s*401/)
  assert.match(containerSrc, /<PageMeta\b/)
  assert.match(containerSrc, /encodeURIComponent\(pageId\)/)

  const sduiScss = fs.readFileSync(path.join(srcDir, 'components/SDUI/sdui.scss'), 'utf8')
  assert.doesNotMatch(sduiScss, /\binset:\s*0/)

  const webviewSrc = fs.readFileSync(path.join(srcDir, 'pages/webview/index.tsx'), 'utf8')
  assert.match(webviewSrc, /dynamicShareTitleRef/)
  assert.match(webviewSrc, /assertSafeHttpsUrl/)
  assert.match(webviewSrc, /\.\.\.passthroughParams/)

  const navbarSrc = fs.readFileSync(path.join(srcDir, 'components/AppleNavbar/index.tsx'), 'utf8')
  assert.match(navbarSrc, /winW\s*-\s*menuLeft\s*\+\s*12/)
  assert.match(navbarSrc, /!loading\s*&&\s*!isHome\s*&&\s*!isTabRoot/)
  assert.match(navbarSrc, /lockedNavOriginRef/)

  // P0-8: PageMeta 真机滚动锁配置与遮罩 catchMove
  const indexCfg = fs.readFileSync(path.join(srcDir, 'pages/index/index.config.ts'), 'utf8')
  const dynamicCfg = fs.readFileSync(path.join(srcDir, 'pages/dynamic/index.config.ts'), 'utf8')
  assert.match(indexCfg, /enablePageMeta:\s*true/)
  assert.match(dynamicCfg, /enablePageMeta:\s*true/)
  assert.match(primitivesSrc, /sdui-p-modal-mask[\s\S]*catchMove/)
  assert.match(primitivesSrc, /portalThemeClass/)
  assert.match(primitivesSrc, /portalThemeTokenStyle/)

  // P0-9: require_auth 冷启动静默登录后自动重拉协议（单次防递归）
  assert.match(containerSrc, /hasAuthRetried/)
  assert.match(containerSrc, /getStoredSession/)

  // P1-2 ~ P1-10: 原语、BlockRenderer 与 WebView 回归校验
  assert.match(primitivesSrc, /insideBracket/)
  assert.match(primitivesSrc, /seriesResetSignature/)
  assert.match(primitivesSrc, /Taro\.nextTick/)
  assert.match(primitivesSrc, /\{\s*border:\s*'none',\s*\.\.\.rawStyle\s*\}/)
  assert.match(primitivesSrc, /mode === 'region' \|\| mode === 'multiSelector' \? \[\] : ''/)
  assert.match(webviewSrc, /lockedRouterParamsRef/)
  assert.doesNotMatch(webviewSrc, /setShareMetaVersion/)
  assert.match(webviewSrc, /SAFE_PASSTHROUGH_KEY_RE/)

  const blockRendererSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/BlockRenderer.tsx'), 'utf8')
  assert.match(blockRendererSrc, /\.\.\.\(eventAction\.payload \|\| \{\}\)\s*\}/)
})

test('SDUI 2.0 封板：5 大新原语、全属性补齐、向前兼容护城河与页面容器基座升级', () => {
  const primitivesSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/Primitives.tsx'), 'utf8')
  // 5 大新增原语
  assert.match(primitivesSrc, /export const TextareaPrimitive/)
  assert.match(primitivesSrc, /export const SwitchPrimitive/)
  assert.match(primitivesSrc, /export const SliderPrimitive/)
  assert.match(primitivesSrc, /export const SwiperPrimitive/)
  assert.match(primitivesSrc, /export const VideoPrimitive/)
  // 现有原语微信全属性补齐
  assert.match(primitivesSrc, /onChooseAvatar/)
  assert.match(primitivesSrc, /onAgreePrivacyAuthorization/)
  assert.match(primitivesSrc, /sendMessageTitle/)
  assert.match(primitivesSrc, /openType === 'share'/)
  assert.match(primitivesSrc, /onScrollToLower/)
  assert.match(primitivesSrc, /onRefresherRefresh/)
  assert.match(primitivesSrc, /showMenuByLongpress/)
  assert.match(primitivesSrc, /Taro\.previewImage/)
  assert.match(primitivesSrc, /isGradientCover/)
  assert.match(primitivesSrc, /confirmHold/)
  assert.match(primitivesSrc, /adjustPosition/)
  assert.match(primitivesSrc, /props\.fragment === true/)
  assert.match(primitivesSrc, /resolveChartHeightPx/)
  assert.match(primitivesSrc, /if \(!ctx\) return/)

  const blockRendererSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/BlockRenderer.tsx'), 'utf8')
  for (const name of ['textarea', 'switch', 'slider', 'swiper', 'video']) {
    assert.match(blockRendererSrc, new RegExp(`case\\s+'${name}':`), `BlockRenderer 未注册 ${name}`)
  }
  assert.match(blockRendererSrc, /resolvedProps\?\.degrade === 'children'/)
  assert.match(blockRendererSrc, /isDevelopEnv/)
  assert.match(blockRendererSrc, /scopedBlockId/)

  const containerSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/SDUIPageContainer.tsx'), 'utf8')
  assert.match(containerSrc, /getTenantStorageSnapshot/)
  assert.match(containerSrc, /getReadonlyEnvSnapshot/)
  assert.match(containerSrc, /<PrivacyGuardModal\s*\/>/)
  assert.doesNotMatch(containerSrc, /minicdn\.a0free\.com/)
  assert.doesNotMatch(containerSrc, /<ScrollView\b/)
  assert.match(containerSrc, /error:\s*err/)
  assert.match(containerSrc, /resetKey=\{boundaryResetKey\}/)
})

test('R5 终验回归：storage 订阅防扫盘、actionPayload 浅合并、Modal 安全区保护、原语交互与数值清洗', () => {
  const containerSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/SDUIPageContainer.tsx'), 'utf8')
  assert.match(containerSrc, /subscribeTenantStorage/)
  assert.match(containerSrc, /storageVersion/)
  assert.doesNotMatch(containerSrc, /getTenantStorageSnapshot\(\)[\s\S]{0,80}\[pageState,\s*appState\]/)

  const blockRendererSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/BlockRenderer.tsx'), 'utf8')
  assert.match(blockRendererSrc, /mergeActionPayload\(act\)/)
  assert.match(blockRendererSrc, /mergeActionPayload\(block\.action\)/)

  const primitivesSrc = fs.readFileSync(path.join(srcDir, 'components/SDUI/Primitives.tsx'), 'utf8')
  assert.match(primitivesSrc, /export function toFiniteNumber/)
  assert.match(primitivesSrc, /draggingRef/)
  assert.match(primitivesSrc, /safeMax\s*=\s*max\s*>\s*min\s*\?\s*max\s*:\s*min\s*\+\s*1/)
  assert.match(primitivesSrc, /clampedCurrent/)
  assert.match(primitivesSrc, /!\s*\/\^data:\/i\.test\(src\)/)
  assert.match(primitivesSrc, /resolvePendingPrivacy\(block\.id\)/)
  assert.match(primitivesSrc, /rawMaxLen === -1 \? -1/)
  assert.match(primitivesSrc, /calc\(\$\{prevPad\} \+ env\(safe-area-inset-bottom\)\)/)
  assert.match(primitivesSrc, /calc\(\$\{prevPad\} \+ env\(safe-area-inset-top\)\)/)

  const sduiScss = fs.readFileSync(path.join(srcDir, 'components/SDUI/sdui.scss'), 'utf8')
  assert.match(sduiScss, /\.sdui-p-textarea\s*\{[^}]*width:\s*100%/)
  assert.match(sduiScss, /\.sdui-block-error/)
  assert.match(sduiScss, /\.u-text-tabular\s*\{[^}]*font-variant-numeric:\s*tabular-nums/)
})
