// minifront/tests/v2-runtime.test.mjs
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import test from 'node:test'
import ts from 'typescript'

function loadRuntime(overrides = {}) {
  const cache = new Map()
  const calls = []
  const taro = new Proxy(
    {
      ENV_TYPE: { WEAPP: 'WEAPP' },
      getEnv: () => overrides.env || 'WEAPP',
      ...overrides.taro
    },
    {
      get(target, key) {
        if (key in target) return target[key]
        return async (options) => {
          calls.push({ method: String(key), options })
          return { statusCode: 200, tempFilePath: '/tmp/doc.pdf' }
        }
      }
    }
  )

  const load = (name) => {
    if (cache.has(name)) return cache.get(name)
    const exports = {}
    cache.set(name, exports)
    const source = readFileSync(new URL(`../src/utils/${name}.ts`, import.meta.url), 'utf8')
    const js = ts.transpileModule(source, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 }
    }).outputText
    vm.runInNewContext(js, {
      exports,
      console,
      setTimeout,
      wx: overrides.wx || {},
      require: (id) => {
        if (id === '@tarojs/taro') return { default: taro }
        if (id === './auth') return { ensureSession: async () => true }
        if (id === './request') {
          return {
            getCurrentAppId: () => 'wx-test',
            request: async (options) => {
              calls.push({ method: 'request', options })
              return overrides.request ? overrides.request(options) : { status: 'success' }
            }
          }
        }
        if (id === '../config/env') return { resolveRemoteUrl: (v) => v, getBaseUrl: () => 'https://api.example.com' }
        if (id === './condition') return load('condition')
        if (id === './cart') return load('cart')
        if (id === './pipes') return load('pipes')
        if (id === './appStore') return load('appStore')
        if (id === './audioPlayer') return load('audioPlayer')
        throw new Error(`未声明的测试依赖: ${id}`)
      }
    })
    return exports
  }

  return {
    action: load('action'),
    condition: load('condition'),
    appStore: load('appStore'),
    audioPlayer: load('audioPlayer'),
    calls
  }
}

test('appStore 白名单命名空间读写、订阅通知与原型污染阻断', () => {
  const { appStore: mod } = loadRuntime()
  const { appStore } = mod
  appStore.reset()

  const snapshots = []
  const unsub = appStore.subscribe((snap) => snapshots.push(snap))

  assert.equal(appStore.set('user.nick_name', '测试用户'), true)
  assert.equal(appStore.get('user.nick_name'), '测试用户')
  assert.equal(appStore.get('$app.user.nick_name'), '测试用户')
  assert.equal(snapshots.length, 1)

  // 非白名单命名空间与原型污染键必须被拒绝
  assert.equal(appStore.set('secret.token', 'bad'), false)
  assert.equal(appStore.set('__proto__.polluted', true), false)
  assert.equal(appStore.set('user.__proto__.polluted', true), false)
  assert.equal(({}).polluted, undefined)

  unsub()
  appStore.set('ui.theme', 'dark')
  assert.equal(snapshots.length, 1)
})

test('audioPlayer 解析 LRC、控制播放并实时同步 $app.player', () => {
  const { audioPlayer: playerMod, appStore: storeMod } = loadRuntime()
  const { audioPlayer, parseLRC, findActiveLyricIndex } = playerMod
  const { appStore } = storeMod
  audioPlayer.reset()

  const lines = parseLRC('[00:01.00]第一句\n[00:05.50]第二句')
  assert.equal(lines.length, 2)
  assert.equal(findActiveLyricIndex(lines, 0.5), -1)
  assert.equal(findActiveLyricIndex(lines, 2.0), 0)
  assert.equal(findActiveLyricIndex(lines, 6.0), 1)

  audioPlayer.play({
    id: 'w1',
    title: '夜曲',
    audio_url: 'https://example.com/a.mp3',
    duration: 100,
    lyrics: '[00:01.00]第一句\n[00:10.00]第二句'
  })
  assert.equal(appStore.get('player.isPlaying'), true)
  assert.equal(appStore.get('player.currentWork.id'), 'w1')

  audioPlayer.seek(12)
  assert.equal(appStore.get('player.progressPercent'), 12)
  assert.equal(appStore.get('player.activeLyricIndex'), 1)

  audioPlayer.pause()
  assert.equal(appStore.get('player.isPlaying'), false)

  audioPlayer.enqueue({ id: 'w2', title: '稻香', audio_url: 'https://example.com/b.mp3' })
  assert.equal(appStore.get('player.queue').length, 2)
  audioPlayer.next()
  assert.equal(appStore.get('player.currentWork.id'), 'w2')
})

test('condition 支持 $data 与 $app 作用域', () => {
  const { condition } = loadRuntime()
  assert.equal(condition.isKnownScopedPath('$data.metrics.views'), true)
  assert.equal(condition.isKnownScopedPath('$app.player.isPlaying'), true)
  assert.equal(
    condition.evaluateCondition(
      { and: [{ path: '$data.total', gt: 10 }, { path: '$app.user.vip', eq: true }] },
      { data: { total: 20 }, app: { user: { vip: true } } }
    ),
    true
  )
})

test('resolveBindingValue 支持管道表达式与 { path, pipes }', () => {
  const { action } = loadRuntime()
  const ctx = { data: { views: 34500, status: 'active' } }
  assert.equal(action.resolveBindingValue('{{$data.views | format_wan}}', ctx), '3.5万')
  assert.equal(action.resolveBindingValue('浏览 {{$data.views | format_wan}} 次', ctx), '浏览 3.5万 次')
  assert.equal(
    action.resolveBindingValue({ path: '$data.status', pipes: [{ name: 'map_label', arg: { active: '在线' } }] }, ctx),
    '在线'
  )
})

test('新增动作 set_app_state / download_file / bind_phone / audio_* 与 responseInterceptors', async () => {
  const intercepted = []
  const { action, appStore: storeMod, calls } = loadRuntime({
    request: async (opts) => {
      if (opts.url === '/api/v1/data/query') {
        const err = new Error('需要会员')
        err.errorCode = 'ERR_PAYWALL'
        throw err
      }
      return { phone: '138****0000' }
    }
  })

  // 1. set_app_state
  await action.dispatchAction({ type: 'set_app_state', payload: { path: 'ui.tab', value: 'rank' } }, {})
  assert.equal(storeMod.appStore.get('ui.tab'), 'rank')

  // 2. download_file
  const dlRes = await action.dispatchAction(
    { type: 'download_file', payload: { url: 'https://example.com/report.pdf', file_type: 'pdf' } },
    {}
  )
  assert.equal(dlRes.filePath, '/tmp/doc.pdf')

  // 3. bind_phone
  const bindRes = await action.dispatchAction(
    { type: 'bind_phone', payload: { code: 'wx-phone-code-123' } },
    {}
  )
  assert.equal(bindRes.phone, '138****0000')
  assert.equal(storeMod.appStore.get('user.phone'), '138****0000')

  // 4. audio_play + audio_control
  await action.dispatchAction(
    { type: 'audio_play', payload: { id: 'track-1', title: '曲目一', audio_url: 'https://example.com/1.mp3' } },
    {}
  )
  assert.equal(storeMod.appStore.get('player.isPlaying'), true)
  await action.dispatchAction({ type: 'audio_control', payload: { command: 'pause' } }, {})
  assert.equal(storeMod.appStore.get('player.isPlaying'), false)

  // 5. request_data 命中 responseInterceptors 自动派发拦截动作
  await action.dispatchAction(
    { type: 'request_data', payload: { url: '/api/v1/data/query', body: { upstream: 'demo', path: '/vip' } } },
    {
      updateState: (k, v) => intercepted.push({ k, v }),
      responseInterceptors: [
        {
          error_code: 'ERR_PAYWALL',
          action: { type: 'set_state', payload: { key: 'show_paywall', value: true } }
        }
      ]
    }
  )
  assert.deepEqual(intercepted, [{ k: 'show_paywall', v: true }])
  assert.ok(calls.some((c) => c.method === 'request' && c.options.url === '/api/v1/auth/bind-phone'))
})

test('condition 防原型穿透、递归深度上限、index/rank 作用域与单 path 真值求值', () => {
  const { condition } = loadRuntime()
  assert.equal(condition.isKnownScopedPath('$index'), true)
  assert.equal(condition.isKnownScopedPath('$rank'), true)
  assert.equal(condition.resolveValue('$state.__proto__', { state: {} }), undefined)
  assert.equal(condition.resolveValue('$state.toString', { state: {} }), undefined)
  assert.equal(condition.evaluateCondition({ path: '$state.flag' }, { state: { flag: false } }), false)
  assert.equal(condition.evaluateCondition({ path: '$state.flag' }, { state: { flag: true } }), true)

  let deep = { path: '$state.flag', eq: true }
  for (let i = 0; i < 20; i++) {
    deep = { and: [deep] }
  }
  assert.equal(condition.evaluateCondition(deep, { state: { flag: true } }), false)
})

test('audioPlayer 兼容 track_id / position、set_app_state 兼容 name 与 destroy 清理', async () => {
  const { action, audioPlayer: playerMod, appStore: storeMod } = loadRuntime()
  await action.dispatchAction({ type: 'set_app_state', payload: { name: 'ui.theme', value: 'dark' } }, {})
  assert.equal(storeMod.appStore.get('ui.theme'), 'dark')

  const st = playerMod.audioPlayer.play({ track_id: 'trk-99', title: '测试曲', duration: 120, audio_url: '' })
  assert.equal(st.currentWork.id, 'trk-99')

  await action.dispatchAction({ type: 'audio_seek', payload: { position: 45 } }, {})
  assert.equal(storeMod.appStore.get('player.currentTime'), 45)

  playerMod.audioPlayer.destroy()
  assert.equal(storeMod.appStore.get('player.currentWork'), null)
})

test('P0-7 & P1-9: condition 裸词不再误判、audioPlayer 全局监听只绑一次且无 audio_url 不反杀状态', async () => {
  const { condition } = loadRuntime()
  assert.equal(condition.isKnownScopedPath('error'), false)
  assert.equal(condition.isKnownScopedPath('rank'), false)
  assert.equal(condition.isKnownScopedPath('index'), false)
  assert.equal(condition.isKnownScopedPath('data'), false)
  assert.equal(condition.isKnownScopedPath('$error'), true)
  assert.equal(condition.isKnownScopedPath('data.list'), true)
  assert.equal(condition.isKnownScopedPath('data.bad key'), false)
  assert.equal(condition.evaluateCondition({ eq: ['$state.status', 'error'] }, { state: { status: 'error' }, error: 'boom' }), true)

  // audioPlayer: bgManager 监听器只绑定一次；无 audio_url 时 stop 旧音轨不反杀新曲目状态；cover_url 走 resolveRemoteUrl
  let onStopBindCount = 0
  let stopCb = null
  const mockBg = {
    onPlay: () => {},
    onPause: () => {},
    onStop: (cb) => { onStopBindCount += 1; stopCb = cb },
    onEnded: () => {},
    onTimeUpdate: () => {},
    onError: () => {},
    onNext: () => {},
    onPrev: () => {},
    play: () => {},
    stop: () => { stopCb?.() }
  }
  const { audioPlayer: playerMod } = loadRuntime({
    taro: { getBackgroundAudioManager: () => mockBg }
  })
  const { audioPlayer } = playerMod

  audioPlayer.play({ id: 'w1', title: '有流曲目', audio_url: 'https://cdn.example.com/1.mp3', cover_url: '/img/1.png' })
  assert.equal(audioPlayer.getState().currentWork.cover_url.endsWith('/img/1.png'), true)
  audioPlayer.play({ id: 'w2', title: '无流曲目' })
  assert.equal(audioPlayer.getState().isPlaying, true, '无 audio_url 切歌停止旧音轨时 onStop 不应反杀当前曲目状态')

  audioPlayer.destroy()
  audioPlayer.play({ id: 'w3', title: '重建后曲目', audio_url: 'https://cdn.example.com/3.mp3' })
  assert.equal(onStopBindCount, 1, '全局 bgManager 监听器只应绑定一次')
})

test('SDUI 2.0 封板：appStore 支持 shared 命名空间；audioPlayer 替换既有队列项且切歌抑制 onStop', () => {
  let stopCb = null
  const mockBg = {
    onPlay: () => {},
    onPause: () => {},
    onStop: (cb) => { stopCb = cb },
    onEnded: () => {},
    onTimeUpdate: () => {},
    onError: () => {},
    play: () => {},
    pause: () => {},
    stop: () => { stopCb?.() },
    set src(_v) { stopCb?.() }
  }
  const { appStore: storeMod, audioPlayer: playerMod } = loadRuntime({
    taro: { getBackgroundAudioManager: () => mockBg }
  })
  const { appStore } = storeMod
  const { audioPlayer } = playerMod

  appStore.reset()
  assert.equal(appStore.set('shared.theme', 'dark'), true)
  assert.equal(appStore.get('$app.shared.theme'), 'dark')

  audioPlayer.reset()
  audioPlayer.enqueue([{ id: 's1', title: '旧标题', audio_url: 'https://cdn.example.com/old.mp3' }])
  const st = audioPlayer.play({ id: 's1', title: '新标题', audio_url: 'https://cdn.example.com/new.mp3' })
  assert.equal(st.queue.length, 1)
  assert.equal(st.queue[0].title, '新标题')
  assert.equal(st.queue[0].audio_url, 'https://cdn.example.com/new.mp3')
  assert.equal(st.isPlaying, true, '切歌重设 bgManager.src 触发异步 onStop 时不应反杀新曲目播放态')
})

test('R5 终验：request.ts 对受保护头按大小写无关先删后强制覆写', async () => {
  const sentHeaders = []
  const source = readFileSync(new URL('../src/utils/request.ts', import.meta.url), 'utf8')
  const js = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 } }).outputText
  const exportsObj = {}
  vm.runInNewContext(js, {
    exports: exportsObj,
    console,
    require: (id) => {
      if (id === '@tarojs/taro') {
        return {
          default: {
            getAccountInfoSync: () => ({ miniProgram: { appId: 'wx-r5' } }),
            getStorageSync: () => '',
            request: async (opts) => {
              sentHeaders.push(opts.header)
              return { statusCode: 200, data: { code: 0, data: { ok: true } } }
            }
          }
        }
      }
      if (id === './auth') {
        return {
          getStoredSession: () => ({ access_token: 'real_token' }),
          refreshSession: async () => null,
          loginWithWechat: async () => null,
          isAccessTokenExpiringSoon: () => false
        }
      }
      if (id === '../config/env') {
        return { getBaseUrl: () => 'https://api.example.com' }
      }
      throw new Error(`未声明依赖: ${id}`)
    }
  })

  await exportsObj.request({
    url: '/api/v1/test',
    header: {
      'x-sdui-version': '0.1',
      'X-Client-Version': '0.0.1',
      'authorization': 'Bearer fake',
      'X-Admin-Token': 'leak',
      'X-Custom-Ok': 'yes'
    }
  })
  const h = sentHeaders[0]
  assert.equal(h['X-SDUI-Version'], '2.0')
  assert.equal(h['x-sdui-version'], undefined)
  assert.equal(h['X-Client-Version'], '2.0.0')
  assert.equal(h['X-Admin-Token'], undefined)
  assert.equal(h['authorization'], undefined)
  assert.equal(h['Authorization'], 'Bearer real_token')
  assert.equal(h['X-WX-AppID'], 'wx-r5')
  assert.equal(h['X-Custom-Ok'], 'yes')
})
