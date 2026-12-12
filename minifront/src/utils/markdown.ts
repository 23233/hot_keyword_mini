// minifront/src/utils/markdown.ts
/**
 * SDUI 2.0 轻量 Markdown 编译器（纯函数、零依赖）
 * 将后端下发的 Markdown 文本编译为微信 rich-text 可直接消费的节点树。
 * 刻意不生成 HTML 字符串：节点对象的文本内容天然免转义，避免 XSS 与转义遗漏。
 * 仅覆盖内容展示所需的稳定子集（标题/段落/列表/引用/代码块/分割线/行内强调/链接/图片），
 * 表格、脚注等重排版语法不纳入，保持协议面收敛。
 */

/** rich-text 节点结构（与微信 rich-text nodes 字段对齐） */
export interface MarkdownNode {
  /** 节点类型：node 为标签节点，text 为纯文本节点 */
  type?: 'node' | 'text'
  /** 标签名（type=node 时有效） */
  name?: string
  /** 文本内容（type=text 时有效） */
  text?: string
  /** 标签属性（不含事件） */
  attrs?: Record<string, string>
  /** 子节点 */
  children?: MarkdownNode[]
}

/** 编译选项 */
export interface MarkdownParseOptions {
  /** 是否允许图片节点，默认 true；关闭后图片整体丢弃 */
  allowImages?: boolean
  /** 是否允许链接节点，默认 true；关闭后降级为纯文本 */
  allowLinks?: boolean
}

// 默认排版：贴合苹果式克制风格，颜色一律继承外层，避免与暗色模式冲突
const STYLE: Record<string, string> = {
  h1: 'font-size:22px;font-weight:600;line-height:1.35;margin:18px 0 10px;',
  h2: 'font-size:19px;font-weight:600;line-height:1.4;margin:16px 0 8px;',
  h3: 'font-size:17px;font-weight:600;line-height:1.45;margin:14px 0 8px;',
  h4: 'font-size:15px;font-weight:600;line-height:1.5;margin:12px 0 6px;',
  h5: 'font-size:14px;font-weight:600;line-height:1.5;margin:12px 0 6px;',
  h6: 'font-size:13px;font-weight:600;line-height:1.5;margin:12px 0 6px;opacity:0.72;',
  p: 'margin:0 0 10px;line-height:1.7;font-size:15px;',
  ul: 'margin:0 0 10px;padding-left:20px;',
  ol: 'margin:0 0 10px;padding-left:20px;',
  li: 'margin:3px 0;line-height:1.7;font-size:15px;',
  blockquote: 'margin:10px 0;padding:2px 0 2px 12px;border-left:3px solid rgba(142,142,147,0.45);opacity:0.82;',
  pre: 'margin:10px 0;padding:12px;border-radius:10px;background:rgba(120,120,128,0.10);overflow-x:auto;',
  code: 'font-family:ui-monospace,Menlo,Consolas,monospace;font-size:13px;background:rgba(120,120,128,0.14);padding:1px 5px;border-radius:4px;',
  a: 'color:#007aff;text-decoration:none;',
  img: 'max-width:100%;height:auto;display:block;border-radius:10px;margin:8px 0;',
  hr: 'border:none;border-top:1px solid rgba(142,142,147,0.28);margin:16px 0;',
  del: 'opacity:0.6;text-decoration:line-through;'
}

// 围栏代码块起始行：```lang 或 ~~~lang
const FENCE_RE = /^ {0,3}(`{3,}|~{3,})\s*([A-Za-z0-9_+-]*)\s*$/
// ATX 标题：# 至 ######，尾部闭合 # 可省略
const HEADING_RE = /^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$/
// 分割线：3 个及以上的 - * _（允许中间夹空格）
const HR_RE = /^ {0,3}(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$/
// 引用行
const QUOTE_RE = /^ {0,3}>\s?(.*)$/
// 无序列表项
const UL_RE = /^(\s*)[-*+]\s+(.*)$/
// 有序列表项
const OL_RE = /^(\s*)(\d{1,9})[.)]\s+(.*)$/
// 行内图片：允许 URL 中出现一层配对括号
const IMAGE_INLINE_RE = /^!\[([^\]]*)\]\(\s*((?:[^()\s]|\([^()]*\))+)(?:\s+"([^"]*)")?\s*\)/
// 行内链接
const LINK_INLINE_RE = /^\[([^\]]*)\]\(\s*((?:[^()\s]|\([^()]*\))+)(?:\s+"([^"]*)")?\s*\)/
// URL 中的控制字符（含换行与 NUL）一律拒绝
const CONTROL_CHAR_RE = /[\u0000-\u001f\u007f]/
// 显式协议前缀
const SCHEME_RE = /^[a-zA-Z][a-zA-Z0-9+.-]*:/
// 位图 data URI（仅图片放行）
const SAFE_IMAGE_DATA_RE = /^data:image\/(?:png|jpe?g|gif|webp);base64,[A-Za-z0-9+/=\s]+$/i

/**
 * 净化 Markdown 中的目标地址
 * 链接只放行 http(s)、协议相对路径与站内相对路径；图片额外放行位图 data URI。
 * 任何未知协议（javascript / vbscript / file / data:text 等）一律返回空串。
 */
export function sanitizeMarkdownUrl(raw: unknown, kind: 'link' | 'image' = 'link'): string {
  if (typeof raw !== 'string') return ''
  const url = raw.trim()
  if (!url || CONTROL_CHAR_RE.test(url)) return ''
  const lower = url.toLowerCase()
  if (lower.startsWith('data:')) {
    return kind === 'image' && SAFE_IMAGE_DATA_RE.test(url) ? url : ''
  }
  if (lower.startsWith('//')) return url
  if (SCHEME_RE.test(url)) {
    return /^https?:/i.test(url) ? url : ''
  }
  // 无协议：视为站内相对路径或纯路径
  return url
}

/** 判断某一行是否开启新的块级结构（用于段落收集的终止判定） */
function isBlockStart(line: string): boolean {
  if (!line.trim()) return true
  return FENCE_RE.test(line) || HEADING_RE.test(line) || HR_RE.test(line) || QUOTE_RE.test(line) || Boolean(matchListLine(line))
}

interface ListLine {
  /** 行首缩进空格数 */
  indent: number
  /** 是否有序列表 */
  ordered: boolean
  /** 列表项文本 */
  text: string
  /** 有序起始序号 */
  order: number
}

/** 识别列表行（分割线优先级更高，调用方需先排除 HR） */
function matchListLine(line: string): ListLine | null {
  if (HR_RE.test(line)) return null
  const ol = OL_RE.exec(line)
  if (ol) return { indent: ol[1].length, ordered: true, text: ol[3].trim(), order: Number(ol[2]) || 1 }
  const ul = UL_RE.exec(line)
  if (ul) return { indent: ul[1].length, ordered: false, text: ul[2].trim(), order: 1 }
  return null
}

/** 统计行首空格数 */
function leadingSpaces(line: string): number {
  const m = /^\s*/.exec(line)
  return m ? m[0].length : 0
}

/** 合并相邻文本节点，避免节点树碎片化（RichText 对每条文本节点都会独立建节点） */
function mergeTextNodes(nodes: MarkdownNode[]): MarkdownNode[] {
  const out: MarkdownNode[] = []
  for (const node of nodes) {
    if (!node) continue
    const prev = out[out.length - 1]
    if (node.type === 'text' && prev && prev.type === 'text' && typeof prev.text === 'string') {
      prev.text += node.text || ''
      continue
    }
    if (node.type === 'text' && !node.text) continue
    out.push(node)
  }
  return out
}

/** 查找未被反斜杠转义的闭合标记位置 */
function findClosingMarker(src: string, marker: string, from: number): number {
  let idx = src.indexOf(marker, from)
  while (idx !== -1) {
    let escapes = 0
    let p = idx - 1
    while (p >= 0 && src[p] === '\\') {
      escapes++
      p--
    }
    if (escapes % 2 === 0) return idx
    idx = src.indexOf(marker, idx + marker.length)
  }
  return -1
}

/** 强调标记的边界判定：左右不能邻接字母数字（避免 snake_case 被误判） */
function isWordChar(ch: string | undefined): boolean {
  return Boolean(ch && /[A-Za-z0-9一-龥]/.test(ch))
}

/**
 * 行内解析：粗体 / 斜体 / 删除线 / 行内代码 / 链接 / 图片 / 转义
 * 强调内部递归解析，支持粗斜体嵌套；未闭合标记原样保留。
 */
function parseInline(src: string, options: Required<MarkdownParseOptions>): MarkdownNode[] {
  const out: MarkdownNode[] = []
  let buffer = ''
  let i = 0
  const len = src.length

  const flush = () => {
    if (buffer) {
      out.push({ type: 'text', text: buffer })
      buffer = ''
    }
  }

  while (i < len) {
    const ch = src[i]

    // 1. 反斜杠转义
    if (ch === '\\' && i + 1 < len) {
      buffer += src[i + 1]
      i += 2
      continue
    }

    // 2. 行内代码
    if (ch === '`') {
      const end = findClosingMarker(src, '`', i + 1)
      if (end > i + 1) {
        flush()
        out.push({
          type: 'node',
          name: 'code',
          attrs: { style: STYLE.code },
          children: [{ type: 'text', text: src.slice(i + 1, end) }]
        })
        i = end + 1
        continue
      }
    }

    // 3. 图片
    if (ch === '!' && src[i + 1] === '[') {
      const m = IMAGE_INLINE_RE.exec(src.slice(i))
      if (m) {
        const url = sanitizeMarkdownUrl(m[2], 'image')
        if (options.allowImages && url) {
          flush()
          out.push({
            type: 'node',
            name: 'img',
            attrs: { src: url, alt: m[1] || '', style: STYLE.img }
          })
        }
        i += m[0].length
        continue
      }
    }

    // 4. 链接
    if (ch === '[') {
      const m = LINK_INLINE_RE.exec(src.slice(i))
      if (m) {
        const url = sanitizeMarkdownUrl(m[2], 'link')
        if (options.allowLinks && url) {
          flush()
          out.push({
            type: 'node',
            name: 'a',
            attrs: { href: url, style: STYLE.a },
            children: parseInline(m[1], options)
          })
        } else {
          // 地址不可信：保留可读文字，丢弃跳转语义
          flush()
          out.push(...parseInline(m[1], options))
        }
        i += m[0].length
        continue
      }
    }

    // 5. 粗斜体 ***文本***
    if (src.startsWith('***', i)) {
      const end = findClosingMarker(src, '***', i + 3)
      if (end > i + 3) {
        flush()
        out.push({
          type: 'node',
          name: 'strong',
          children: [{ type: 'node', name: 'em', children: parseInline(src.slice(i + 3, end), options) }]
        })
        i = end + 3
        continue
      }
    }

    // 6. 粗体 **文本** / __文本__
    if (src.startsWith('**', i) || src.startsWith('__', i)) {
      const marker = src.slice(i, i + 2)
      const boundaryOk = marker === '**' || !isWordChar(src[i - 1])
      const end = boundaryOk ? findClosingMarker(src, marker, i + 2) : -1
      if (end > i + 2) {
        flush()
        out.push({ type: 'node', name: 'strong', children: parseInline(src.slice(i + 2, end), options) })
        i = end + 2
        continue
      }
    }

    // 7. 删除线 ~~文本~~
    if (src.startsWith('~~', i)) {
      const end = findClosingMarker(src, '~~', i + 2)
      if (end > i + 2) {
        flush()
        out.push({
          type: 'node',
          name: 'del',
          attrs: { style: STYLE.del },
          children: parseInline(src.slice(i + 2, end), options)
        })
        i = end + 2
        continue
      }
    }

    // 8. 斜体 *文本* / _文本_（必须紧贴非空白内容，且不误伤下划线命名）
    if (ch === '*' || ch === '_') {
      const next = src[i + 1]
      const boundaryOk = ch === '*' ? true : !isWordChar(src[i - 1])
      if (boundaryOk && next && !/\s/.test(next) && next !== ch) {
        const end = findClosingMarker(src, ch, i + 1)
        if (end > i + 1 && !/\s/.test(src[end - 1])) {
          const after = src[end + 1]
          if (ch === '*' || !isWordChar(after)) {
            flush()
            out.push({ type: 'node', name: 'em', children: parseInline(src.slice(i + 1, end), options) })
            i = end + 1
            continue
          }
        }
      }
    }

    buffer += ch
    i++
  }

  flush()
  return mergeTextNodes(out)
}

/** 组装段落节点：多行之间插入 br，避免中文内容出现多余空格 */
function buildParagraph(lines: string[], options: Required<MarkdownParseOptions>): MarkdownNode {
  const children: MarkdownNode[] = []
  lines.forEach((line, idx) => {
    if (idx > 0) children.push({ type: 'node', name: 'br' })
    children.push(...parseInline(line, options))
  })
  return { type: 'node', name: 'p', attrs: { style: STYLE.p }, children: mergeTextNodes(children) }
}

/** 递归解析列表块，返回列表节点与下一个待处理行号 */
function parseListBlock(
  lines: string[],
  start: number,
  options: Required<MarkdownParseOptions>
): { node: MarkdownNode; next: number } | null {
  const head = matchListLine(lines[start])
  if (!head) return null

  const baseIndent = head.indent
  const ordered = head.ordered
  const items: MarkdownNode[] = []
  let currentChildren: MarkdownNode[] = []
  let itemStarted = false
  let i = start

  const pushItem = () => {
    if (!itemStarted) return
    items.push({ type: 'node', name: 'li', attrs: { style: STYLE.li }, children: currentChildren })
    currentChildren = []
    itemStarted = false
  }

  while (i < lines.length) {
    const raw = lines[i]

    // 空行：向后预判，仍属于本列表则跳过，否则结束
    if (!raw.trim()) {
      let j = i + 1
      while (j < lines.length && !lines[j].trim()) j++
      const ahead = j < lines.length ? matchListLine(lines[j]) : null
      if (ahead && ahead.indent >= baseIndent) {
        i++
        continue
      }
      break
    }

    const item = matchListLine(raw)
    if (item && item.indent === baseIndent) {
      // 标记类型切换（ul ↔ ol）视为新列表，交回上层
      if (item.ordered !== ordered) break
      pushItem()
      currentChildren.push(...parseInline(item.text, options))
      itemStarted = true
      i++
      continue
    }

    if (item && item.indent > baseIndent) {
      // 更高缩进：嵌套子列表
      const sub = parseListBlock(lines, i, options)
      if (!sub) break
      currentChildren.push(sub.node)
      i = sub.next
      continue
    }

    // 非列表续行：缩进更深时作为当前项的软换行内容
    if (itemStarted && leadingSpaces(raw) > baseIndent) {
      currentChildren.push({ type: 'node', name: 'br' })
      currentChildren.push(...parseInline(raw.trim(), options))
      i++
      continue
    }

    break
  }

  pushItem()
  if (items.length === 0) return null

  const attrs: Record<string, string> = { style: ordered ? STYLE.ol : STYLE.ul }
  if (ordered && head.order > 1) attrs.start = String(head.order)
  const node: MarkdownNode = { type: 'node', name: ordered ? 'ol' : 'ul', attrs, children: items }
  return { node, next: i }
}

/**
 * 编译 Markdown 文本为 RichText 节点数组
 * 空输入、纯空白输入与非法类型一律返回空数组，调用方可直接作为空态判定。
 */
export function parseMarkdown(source: string, options: MarkdownParseOptions = {}): MarkdownNode[] {
  if (typeof source !== 'string' || !source.trim()) return []
  const opts: Required<MarkdownParseOptions> = {
    allowImages: options.allowImages !== false,
    allowLinks: options.allowLinks !== false
  }
  const lines = source.replace(/\r\n?/g, '\n').replace(/\t/g, '  ').split('\n')
  const nodes: MarkdownNode[] = []
  let i = 0

  while (i < lines.length) {
    const line = lines[i]
    if (!line.trim()) {
      i++
      continue
    }

    // 围栏代码块：内部内容不参与任何 Markdown 解析
    const fence = FENCE_RE.exec(line)
    if (fence) {
      const markerChar = fence[1][0]
      const markerLen = fence[1].length
      const closing = new RegExp(`^ {0,3}${markerChar === '`' ? '`' : '~'}{${markerLen},}\\s*$`)
      const body: string[] = []
      i++
      while (i < lines.length) {
        if (closing.test(lines[i])) {
          i++
          break
        }
        body.push(lines[i])
        i++
      }
      nodes.push({
        type: 'node',
        name: 'pre',
        attrs: { style: STYLE.pre },
        children: [{ type: 'node', name: 'code', children: [{ type: 'text', text: body.join('\n') }] }]
      })
      continue
    }

    // 标题
    const heading = HEADING_RE.exec(line)
    if (heading) {
      const level = heading[1].length
      nodes.push({
        type: 'node',
        name: `h${level}`,
        attrs: { style: STYLE[`h${level}`] },
        children: parseInline(heading[2], opts)
      })
      i++
      continue
    }

    // 分割线
    if (HR_RE.test(line)) {
      nodes.push({ type: 'node', name: 'hr', attrs: { style: STYLE.hr } })
      i++
      continue
    }

    // 引用块：递归编译内部内容，支持嵌套的段落与列表
    if (QUOTE_RE.test(line)) {
      const body: string[] = []
      while (i < lines.length) {
        const q = QUOTE_RE.exec(lines[i])
        if (!q) break
        body.push(q[1])
        i++
      }
      nodes.push({
        type: 'node',
        name: 'blockquote',
        attrs: { style: STYLE.blockquote },
        children: parseMarkdown(body.join('\n'), opts)
      })
      continue
    }

    // 列表
    if (matchListLine(line)) {
      const list = parseListBlock(lines, i, opts)
      if (list) {
        nodes.push(list.node)
        i = list.next
        continue
      }
    }

    // 普通段落：收集到空行或下一个块级结构为止
    const para: string[] = [line.trim()]
    i++
    while (i < lines.length && !isBlockStart(lines[i])) {
      para.push(lines[i].trim())
      i++
    }
    nodes.push(buildParagraph(para, opts))
  }

  return nodes
}
