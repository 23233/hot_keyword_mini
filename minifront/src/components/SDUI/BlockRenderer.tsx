// BlockRenderer.tsx
import React from 'react'
import { View, Text } from '@tarojs/components'
import Taro from '@tarojs/taro'
import { BlockItem, BlockAction } from '../../types/sdui'
import { evaluateCondition } from '../../utils/condition'
import { resolveBlockPropsBindings } from '../../utils/action'
import { collectBlockDependencies } from '../../utils/blockDeps'
import { areBlockRendererPropsEqual } from '../../utils/scopedContext'
import { useScopedBlockContext } from './useScopedBlockContext'
import { BlockErrorBoundary } from './BlockErrorBoundary'
import {
  ViewPrimitive,
  TextPrimitive,
  ImagePrimitive,
  ScrollPrimitive,
  ForPrimitive,
  InputPrimitive,
  TextareaPrimitive,
  SwitchPrimitive,
  SliderPrimitive,
  SwiperPrimitive,
  VideoPrimitive,
  PickerPrimitive,
  ButtonPrimitive,
  IconPrimitive,
  ModalPrimitive,
  ChartPrimitive,
  WebViewPrimitive,
  CanvasStagePrimitive,
  MarkdownPrimitive,
  FormPrimitive,
  FieldPrimitive,
  MasonryPrimitive,
  StickyGroupPrimitive,
  DateRangePrimitive,
  SortablePrimitive,
  ProgressPrimitive
} from './Primitives'
import './sdui.scss'

interface BlockRendererProps {
  /** 当前 SDUI 节点 */
  block: BlockItem
  /** 动作派发回调 */
  onAction?: (action?: BlockAction, extraContext?: Record<string, any>) => void
  /** 运行时上下文 */
  context?: Record<string, any>
  /** 错误边界重置键（页面刷新或版本变更时重置错误态） */
  resetKey?: string | number
  /** 依赖抽取源：循环克隆行复用模板的依赖结果，避免每行重复序列化子树 */
  depSource?: BlockItem
}

interface BlockRendererInnerProps extends BlockRendererProps {
  /** 完整（未经作用域裁剪）上下文：渲染以它为准，切片结果只用于判断是否需要重渲染 */
  fullContext?: Record<string, any>
  /** 完整上下文的最新提交值：供动作派发读取，保证 memo 命中时也不读到旧闭包 */
  fullContextRef?: React.MutableRefObject<Record<string, any> | undefined>
}

// 渲染递归深度熔断阈值，防止超深嵌套协议拖垮前端渲染
const MAX_RENDER_DEPTH = 24

/** 判断当前是否处于微信开发版（develop）环境，生产/体验版严禁向终端用户暴露红字报错框 */
function isDevelopEnv(context?: Record<string, any>): boolean {
  const ctxEnv = context?.$env?.envVersion || context?.env?.envVersion
  if (typeof ctxEnv === 'string' && ctxEnv) {
    return ctxEnv === 'develop'
  }
  try {
    const info = Taro.getAccountInfoSync?.()
    return info?.miniProgram?.envVersion === 'develop'
  } catch {
    return false
  }
}

/**
 * SDUI 2.0 极简原子调度渲染器 (BlockRenderer)
 * 彻底移除业务特化组件与默认外框，100% 路由至 12+1 个无样式原子原语。
 */
/**
 * 内部渲染实现：接收已完成作用域切片处理的上下文。
 * 外层由 BlockRenderer 负责按依赖裁剪上下文，并交给 React.memo 跳过无变化子树。
 * 注意：渲染与动作派发一律使用 fullContextRef 里的完整上下文，
 * 切片上下文只承担「是否需要重渲染」的判定，避免动作读到被裁空的 $data / $state。
 */
const BlockRendererInner: React.FC<BlockRendererInnerProps> = ({ block, onAction, context, resetKey, fullContext, fullContextRef }) => {
  if (!block || !block.type) return null

  // 完整运行时上下文：渲染一律使用本次提交传进来的完整上下文（不经作用域裁剪）
  const runtimeContext = fullContext || context

  // 1. 渲染深度熔断
  const renderDepth = Number(runtimeContext?.__render_depth) || 0
  if (renderDepth > MAX_RENDER_DEPTH) {
    if (!isDevelopEnv(runtimeContext)) return null
    return (
      <View className="sdui-fallback-block">
        <Text className="fallback-hint">组件嵌套层级过深，已停止渲染</Text>
      </View>
    )
  }

  // 2. 构建当前节点作用域，确保 $item / $index 透传至 props、visible_when、conditional_tw 与 action
  const rawBlockContext: Record<string, any> = {
    ...runtimeContext,
    __render_depth: renderDepth + 1,
    props: block.props || {}
  }

  // 3. 解析节点 props 绑定并求值 visible_when
  const resolvedProps = resolveBlockPropsBindings(block.props || {}, rawBlockContext, block.type)
  const blockContext: Record<string, any> = { ...rawBlockContext, props: resolvedProps }

  if (block.visible_when !== undefined && !evaluateCondition(block.visible_when, blockContext)) {
    return null
  }

  // 4. 计算循环作用域化唯一块 ID，防止 for / swiper 跨行 DOM id 与 blockStates 串态
  const loopPath = blockContext?.__loop_path ? String(blockContext.__loop_path) : ''
  const scopedBlockId = loopPath
    ? (block.id === loopPath ? block.id : `${loopPath}:${block.id}`)
    : block.id

  // 5. 块级局部状态多态（loading / empty / error）
  const blockState =
    runtimeContext?.blockStates?.[scopedBlockId] ??
    runtimeContext?.blockStates?.[block.id] ??
    (block.props as any)?._state
  if (blockState === 'loading' && block.loading) {
    return <BlockRenderer block={block.loading} onAction={onAction} context={blockContext} />
  }
  if (blockState === 'empty' && block.empty) {
    return <BlockRenderer block={block.empty} onAction={onAction} context={blockContext} />
  }
  if ((blockState === 'error' || blockState === 'offline') && block.error) {
    return <BlockRenderer block={block.error} onAction={onAction} context={blockContext} />
  }

  // 6. 统一事件动作拦截器
  const handleWrappedAction = (act?: BlockAction, extraContext?: Record<string, any>) => {
    // 事件触发时重新读取完整上下文：memo 命中时本闭包里的 blockContext 是旧快照，
    // 直接用它会让「读取未渲染键」的动作（append 合并底稿、toggle_state 等）拿到过期数据。
    const liveContext = fullContextRef?.current
    // 拖拽/手势结束后的抑制窗口：由容器注入 __suppressTap 判定函数，命中则吞掉本次点击
    const suppressTap = (liveContext as any)?.__suppressTap
    if (typeof suppressTap === 'function' ? suppressTap() : suppressTap === true) {
      return
    }
    const actionBase: Record<string, any> = liveContext
      ? { ...liveContext, __render_depth: renderDepth + 1, props: resolvedProps }
      : blockContext
    const baseItem = actionBase?.$item ?? actionBase?.item
    const extItem = extraContext?.$item ?? extraContext?.item
    const finalItem = extItem !== undefined ? extItem : baseItem
    const mergedContext: Record<string, any> = {
      ...actionBase,
      ...(extraContext || {}),
      __block_id: scopedBlockId,
      item: finalItem,
      $item: finalItem,
      index: extraContext?.index ?? actionBase?.$index ?? actionBase?.index,
      $index: extraContext?.$index ?? extraContext?.index ?? actionBase?.$index ?? actionBase?.index,
      rank: extraContext?.rank ?? actionBase?.$rank ?? actionBase?.rank,
      $rank: extraContext?.$rank ?? extraContext?.rank ?? actionBase?.$rank ?? actionBase?.rank
    }

    const actionPayload = (mergedContext as any)?.actionPayload
    const mergeActionPayload = (target: any): any => {
      if (!actionPayload || typeof actionPayload !== 'object' || Object.keys(actionPayload).length === 0) {
        return target
      }
      if (Array.isArray(target)) {
        return target.map((item) =>
          item && typeof item === 'object'
            ? { ...item, payload: { ...actionPayload, ...(item.payload || {}) } }
            : item
        )
      }
      if (target && typeof target === 'object') {
        return { ...target, payload: { ...actionPayload, ...(target.payload || {}) } }
      }
      return target
    }

    const hasValidAct = act && (Array.isArray(act) ? act.length > 0 : Boolean(act.type))
    const isDistinctSubAction = hasValidAct && act !== block.action
    if (isDistinctSubAction) {
      onAction?.(mergeActionPayload(act), mergedContext)
      return
    }

    const eventName =
      (extraContext && extraContext.__event) ||
      (block.events?.tap ? 'tap' : (block.events?.submit ? 'submit' : (block.events ? Object.keys(block.events)[0] : undefined)))
    if (block.events && eventName && block.events[eventName]) {
      const targetActions = Array.isArray(block.events[eventName])
        ? (block.events[eventName] as BlockAction[])
        : [block.events[eventName] as BlockAction]
      const enrichedActions = targetActions.map((eventAction) => ({
        ...eventAction,
        payload: {
          ...((mergedContext as any)?.actionPayload || {}),
          ...((!Array.isArray(act) && act && act.payload) || {}),
          ...(eventAction.payload || {})
        }
      }))
      onAction?.(enrichedActions as any, mergedContext)
    } else if (hasValidAct) {
      onAction?.(mergeActionPayload(act), mergedContext)
    } else if (block.action) {
      onAction?.(mergeActionPayload(block.action), mergedContext)
    }
  }

  // 7. 构造已解析 props 与作用域化 id 的节点对象，透传给原子原语
  const resolvedBlock: BlockItem = {
    ...block,
    id: scopedBlockId,
    props: resolvedProps
  }

  const renderChildBlock = (child: BlockItem, childCtx?: Record<string, any>) => {
    // __dep_source 只用于复用模板依赖，不能泄漏进渲染上下文
    const { __dep_source: depSource, ...restCtx } = (childCtx || {}) as Record<string, any>
    return (
      <BlockRenderer
        block={child}
        depSource={depSource}
        onAction={onAction}
        context={{ ...blockContext, isNested: true, ...restCtx }}
      />
    )
  }

  const commonProps = {
    block: resolvedBlock,
    onAction: handleWrappedAction,
    context: blockContext,
    renderBlock: renderChildBlock
  }

  // 8. 路由至 27 个无样式原子原语（纯 SDUI 2.0，含向前兼容护城河）
  const renderPrimitive = () => {
    switch (block.type) {
      case 'view':
        return <ViewPrimitive {...commonProps} />
      case 'text':
        return <TextPrimitive {...commonProps} />
      case 'image':
        return <ImagePrimitive {...commonProps} />
      case 'scroll':
        return <ScrollPrimitive {...commonProps} />
      case 'for':
        return <ForPrimitive {...commonProps} />
      case 'for_virtual':
        // for_virtual 为 for 的虚拟滚动变体，仅在客户端申报 for_virtual 能力时由服务端下发
        return <ForPrimitive {...commonProps} />
      case 'input':
        return <InputPrimitive {...commonProps} />
      case 'textarea':
        return <TextareaPrimitive {...commonProps} />
      case 'switch':
        return <SwitchPrimitive {...commonProps} />
      case 'slider':
        return <SliderPrimitive {...commonProps} />
      case 'swiper':
        return <SwiperPrimitive {...commonProps} />
      case 'video':
        return <VideoPrimitive {...commonProps} />
      case 'picker':
        return <PickerPrimitive {...commonProps} />
      case 'button':
        return <ButtonPrimitive {...commonProps} />
      case 'icon':
        return <IconPrimitive {...commonProps} />
      case 'modal':
        return <ModalPrimitive {...commonProps} />
      case 'chart':
        return <ChartPrimitive {...commonProps} />
      case 'webview':
        return <WebViewPrimitive {...commonProps} />
      case 'canvas_stage':
        return <CanvasStagePrimitive {...commonProps} />
      case 'markdown':
        return <MarkdownPrimitive {...commonProps} />
      case 'form':
        return <FormPrimitive {...commonProps} />
      case 'field':
        return <FieldPrimitive {...commonProps} />
      case 'masonry':
        return <MasonryPrimitive {...commonProps} />
      case 'sticky_group':
        return <StickyGroupPrimitive {...commonProps} />
      case 'date_range':
        return <DateRangePrimitive {...commonProps} />
      case 'sortable':
        return <SortablePrimitive {...commonProps} />
      case 'progress':
        return <ProgressPrimitive {...commonProps} />
      default: {
        // 向前兼容护城河：1. block.fallback -> 2. props.degrade === 'children' -> 3. 非 develop 静默返回 null
        if (block.fallback) {
          return <BlockRenderer block={block.fallback} onAction={onAction} context={blockContext} resetKey={resetKey} />
        }
        if (resolvedProps?.degrade === 'children') {
          const degradeChildren: BlockItem[] = Array.isArray(block.children) ? block.children : []
          if (degradeChildren.length > 0) {
            return (
              <>
                {degradeChildren.map((child, idx) => (
                  <React.Fragment key={child.id || `${block.id}_deg_${idx}`}>
                    {renderChildBlock(child)}
                  </React.Fragment>
                ))}
              </>
            )
          }
          return null
        }
        if (!isDevelopEnv(blockContext)) {
          return null
        }
        return (
          <View className="sdui-fallback-block">
            <Text className="fallback-hint">暂未支持的原语类型: {block.type}</Text>
          </View>
        )
      }
    }
  }

  const effectiveResetKey = resetKey ?? context?.__reset_key
  const boundaryProps: any = { block, resetKey: effectiveResetKey }
  return <BlockErrorBoundary {...boundaryProps}>{renderPrimitive()}</BlockErrorBoundary>
}

/** memo 化的内部实现：作用域上下文引用稳定时整棵子树跳过 diff 与 setData 过桥 */
const MemoizedBlockRenderer = React.memo(BlockRendererInner, areBlockRendererPropsEqual)

/**
 * SDUI 积木渲染入口。
 * 先按子树实际引用的 $data/$state/$app/$storage 键裁剪上下文，
 * 再把稳定上下文交给 memo 化渲染器；出现动态访问等不安全场景时自动退回全量上下文。
 * 完整上下文同时以 prop（供本次渲染）与 ref（供动作派发读取最新提交值）传入：
 * 切片只决定「要不要重渲染」，渲染与动作始终读完整数据。
 */
export const BlockRenderer: React.FC<BlockRendererProps> = (props) => {
  const deps = collectBlockDependencies(props.depSource || props.block)
  const scopedContext = useScopedBlockContext(props.context, deps)
  const fullContextRef = React.useRef<Record<string, any> | undefined>(props.context)
  // 在提交后写入最新完整上下文：动作派发可能读取切片之外的键，
  // 而被 memo 跳过的子树不会重建闭包，因此不能在渲染期把完整上下文塞进闭包。
  React.useEffect(() => {
    fullContextRef.current = props.context
  })
  return (
    <MemoizedBlockRenderer
      {...props}
      context={scopedContext}
      fullContext={props.context}
      fullContextRef={fullContextRef}
    />
  )
}

/**
 * 页面顶层积木渲染器：在 BlockRenderer 外再包一层错误边界，
 * 兜住 BlockRenderer 自身在求值/调度阶段抛出的异常。
 */
export const SafeBlockRenderer: React.FC<BlockRendererProps> = (props) => {
  const effectiveResetKey = props.resetKey ?? props.context?.__reset_key
  const boundaryProps: any = { block: props.block, resetKey: effectiveResetKey }
  return (
    <BlockErrorBoundary {...boundaryProps}>
      <BlockRenderer {...props} />
    </BlockErrorBoundary>
  )
}
