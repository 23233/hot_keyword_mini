// minifront/src/utils/scopedContext.ts
/**
 * 积木作用域上下文构建（纯函数，可单测）。
 *
 * 与 useScopedBlockContext 的分工：本模块只负责「算」——
 * 按依赖切片、缓存切片、判断上下文引用是否可以复用；
 * Hook 只负责持有缓存引用。这样核心逻辑可以脱离 React 直接验证。
 */
import type { BlockDependency } from './blockDeps'

/** 空切片共享常量：无依赖时复用同一引用，保证上下文引用稳定 */
export const EMPTY_SCOPE_SLICE: Record<string, any> = Object.freeze({})

/** 需要按根键切片隔离的上下文命名空间 */
export const SCOPED_BUCKETS = ['data', 'state', 'app', 'storage'] as const

/** 不参与引用比较的上下文键：props 由 deps.props 单独控制，__render_depth 为渲染期注入 */
export const NON_TRACKED_CONTEXT_KEYS: ReadonlySet<string> = new Set(['props', '__render_depth'])

interface SliceCacheEntry {
  /** 键序列签名，键列表变化时必须重建 */
  keySig: string
  /** 上一次各键对应的值引用 */
  values: any[]
  /** 上一次生成的切片视图，值未变时复用 */
  view: Record<string, any>
}

/** 作用域缓存状态，由调用方（Hook 的 ref）长期持有 */
export interface ScopeCacheState {
  /** 各命名空间的切片缓存 */
  slices: Record<string, SliceCacheEntry>
  /** 上一次生成的上下文对象 */
  ctx: Record<string, any> | null
  /** 上一次参与比较的引用序列 */
  refs: any[]
}

/** 创建空的作用域缓存 */
export function createScopeCache(): ScopeCacheState {
  return { slices: {}, ctx: null, refs: [] }
}

/** 清空作用域缓存（退回全量上下文后调用，避免下次误用旧切片） */
export function resetScopeCache(cache: ScopeCacheState): void {
  cache.slices = {}
  cache.ctx = null
  cache.refs = []
}

/**
 * 按依赖构建作用域上下文。
 * 依赖值引用全部未变时返回上一次的上下文对象（引用稳定），供 React.memo 跳过重渲染。
 */
export function buildScopedBlockContext(
  context: Record<string, any>,
  deps: BlockDependency,
  cache: ScopeCacheState
): Record<string, any> {
  const next: Record<string, any> = { ...context }
  const refs: any[] = []

  for (const bucket of SCOPED_BUCKETS) {
    const keys = deps[bucket]
    const source = context[bucket]
    if (!Array.isArray(keys) || keys.length === 0) {
      next[bucket] = EMPTY_SCOPE_SLICE
      continue
    }
    const values = keys.map((key) => (source && typeof source === 'object' ? source[key] : undefined))
    const keySig = keys.join('|')
    const prev = cache.slices[bucket]
    let view: Record<string, any>
    if (
      prev &&
      prev.keySig === keySig &&
      prev.values.length === values.length &&
      values.every((value, index) => Object.is(value, prev.values[index]))
    ) {
      view = prev.view
    } else {
      view = {}
      for (let index = 0; index < keys.length; index += 1) {
        view[keys[index]] = values[index]
      }
      cache.slices[bucket] = { keySig, values, view }
    }
    next[bucket] = view
    refs.push(view)
  }

  for (const key of Object.keys(context)) {
    if ((SCOPED_BUCKETS as readonly string[]).includes(key)) continue
    if (NON_TRACKED_CONTEXT_KEYS.has(key) && !deps.props) continue
    refs.push(context[key])
  }

  const prevRefs = cache.refs
  if (
    cache.ctx &&
    prevRefs.length === refs.length &&
    refs.every((value, index) => Object.is(value, prevRefs[index]))
  ) {
    return cache.ctx
  }

  cache.ctx = next
  cache.refs = refs
  return next
}

/** BlockRenderer 的 memo 比较所需的最小字段（只取判定用到的部分，便于纯函数单测） */
export interface BlockRenderMemoProps {
  /** 当前渲染节点；循环行每帧都会克隆新对象，不能直接作为唯一判定依据 */
  block?: { id?: string } | null
  /** 依赖抽取源；循环行传模板引用（页面生命周期内稳定） */
  depSource?: unknown
  /** 已完成作用域切片的上下文 */
  context?: unknown
  /** 错误边界重置键 */
  resetKey?: unknown
  /** 动作派发回调 */
  onAction?: unknown
}

/**
 * BlockRenderer 的 React.memo 比较函数。
 *
 * 与默认浅比较的差异：
 * 1. 协议来源用 depSource（模板）而非 block 判定——for / swiper 每帧都 `{ ...template, id }` 克隆，
 *    直接比较 block 会让行级 memo 永远命不中；
 * 2. 仍然比较 block.id——索引位移时节点 id 必须刷新，否则页面元素 id 会残留旧行号；
 * 3. 只比较切片上下文：完整上下文（fullContext）不参与判定，渲染与动作派发另行读取最新值，
 *    这样切片未变的子树才能真正跳过重渲染。
 */
export function areBlockRendererPropsEqual(
  prev: BlockRenderMemoProps,
  next: BlockRenderMemoProps
): boolean {
  const prevSource = prev.depSource ?? prev.block
  const nextSource = next.depSource ?? next.block
  return (
    prevSource === nextSource &&
    (prev.block?.id ?? '') === (next.block?.id ?? '') &&
    prev.context === next.context &&
    prev.resetKey === next.resetKey &&
    prev.onAction === next.onAction
  )
}
