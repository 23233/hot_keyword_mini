// minifront/src/utils/appStore.ts
/**
 * SDUI v2 跨页全局响应式状态中心 ($app)
 * 严格限定白名单顶层命名空间，阻断原型污染，支持点路径读写与订阅通知。
 */

/** 允许写入和读取的顶层命名空间白名单 */
export const ALLOWED_APP_NAMESPACES = new Set(['user', 'player', 'entitlements', 'ui', 'shared'] as const)
export type AppNamespace = 'user' | 'player' | 'entitlements' | 'ui' | 'shared'

/** 全局状态快照类型 */
export interface AppStoreState {
  user: Record<string, any>
  player: Record<string, any>
  entitlements: Record<string, any>
  ui: Record<string, any>
  shared: Record<string, any>
}

export type AppStoreListener = (snapshot: AppStoreState) => void

const UNSAFE_KEYS = new Set(['__proto__', 'constructor', 'prototype'])

function createInitialState(): AppStoreState {
  return {
    user: {},
    player: {},
    entitlements: {},
    ui: {},
    shared: {}
  }
}

/** 校验并拆分点路径，阻断原型链危险键与非白名单命名空间 */
function parseSafePath(path: string): string[] | null {
  if (!path || typeof path !== 'string') return null
  const normalized = path.trim().replace(/^\$?app\./, '')
  if (!normalized) return null
  const segments = normalized.split('.').map((s) => s.trim()).filter(Boolean)
  if (segments.length === 0) return null
  if (!ALLOWED_APP_NAMESPACES.has(segments[0] as AppNamespace)) return null
  for (const seg of segments) {
    if (UNSAFE_KEYS.has(seg)) return null
  }
  return segments
}

/** 深拷贝普通对象/数组，防止外部直接修改内部状态引用导致状态污染 */
function sanitizeClone(value: any): any {
  if (value === null || value === undefined || typeof value !== 'object') return value
  if (Array.isArray(value)) {
    return value.map((item) => sanitizeClone(item))
  }
  const cloned: Record<string, any> = {}
  for (const key of Object.keys(value)) {
    if (UNSAFE_KEYS.has(key)) continue
    cloned[key] = sanitizeClone(value[key])
  }
  return cloned
}

class AppStore {
  private state: AppStoreState = createInitialState()
  private listeners = new Set<AppStoreListener>()

  /** 获取当前只读快照 */
  getSnapshot(): AppStoreState {
    return this.state
  }

  /** 按点路径读取值，例如 "player.isPlaying" 或 "$app.user.nick_name" */
  get(path?: string): any {
    if (!path) return this.state
    const segments = parseSafePath(path)
    if (!segments) return undefined
    let current: any = this.state
    for (const seg of segments) {
      if (current == null || typeof current !== 'object') return undefined
      if (!Object.prototype.hasOwnProperty.call(current, seg)) return undefined
      current = current[seg]
    }
    return current
  }

  /**
   * 按点路径写入值（仅允许白名单顶层命名空间，不可变更新以触发 React 订阅重渲染）
   * @returns 是否写入成功
   */
  set(path: string, value: any): boolean {
    const segments = parseSafePath(path)
    if (!segments) return false

    const safeValue = sanitizeClone(value)

    // 仅更新顶层命名空间（如 set('player', { isPlaying: true })）
    if (segments.length === 1) {
      const ns = segments[0] as AppNamespace
      const nextVal = safeValue && typeof safeValue === 'object' && !Array.isArray(safeValue) ? safeValue : {}
      this.state = {
        ...this.state,
        [ns]: nextVal
      }
      this.emit()
      return true
    }

    // 不可变逐层拷贝更新嵌套路径
    const updateNested = (node: Record<string, any>, idx: number): Record<string, any> => {
      const key = segments[idx]
      const copy: Record<string, any> = node && typeof node === 'object' && !Array.isArray(node) ? { ...node } : {}
      if (idx === segments.length - 1) {
        copy[key] = safeValue
        return copy
      }
      const nextChild = Object.prototype.hasOwnProperty.call(copy, key) ? copy[key] : {}
      copy[key] = updateNested(nextChild, idx + 1)
      return copy
    }

    this.state = updateNested(this.state as any, 0) as AppStoreState
    this.emit()
    return true
  }

  /** 批量增量合并更新某个白名单命名空间（保留未变化字段的不可变引用，不深拷贝未改动字段） */
  patch(namespace: AppNamespace, patchObj: Record<string, any>): boolean {
    if (!ALLOWED_APP_NAMESPACES.has(namespace) || !patchObj || typeof patchObj !== 'object' || Array.isArray(patchObj)) {
      return false
    }
    const prevNs = this.state[namespace]
    let changed = false
    const cleanPatch: Record<string, any> = {}
    for (const key of Object.keys(patchObj)) {
      if (UNSAFE_KEYS.has(key)) continue
      const rawVal = patchObj[key]
      const nextVal = rawVal !== null && typeof rawVal === 'object' ? sanitizeClone(rawVal) : rawVal
      if (!Object.is(prevNs[key], nextVal)) {
        changed = true
      }
      cleanPatch[key] = nextVal
    }
    if (!changed) return true
    this.state = {
      ...this.state,
      [namespace]: {
        ...prevNs,
        ...cleanPatch
      }
    }
    this.emit()
    return true
  }

  /** 订阅全局状态变更，返回取消订阅函数 */
  subscribe(listener: AppStoreListener): () => void {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  /** 重置指定命名空间或全部状态（主要用于退出登录或单元测试清理） */
  reset(namespace?: AppNamespace): void {
    if (namespace) {
      if (!ALLOWED_APP_NAMESPACES.has(namespace)) return
      this.state = {
        ...this.state,
        [namespace]: {}
      }
    } else {
      this.state = createInitialState()
    }
    this.emit()
  }

  private emit(): void {
    const snapshot = this.state
    this.listeners.forEach((listener) => {
      try {
        listener(snapshot)
      } catch (err) {
        console.error('[AppStore] 订阅回调执行异常:', err)
      }
    })
  }
}

/** 跨页共享的全局状态单例 */
export const appStore = new AppStore()

/** 便捷读取函数 */
export function getAppState(path?: string): any {
  return appStore.get(path)
}

/** 便捷写入函数 */
export function setAppState(path: string, value: any): boolean {
  return appStore.set(path, value)
}

/** 便捷订阅函数 */
export function subscribeAppStore(listener: AppStoreListener): () => void {
  return appStore.subscribe(listener)
}
