// minifront/src/app.config.ts
const enableSubgames = process.env.TARO_APP_ENABLE_SUBGAMES === 'true'
const enableBgAudio = process.env.TARO_APP_ENABLE_BG_AUDIO === 'true'

const appConfig: Record<string, any> = {
  pages: [
    'pages/index/index',
    'pages/dynamic/index',
    'pages/webview/index'
  ],
  __usePrivacyCheck__: true,
  window: {
    backgroundTextStyle: 'dark',
    navigationBarBackgroundColor: '#000000',
    navigationBarTitleText: '',
    navigationBarTextStyle: 'white',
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
