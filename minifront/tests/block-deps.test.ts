// minifront/tests/block-deps.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import { collectBlockDependencies, EMPTY_BLOCK_DEPENDENCY } from '../src/utils/blockDeps.ts'
import { buildScopedBlockContext, createScopeCache, EMPTY_SCOPE_SLICE, resetScopeCache, areBlockRendererPropsEqual } from '../src/utils/scopedContext.ts'

test('collectBlockDependencies 抽取 props / 条件 / 动作中的 $data 根键并去重', () => {
  const block = {
    id: 'list',
    type: 'for',
    props: { items: '{{$data.favorites.songs | default:$data.favorites.items}}' },
    visible_when: { path: '$state.fav_type', eq: 'song' },
    action: { type: 'request', payload: { body: { path: '{{$data.favorites}}' } } },
    children: [{ id: 'c', type: 'text', props: { content: '{{$app.user.nickname}}' } }],
    template: { id: 't', type: 'text', props: { content: '{{$storage.last_seen}}' } }
  }
  const deps = collectBlockDependencies(block)
  assert.deepEqual(deps.data, ['favorites'])
  assert.deepEqual(deps.state, ['fav_type'])
  assert.deepEqual(deps.app, ['user'])
  assert.deepEqual(deps.storage, ['last_seen'])
  assert.equal(deps.unsafe, false)
  assert.equal(deps.props, false)
})

test('collectBlockDependencies 识别动态下标与裸引用为 unsafe', () => {
  assert.equal(collectBlockDependencies({ props: { x: '{{$data[$state.key]}}' } }).unsafe, true)
  assert.equal(collectBlockDependencies({ props: { x: '{{$data}}' } }).unsafe, true)
  assert.equal(collectBlockDependencies({ props: { x: '{{$state}}' } }).unsafe, true)
  assert.equal(collectBlockDependencies({ props: { x: '{{$app}}' } }).unsafe, true)
})

test('collectBlockDependencies 识别 $props 引用与非对象输入', () => {
  assert.equal(collectBlockDependencies({ props: { x: '{{$props.title}}' } }).props, true)
  assert.equal(collectBlockDependencies(null), EMPTY_BLOCK_DEPENDENCY)
  assert.equal(collectBlockDependencies('not-a-block'), EMPTY_BLOCK_DEPENDENCY)
})

test('collectBlockDependencies 按对象引用缓存结果', () => {
  const block = { id: 'a', type: 'text', props: { content: '{{$data.rankings}}' } }
  assert.equal(collectBlockDependencies(block), collectBlockDependencies(block))
})

test('buildScopedBlockContext 只保留依赖键，并对未引用的键变化保持引用稳定', () => {
  const cache = createScopeCache()
  const deps = collectBlockDependencies({ props: { x: '{{$data.rankings.items}}', y: '{{$state.fav_type}}' } })
  const data = { rankings: { items: [1, 2] }, favorites: { items: [3] } }
  const state = { fav_type: 'song', other: 1 }
  const base = { data, state, page: { page_id: 'p' }, blockStates: {}, updateState: () => {} }

  const first = buildScopedBlockContext(base, deps, cache)
  assert.deepEqual(Object.keys(first.data), ['rankings'])
  assert.deepEqual(Object.keys(first.state), ['fav_type'])

  // 未引用的 favorites / other 变化不得触发新上下文
  const second = buildScopedBlockContext(
    { ...base, data: { ...data, favorites: { items: [4] } }, state: { ...state, other: 2 } },
    deps,
    cache
  )
  assert.equal(second, first)

  // 引用的 rankings 变化必须产出新上下文
  const third = buildScopedBlockContext(
    { ...base, data: { ...data, rankings: { items: [9] } } },
    deps,
    cache
  )
  assert.notEqual(third, first)
  assert.deepEqual(third.data.rankings, { items: [9] })
})

test('buildScopedBlockContext 未引用的 props 变化不触发重渲染，引用 $props 时触发', () => {
  const deps = collectBlockDependencies({ props: { x: '{{$data.a}}' } })
  const cache = createScopeCache()
  const base = { data: { a: 1 }, state: {}, app: {}, storage: {}, props: { title: 'x' }, page: {} }
  const first = buildScopedBlockContext(base, deps, cache)
  const second = buildScopedBlockContext({ ...base, props: { title: 'y' } }, deps, cache)
  assert.equal(second, first)

  const propsDeps = collectBlockDependencies({ props: { x: '{{$props.title}}' } })
  const propsCache = createScopeCache()
  const p1 = buildScopedBlockContext(base, propsDeps, propsCache)
  const p2 = buildScopedBlockContext({ ...base, props: { title: 'y' } }, propsDeps, propsCache)
  assert.notEqual(p2, p1)
})

test('buildScopedBlockContext 无依赖时使用共享空切片且保持稳定', () => {
  const deps = collectBlockDependencies({ id: 'static', type: 'text', props: { content: '固定文案' } })
  const cache = createScopeCache()
  const page = { p: 1 }
  const a = buildScopedBlockContext({ data: { x: 1 }, state: { y: 1 }, app: {}, storage: {}, page }, deps, cache)
  const b = buildScopedBlockContext({ data: { x: 2 }, state: { y: 2 }, app: {}, storage: {}, page }, deps, cache)
  assert.equal(a.data, EMPTY_SCOPE_SLICE)
  assert.equal(a.state, EMPTY_SCOPE_SLICE)
  assert.equal(a, b)
})

test('buildScopedBlockContext 块级状态变化必须触发重渲染', () => {
  const deps = collectBlockDependencies({ props: { content: '{{$data.a}}' } })
  const cache = createScopeCache()
  const base = { data: { a: 1 }, state: {}, app: {}, storage: {}, blockStates: { b1: 'normal' }, page: {} }
  const first = buildScopedBlockContext(base, deps, cache)
  const second = buildScopedBlockContext({ ...base, blockStates: { b1: 'loading' } }, deps, cache)
  assert.notEqual(second, first)
})

test('resetScopeCache 清空后重新构建不误用旧切片', () => {
  const deps = collectBlockDependencies({ props: { content: '{{$data.a}}' } })
  const cache = createScopeCache()
  const base = { data: { a: 1 }, state: {}, app: {}, storage: {}, page: {} }
  const first = buildScopedBlockContext(base, deps, cache)
  resetScopeCache(cache)
  const second = buildScopedBlockContext(base, deps, cache)
  assert.notEqual(second, first)
  assert.deepEqual(second.data, { a: 1 })
})

test('collectBlockDependencies 补采 state_key / visible_key 裸键名索引的 state 依赖', () => {
  const deps = collectBlockDependencies({
    id: 'inp',
    type: 'input',
    props: { state_key: 'search_text', placeholder: '搜索' }
  })
  assert.deepEqual(deps.state, ['search_text'])

  const modal = collectBlockDependencies({
    id: 'm',
    type: 'modal',
    props: { visible_key: 'sheet_open' },
    children: [{ id: 'c', type: 'switch', props: { state_key: 'notify_on' } }]
  })
  assert.deepEqual(modal.state, ['sheet_open', 'notify_on'])
  assert.equal(modal.unsafe, false)
})

test('collectBlockDependencies 将模板表达式形式的键名视为 unsafe', () => {
  const deps = collectBlockDependencies({ props: { state_key: '{{$item.key}}' } })
  assert.equal(deps.unsafe, true)
})

test('受控组件在 state 切片中保留裸键名，未引用键变化不触发重渲染', () => {
  const deps = collectBlockDependencies({ type: 'input', props: { state_key: 'search_text' } })
  const cache = createScopeCache()
  const base = { data: {}, state: { search_text: 'a', other: 1 }, app: {}, storage: {}, page: {} }
  const first = buildScopedBlockContext(base, deps, cache)
  assert.equal(first.state.search_text, 'a')
  assert.equal(Object.keys(first.state).length, 1)

  const same = buildScopedBlockContext({ ...base, state: { search_text: 'a', other: 2 } }, deps, cache)
  assert.equal(same, first)

  const next = buildScopedBlockContext({ ...base, state: { search_text: 'ab', other: 1 } }, deps, cache)
  assert.notEqual(next, first)
  assert.equal(next.state.search_text, 'ab')
})

test('collectBlockDependencies 支持与 condition.ts 一致的连字符键名', () => {
  const deps = collectBlockDependencies({ props: { content: '{{$state.active-tab}}' } })
  assert.deepEqual(deps.state, ['active-tab'], '连字符键名必须完整抽取，不能被截断成 active')
  assert.equal(deps.unsafe, false)

  const dataDeps = collectBlockDependencies({ props: { items: '{{$data.rank-list.items}}' } })
  assert.deepEqual(dataDeps.data, ['rank-list'])
})

test('areBlockRendererPropsEqual 用模板引用判定循环行，切片未变时命中 memo', () => {
  const template = { id: 'row', type: 'view' }
  const scoped = { data: { items: 1 } }
  const onAction = () => {}
  const base = {
    block: { ...template, id: 'for_0' },
    depSource: template,
    context: scoped,
    resetKey: 'r1',
    onAction
  }

  // 每帧都会克隆新的 block 对象；模板与切片引用未变时必须命中 memo（此前永远命不中）
  assert.equal(
    areBlockRendererPropsEqual(base, { ...base, block: { ...template, id: 'for_0' } }),
    true
  )
  // 索引位移导致节点 id 变化：必须重渲染，避免页面元素 id 残留旧行号
  assert.equal(
    areBlockRendererPropsEqual(base, { ...base, block: { ...template, id: 'for_1' } }),
    false
  )
  // 协议变更（模板引用变化）
  assert.equal(
    areBlockRendererPropsEqual(base, { ...base, depSource: { id: 'row', type: 'view' } }),
    false
  )
  // 切片引用变化
  assert.equal(
    areBlockRendererPropsEqual(base, { ...base, context: { data: { items: 2 } } }),
    false
  )
  // 动作派发回调变化
  assert.equal(
    areBlockRendererPropsEqual(base, { ...base, onAction: () => {} }),
    false
  )
})

test('areBlockRendererPropsEqual 非循环积木按 block 引用判定', () => {
  const block = { id: 'a', type: 'text' }
  const context = {}
  assert.equal(areBlockRendererPropsEqual({ block, context }, { block, context }), true)
  assert.equal(
    areBlockRendererPropsEqual({ block, context }, { block: { id: 'a', type: 'text' }, context }),
    false
  )
})
