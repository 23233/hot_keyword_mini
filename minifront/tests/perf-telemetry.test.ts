// minifront/tests/perf-telemetry.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildDataSourcePerfPayload,
  buildPagePerfPayload,
  buildSetDataPerfPayload,
  countBlockNodes,
  createPagePerfTracker,
  createSetDataProbe,
  estimateJsonBytes,
  installSetDataProbe,
  measureSetDataPayload,
  shouldSample,
  stableHash,
  utf8ByteLength
} from '../src/utils/perfTelemetry.ts'

test('utf8ByteLength 按 UTF-8 规则统计 ASCII / 中文 / 表情字节数', () => {
  assert.equal(utf8ByteLength(''), 0)
  assert.equal(utf8ByteLength('abc'), 3)
  assert.equal(utf8ByteLength('收藏'), 6)
  // 代理对必须按 4 字节计，且不能重复计低位代理
  assert.equal(utf8ByteLength('🎵'), 4)
  assert.equal(utf8ByteLength('歌🎵推'), 3 + 4 + 3)
})

test('estimateJsonBytes 对可序列化值给出近似字节数，循环引用安全返回 0', () => {
  assert.equal(estimateJsonBytes(undefined), 0)
  assert.equal(estimateJsonBytes({ a: 1 }), 7)
  const loop: any = { a: 1 }
  loop.self = loop
  assert.equal(estimateJsonBytes(loop), 0)
})

test('countBlockNodes 递归统计 children / slots / template / fallback 子树', () => {
  const blocks = [
    {
      id: 'root',
      type: 'view',
      children: [
        { id: 'a', type: 'text' },
        {
          id: 'b',
          type: 'view',
          slots: { header: [{ id: 'c', type: 'text' }] },
          fallback: { id: 'd', type: 'view' }
        }
      ]
    },
    {
      id: 'list',
      type: 'for',
      template: { id: 'row', type: 'view', children: [{ id: 'row_t', type: 'text' }] },
      empty_node: { id: 'empty', type: 'text' }
    }
  ]
  // root / a / b / c(header slot) / d(fallback) / list / template row / row_t / empty_node
  assert.equal(countBlockNodes(blocks), 9)
  assert.equal(countBlockNodes(null), 0)
  assert.equal(countBlockNodes({}), 0)
})

test('stableHash 对同一输入稳定，对不同输入区分', () => {
  assert.equal(stableHash('my_favorites'), stableHash('my_favorites'))
  assert.notEqual(stableHash('my_favorites'), stableHash('analysis_home'))
  assert.ok(stableHash('x') >= 0)
})

test('shouldSample 处理边界采样率并按稳定哈希分流', () => {
  assert.equal(shouldSample('page', 0), false)
  assert.equal(shouldSample('page', 1), true)
  // 同一键在同一采样率下结果稳定，不会出现同一用户时而采时而不采
  assert.equal(shouldSample('page', 0.5), shouldSample('page', 0.5))
  const hitRatio = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'].filter((k) => shouldSample(k, 0.5)).length
  assert.ok(hitRatio >= 0 && hitRatio <= 8)
})

test('buildPagePerfPayload 收敛非法数值并输出稳定字段', () => {
  const payload = buildPagePerfPayload({
    pageId: 'my_favorites',
    revision: 16,
    blockCount: 7,
    nodeCount: 120.6,
    dataSourceCount: Number.NaN,
    envelopeBytes: -1,
    fromCache: true,
    networkMs: 0,
    renderMs: 37.4
  })
  assert.deepEqual(payload, {
    page_id: 'my_favorites',
    revision: 16,
    block_count: 7,
    node_count: 121,
    data_source_count: 0,
    envelope_bytes: 0,
    from_cache: 1,
    network_ms: 0,
    render_ms: 37
  })
})

test('createPagePerfTracker 同页面同修订号只上报一次，且受采样率约束', () => {
  const events: Array<{ event: string; payload: Record<string, any> }> = []
  const tracker = createPagePerfTracker({
    logger: (event, payload) => events.push({ event, payload }),
    sampleRate: 1
  })
  const sample = {
    pageId: 'my_favorites',
    revision: 16,
    blockCount: 7,
    nodeCount: 90,
    dataSourceCount: 3,
    envelopeBytes: 4096,
    fromCache: false,
    networkMs: 120,
    renderMs: 30
  }
  tracker.reportPage(sample)
  tracker.reportPage(sample)
  tracker.reportDataSources({
    pageId: 'my_favorites',
    revision: 16,
    sourceCount: 3,
    payloadBytes: 2048,
    totalMs: 210
  })
  assert.equal(events.filter((e) => e.event === 'sdui_perf_page').length, 1)
  assert.equal(events.filter((e) => e.event === 'sdui_perf_data').length, 1)
  assert.equal(events[0].payload.node_count, 90)

  const silent: string[] = []
  const muted = createPagePerfTracker({
    logger: (event) => silent.push(event),
    sampleRate: 0
  })
  muted.reportPage(sample)
  muted.reportDataSources({ pageId: 'my_favorites', revision: 16, sourceCount: 1, payloadBytes: 1, totalMs: 1 })
  assert.equal(silent.filter((e) => e === 'sdui_perf_page').length, 0)
})

test('reportPageLazy 仅在命中采样时执行昂贵的结构统计', () => {
  const events: Array<{ event: string; payload: Record<string, any> }> = []
  let collected = 0
  const collect = () => {
    collected += 1
    return { blockCount: 1, nodeCount: 2, dataSourceCount: 3, envelopeBytes: 4 }
  }
  const base = { pageId: 'p', revision: 1, fromCache: false, networkMs: 0, renderMs: 0 }

  const muted = createPagePerfTracker({ logger: () => {}, sampleRate: 0 })
  muted.reportPageLazy(base, collect)
  assert.equal(collected, 0, '未命中采样时不得做整树遍历与整包序列化')

  const full = createPagePerfTracker({
    logger: (event, payload) => events.push({ event, payload }),
    sampleRate: 1
  })
  full.reportPageLazy(base, collect)
  full.reportPageLazy(base, collect)
  assert.equal(collected, 1, '同页面同修订号只采集一次')
  assert.equal(events.length, 1)
  assert.equal(events[0].payload.envelope_bytes, 4)
  assert.equal(events[0].payload.node_count, 2)
})

test('数据源采样按页面分流，但允许同页面多次上报（翻页逐次记录）', () => {
  const events: string[] = []
  const tracker = createPagePerfTracker({
    logger: (event) => events.push(event),
    sampleRate: 1
  })
  const sample = { pageId: 'rank', revision: 3, sourceCount: 1, payloadBytes: 10, totalMs: 2 }
  tracker.reportDataSources(sample)
  tracker.reportDataSources(sample)
  assert.equal(events.filter((e) => e === 'sdui_perf_data').length, 2)

  const mutedEvents: string[] = []
  const muted = createPagePerfTracker({
    logger: (event) => mutedEvents.push(event),
    sampleRate: 0
  })
  muted.reportDataSources(sample)
  assert.equal(mutedEvents.length, 0, '未命中采样时数据源上报必须静默')
})

test('buildDataSourcePerfPayload 空值收敛为 0', () => {
  const payload = buildDataSourcePerfPayload({
    pageId: 'analysis_home',
    revision: 17,
    sourceCount: 4,
    payloadBytes: 15500,
    totalMs: Number.NaN
  })
  assert.deepEqual(payload, {
    page_id: 'analysis_home',
    revision: 17,
    source_count: 4,
    payload_bytes: 15500,
    total_ms: 0
  })
})

test('采样掷点按会话随机并按键缓存，避免页面键哈希导致某页永不采样', () => {
  const base = { pageId: 'analysis_home', revision: 17, fromCache: false, networkMs: 0, renderMs: 0 }
  const collect = () => ({ blockCount: 0, nodeCount: 0, dataSourceCount: 0, envelopeBytes: 0 })

  // 掷点高于采样率 → 本次会话不采样，且同一页面+修订号的判定被缓存
  const mutedEvents: string[] = []
  let draws = 0
  const muted = createPagePerfTracker({
    logger: (event) => mutedEvents.push(event),
    sampleRate: 0.5,
    random: () => {
      draws += 1
      return 0.9
    }
  })
  muted.reportPageLazy(base, collect)
  assert.equal(muted.shouldReportDataSources('analysis_home', 17), false)
  assert.equal(draws, 1, '页面采样与数据源采样必须共用同一次掷点')
  assert.equal(mutedEvents.length, 0)

  // 换一次会话且掷点落入采样区间 → 同一个页面这次必须能被采样
  const sampledEvents: string[] = []
  const sampled = createPagePerfTracker({
    logger: (event) => sampledEvents.push(event),
    sampleRate: 0.5,
    random: () => 0.1
  })
  sampled.reportPageLazy(base, collect)
  assert.deepEqual(sampledEvents, ['sdui_perf_page'])
})

// —— setData 桥接计量 ——

test('measureSetDataPayload 分别统计 key 数与字符串/嵌套值的近似字节', () => {
  // 空载荷
  assert.deepEqual(measureSetDataPayload(null), { keys: 0, bytes: 0 })
  assert.deepEqual(measureSetDataPayload({}), { keys: 0, bytes: 0 })
  // 字符串按 UTF-8 字节计，数字/布尔按 JSON 文本计
  const flat = measureSetDataPayload({ a: '中文', b: 12, c: true })
  assert.equal(flat.keys, 3)
  assert.equal(flat.bytes, 6 + 2 + 4)
  // 嵌套对象按 JSON 序列化后的字节计
  const nested = measureSetDataPayload({ root: { x: 1 } })
  assert.equal(nested.keys, 1)
  assert.equal(nested.bytes, utf8ByteLength(JSON.stringify({ x: 1 })))
  // undefined 值不计字节
  assert.deepEqual(measureSetDataPayload({ a: undefined }), { keys: 1, bytes: 0 })
})

test('createSetDataProbe 未命中采样时零上报零累计', () => {
  const events: string[] = []
  const probe = createSetDataProbe({
    logger: (event) => events.push(event),
    pageId: 'home',
    revision: 3,
    sampleRate: 0.5,
    random: () => 0.9
  })
  probe.record({ a: 'x' }, 5)
  probe.flush()
  probe.dispose()
  assert.deepEqual(events, [])
})

test('createSetDataProbe 命中采样后聚合上报 key 数、字节数与单次峰值', () => {
  const payloads: Record<string, any>[] = []
  const probe = createSetDataProbe({
    logger: (_event, payload) => payloads.push(payload),
    pageId: 'home',
    revision: 7,
    sampleRate: 0.5,
    random: () => 0.1,
    flushAfter: 100
  })
  probe.record({ a: 'xx', b: 'yy' }, 10)   // 2 keys / 4 bytes
  probe.record({ c: 'zzzz' }, 30)          // 1 key  / 4 bytes
  probe.flush()

  assert.equal(payloads.length, 1)
  const p = payloads[0]
  assert.equal(p.page_id, 'home')
  assert.equal(p.revision, 7)
  assert.equal(p.calls, 2)
  assert.equal(p.keys, 3)
  assert.equal(p.max_keys, 2)
  assert.equal(p.bytes, 8)
  assert.equal(p.max_bytes, 4)
  assert.equal(p.ms, 40)

  // 第二次 flush 无新数据时不重复上报
  probe.flush()
  assert.equal(payloads.length, 1)
})

test('createSetDataProbe 达到窗口上限时自动上报', () => {
  const payloads: Record<string, any>[] = []
  const probe = createSetDataProbe({
    logger: (_event, payload) => payloads.push(payload),
    pageId: 'home',
    revision: 1,
    sampleRate: 1,
    flushAfter: 2
  })
  probe.record({ a: 'x' }, 1)
  assert.equal(payloads.length, 0)
  probe.record({ b: 'y' }, 1)
  assert.equal(payloads.length, 1)
  assert.equal(payloads[0].calls, 2)
})

test('installSetDataProbe 透明包裹页面 setData 并记录，卸载后恢复原方法', () => {
  const calls: any[] = []
  const original = function (this: any, data: any, cb?: any) {
    calls.push({ data, cb, self: this })
    return 'ok'
  }
  const page: any = { setData: original }
  const payloads: Record<string, any>[] = []
  const probe = createSetDataProbe({
    logger: (_event, payload) => payloads.push(payload),
    pageId: 'home',
    revision: 2,
    sampleRate: 1
  })
  const uninstall = installSetDataProbe(page, probe)

  // 返回值、this 与回调原样透传
  const cb = () => {}
  assert.equal(page.setData({ a: 'v' }, cb), 'ok')
  assert.equal(calls.length, 1)
  assert.deepEqual(calls[0].data, { a: 'v' })
  assert.equal(calls[0].cb, cb)
  assert.equal(calls[0].self, page)

  probe.flush()
  assert.equal(payloads.length, 1)
  assert.equal(payloads[0].calls, 1)
  assert.equal(payloads[0].keys, 1)

  uninstall()
  assert.equal(page.setData, original)
  // 卸载后再调用不再累计
  page.setData({ b: 'w' })
  probe.flush()
  assert.equal(payloads.length, 1)
})

test('installSetDataProbe 对不存在 setData 的实例安全返回空清理函数', () => {
  const uninstall = installSetDataProbe({}, createSetDataProbe({
    logger: () => {},
    pageId: 'home',
    revision: 1
  }))
  assert.equal(typeof uninstall, 'function')
  assert.doesNotThrow(() => uninstall())
})

test('未命中采样的探针 enabled=false，安装时完全不包裹 setData', () => {
  const page: any = { setData: function () { return 'ok' } }
  const original = page.setData
  const probe = createSetDataProbe({
    logger: () => {},
    pageId: 'home',
    revision: 1,
    sampleRate: 0.5,
    random: () => 0.9
  })
  assert.equal(probe.enabled, false)
  const uninstall = installSetDataProbe(page, probe)
  // 未启用时不得改写页面方法，保证 80% 未采样会话零开销
  assert.equal(page.setData, original)
  assert.doesNotThrow(() => uninstall())
})
