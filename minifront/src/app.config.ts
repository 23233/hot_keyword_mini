// minifront/src/app.config.ts
const enableSubgames = process.env.TARO_APP_ENABLE_SUBGAMES === 'true'
const enableBgAudio = process.env.TARO_APP_ENABLE_BG_AUDIO === 'true'
// 本地原语验收页：仅验收构建显式开启，正式提审包默认不包含该页面
const enableSDUILab = process.env.TARO_APP_SDUI_LAB === 'true'

const appConfig: Record<string, any> = {
  pages: [
    'pages/index/index',
    'pages/dynamic/index',
    'pages/webview/index',
    ...(enableSDUILab ? ['pages/sdui_lab/index'] : [])
  ],
  lazyCodeLoading: 'requiredComponents',
  __usePrivacyCheck__: true,
  window: {
    backgroundColor: '#f5f5f7',
    backgroundTextStyle: 'dark',
    navigationBarBackgroundColor: '#ffffff',
    navigationBarTitleText: '',
    navigationBarTextStyle: 'black',
    navigationStyle: 'custom'
  }
}

if (enableSubgames) {
  appConfig.subPackages = [
    {
      root: 'subgames',
      pages: [
        'beatEcho/index',
        'orbitBeat/index'
      ]
    }
  ]
}

if (enableBgAudio) {
  appConfig.requiredBackgroundModes = ['audio']
}

export default defineAppConfig(appConfig)
