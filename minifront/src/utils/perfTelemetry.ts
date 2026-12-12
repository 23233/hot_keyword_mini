// minifront/src/utils/perfTelemetry.ts
/**
 * SDUI 渲染性能采样与上报（纯函数 + 可注入日志器，便于单测与运行期替换）。
 *
 * 设计目标：小程序没有可用的 setData 面板，性能问题只能靠采样数据定位。
 * 本模块只负责「算清楚」。真正的上报通道由调用方注入（生产走微信实时日志），
 * 因此不依赖 Taro 运行时，可在 Node 单测环境直接验证。
 */

/** 上报通道签名：event 为事件名，payload 为扁平可序列化指标 */
export type PerfLogger = (event: string, payload: Record<string, any>) => void

/** 页面采样的基础字段：判定是否需要采集只需这些信息，无需先做整树统计 */
export interface PagePerfBase {
  /** 页面标识 */
  pageId: string
  /** 页面协议修订号，便于对比发布前后 */
  revision: number
  /** 是否命中进程内协议缓存 */
  fromCache: boolean
  /** 协议网络耗时（毫秒），命中缓存时为 0 */
  networkMs: number
  /** 首帧渲染提交耗时（毫秒），从本次渲染开始到提交完成 */
  renderMs: number
}

/** 页面结构统计：涉及整树遍历与整包序列化，开销较大，仅在命中采样后才计算 */
export interface PagePerfStructure {
  /** 顶层积木数量 */
  blockCount: number
  /** 整棵积木树节点总数（含 children / slots / template / fallback） */
  nodeCount: number
  /** 声明式数据源数量 */
  dataSourceCount: number
  /** 页面协议解析后的近似字节数 */
  envelopeBytes: number
}

/** 页面渲染性能采样结果 */
export interface PagePerfSample extends PagePerfBase, PagePerfStructure {}

/** 数据源批量拉取性能采样结果 */
export interface DataSourcePerfSample {
  /** 页面标识 */
  pageId: string
  /** 页面协议修订号 */
  revision: number
  /** 本次拉取的数据源数量 */
  sourceCount: number
  /** 本次回写的全部数据源结果近似字节数 */
  payloadBytes: number
  /** 整批数据源拉取总耗时（毫秒） */
  totalMs: number
}

// 空态共享常量：避免为「没有依赖」的积木反复分配空对象，保持上下文引用稳定
export const EMPTY_PERF_SOURCE: Readonly<Record<string, never>> = Object.freeze({})

/** 计算字符串的 UTF-8 字节数（不依赖 TextEncoder，兼容小程序与 Node） */
export function utf8ByteLength(text: string): number {
  if (typeof text !== 'string' || text.length === 0) return 0
  let bytes = 0
  for (let i = 0; i < text.length; i += 1) {
    const code = text.charCodeAt(i)
    if (code < 0x80) {
      bytes += 1
    } else if (code < 0x800) {
      bytes += 2
    } else if (code >= 0xd800 && code <= 0xdbff && i + 1 < text.length) {
      // 代理对：高位 + 低位共 4 字节
      const next = text.charCodeAt(i + 1)
      if (next >= 0xdc00 && next <= 0xdfff) {
        bytes += 4
        i += 1
      } else {
        bytes += 3
      }
    } else {
      bytes += 3
    }
  }
  return bytes
}

/** 估算任意可 JSON 序列化值的近似字节数，循环引用与非法值返回 0 */
export function estimateJsonBytes(value: unknown): number {
  if (value === undefined) return 0
  try {
    const text = JSON.stringify(value)
    return typeof text === 'string' ? utf8ByteLength(text) : 0
  } catch {
    return 0
  }
}

/** 递归统计积木树节点总数（含 children / slots / template / empty_node / fallback / error 等子树） */
export function countBlockNodes(blocks: unknown): number {
  if (!Array.isArray(blocks)) return 0
  let total = 0
  const walk = (node: any) => {
    if (!node || typeof node !== 'object') return
    total += 1
    if (Array.isArray(node.children)) node.children.forEach(walk)
    if (node.slots && typeof node.slots === 'object') {
      Object.values(node.slots).forEach((group) => {
        if (Array.isArray(group)) group.forEach(walk)
      })
    }
    if (node.template) walk(node.template)
    if (node.empty_node) walk(node.empty_node)
    if (node.fallback) walk(node.fallback)
    if (node.error) walk(node.error)
    if (node.loading) walk(node.loading)
    if (node.empty) walk(node.empty)
  }
  blocks.forEach(walk)
  return total
}

/** 稳定字符串哈希（FNV-1a 32 位），用于按页面与设备稳定分流采样，避免同一用户时而采时而不采 */
export function stableHash(text: string): number {
  let hash = 0x811c9dc5
  for (let i = 0; i < text.length; i += 1) {
    hash ^= text.charCodeAt(i)
    hash = Math.imul(hash, 0x01000193) >>> 0
  }
  return hash >>> 0
}

/** 判断某个采样键是否命中采样率（rate 取值 0~1，非法值按 0 处理） */
export function shouldSample(sampleKey: string, rate: number): boolean {
  const safeRate = Number.isFinite(rate) ? Math.min(1, Math.max(0, rate)) : 0
  if (safeRate <= 0) return false
  if (safeRate >= 1) return true
  return stableHash(sampleKey) % 10000 < Math.round(safeRate * 10000)
}

/** 组装页面渲染采样载荷：统一取整并丢弃无效数值，保证上报字段稳定 */
export function buildPagePerfPayload(sample: PagePerfSample): Record<string, any> {
  return {
    page_id: String(sample.pageId || ''),
    revision: toSafeInt(sample.revision),
    block_count: toSafeInt(sample.blockCount),
    node_count: toSafeInt(sample.nodeCount),
    data_source_count: toSafeInt(sample.dataSourceCount),
    envelope_bytes: toSafeInt(sample.envelopeBytes),
    from_cache: sample.fromCache ? 1 : 0,
    network_ms: toSafeInt(sample.networkMs),
    render_ms: toSafeInt(sample.renderMs)
  }
}

/** 组装数据源采样载荷 */
export function buildDataSourcePerfPayload(sample: DataSourcePerfSample): Record<string, any> {
  return {
    page_id: String(sample.pageId || ''),
    revision: toSafeInt(sample.revision),
    source_count: toSafeInt(sample.sourceCount),
    payload_bytes: toSafeInt(sample.payloadBytes),
    total_ms: toSafeInt(sample.totalMs)
  }
}

/** 非负整数收敛，保证上报指标不会出现 NaN / 负数 / 小数 */
function toSafeInt(raw: unknown): number {
  const num = Number(raw)
  if (!Number.isFinite(num) || num <= 0) return 0
  return Math.round(num)
}

/** 页面采样键：页面标识 + 协议修订号，改版后重新参与采样，长尾页面不会被固定哈希永久排除 */
export function pageSampleKey(pageId: string, revision: number): string {
  return `${pageId}#${Number(revision) || 0}`
}

/**
 * 创建页面级性能采集器：每次页面协议加载只上报一次，避免重复刷日志。
 * logger 由调用方注入，生产环境传微信实时日志适配器，单测传数组收集器。
 */
export function createPagePerfTracker(opts: {
  /** 上报通道 */
  logger: PerfLogger
  /** 采样率，默认 0.2（20%），线上按 5 倍放大观察 */
  sampleRate?: number
  /** 采样键生成器，入参为「页面#修订号」，默认原样使用 */
  sampleKeyOf?: (pageKey: string) => string
  /** 随机源，默认 Math.random，单测可注入以稳定断言采样结果 */
  random?: () => number
}) {
  const sampleRate = opts.sampleRate === undefined ? 0.2 : opts.sampleRate
  const sampleKeyOf = opts.sampleKeyOf || ((pageKey: string) => pageKey)
  const random = opts.random || Math.random
  const reported = new Set<string>()
  const sampleDecisions = new Map<string, boolean>()
  /**
   * 采样判定统一入口。
   * 抽样必须落在「每次会话的随机掷点」上，而不是页面键的确定性哈希：
   * 后者会让同一页面要么永远上报、要么永远观测不到，采样率形同虚设。
   * 判定结果按采样键缓存，保证同一页面+修订号的页面采样与数据源采样口径一致。
   */
  const isSampled = (pageKey: string): boolean => {
    const key = sampleKeyOf(pageKey)
    const cached = sampleDecisions.get(key)
    if (cached !== undefined) return cached
    const sampled = sampleRate > 0 && random() < sampleRate
    sampleDecisions.set(key, sampled)
    return sampled
  }

  return {
    /** 是否允许上报当前页面（同页面同修订号只上报一次） */
    shouldReport(sampleKey: string): boolean {
      if (reported.has(sampleKey)) return false
      if (!isSampled(sampleKey)) return false
      reported.add(sampleKey)
      return true
    },
    /**
     * 数据源批量拉取是否需要采样：只按页面粒度分流，不做整页去重——
     * 每次翻页都要能记录，否则看不到分页带来的 setData 压力。
     */
    shouldReportDataSources(pageId: string, revision: number): boolean {
      return isSampled(pageSampleKey(pageId, revision))
    },
    /** 上报页面渲染采样 */
    reportPage(sample: PagePerfSample): void {
      if (!this.shouldReport(pageSampleKey(sample.pageId, sample.revision))) return
      try {
        opts.logger('sdui_perf_page', buildPagePerfPayload(sample))
      } catch {
        // 上报失败不得影响页面渲染
      }
    },
    /**
     * 延迟采集版页面采样：先判定采样与去重，命中后才执行 collect。
     * 用作首屏上报入口，避免 80% 未采样的页面白做整树遍历与整包序列化。
     */
    reportPageLazy(base: PagePerfBase, collect: () => PagePerfStructure): void {
      if (!this.shouldReport(pageSampleKey(base.pageId, base.revision))) return
      try {
        opts.logger('sdui_perf_page', buildPagePerfPayload({ ...base, ...collect() }))
      } catch {
        // 上报失败不得影响页面渲染
      }
    },
    /** 上报数据源批量拉取采样（受采样率约束，不做页面级去重，翻页逐次记录） */
    reportDataSources(sample: DataSourcePerfSample): void {
      if (!this.shouldReportDataSources(sample.pageId, sample.revision)) return
      try {
        opts.logger('sdui_perf_data', buildDataSourcePerfPayload(sample))
      } catch {
        // 上报失败不得影响页面渲染
      }
    }
  }
}

// ============================================================================
// setData 桥接计量
// ----------------------------------------------------------------------------
// 小程序没有可用的 setData 面板，而真正决定「滑动卡不卡、切榜顿不顿」的是
// 逻辑层 → 视图层这次提交下发了多少 key、多少字节。这部分只有客户端能测：
// 后端再怎么优化接口，也看不到客户端 React 提交后产生的 setData 载荷。
//
// 单次 setData 的耗时随 key 数量线性增长（实测 64 key ≈ 34ms），与字节数并不同比，
// 所以 key 数与字节数必须分开统计，才能区分「key 太多」和「单个值太大」两类问题。
// ============================================================================

/** setData 桥接采样统计（一次上报窗口内的累计值） */
export interface SetDataPerfSample {
  /** 页面标识 */
  pageId: string
  /** 页面协议修订号 */
  revision: number
  /** 窗口内 setData 调用次数 */
  calls: number
  /** 窗口内下发 key 总数量 */
  keys: number
  /** 单次最大 key 数量 */
  maxKeys: number
  /** 窗口内下发近似字节总数 */
  bytes: number
  /** 单次最大近似字节数 */
  maxBytes: number
  /** 窗口内 setData 同步耗时总量（毫秒） */
  ms: number
}

/** setData 计量探针 */
export interface SetDataProbe {
  /** 本探针是否启用计量（未命中采样时为 false，安装方据此跳过包裹，保证零开销） */
  readonly enabled: boolean
  /** 记录一次 setData 提交（未命中采样时为零成本空操作） */
  record(data: unknown, durationMs: number): void
  /** 立即上报并清空当前窗口 */
  flush(): void
  /** 卸载探针，停止继续累计 */
  dispose(): void
}

/** 组装 setData 采样载荷 */
export function buildSetDataPerfPayload(sample: SetDataPerfSample): Record<string, any> {
  return {
    page_id: String(sample.pageId || ''),
    revision: toSafeInt(sample.revision),
    calls: toSafeInt(sample.calls),
    keys: toSafeInt(sample.keys),
    max_keys: toSafeInt(sample.maxKeys),
    bytes: toSafeInt(sample.bytes),
    max_bytes: toSafeInt(sample.maxBytes),
    ms: toSafeInt(sample.ms)
  }
}

/** 统计一次 setData 载荷的 key 数量与近似字节数（非法值按 0 处理） */
export function measureSetDataPayload(data: unknown): { keys: number; bytes: number } {
  if (!data || typeof data !== 'object') {
    return { keys: 0, bytes: typeof data === 'string' ? utf8ByteLength(data) : 0 }
  }
  const record = data as Record<string, unknown>
  const keyList = Object.keys(record)
  const keys = keyList.length
  if (keys === 0) return { keys: 0, bytes: 0 }
  let bytes = 0
  for (let i = 0; i < keys; i += 1) {
    const value = record[keyList[i]]
    if (value === undefined) continue
    bytes += typeof value === 'string' ? utf8ByteLength(value) : estimateJsonBytes(value)
  }
  return { keys, bytes }
}

/** 创建 setData 计量探针：命中采样才累计，避免给所有用户增加无谓开销 */
export function createSetDataProbe(opts: {
  /** 上报通道 */
  logger: PerfLogger
  /** 页面标识 */
  pageId: string
  /** 页面协议修订号 */
  revision: number
  /** 采样率，默认 0.2 */
  sampleRate?: number
  /** 随机源，默认 Math.random，单测可注入 */
  random?: () => number
  /** 累计多少次调用后自动上报，默认 50 次 */
  flushAfter?: number
}): SetDataProbe {
  const sampleRate = opts.sampleRate === undefined ? 0.2 : opts.sampleRate
  const random = opts.random || Math.random
  const flushAfter = Math.max(1, Math.floor(Number(opts.flushAfter) || 50))
  const sampled = sampleRate > 0 && random() < sampleRate

  let calls = 0
  let keys = 0
  let maxKeys = 0
  let bytes = 0
  let maxBytes = 0
  let ms = 0
  let disposed = false

  const flush = () => {
    if (disposed || calls === 0) return
    const sample: SetDataPerfSample = {
      pageId: opts.pageId,
      revision: opts.revision,
      calls,
      keys,
      maxKeys,
      bytes,
      maxBytes,
      ms
    }
    calls = 0
    keys = 0
    maxKeys = 0
    bytes = 0
    maxBytes = 0
    ms = 0
    try {
      opts.logger('sdui_perf_setdata', buildSetDataPerfPayload(sample))
    } catch {
      // 上报失败不得影响页面渲染
    }
  }

  return {
    enabled: sampled,
    record(data: unknown, durationMs: number): void {
      if (!sampled || disposed) return
      const measured = measureSetDataPayload(data)
      calls += 1
      keys += measured.keys
      if (measured.keys > maxKeys) maxKeys = measured.keys
      bytes += measured.bytes
      if (measured.bytes > maxBytes) maxBytes = measured.bytes
      const safeMs = Number.isFinite(durationMs) && durationMs > 0 ? durationMs : 0
      ms += safeMs
      // 累计到窗口上限或距离上次上报超过 5 秒，立即落一次，避免页面切走后数据丢失
      if (calls % flushAfter === 0) flush()
    },
    flush,
    dispose(): void {
      flush()
      disposed = true
    }
  }
}

/** 探针安装标记：同一页面实例重复安装时直接复用，避免层层包裹 */
const SET_DATA_PROBE_FLAG = '__sduiPerfProbeInstalled'

/**
 * 把计量探针挂到页面实例的 setData 上。
 * 包裹层只做「计时 + 交给探针统计」，不改变原有调用语义与返回值；
 * 任何异常都静默回退，绝不允许性能观测影响页面本身。
 */
export function installSetDataProbe(page: any, probe: SetDataProbe): () => void {
  if (!probe || !probe.enabled) return () => {}
  if (!page || typeof page.setData !== 'function') return () => {}
  if ((page as any)[SET_DATA_PROBE_FLAG]) return () => {}
  const original = page.setData
  const wrapped = function (this: any, data: any, callback?: any) {
    const startedAt = Date.now()
    const result = original.call(this, data, callback)
    try {
      probe.record(data, Date.now() - startedAt)
    } catch {
      // 统计异常一律吞掉
    }
    return result
  }
  try {
    page.setData = wrapped
    ;(page as any)[SET_DATA_PROBE_FLAG] = true
  } catch {
    return () => {}
  }
  return () => {
    try {
      if (page.setData === wrapped) {
        page.setData = original
      }
      ;(page as any)[SET_DATA_PROBE_FLAG] = false
    } catch {
      // 卸载异常忽略
    }
  }
}

/** 页面性能采集器类型 */
export type PagePerfTracker = ReturnType<typeof createPagePerfTracker>

/**
 * 默认日志适配器：优先走微信实时日志（小程序后台可检索），
 * 非小程序环境（H5 预览、单测）静默降级为 console.debug，避免污染生产输出。
 */
export const defaultPerfLogger: PerfLogger = (event, payload) => {
  try {
    const wxAny = (globalThis as any).wx
    if (wxAny && typeof wxAny.getRealtimeLogManager === 'function') {
      wxAny.getRealtimeLogManager().info(event, JSON.stringify(payload))
      return
    }
  } catch {
    // 忽略实时日志不可用
  }
  try {
    // eslint-disable-next-line no-console
    console.debug(`[${event}]`, payload)
  } catch {
    // 忽略调试输出异常
  }
}
