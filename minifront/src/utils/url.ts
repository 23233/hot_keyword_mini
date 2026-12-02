// url.ts

/** 安全解码 URL 组件，遇到非法百分号编码时保留原串不抛异常。 */
function safeDecodeURIComponent(raw: string): string {
  try {
    return decodeURIComponent(raw)
  } catch {
    return raw
  }
}

/** 在目标路径或查询串中设置参数，保留原 query/hash 并覆盖同名键。 */
export function setUrlQueryParams(target: string, params: Record<string, string>): string {
  const hashIdx = target.indexOf('#')
  const beforeHash = hashIdx >= 0 ? target.slice(0, hashIdx) : target
  const hash = hashIdx >= 0 ? target.slice(hashIdx + 1) : ''
  const queryIdx = beforeHash.indexOf('?')
  const pathPart = queryIdx >= 0 ? beforeHash.slice(0, queryIdx) : beforeHash
  const rawQuery = queryIdx >= 0 ? beforeHash.slice(queryIdx + 1) : ''
  const entries = new Map<string, string>()
  rawQuery.split('&').filter(Boolean).forEach((pair) => {
    const [rawKey, ...rest] = pair.split('=')
    entries.set(safeDecodeURIComponent(rawKey), rest.join('='))
  })
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && String(value) !== '') {
      entries.set(key, encodeURIComponent(String(value)))
    }
  })
  const query = Array.from(entries.entries())
    .map(([key, value]) => `${encodeURIComponent(key)}=${value}`)
    .join('&')
  return `${pathPart}${query ? `?${query}` : ''}${hash ? `#${hash}` : ''}`
}


/** 在纯查询串（不带 ? 前缀）中设置参数，供朋友圈分享 query 使用。 */
export function setQueryStringParams(query: string, params: Record<string, string>): string {
  const normalized = query.startsWith('?') ? query.slice(1) : query
  return setUrlQueryParams(`?${normalized}`, params).replace(/^\?/, '')
}
