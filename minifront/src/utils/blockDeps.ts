// minifront/src/utils/blockDeps.ts
/**
 * 积木依赖抽取（纯函数，零平台依赖）。
 *
 * 小程序里每一次 React 重渲染都会在逻辑层做 diff，并在变化时通过 setData 过桥。
 * 现有实现把 $data / $state / $app / $storage 打包进同一个上下文对象，
 * 任意一个键变化都会让整棵树重渲染。本模块负责在渲染前静态抽取「这棵子树到底读了哪些键」，
 * 供 useScopedBlockContext 只订阅这些键，从而把重绘范围收敛到真正变化的积木。
 *
 * 安全优先：只要出现无法静态枚举的访问（如 $data[expr] 或裸 $data），
 * 就标记 unsafe，调用方必须退回全量上下文，宁可多渲染也不能渲染出错。
 */

/** 单个积木子树的依赖描述 */
export interface BlockDependency {
  /** 引用的 $data 根键列表(如 favorites / rankings) */
  data: string[]
  /** 引用的 $state 根键列表 */
  state: string[]
  /** 引用的 $app 根键列表 */
  app: string[]
  /** 引用的 $storage 根键列表 */
  storage: string[]
  /** 是否引用了父级 $props（引用后不能排除 props 引用比较） */
  props: boolean
  /** 是否存在无法静态枚举的访问，命中时必须退回全量上下文 */
  unsafe: boolean
}

/** 空依赖共享常量，避免重复分配 */
export const EMPTY_BLOCK_DEPENDENCY: BlockDependency = Object.freeze({
  data: Object.freeze([]) as unknown as string[],
  state: Object.freeze([]) as unknown as string[],
  app: Object.freeze([]) as unknown as string[],
  storage: Object.freeze([]) as unknown as string[],
  props: false,
  unsafe: false
})

// 每个积木对象只序列化一次：积木来自协议缓存，引用在页面生命周期内稳定
const dependencyCache = new WeakMap<object, BlockDependency>()

/**
 * 抽取指定前缀的根键；返回剩余文本用于判断是否存在动态访问。
 * 键名字符集必须与 condition.ts 的 SCOPED_PATH_RE 完全一致（路径段允许连字符），
 * 否则 {{$state.active-tab}} 会被截成 active，导致该积木永不更新。
 */
function extractKeys(text: string, prefix: string): { keys: string[]; rest: string } {
  const keys = new Set<string>()
  const pattern = new RegExp(`\\${prefix}\\.([A-Za-z0-9_-]+)`, 'g')
  const rest = text.replace(pattern, (_match, key: string) => {
    keys.add(key)
    return ''
  })
  return { keys: Array.from(keys), rest }
}

/** 判断剩余文本里是否还残留裸引用（如 $data[expr]、{{$data}}），命中即视为动态访问 */
function hasDynamicAccess(rest: string, prefix: string): boolean {
  return new RegExp(`\\${prefix}(?![A-Za-z0-9_])`).test(rest)
}

/**
 * 以「裸键名」直接索引 context.state 的 props 字段。
 * input / switch / slider / picker 通过 state_key 读写受控值，modal 通过 visible_key 控制显隐，
 * 这些访问在序列化文本里不带 $state. 前缀，静态文本扫描看不到，必须结构化补采，
 * 否则作用域切片会把 state 裁成空对象，受控组件会失去绑定。
 */
const DIRECT_STATE_PROP_KEYS: readonly string[] = ['state_key', 'visible_key']

/** 结构化遍历积木，采集裸键名索引的 state 依赖；动态键名（含模板表达式）按不安全处理 */
function collectDirectStateKeys(node: unknown, keys: Set<string>, depth = 0): boolean {
  if (depth > 64 || !node || typeof node !== 'object') return false
  if (Array.isArray(node)) {
    return node.some((item) => collectDirectStateKeys(item, keys, depth + 1))
  }
  let unsafe = false
  for (const [key, value] of Object.entries(node as Record<string, unknown>)) {
    if (DIRECT_STATE_PROP_KEYS.includes(key)) {
      if (typeof value === 'string') {
        const trimmed = value.trim()
        if (trimmed.includes('{{')) {
          // 键名本身是表达式（如 {{$item.key}}），无法静态枚举，退回全量上下文
          unsafe = true
        } else if (trimmed) {
          keys.add(trimmed)
        }
      }
      continue
    }
    if (collectDirectStateKeys(value, keys, depth + 1)) unsafe = true
  }
  return unsafe
}

/** 从任意可序列化结构中抽取依赖；序列化失败时按 unsafe 处理 */
function collectFromText(text: string): BlockDependency {
  const data = extractKeys(text, '$data')
  const state = extractKeys(text, '$state')
  const app = extractKeys(text, '$app')
  const storage = extractKeys(text, '$storage')

  const unsafe =
    hasDynamicAccess(data.rest, '$data') ||
    hasDynamicAccess(state.rest, '$state') ||
    hasDynamicAccess(app.rest, '$app') ||
    hasDynamicAccess(storage.rest, '$storage')

  return {
    data: data.keys,
    state: state.keys,
    app: app.keys,
    storage: storage.keys,
    props: /\$props\./.test(text),
    unsafe
  }
}

/**
 * 抽取积木子树（含 children / slots / template / empty_node / fallback / 动作载荷）的依赖。
 * 结果按积木对象引用缓存，同一份协议重复渲染不重复扫描。
 */
export function collectBlockDependencies(block: unknown): BlockDependency {
  if (!block || typeof block !== 'object') return EMPTY_BLOCK_DEPENDENCY
  const cached = dependencyCache.get(block as object)
  if (cached) return cached

  let deps: BlockDependency
  try {
    const text = JSON.stringify(block)
    if (typeof text === 'string' && text.length > 0) {
      deps = collectFromText(text)
      // 补采裸键名索引的 state 依赖（受控组件的 state_key / visible_key）
      const directStateKeys = new Set<string>()
      const hasDynamicStateKey = collectDirectStateKeys(block, directStateKeys)
      if (directStateKeys.size > 0) {
        deps = { ...deps, state: Array.from(new Set([...deps.state, ...directStateKeys])) }
      }
      if (hasDynamicStateKey) {
        deps = { ...deps, unsafe: true }
      }
    } else {
      deps = EMPTY_BLOCK_DEPENDENCY
    }
  } catch {
    // 序列化失败（循环引用等非法协议）时退回全量上下文，保证渲染正确性
    deps = { ...EMPTY_BLOCK_DEPENDENCY, unsafe: true }
  }
  dependencyCache.set(block as object, deps)
  return deps
}
