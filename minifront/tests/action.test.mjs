// action.test.mjs
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import test from 'node:test'
import ts from 'typescript'

// 编译实际源码，仅替换平台依赖；不复制绑定或动作实现。
function loadActions(overrides = {}) {
  const cache = new Map()
  const calls = []
  const taro = new Proxy({ ENV_TYPE: { WEAPP: 'WEAPP' }, getEnv: () => 'WEAPP', ...overrides.taro }, {
    get(target, key) { return target[key] || (async (options) => { calls.push({ method: key, options }); return {} }) }
  })
  const load = (name) => {
    if (cache.has(name)) return cache.get(name)
    const exports = {}
    cache.set(name, exports)
    const source = readFileSync(new URL(`../src/utils/${name}.ts`, import.meta.url), 'utf8')
    const js = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 } }).outputText
    vm.runInNewContext(js, {
      exports, console, setTimeout, wx: overrides.wx || {},
      require: (id) => {
        if (id === '@tarojs/taro') return { default: taro }
        if (id === './auth') return {
          ensureSession: async () => true,
          getValidAccessToken: async () => 'tok-test',
          getStoredSession: () => ({ access_token: 'tok-test' }),
          refreshSession: async () => ({ access_token: 'tok-refreshed' }),
          loginWithWechat: async () => ({ access_token: 'tok-relogin' }),
          ...(overrides.auth || {})
        }
        if (id === './request') return {
          getCurrentAppId: () => 'wx-test',
          request: async (options) => { calls.push({ method: 'request', options }); return overrides.request ? overrides.request(options) : { status: 'success' } }
        }
        if (id === '../config/env') return { getBaseUrl: () => 'https://api.example.com', resolveRemoteUrl: value => value }
        if (id === './condition') return load('condition')
        if (id === './pipes') return load('pipes')
        if (id === './appStore') return load('appStore')
        if (id === './audioPlayer') return load('audioPlayer')
        if (id === './statePath') return load('statePath')
        if (id === './formRules') return load('formRules')
        if (id === './sortable') return load('sortable')
        throw new Error(`未声明的测试依赖: ${id}`)
      }
    })
    return exports
  }
  return { ...load('action'), calls }
}

test('业务 key/id 和对象绑定解析，子积木与 Tab 标识保留', () => {
  const { resolveBlockPropsBindings } = loadActions()
  const result = resolveBlockPropsBindings({
    items: [{ key: '$item.id', id: '$item.id', label: '$item.name' }],
    bound: { path: '$item.id' },
    tabs: [{ key: 'state', title: '状态', blocks: [] }],
    children: [{ id: 'child', type: 'text', props: { text: '$item.name' } }]
  }, { item: { id: 'row-1', name: '业务项' }, state: {} }, 'tabs')
  assert.equal(result.items[0].id, 'row-1')
  assert.equal(result.bound, 'row-1')
  assert.equal(result.items[0].key, 'row-1')
  assert.equal(result.tabs[0].key, 'state')
  assert.equal(result.children[0].props.text, '$item.name')
})

test('reset_state 清空实际页面状态且不污染原对象', async () => {
  const { dispatchAction } = loadActions()
  const original = { first: 1, second: true }
  const displayed = { ...original }
  const context = { state: original, updateState: (key, value) => { displayed[key] = value } }
  await dispatchAction({ type: 'reset_state' }, context)
  assert.equal(displayed.first, undefined)
  assert.equal(displayed.second, undefined)
  assert.deepEqual(original, { first: 1, second: true })
})

test('repeat 动态数组在客户端最多展开 200 项', () => {
  const { capRepeatItems, MAX_REPEAT_ITEMS } = loadActions()
  const capped = capRepeatItems(Array.from({ length: 300 }, (_, index) => index))
  assert.equal(MAX_REPEAT_ITEMS, 200)
  assert.equal(capped.length, 200)
  assert.equal(capped[199], 199)
  assert.equal(capRepeatItems([1, 2]).length, 2)
})

test('request_data 按 target 自动切换块级 loading 与恢复', async () => {
  let resolveRequest
  const { dispatchAction } = loadActions({ request: () => new Promise((resolve) => { resolveRequest = resolve }) })
  const states = []
  const pending = dispatchAction({ type: 'request', payload: { endpoint: 'query.score', target: 'block-x' } }, {
    setBlockState: (id, state) => states.push([id, state])
  })
  assert.deepEqual(states, [['block-x', 'loading']])
  resolveRequest({ status: 'success' })
  await pending
  assert.deepEqual(states, [['block-x', 'loading'], ['block-x', 'normal']])
})

test('同一积木的 request_data 在途时拒绝重复触发，完成后恢复', async () => {
  const resolvers = []
  const { dispatchAction, calls } = loadActions({ request: () => new Promise((resolve) => { resolvers.push(resolve) }) })
  const context = { __block_id: 'block-lock', setBlockState: () => {} }
  const first = dispatchAction({ type: 'request', payload: { endpoint: 'query.score' } }, context)
  const second = await dispatchAction({ type: 'request', payload: { endpoint: 'query.score' } }, context)
  assert.equal(second, false)
  assert.equal(calls.filter((call) => call.method === 'request').length, 1)
  resolvers[0]({ status: 'ok' })
  await first
  const third = dispatchAction({ type: 'request', payload: { endpoint: 'query.score' } }, context)
  await Promise.resolve()
  assert.equal(calls.filter((call) => call.method === 'request').length, 2)
  resolvers[1]({ status: 'ok' })
  await third
})

test('request_data 失败时把 target 块切换到 error 状态', async () => {
  const { dispatchAction } = loadActions({ request: async () => { throw new Error('模拟失败') } })
  const states = []
  const ok = await dispatchAction({ type: 'request', payload: { endpoint: 'query.score', target: 'block-y' } }, {
    setBlockState: (id, state) => states.push([id, state])
  })
  assert.equal(ok, false)
  assert.deepEqual(states, [['block-y', 'loading'], ['block-y', 'error']])
})

test('query.score 是端点名称，不得被当作 query 数据绑定', async () => {
  const { dispatchAction, calls } = loadActions()
  await dispatchAction({ type: 'request', payload: { endpoint: 'query.score', body: { query_value: '测试' } } }, { query: {} })
  const request = calls.find(call => call.method === 'request')
  assert.equal(request.options.data.endpoint, 'query.score')
  assert.equal(request.options.data.payload.query_value, '测试')
})

test('事件序列使用最新状态和结果，失败时终止后续动作', async () => {
  const { dispatchEvents, calls } = loadActions()
  const state = {}
  await dispatchEvents({ tap: [
    { type: 'set_state', payload: { key: 'enabled', value: true } },
    { type: 'toggle_state', payload: { key: 'enabled' } },
    { type: 'toast', payload: { text: '$result.value' } }
  ] }, 'tap', { state, updateState: (key, value) => { state[key] = value } })
  assert.equal(state.enabled, false)
  // 未知动作默认跳过不阻断；strict: true 时才阻断后续动作
  await dispatchEvents({ tap: [ { type: 'unknown', strict: true }, { type: 'toast', payload: { text: '不应执行' } } ] })
  assert.ok(!calls.some(call => call.options?.title === '不应执行'))
  await dispatchEvents({ tap: [ { type: 'unknown' }, { type: 'toast', payload: { text: '应继续执行' } } ] })
  assert.ok(calls.some(call => call.options?.title === '应继续执行'))
})

test('缺少支付参数时拒绝调起微信支付', async () => {
  const { dispatchAction, calls } = loadActions()
  assert.equal(await dispatchAction({ type: 'request_payment', payload: { sku: 'sku-test' } }), false)
  assert.equal(calls.filter(call => call.method === 'requestPayment').length, 0)
})

test('支付动作透传优惠券 ID', async () => {
  const { dispatchAction, calls } = loadActions({
    request: async () => ({
      payment: { timeStamp: 1, nonceStr: 'n', package: 'p', paySign: 's' },
      order: { out_trade_no: '' }
    })
  })
  const result = await dispatchAction({
    type: 'request_payment',
    payload: { sku: 'a', coupon_id: 'coupon-1' }
  }, {})
  assert.ok(result)
  const request = calls.find(call => call.method === 'request')
  assert.equal(request.options.data.sku, 'a')
  assert.equal(request.options.data.coupon_id, 'coupon-1')
})

test('普通业务树不因 title/children 或 tabs 字段保留绑定', () => {
  const { resolveBlockPropsBindings } = loadActions()
  const record = { id: '$item.id', key: '$item.id', title: '部门', children: [] }
  const resolved = resolveBlockPropsBindings({ record, tabs: [record] }, { item: { id: '部门一' } }, 'view')
  assert.equal(resolved.record.id, '部门一')
  assert.equal(resolved.tabs[0].key, '部门一')
})

test('复制等待平台回调，失败只执行失败链并阻断后续事件', async () => {
  let pending
  const { dispatchEvents, calls } = loadActions({ taro: { setClipboardData: () => new Promise((_resolve, reject) => { pending = reject }) } })
  const promise = dispatchEvents({ tap: [{ type: 'copy_text', payload: { text: '复制内容' },
    on_success: [{ type: 'toast', payload: { text: '不应成功' } }],
    on_error: [{ type: 'toast', payload: { text: '已处理失败' } }]
  }, { type: 'toast', payload: { text: '不应继续' } }] })
  assert.equal(calls.length, 0)
  pending(new Error('平台拒绝'))
  assert.equal(await promise, false)
  assert.deepEqual(calls.filter(call => call.method === 'showToast').map(call => call.options.title), ['已处理失败'])
})

test('跨小程序拒绝时执行失败链', async () => {
  const { dispatchAction, calls } = loadActions({
    taro: { navigateToMiniProgram: async () => { throw new Error('跨小程序拒绝') } }
  })
  assert.equal(await dispatchAction({
    type: 'open_miniprogram',
    payload: { target_app_id: 'wx-test' },
    on_success: [{ type: 'toast', payload: { text: '不应成功' } }],
    on_error: [{ type: 'toast', payload: { text: '失败:open_miniprogram' } }]
  }), false)
  assert.deepEqual(calls.map(call => call.options.title), ['失败:open_miniprogram'])
})

test('通用、请求和订阅成功子链均在失败处停止', async () => {
  const { dispatchAction, calls } = loadActions()
  for (const parent of [
    { type: 'toast', payload: { text: '父动作' } },
    { type: 'request', payload: { endpoint: 'query.score' } },
    { type: 'subscribe_message', payload: { template_id: 'template' } }
  ]) {
    assert.equal(await dispatchAction({ ...parent, on_success: [
      { type: 'unknown', strict: true }, { type: 'toast', payload: { text: '不应继续' } }
    ] }), false)
  }
  assert.ok(!calls.some(call => call.options?.title === '不应继续'))
})

test('平台原生动作在运行时拒绝越界参数', async () => {
  const { dispatchAction, calls } = loadActions()
  for (const action of [
    { type: 'upload_file', payload: { file_path: 'tmp/a.png', presigned_url: 'http://upload.example.com/a.png' } },
    { type: 'open_location', payload: { latitude: 91, longitude: 114 } },
    { type: 'open_customer_service', payload: { url: 'https://work.weixin.qq.com/kfid/test' } },
    { type: 'save_image', payload: { url: 'javascript:alert(1)' } }
  ]) {
    assert.equal(await dispatchAction(action), false, `${action.type} 应拒绝非法参数`)
  }
  assert.equal(calls.filter(call => ['request', 'openLocation', 'downloadFile', 'navigateTo'].includes(String(call.method))).length, 0)
})

test('预签名上传只透传非敏感请求头', async () => {
  let uploaded
  const { dispatchAction } = loadActions({
    taro: {
      getFileSystemManager: () => ({ readFile: options => options.success({ data: new ArrayBuffer(4) }) }),
      request: async options => { uploaded = options; return { statusCode: 200 } }
    }
  })
  const result = await dispatchAction({
    type: 'upload_file',
    payload: {
      file_path: 'tmp/a.png',
      presigned_url: 'https://upload.example.com/a.png',
      final_url: 'https://cdn.example.com/a.png',
      upload_headers: { 'Content-Type': 'image/png', Authorization: 'Bearer forbidden', Cookie: 'forbidden' }
    }
  })
  assert.equal(result.url, 'https://cdn.example.com/a.png')
  assert.deepEqual({ ...uploaded.header }, { 'Content-Type': 'image/png' })
})

test('级联链超过深度上限时熔断终止，不死循环不崩溃', async () => {
  const { dispatchAction, calls } = loadActions()
  // 构造 60 层 on_success 嵌套链，运行时熔断阈值 32 层
  let chain = { type: 'toast', payload: { text: '层0' } }
  for (let i = 1; i <= 60; i++) {
    chain = { type: 'toast', payload: { text: `层${i}` }, on_success: [chain] }
  }
  const result = await dispatchAction(chain)
  assert.equal(result, false)
  const toastCount = calls.filter(call => call.method === 'showToast').length
  assert.ok(toastCount > 0 && toastCount <= 40, `熔断前执行的层数应有限，实际 ${toastCount}`)
})

test('request_data 相对路径必须命中业务路由白名单', async () => {
  const { dispatchAction, calls } = loadActions()
  // 敏感内部路由必须拒绝
  for (const url of ['/api/v1/admin/apps', '/api/v1/mcp', '/api/v1/payment/notify/wx1', '/api/v1/webview/ticket']) {
    await dispatchAction({ type: 'request', payload: { url, method: 'GET' } }, {})
  }
  assert.equal(calls.filter(call => call.method === 'request').length, 0, '敏感路由不得发出请求')
  // 白名单业务路由允许通过
  await dispatchAction({ type: 'request', payload: { url: '/api/v1/articles?page=1', method: 'GET' } }, {})
  const request = calls.find(call => call.method === 'request')
  assert.ok(request, '白名单业务路由应放行')
  assert.equal(request.options.url, '/api/v1/articles?page=1')
  // 非 /api/v1/ 前缀的相对路径必须拒绝
  calls.length = 0
  await dispatchAction({ type: 'request', payload: { url: '/internal/secret', method: 'GET' } }, {})
  assert.equal(calls.filter(call => call.method === 'request').length, 0, '非 /api/v1/ 路由应拒绝')
  // /api/v1/ 下非黑名单路由允许通过
  await dispatchAction({ type: 'request', payload: { url: '/api/v1/custom/items', method: 'GET' } }, {})
  assert.equal(calls.filter(call => call.method === 'request').length, 1, '/api/v1/ 常规业务路由应放行')
})

test('路径参数键含正则元字符时按字面量替换且不崩溃', async () => {
  const { dispatchAction, calls } = loadActions()
  await dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/articles/{a.b(c)}/comments',
      method: 'GET',
      path_params: { 'a.b(c)': '42' }
    }
  }, {})
  const request = calls.find(call => call.method === 'request')
  assert.equal(request.options.url, '/api/v1/articles/42/comments')
})

test('协议数据中的原型危险键被丢弃，不污染对象', async () => {
  const { resolveObjectBindings, dispatchAction } = loadActions()
  const parsed = JSON.parse('{"ok":1,"__proto__":{"polluted":true},"nested":{"constructor":1}}')
  const resolved = resolveObjectBindings(parsed, {})
  assert.equal(resolved.ok, 1)
  assert.equal(Object.prototype.polluted, undefined, '不得污染 Object.prototype')
  assert.equal(Object.getOwnPropertyNames(resolved.nested).includes('constructor'), false, '危险键不得成为自有属性')
  assert.equal(Object.getOwnPropertyNames(resolved).includes('__proto__'), false, '__proto__ 不得成为自有属性')
  // 绑定路径读取也阻断危险键
  await dispatchAction({ type: 'set_state', payload: { key: 'probe', value: { path: '$entity.__proto__.polluted' } } }, { entity: parsed, state: {}, updateState: () => {} })
})

test('请求成功默认不再自动复制 result.code', async () => {
  const { dispatchAction, calls } = loadActions({ request: async () => ({ code: 'VIP-TEST-CODE', msg: '领取成功' }) })
  const result = await dispatchAction({ type: 'request', payload: { endpoint: 'game.redeem' } }, {})
  assert.equal(result.code, 'VIP-TEST-CODE')
  assert.equal(calls.filter(call => call.method === 'setClipboardData').length, 0, '通用层不得代劳复制')
})

test('open_webview 只传 url_key，不转发裸 URL', async () => {
  const { dispatchAction, calls } = loadActions()
  const result = await dispatchAction({ type: 'open_webview', payload: { url_key: 'help_center', web_url: 'https://evil.example.com', url: 'https://evil.example.com' } }, {})
  assert.notEqual(result, false)
  const navigate = calls.find(call => call.method === 'navigateTo')
  assert.ok(navigate)
  assert.match(navigate.options.url, /url_key=help_center/)
  assert.equal(navigate.options.url.includes('evil.example.com'), false)
})

test('open_webview 缺少 url_key 时拒绝跳转', async () => {
  const { dispatchAction, calls } = loadActions()
  assert.equal(await dispatchAction({ type: 'open_webview', payload: {} }, {}), false)
  assert.equal(calls.filter(call => call.method === 'navigateTo').length, 0)
})

test('嵌套事件序列按序执行并向下传递最新结果', async () => {
  const { dispatchAction, calls } = loadActions()
  const state = {}
  await dispatchAction({
    type: 'toast', payload: { text: '入口' },
    on_success: [{ type: 'set_state', payload: { key: 'step', value: 1 } }]
  }, { state, updateState: (key, value) => { state[key] = value } })
  // 入口动作成功后，子链 set_state 应已写入共享状态
  assert.equal(state.step, 1)
})

test('open_policy 优先调用微信原生隐私协议接口', async () => {
  const { dispatchAction, calls } = loadActions()
  await dispatchAction({ type: 'open_policy' }, {})
  assert.ok(calls.some(call => call.method === 'openPrivacyContract'))
})

test('subscribe_message 同步 tick 验证：返回 Promise 前已同步调用 requestSubscribeMessage', async () => {
  let invokedSynchronously = false
  let receivedTmplIds = null
  const { dispatchAction } = loadActions({
    taro: {
      requestSubscribeMessage: (opts) => {
        invokedSynchronously = true
        receivedTmplIds = opts.tmplIds
        return Promise.resolve({ 'tmpl-sync-1': 'accept' })
      }
    }
  })
  const pending = dispatchAction({
    type: 'subscribe_message',
    payload: { tmpl_ids: ['tmpl-sync-1'], silent: true }
  }, {})
  // 断言：在任何 await 之前（同一同步调用栈），requestSubscribeMessage 必须已被调用
  assert.equal(invokedSynchronously, true, '必须在同步调用栈内立即调用 requestSubscribeMessage')
  assert.deepEqual(JSON.parse(JSON.stringify(receivedTmplIds)), ['tmpl-sync-1'])
  await pending
})

test('subscribe_message 多模板部分授权过滤：仅 accept 1 个时触发 on_accept 且注入精确上下文', async () => {
  const state = {}
  const { dispatchAction } = loadActions({
    taro: {
      requestSubscribeMessage: async () => ({
        'tmpl-a': 'accept',
        'tmpl-b': 'reject'
      })
    }
  })
  await dispatchAction({
    type: 'subscribe_message',
    payload: { template_ids: ['tmpl-a', 'tmpl-b'] },
    on_accept: [
      { type: 'set_state', payload: { key: 'accepted', value: '$accepted_template_ids' } },
      { type: 'set_state', payload: { key: 'count', value: '$accepted_count' } },
      { type: 'set_state', payload: { key: 'rejected', value: '$rejected_template_ids' } }
    ],
    on_reject: [
      { type: 'set_state', payload: { key: 'wrong_branch', value: true } }
    ]
  }, { state, updateState: (k, v) => { state[k] = v } })

  assert.deepEqual(JSON.parse(JSON.stringify(state.accepted)), ['tmpl-a'])
  assert.equal(state.count, 1)
  assert.deepEqual(JSON.parse(JSON.stringify(state.rejected)), ['tmpl-b'])
  assert.equal(state.wrong_branch, undefined)
})

test('subscribe_message 搭便车不阻断验证：reject 或 API 报错时 on_complete 主业务依然执行', async () => {
  // 场景 1：用户全部拒绝
  const rejectState = {}
  const rejectRun = loadActions({
    taro: {
      requestSubscribeMessage: async () => ({ 'tmpl-1': 'reject' })
    }
  })
  await rejectRun.dispatchAction({
    type: 'subscribe_message',
    payload: { tmpl_ids: ['tmpl-1'], silent: true },
    on_reject: [{ type: 'set_state', payload: { key: 'rejected', value: true } }],
    on_complete: [{ type: 'set_state', payload: { key: 'main_done', value: 'from_reject' } }]
  }, { state: rejectState, updateState: (k, v) => { rejectState[k] = v } })
  assert.equal(rejectState.rejected, true)
  assert.equal(rejectState.main_done, 'from_reject')

  // 场景 2：微信 API 报错 + silent: true 不弹错误 Toast，且 on_complete 依然执行
  const failState = {}
  const failRun = loadActions({
    taro: {
      requestSubscribeMessage: async () => { throw new Error('requestSubscribeMessage:fail') }
    }
  })
  await failRun.dispatchAction({
    type: 'subscribe_message',
    payload: { tmpl_ids: ['tmpl-1'], silent: true },
    on_complete: [{ type: 'set_state', payload: { key: 'main_done', value: 'from_fail' } }]
  }, { state: failState, updateState: (k, v) => { failState[k] = v } })
  assert.equal(failState.main_done, 'from_fail')
  assert.equal(failRun.calls.filter(c => c.method === 'showToast').length, 0, 'silent: true 时失败不得弹错误 Toast')
})

test('open_setting 调用 withSubscriptions: true 并执行 on_success', async () => {
  const state = {}
  const { dispatchAction, calls } = loadActions({
    taro: {
      openSetting: async (opts) => {
        calls.push({ method: 'openSetting', options: opts })
        return { subscriptionsSetting: { mainSwitch: true } }
      }
    }
  })
  await dispatchAction({
    type: 'open_setting',
    on_success: [{ type: 'set_state', payload: { key: 'opened', value: true } }]
  }, { state, updateState: (k, v) => { state[k] = v } })
  const call = calls.find(c => c.method === 'openSetting')
  assert.ok(call, '应调用 Taro.openSetting')
  assert.equal(call.options.withSubscriptions, true)
  assert.equal(state.opened, true)
})

test('request_data 兼容 payload.data 作为请求体，且 on_success 复用同路由不触发互斥自锁', async () => {
  const updatedData = {}
  let reqCount = 0
  const { dispatchAction, calls } = loadActions({
    request: async (opts) => {
      reqCount += 1
      if (reqCount === 1) return { ok: true }
      return { daily_report_auth_count: 4 }
    }
  })

  await dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      method: 'POST',
      silent: true,
      data: {
        upstream: 'gtt_analytics',
        path: '/mini_analysis/u/artist_shield/subscribe',
        method: 'POST',
        body: { tmpl_id: 'tmpl-daily' }
      }
    },
    on_success: [
      {
        type: 'request',
        payload: {
          url: '/api/v1/data/query',
          method: 'POST',
          silent: true,
          body: {
            upstream: 'gtt_analytics',
            path: '/mini_analysis/u/artist_shield/subscription_status',
            method: 'GET'
          },
          response: { save_to_data: 'shield_sub' }
        }
      }
    ]
  }, {
    __block_id: 'ass_add_daily_btn',
    data: { shield_sub: { daily_report_auth_count: 3 } },
    updateDataSource: (k, v) => { updatedData[k] = v }
  })

  const reqCalls = calls.filter(c => c.method === 'request')
  assert.equal(reqCalls.length, 2, '父请求与 on_success 同路由刷新请求均应发出')
  assert.equal(reqCalls[0].options.data.upstream, 'gtt_analytics')
  assert.equal(reqCalls[0].options.data.path, '/mini_analysis/u/artist_shield/subscribe')
  assert.equal(updatedData.shield_sub.daily_report_auth_count, 4)
})

test('request_data 拒绝路径穿越、二次校验 path_params，提前返回释放锁，silent 不弹 loading 且 on_error 兼容单对象', async () => {
  const state = {}
  const { dispatchAction, calls } = loadActions({
    request: async () => { throw new Error('boom') }
  })
  const ctx = { __block_id: 'lock_test_btn', state, updateState: (k, v) => { state[k] = v } }

  // 1. 路径穿越与非法编码被拦截，且不会永久死锁
  assert.equal(await dispatchAction({ type: 'request', payload: { url: '/api/v1/articles/../admin' } }, ctx), false)
  assert.equal(await dispatchAction({ type: 'request', payload: { url: '/api/v1/articles/%2e%2e/admin' } }, ctx), false)
  assert.equal(await dispatchAction({ type: 'request', payload: { url: '/api/v1/articles/{id}', path_params: { id: '../admin' } } }, ctx), false)

  // 2. 再次触发合法请求时锁已释放；silent: true 不弹 showLoading；on_error 支持单对象
  const res = await dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      silent: true,
      on_error: { type: 'set_state', payload: { key: 'err_handled', value: true } }
    }
  }, ctx)
  assert.equal(res, false)
  assert.equal(state.err_handled, true)
  assert.equal(calls.filter(c => c.method === 'showLoading').length, 0)
})

test('dispatchEvents 数组含 subscribe_message 时同步首拍触发且模板 ID 去重截断至 3 个', async () => {
  let syncInvoked = false
  let receivedIds = []
  const { dispatchEvents } = loadActions({
    taro: {
      requestSubscribeMessage: (opts) => {
        syncInvoked = true
        receivedIds = opts.tmplIds
        opts.success?.({ t1: 'accept' })
      }
    }
  })

  const state = {}
  const p = dispatchEvents({
    tap: [
      { type: 'set_state', payload: { target: 'step', val: 1 } },
      { type: 'subscribe_message', payload: { tmpl_ids: ['t1', 't2', 't1', 't3', 't4'] } }
    ]
  }, 'tap', { state, updateState: (k, v) => { state[k] = v } })
  assert.equal(syncInvoked, true, '前置全为可执行同步动作时，subscribe_message 应在同步 tick 触发')
  assert.equal(state.step, 1)
  assert.deepEqual(Array.from(receivedIds), ['t1', 't2', 't3'])
  await p
})

test('resolveBlockPropsBindings 支持 chart.series 绑定并保留结构键，保护 $99.00 与未命中插值', () => {
  const { resolveBlockPropsBindings, resolveBindingValue } = loadActions()
  const ctx = {
    data: { points: [10, 20, 30] },
    state: { price: '$99.00' }
  }
  const resolved = resolveBlockPropsBindings({
    series: [{ type: 'line', name: '趋势', data: '$data.points' }],
    children: [{ type: 'text', props: { text: '$item.name' } }],
    action: { type: 'toast', payload: { title: '$item.name' } }
  }, ctx, 'chart')

  assert.deepEqual(resolved.series[0].data, [10, 20, 30])
  assert.equal(resolved.children[0].props.text, '$item.name')
  assert.equal(resolved.action.payload.title, '$item.name')
  assert.equal(resolveBindingValue('$99.00', ctx), '$99.00')
  assert.equal(resolveBindingValue('共 {{$state.missing}} 条', ctx), '共  条')
})

test('navigate_page 校验 page_id、storage 强制租户前缀、toast 兼容 title 与原型键防护', async () => {
  const storage = {}
  const state = {}
  const { dispatchAction, calls } = loadActions({
    taro: {
      setStorageSync: (k, v) => { storage[k] = v },
      removeStorageSync: (k) => { delete storage[k] }
    }
  })
  const ctx = { state, updateState: (k, v) => { state[k] = v } }

  assert.equal(await dispatchAction({ type: 'navigate', payload: { page_id: '../evil' } }, ctx), false)
  await dispatchAction({ type: 'toast', payload: { title: '标题兼容' } }, ctx)
  assert.ok(calls.some(c => c.method === 'showToast' && c.options.title === '标题兼容'))

  await dispatchAction({ type: 'storage_set', payload: { key: 'theme', value: 'dark' } }, ctx)
  const storedKey = Object.keys(storage).find(k => k.startsWith('sdui_kv_') && k.endsWith('_theme'))
  assert.ok(storedKey, 'storage_set 应强制加 sdui_kv_<appId>_ 前缀')
  assert.equal(storage[storedKey], 'dark')
  assert.equal(await dispatchAction({ type: 'storage_set', payload: { key: '../bad key', value: 1 } }, ctx), false)

  await dispatchAction({ type: 'set_state', payload: { key: '__proto__', value: { polluted: true } } }, ctx)
  assert.equal(({}).polluted, undefined)
})

test('P0-10: dispatchEvents 订阅链顺序修复、request_data 增量追加与错误锁释放、分包路由与防二次求值', async () => {
  // 1. 前置动作返回 false 时绝不执行 subscribe_message 回调链
  let onCompleteCalled = false
  const { dispatchEvents: de1 } = loadActions({
    taro: {
      requestSubscribeMessage: (opts) => opts.success?.({ t1: 'accept' })
    }
  })
  const blocked = await de1({
    tap: [
      { type: 'storage_set', payload: { key: 'invalid key with space!', value: 1 } },
      {
        type: 'subscribe_message',
        payload: { tmpl_ids: ['t1'] },
        on_complete: { type: 'set_state', payload: { key: 'ran', value: true } }
      }
    ]
  }, 'tap', { updateState: () => { onCompleteCalled = true } })
  assert.equal(blocked, false)
  assert.equal(onCompleteCalled, false, '前置动作阻断时绝不执行订阅回调链')

  // 2. 前置纯同步动作更新 state 后，消费 subscribePromise 使用最新 currentContext
  const state2 = {}
  const { dispatchEvents: de2 } = loadActions({
    taro: {
      requestSubscribeMessage: (opts) => opts.success?.({ t1: 'accept' })
    }
  })
  await de2({
    tap: [
      { type: 'set_state', payload: { key: 'step1', value: 'fresh' } },
      {
        type: 'subscribe_message',
        payload: { tmpl_ids: ['t1'] },
        on_accept: { type: 'set_state', payload: { key: 'copied', value: '$state.step1' } }
      }
    ]
  }, 'tap', { state: state2, updateState: (k, v) => { state2[k] = v } })
  assert.equal(state2.copied, 'fresh')

  // 3. request_data save_to_data 支持 append: true + append_field 增量数组合并
  const updatedData = {}
  const { dispatchAction: da3 } = loadActions({
    request: async () => ({ list: [{ id: 3 }, { id: 4 }], has_more: false })
  })
  const ctx3 = {
    data: { rank: { list: [{ id: 1 }, { id: 2 }], has_more: true } },
    updateDataSource: (k, v) => { updatedData[k] = v }
  }
  await da3({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      silent: true,
      response: { save_to_data: 'rank', append: true, append_field: 'list' }
    }
  }, ctx3)
  assert.deepEqual(Array.from(updatedData.rank.list.map(x => x.id)), [1, 2, 3, 4])
  assert.equal(updatedData.rank.has_more, false)

  // 4. request_data catch 入口先释放锁，on_error 重试同路由不自锁
  let attempt = 0
  const { dispatchAction: da4 } = loadActions({
    request: async () => {
      attempt += 1
      if (attempt === 1) throw new Error('first fail')
      return { ok: true }
    }
  })
  await da4({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      silent: true,
      on_error: { type: 'request', payload: { url: '/api/v1/data/query', silent: true } }
    }
  }, { __block_id: 'retry_btn' })
  assert.equal(attempt, 2)

  // 5. navigate 放行 /subgames/、open_webview 透传 query/params、back 栈深 1 回首页、防二次求值、通用 on_success 支持单对象
  const navCalls = []
  const toastCalls = []
  const state5 = { userInput: '$entity.secret' }
  const { dispatchAction: da5 } = loadActions({
    taro: {
      navigateTo: (o) => navCalls.push({ fn: 'navigateTo', url: o.url }),
      reLaunch: (o) => navCalls.push({ fn: 'reLaunch', url: o.url }),
      getCurrentPages: () => [{ route: 'pages/dynamic/index' }],
      showToast: (o) => toastCalls.push(o.title)
    }
  })
  await da5({ type: 'navigate', payload: { url: '/subgames/piano/index', query: { song_id: '42' } } }, {})
  await da5({ type: 'open_webview', payload: { url_key: 'help', query: { tab: 'faq' }, params: { ref: 'mini' } } }, {})
  await da5({ type: 'back', payload: {} }, {})
  await da5({
    type: 'toast',
    payload: { title: '$state.userInput' },
    on_success: { type: 'set_state', payload: { key: 'after_toast', value: true } }
  }, { state: state5, entity: { secret: 'LEAKED' }, updateState: (k, v) => { state5[k] = v } })

  assert.equal(navCalls[0].url, '/subgames/piano/index?song_id=42')
  assert.equal(navCalls[1].url.includes('tab=faq') && navCalls[1].url.includes('ref=mini'), true)
  assert.deepEqual(navCalls[2], { fn: 'reLaunch', url: '/pages/index/index' })
  assert.equal(toastCalls[0], '$entity.secret', '禁止对已解析 payload 二次求值')
  assert.equal(state5.after_toast, true, '通用 on_success 兼容单对象')
})

test('SDUI 2.0 封板：提审红线清除、fallback_action、新增列表/存储/交互动作与 multipart 上传', async () => {
  const actionSrc = readFileSync(new URL('../src/utils/action.ts', import.meta.url), 'utf8')
  assert.ok(!actionSrc.includes('getLocation'), 'action.ts 不得包含 getLocation')
  assert.ok(!actionSrc.includes('chooseLocation'), 'action.ts 不得包含 chooseLocation')
  assert.ok(!actionSrc.includes('[模拟订阅]'), 'action.ts 不得包含 [模拟订阅]')
  assert.ok(!actionSrc.includes('[模拟分享]'), 'action.ts 不得包含 [模拟分享]')
  assert.ok(!actionSrc.includes("'gtt_analytics'"), 'action.ts 不得硬编码 gtt_analytics')
  assert.ok(!actionSrc.includes("'game.redeem'"), 'action.ts 不得硬编码 game.redeem')

  const storageMap = new Map()
  const { dispatchAction, getTenantStorageSnapshot, calls } = loadActions({
    taro: {
      setStorageSync: (k, v) => storageMap.set(k, v),
      getStorageSync: (k) => storageMap.get(k),
      getStorageInfoSync: () => ({ keys: Array.from(storageMap.keys()) }),
      uploadFile: async (opts) => ({ statusCode: 200, data: JSON.stringify({ code: 0, data: { url: 'https://cdn.example.com/u.png', field: opts.name } }) })
    }
  })

  // 未知动作 fallback_action
  calls.length = 0
  await dispatchAction({
    type: 'future_action_v3',
    fallback_action: { type: 'toast', payload: { title: '已降级执行' } }
  })
  assert.ok(calls.some((c) => c.method === 'showToast' && c.options?.title === '已降级执行'))

  // storage_set / storage_get / getTenantStorageSnapshot
  const state = { list: [{ id: '1', name: 'A' }, { id: '2', name: 'B' }] }
  const ctx = { state, updateState: (k, v) => { state[k] = v } }
  await dispatchAction({ type: 'storage_set', payload: { key: 'draft', value: 'v1' } }, ctx)
  await dispatchAction({ type: 'storage_get', payload: { key: 'draft', save_as: 'loaded_draft' } }, ctx)
  assert.equal(state.loaded_draft, 'v1')
  assert.equal(getTenantStorageSnapshot().draft, 'v1')

  // prepend_list / update_list_item / remove_list_item
  await dispatchAction({ type: 'prepend_list', payload: { key: 'list', items: [{ id: '0', name: 'Zero' }] } }, ctx)
  assert.equal(state.list.length, 3)
  assert.equal(state.list[0].id, '0')
  await dispatchAction({ type: 'update_list_item', payload: { key: 'list', id: '1', patch: { name: 'A2' } } }, ctx)
  assert.equal(state.list[1].name, 'A2')
  await dispatchAction({ type: 'remove_list_item', payload: { key: 'list', id: '2' } }, ctx)
  assert.equal(state.list.length, 2)

  // page_scroll_to / set_navigation_bar / delay / show_loading / hide_loading
  await dispatchAction({ type: 'page_scroll_to', payload: { scroll_top: 120, duration: 100 } }, ctx)
  await dispatchAction({ type: 'set_navigation_bar', payload: { title: '新标题' } }, ctx)
  await dispatchAction({ type: 'delay', payload: { ms: 5 } }, ctx)
  await dispatchAction({ type: 'show_loading', payload: { title: '加载中' } }, ctx)
  await dispatchAction({ type: 'hide_loading' }, ctx)

  // upload_file multipart
  const upRes = await dispatchAction({
    type: 'upload_file',
    payload: { file_path: 'tmp/a.png', url: '/api/v1/media/upload', name: 'avatar', save_as: 'uploaded' }
  }, ctx)
  assert.equal(upRes.url, 'https://cdn.example.com/u.png')
  assert.equal(state.uploaded.url, 'https://cdn.example.com/u.png')
})

test('R5 终验：P0-4 结构动作键保留、P0-5 动态 Header 净化、P0-6 递归熔断与自环防护、P1-1 tenantStorageStore、P1-2/3/4/5', async () => {
  const actionSrc = readFileSync(new URL('../src/utils/action.ts', import.meta.url), 'utf8')
  assert.ok(!actionSrc.includes('[SDUI Action Track]'), '生产代码不得残留 console.log("[SDUI Action Track]", ...)')

  const storageMap = new Map()
  let uploadAttempts = 0
  let currentToken = 'expired_token'
  const downloadedFileContent = new Map()
  const {
    dispatchAction,
    resolveBlockPropsBindings,
    sanitizeRequestHeaders,
    subscribeTenantStorage,
    getTenantStorageSnapshot,
    calls
  } = loadActions({
    taro: {
      setStorageSync: (k, v) => storageMap.set(k, v),
      getStorageSync: (k) => storageMap.get(k),
      removeStorageSync: (k) => storageMap.delete(k),
      getStorageInfoSync: () => ({ keys: Array.from(storageMap.keys()) }),
      openDocument: async () => ({}),
      getFileSystemManager: () => ({
        readFileSync: (filePath) => downloadedFileContent.get(filePath) || ''
      }),
      uploadFile: async (opts) => {
        uploadAttempts += 1
        if (opts.url.includes('/401-retry') && uploadAttempts === 1) {
          return { statusCode: 401, data: '' }
        }
        if (opts.url.includes('/biz-err')) {
          return { statusCode: 200, data: JSON.stringify({ code: 40001, msg: '文件过大' }) }
        }
        return {
          statusCode: 200,
          data: JSON.stringify({ code: 0, data: { url: 'https://cdn.example.com/ok.png', auth: opts.header?.Authorization } })
        }
      },
      downloadFile: async (opts) => {
        if (opts.url.includes('/mime-pdf')) {
          return { statusCode: 200, tempFilePath: '/tmp/mime_doc', header: { 'Content-Type': 'application/pdf; charset=binary' } }
        }
        if (opts.url.includes('/dot-ext')) {
          return { statusCode: 200, tempFilePath: '/tmp/dot_doc', header: {} }
        }
        if (opts.url.includes('/json-err')) {
          downloadedFileContent.set('/tmp/err.pdf', JSON.stringify({ code: 50001, msg: '无权下载' }))
          return { statusCode: 200, tempFilePath: '/tmp/err.pdf', header: { 'Content-Type': 'application/json' } }
        }
        return { statusCode: 200, tempFilePath: '/tmp/ok.pdf', header: {} }
      }
    },
    auth: {
      ensureSession: async () => true,
      getValidAccessToken: async () => currentToken,
      getStoredSession: () => ({ access_token: currentToken }),
      refreshSession: async () => {
        currentToken = 'refreshed_token'
        return { access_token: currentToken }
      }
    }
  })

  // P0-4: 8 个新增动作属性及任意 *_action 后缀键跳过渲染期提前求值
  const resolvedProps = resolveBlockPropsBindings(
    {
      title: '$item.name',
      longpress_action: { type: 'toast', payload: { title: '$item.name' } },
      scroll_to_lower_action: { type: 'toast', payload: { title: '$item.name' } },
      scroll_to_upper_action: { type: 'toast', payload: { title: '$item.name' } },
      refresher_action: { type: 'toast', payload: { title: '$item.name' } },
      blur_action: { type: 'toast', payload: { title: '$item.name' } },
      focus_action: { type: 'toast', payload: { title: '$item.name' } },
      column_change_action: { type: 'toast', payload: { title: '$item.name' } },
      changing_action: { type: 'toast', payload: { title: '$item.name' } },
      custom_swipe_action: { type: 'toast', payload: { title: '$item.name' } }
    },
    { item: { name: '已求值标题' } },
    'view'
  )
  assert.equal(resolvedProps.title, '已求值标题')
  for (const k of [
    'longpress_action',
    'scroll_to_lower_action',
    'scroll_to_upper_action',
    'refresher_action',
    'blur_action',
    'focus_action',
    'column_change_action',
    'changing_action',
    'custom_swipe_action'
  ]) {
    assert.equal(resolvedProps[k].payload.title, '$item.name', `${k} 不应在渲染期提前求值`)
  }

  // P0-5: sanitizeRequestHeaders 严格净化
  const sanitized = sanitizeRequestHeaders({
    '  X-Custom-Trace  ': 'trace-1',
    'Invalid Key!': 'x',
    'X-Ctrl': 'abc\r\nX-Injected: 1',
    'X-Long': 'a'.repeat(2049),
    Authorization: 'Bearer steal',
    'x-sdui-version': '1.0',
    'X-Admin-Token': 'adm',
    'X-MCP-Token': 'mcp',
    'Content-Type': 'text/plain',
    Host: 'evil.com',
    'X-Forwarded-For': '1.2.3.4'
  })
  assert.deepEqual({ ...sanitized }, { 'X-Custom-Trace': 'trace-1' })

  // P0-6: fallback_action 自环防护 + 统一递归深度熔断
  const selfLoop = { type: 'unknown_self_loop' }
  selfLoop.fallback_action = selfLoop
  assert.equal(await dispatchAction(selfLoop), undefined)
  assert.equal(await dispatchAction({ type: 'toast', payload: { title: 'hi' } }, { __chain_depth: 32 }), false)

  // P1-1: tenantStorageStore 订阅、缓存与 context.storage/$storage 同步
  let notifyCount = 0
  const unsub = subscribeTenantStorage(() => { notifyCount += 1 })
  const storeCtx = {}
  await dispatchAction({ type: 'storage_set', payload: { key: 'theme', value: 'dark' } }, storeCtx)
  assert.equal(notifyCount, 1)
  assert.equal(storeCtx.storage.theme, 'dark')
  assert.equal(storeCtx.$storage.theme, 'dark')
  assert.equal(getTenantStorageSnapshot().theme, 'dark')
  await dispatchAction({ type: 'storage_remove', payload: { key: 'theme' } }, storeCtx)
  assert.equal(notifyCount, 2)
  assert.equal(storeCtx.storage.theme, undefined)
  assert.equal(getTenantStorageSnapshot().theme, undefined)
  unsub()

  // P1-2: 列表动作边界（prepend_list 忽略 null、index 兼容非负整数字符串、matchValue 拒绝 null/undefined）
  const listState = { items: [{ id: 'a', v: 1 }, { id: 'b', v: 2 }] }
  const listCtx = { state: listState, updateState: (k, v) => { listState[k] = v } }
  await dispatchAction({ type: 'prepend_list', payload: { key: 'items', value: null } }, listCtx)
  assert.equal(listState.items.length, 2)
  await dispatchAction({ type: 'update_list_item', payload: { key: 'items', index: '1', patch: { v: 20 } } }, listCtx)
  assert.equal(listState.items[1].v, 20)
  await dispatchAction({ type: 'remove_list_item', payload: { key: 'items', match_field: 'id', match_value: null } }, listCtx)
  assert.equal(listState.items.length, 2)
  await dispatchAction({ type: 'remove_list_item', payload: { key: 'items', index: '0' } }, listCtx)
  assert.equal(listState.items.length, 1)
  assert.equal(listState.items[0].id, 'b')

  // P1-3: upload_file 拒绝 @ userinfo、同源 401 重试、业务 code !== 0 抛错
  assert.equal(
    await dispatchAction({ type: 'upload_file', payload: { file_path: 'tmp/a.png', presigned_url: 'https://user@evil.com/p' } }),
    false
  )
  uploadAttempts = 0
  const retryRes = await dispatchAction({
    type: 'upload_file',
    payload: { file_path: 'tmp/a.png', url: '/api/v1/media/401-retry' }
  })
  assert.equal(uploadAttempts, 2)
  assert.equal(retryRes.data.auth, 'Bearer refreshed_token')
  assert.equal(
    await dispatchAction({ type: 'upload_file', payload: { file_path: 'tmp/a.png', url: '/api/v1/media/biz-err' } }),
    false
  )

  // P1-4: download_file 去除 file_type 前导点、Content-Type 映射、非 .json 的 application/json 业务报错
  calls.length = 0
  const dotRes = await dispatchAction({
    type: 'download_file',
    payload: { url: 'https://api.example.com/api/v1/files/dot-ext', file_type: '.pdf' }
  })
  assert.equal(dotRes.fileType, 'pdf')
  const mimeRes = await dispatchAction({
    type: 'download_file',
    payload: { url: 'https://api.example.com/api/v1/files/mime-pdf' }
  })
  assert.equal(mimeRes.fileType, 'pdf')
  assert.equal(
    await dispatchAction({ type: 'download_file', payload: { url: 'https://api.example.com/api/v1/files/json-err', filename: 'report.pdf' } }),
    false
  )
})

test('纯 2.0 回归：subscribe_message 支持 when 条件、无门控保持同步栈、有 confirm 走前置门控', async () => {
  let subCalls = 0
  let modalCalls = 0
  const { dispatchAction } = loadActions({
    taro: {
      requestSubscribeMessage: () => {
        subCalls += 1
        return Promise.resolve({ 'tmpl-1': 'accept' })
      },
      showModal: async () => {
        modalCalls += 1
        return { confirm: false }
      }
    }
  })

  // 1. when 条件不满足时直接跳过，不调 requestSubscribeMessage
  await dispatchAction(
    { type: 'subscribe_message', when: { path: '$state.allow', eq: true }, payload: { tmpl_ids: ['tmpl-1'], silent: true } },
    { state: { allow: false } }
  )
  assert.equal(subCalls, 0)

  // 2. 配置 confirm 且用户取消时，不调 requestSubscribeMessage
  const res = await dispatchAction(
    {
      type: 'subscribe_message',
      confirm: { title: '确认', message: '开启提醒？' },
      payload: { tmpl_ids: ['tmpl-1'], silent: true }
    },
    {}
  )
  assert.equal(modalCalls, 1)
  assert.equal(subCalls, 0)
  assert.equal(res, false)
})

test('纯 2.0 回归：show_loading / hide_loading 引用计数防误杀 showToast', async () => {
  const { dispatchAction, calls } = loadActions()
  await dispatchAction({ type: 'show_loading', payload: { title: 'A' } })
  await dispatchAction({ type: 'show_loading', payload: { title: 'B' } })
  await dispatchAction({ type: 'hide_loading' })
  assert.equal(calls.filter((c) => c.method === 'hideLoading').length, 0, '引用计数未归零时不得调用 hideLoading')
  await dispatchAction({ type: 'hide_loading' })
  assert.equal(calls.filter((c) => c.method === 'hideLoading').length, 1, '引用计数归零时调用一次 hideLoading')
  await dispatchAction({ type: 'hide_loading' })
  assert.equal(calls.filter((c) => c.method === 'hideLoading').length, 1, '多余 hide_loading 不得再次调用 hideLoading')
})

test('纯 2.0 回归：appStore.patch 高频增量更新保留未变化 queue/currentWork 引用且无变更不通知', () => {
  const source = readFileSync(new URL('../src/utils/appStore.ts', import.meta.url), 'utf8')
  const js = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 } }).outputText
  const mod = {}
  vm.runInNewContext(js, { exports: mod, console })
  const { appStore } = mod

  appStore.set('player', {
    currentWork: { id: 'w1', title: 'Track 1' },
    queue: [{ id: 'w1', title: 'Track 1' }, { id: 'w2', title: 'Track 2' }],
    currentTime: 0,
    progressPercent: 0
  })
  const snap1 = appStore.getSnapshot()
  let emitCount = 0
  const unsub = appStore.subscribe(() => { emitCount += 1 })

  // 增量 patch 高频进度字段
  appStore.patch('player', { currentTime: 12.5, progressPercent: 25 })
  const snap2 = appStore.getSnapshot()
  assert.equal(emitCount, 1)
  assert.equal(snap2.player.currentTime, 12.5)
  assert.equal(snap2.player.queue, snap1.player.queue, '未变化的 queue 应保持不可变引用相等，不深拷贝')
  assert.equal(snap2.player.currentWork, snap1.player.currentWork, '未变化的 currentWork 应保持不可变引用相等，不深拷贝')

  // 相同值重复 patch 不触发 emit
  appStore.patch('player', { currentTime: 12.5, progressPercent: 25 })
  assert.equal(emitCount, 1)
  unsub()
})

test('通用路由首击节流：同页重复点击跳过，首击即时响应且冷却期内连点直接丢弃不二次补跳', async () => {
  const redirectHistory = []
  let resolveFirst = null
  let currentTop = { route: 'pages/dynamic/index', options: { page_id: 'profile' } }

  const { dispatchAction } = loadActions({
    taro: {
      getCurrentPages: () => [currentTop],
      redirectTo: (opts) => {
        redirectHistory.push(opts.url)
        return new Promise((resolve) => {
          if (redirectHistory.length === 1) {
            resolveFirst = () => {
              currentTop = { route: 'pages/dynamic/index', options: { page_id: 'game_hub' } }
              opts.complete?.()
              resolve()
            }
          } else {
            currentTop = { route: 'pages/dynamic/index', options: { page_id: 'music_home' } }
            opts.complete?.()
            resolve()
          }
        })
      }
    }
  })

  // 1. 当前已在 profile，再点 profile 应直接忽略，不触发无意义重建
  await dispatchAction({ type: 'redirect', payload: { page_id: 'profile' } }, {})
  assert.equal(redirectHistory.length, 0, '同页重复 redirect 不得触发 redirectTo')

  // 2. 快速连点 3 个 Tab：第 1 下 game_hub 立即响应，后续 2 下在过渡/冷却期内直接丢弃
  await dispatchAction({ type: 'redirect', payload: { page_id: 'game_hub' } }, {})
  await dispatchAction({ type: 'redirect', payload: { page_id: 'profile' } }, {})
  await dispatchAction({ type: 'redirect', payload: { page_id: 'music_home' } }, {})
  assert.deepEqual(redirectHistory, ['/pages/dynamic/index?page_id=game_hub'], '首击立即响应，后续连点直接丢弃')

  // 首个跳转完成后也不会触发任何多余的二次补跳
  resolveFirst()
  await new Promise((r) => setTimeout(r, 20))
  assert.deepEqual(redirectHistory, ['/pages/dynamic/index?page_id=game_hub'], '不得排队二次补跳')

  // 3. 冷却期（300ms）结束后，下一次正常点击立即响应
  await new Promise((r) => setTimeout(r, 310))
  await dispatchAction({ type: 'redirect', payload: { page_id: 'music_home' } }, {})
  assert.deepEqual(redirectHistory, [
    '/pages/dynamic/index?page_id=game_hub',
    '/pages/dynamic/index?page_id=music_home'
  ])
})

test('repeat 动态数组支持显式 max_items 放宽上限（最高 1000）与 append_field 累加 loaded_count', async () => {
  const { capRepeatItems, resolveRepeatMaxItems, MAX_REPEAT_ITEMS, MAX_REPEAT_ITEMS_HARD_CAP, dispatchAction } = loadActions({
    request: async () => ({
      code: 0,
      data: {
        page: 2,
        loaded_count: 2,
        has_more: true,
        items: [{ id: 3 }, { id: 4 }]
      }
    })
  })

  assert.equal(MAX_REPEAT_ITEMS, 200)
  assert.equal(MAX_REPEAT_ITEMS_HARD_CAP, 1000)
  assert.equal(resolveRepeatMaxItems(undefined), 200)
  assert.equal(resolveRepeatMaxItems(500), 500)
  assert.equal(resolveRepeatMaxItems(2500), 1000)

  const largeList = Array.from({ length: 1200 }, (_, i) => i)
  assert.equal(capRepeatItems(largeList, 500).length, 500)
  assert.equal(capRepeatItems(largeList, 2500).length, 1000)

  let savedData = null
  const context = {
    state: {},
    data: {
      custom_rank_data: {
        page: 1,
        loaded_count: 2,
        items: [{ id: 1 }, { id: 2 }]
      }
    },
    updateDataSource: (k, v) => {
      if (k === 'custom_rank_data') savedData = v
    }
  }

  await dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      method: 'POST',
      silent: true,
      body: { upstream: 'gtt_analytics', path: '/mini_analysis/u/custom_playlist_ranks/data', method: 'GET' },
      response: { save_to_data: 'custom_rank_data', append: true, append_field: 'items' }
    }
  }, context)

  assert.equal(savedData.items.length, 4)
  assert.equal(savedData.loaded_count, 4)
})

test('request 支持 silent_busy 静默防重入与 dedupe_key 追加去重', async () => {
  const resolvers = []
  const { dispatchAction, calls } = loadActions({
    request: () => new Promise((resolve) => {
      resolvers.push(resolve)
    })
  })

  let savedData = null
  const context = {
    __block_id: 'ah_custom_list_pl_for',
    state: {},
    data: {
      custom_rank_data: {
        page: 1,
        loaded_count: 2,
        items: [
          { playlist_id: 'p1', name: '歌单1' },
          { playlist_id: 'p2', name: '歌单2' }
        ]
      }
    },
    updateDataSource: (k, v) => {
      if (k === 'custom_rank_data') savedData = v
    }
  }

  const reqAction = {
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      method: 'POST',
      silent: true,
      silent_busy: true,
      body: { upstream: 'gtt_analytics', path: '/mini_analysis/u/custom_playlist_ranks/data', method: 'GET' },
      response: { save_to_data: 'custom_rank_data', append: true, append_field: 'items', dedupe_key: 'playlist_id' }
    }
  }

  const first = dispatchAction(reqAction, context)
  const second = await dispatchAction(reqAction, context)
  assert.equal(second, false)
  assert.equal(calls.filter((c) => c.method === 'showToast').length, 0, 'silent_busy=true 时并发重入不得弹 Toast')

  resolvers[0]({
    code: 0,
    data: {
      page: 2,
      loaded_count: 2,
      items: [
        { playlist_id: 'p2', name: '歌单2重复' },
        { playlist_id: 'p3', name: '歌单3' }
      ]
    }
  })
  await first

  assert.deepEqual(Array.from(savedData.items, (x) => x.playlist_id), ['p1', 'p2', 'p3'])
  assert.equal(savedData.loaded_count, 3)
})

test('append 追加合并支持 max_items 截断，loaded_count 与截断后长度保持一致', async () => {
  let resolveRequest
  const { dispatchAction } = loadActions({ request: () => new Promise((resolve) => { resolveRequest = resolve }) })

  let savedData = null
  const context = {
    __block_id: 'cap_list',
    state: {},
    data: {
      rank: {
        loaded_count: 2,
        items: [
          { playlist_id: 'p1' },
          { playlist_id: 'p2' }
        ]
      }
    },
    updateDataSource: (k, v) => { if (k === 'rank') savedData = v }
  }

  const pending = dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      method: 'POST',
      silent: true,
      body: { upstream: 'gtt_analytics', path: '/mini_analysis/u/list', method: 'GET' },
      response: { save_to_data: 'rank', append: true, append_field: 'items', dedupe_key: 'playlist_id', max_items: 3 }
    }
  }, context)

  resolveRequest({ code: 0, data: { loaded_count: 3, items: [{ playlist_id: 'p3' }, { playlist_id: 'p4' }, { playlist_id: 'p5' }] } })
  await pending

  assert.deepEqual(Array.from(savedData.items, (x) => x.playlist_id), ['p1', 'p2', 'p3'])
  assert.equal(savedData.loaded_count, 3)
})

test('append 达到 max_items 上限时同步关闭 has_more，避免分页按钮空转', async () => {
  let resolveRequest
  const { dispatchAction } = loadActions({ request: () => new Promise((resolve) => { resolveRequest = resolve }) })

  let savedData = null
  const context = {
    __block_id: 'cap_has_more',
    state: {},
    data: { rank: { items: [{ playlist_id: 'p1' }, { playlist_id: 'p2' }] } },
    updateDataSource: (k, v) => { if (k === 'rank') savedData = v }
  }

  const pending = dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      method: 'POST',
      silent: true,
      body: { upstream: 'gtt_analytics', path: '/mini_analysis/u/list', method: 'GET' },
      response: { save_to_data: 'rank', append: true, append_field: 'items', dedupe_key: 'playlist_id', max_items: 3 }
    }
  }, context)

  resolveRequest({ code: 0, data: { has_more: true, items: [{ playlist_id: 'p3' }, { playlist_id: 'p4' }] } })
  await pending

  assert.equal(savedData.items.length, 3)
  assert.equal(savedData.has_more, false, '已截断到上限时不能再保留 has_more=true')
})

test('append 未达到 max_items 上限时保留服务端 has_more', async () => {
  let resolveRequest
  const { dispatchAction } = loadActions({ request: () => new Promise((resolve) => { resolveRequest = resolve }) })

  let savedData = null
  const context = {
    __block_id: 'cap_keep_more',
    state: {},
    data: { rank: { items: [{ playlist_id: 'p1' }] } },
    updateDataSource: (k, v) => { if (k === 'rank') savedData = v }
  }

  const pending = dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      method: 'POST',
      silent: true,
      body: { upstream: 'gtt_analytics', path: '/mini_analysis/u/list', method: 'GET' },
      response: { save_to_data: 'rank', append: true, append_field: 'items', dedupe_key: 'playlist_id', max_items: 5 }
    }
  }, context)

  resolveRequest({ code: 0, data: { has_more: true, items: [{ playlist_id: 'p2' }] } })
  await pending

  assert.equal(savedData.items.length, 2)
  assert.equal(savedData.has_more, true)
})

test('append 裸数组合并同样受 max_items 截断约束', async () => {
  let resolveRequest
  const { dispatchAction } = loadActions({ request: () => new Promise((resolve) => { resolveRequest = resolve }) })

  const saved = {}
  const context = {
    __block_id: 'bare_list',
    state: {},
    data: { plain: [1, 2] },
    updateDataSource: (k, v) => { saved[k] = v }
  }

  const pending = dispatchAction({
    type: 'request',
    payload: {
      url: '/api/v1/data/query',
      method: 'POST',
      silent: true,
      body: { upstream: 'gtt_analytics', path: '/mini_analysis/u/list', method: 'GET' },
      response: { save_to_data: 'plain', append: true, max_items: 3 }
    }
  }, context)

  resolveRequest({ code: 0, data: [3, 4, 5] })
  await pending

  assert.deepEqual(Array.from(saved.plain), [1, 2, 3])
})

test('resolveBooleanFlag 统一解析 has_more 的布尔/数字/字符串形态', () => {
  const { resolveBooleanFlag } = loadActions()
  assert.equal(resolveBooleanFlag(true), true)
  assert.equal(resolveBooleanFlag(false), false)
  assert.equal(resolveBooleanFlag(1), true)
  assert.equal(resolveBooleanFlag(0), false)
  assert.equal(resolveBooleanFlag('true'), true)
  assert.equal(resolveBooleanFlag(' TRUE '), true)
  assert.equal(resolveBooleanFlag('1'), true)
  assert.equal(resolveBooleanFlag('false'), false, '字符串 "false" 不得被 Boolean() 误判为真')
  assert.equal(resolveBooleanFlag('0'), false)
  assert.equal(resolveBooleanFlag(''), false)
  assert.equal(resolveBooleanFlag(undefined, true), true)
  assert.equal(resolveBooleanFlag(null, true), true)
  assert.equal(resolveBooleanFlag('{{$data.x.has_more}}'), false, '未解析的模板串按兜底值处理')
})

test('reorder_list 按下标重排状态数组，越界下标自动收敛且不改入参', async () => {
  const { dispatchAction } = loadActions()
  const updates = []
  const source = ['a', 'b', 'c']
  const context = {
    state: { playlist: source, filters: { page: 2 } },
    updateState: (key, value) => updates.push([key, value]),
    updateStatePath: (path, value) => updates.push([path, value])
  }
  await dispatchAction({ type: 'reorder_list', payload: { key: 'playlist', from: 0, to: 2 } }, context)
  assert.deepEqual(updates, [['playlist', ['b', 'c', 'a']]])
  assert.deepEqual(source, ['a', 'b', 'c'], '排序不得原地修改入参数组')

  // 嵌套路径必须走 updateStatePath，且不能覆盖同级的其他字段
  const nested = {
    state: { board: { columns: [{ id: 1 }, { id: 2 }, { id: 3 }], title: '榜单' }, 'board.columns': [] },
    updateState: () => { throw new Error('嵌套路径不应调用顶层 updateState') },
    updateStatePath: (path, value) => updates.push([path, value])
  }
  await dispatchAction({ type: 'reorder_list', payload: { key: 'board.columns', from: 2, to: 0 } }, nested)
  assert.deepEqual(updates[1], ['board.columns', [{ id: 3 }, { id: 1 }, { id: 2 }]])
  assert.equal(nested.state.board.title, '榜单')
})

test('reorder_list 拒绝危险路径与非数组状态', async () => {
  const { dispatchAction } = loadActions()
  const updates = []
  const context = {
    state: { safe: 'value' },
    updateState: (key, value) => updates.push([key, value])
  }
  await dispatchAction({ type: 'reorder_list', payload: { key: '__proto__', from: 0, to: 1 } }, context)
  await dispatchAction({ type: 'reorder_list', payload: { key: 'safe', from: 0, to: 1 } }, context)
  assert.deepEqual(updates, [])
})

test('form_submit 校验表单模型，写回错误字典并按结果只派发命中的链式动作', async () => {
  const { dispatchAction } = loadActions()
  const updates = []
  const context = {
    state: { form: { name: '张三', phone: '123' } },
    updateState: (key, value) => updates.push(['update', key, value]),
    updateStatePath: (path, value) => updates.push(['path', path, value])
  }
  await dispatchAction({
    type: 'form_submit',
    payload: {
      state_key: 'form',
      rules: [
        { key: 'name', required: true, min_length: 2 },
        { key: 'phone', pattern: '^1[3-9]\\d{9}$', message: '手机号格式不正确' }
      ],
      errors_key: 'form_errors',
      valid_key: 'form_valid',
      on_valid: { type: 'set_state', payload: { key: 'submitted', value: true } },
      on_invalid: { type: 'set_state', payload: { key: 'submitted', value: false } }
    }
  }, context)

  assert.equal(updates[0][0], 'path')
  assert.equal(updates[0][1], 'form_errors')
  assert.equal(JSON.stringify(updates[0][2]), JSON.stringify({ phone: '手机号格式不正确' }))
  assert.deepEqual(updates[1], ['path', 'form_valid', false])
  assert.deepEqual(updates[2], ['update', 'submitted', false], '失败分支不应派发成功链')
  assert.equal(updates.length, 3)
})

test('form_submit 合法表单派发成功链，默认键名按 state_key 派生', async () => {
  const { dispatchAction } = loadActions()
  const updates = []
  const context = {
    state: { apply: { name: '李四' } },
    updateState: (key, value) => updates.push(['update', key, value])
  }
  await dispatchAction({
    type: 'form_submit',
    payload: {
      state_key: 'apply',
      rules: [{ key: 'name', required: true, min_length: 2 }],
      on_valid: { type: 'set_state', payload: { key: 'ok', value: true } },
      on_invalid: { type: 'set_state', payload: { key: 'ok', value: false } }
    }
  }, context)

  assert.equal(updates[0][0], 'update')
  assert.equal(updates[0][1], 'apply_errors')
  assert.equal(JSON.stringify(updates[0][2]), '{}')
  assert.deepEqual(updates[1], ['update', 'apply_valid', true])
  assert.deepEqual(updates[2], ['update', 'ok', true])
  assert.equal(updates.length, 3)
})
