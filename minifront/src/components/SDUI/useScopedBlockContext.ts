// minifront/src/components/SDUI/useScopedBlockContext.ts
import { useRef } from 'react'
import type { BlockDependency } from '../../utils/blockDeps'
import { buildScopedBlockContext, createScopeCache, resetScopeCache } from '../../utils/scopedContext'

/**
 * 为单个积木子树构建「按需切片」的渲染上下文。
 *
 * - 只把子树实际引用的 $data/$state/$app/$storage 根键放进上下文；
 * - 这些键的值引用都没变时，返回上一次的上下文对象（引用稳定），
 *   配合 React.memo 可让整棵子树跳过重渲染与 setData 过桥；
 * - 出现动态访问（unsafe）时原样返回入参上下文，优先保证渲染正确。
 */
export function useScopedBlockContext(
  context: Record<string, any> | undefined,
  deps: BlockDependency
): Record<string, any> | undefined {
  const cacheRef = useRef(createScopeCache())

  if (!context || deps.unsafe) {
    resetScopeCache(cacheRef.current)
    return context
  }

  return buildScopedBlockContext(context, deps, cacheRef.current)
}
