// minifront/tests/markdown.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import { parseMarkdown, sanitizeMarkdownUrl } from '../src/utils/markdown.ts'

/** 剥掉样式属性，聚焦结构断言，避免样式微调打碎用例 */
function stripStyle(node: any): any {
  if (Array.isArray(node)) return node.map(stripStyle)
  if (!node || typeof node !== 'object') return node
  const out: any = {}
  for (const [k, v] of Object.entries(node)) {
    if (k === 'attrs') {
      const attrs = { ...(v as Record<string, string>) }
      delete attrs.style
      if (Object.keys(attrs).length > 0) out.attrs = attrs
      continue
    }
    out[k] = stripStyle(v)
  }
  return out
}

function slice(src: string, opts?: any) {
  return stripStyle(parseMarkdown(src, opts))
}

test('标题：h1-h6 按层级输出且行内语法生效', () => {
  assert.deepEqual(slice('# 一级 **粗**'), [
    { type: 'node', name: 'h1', children: [{ type: 'text', text: '一级 ' }, { type: 'node', name: 'strong', children: [{ type: 'text', text: '粗' }] }] }
  ])
  assert.equal(slice('###### 六级')[0].name, 'h6')
  // 7 个 # 不是标题
  assert.equal(slice('####### 不是标题')[0].name, 'p')
})

test('段落：连续行用 br 软换行连接，段间空行切分', () => {
  assert.deepEqual(slice('第一行\n第二行\n\n第二段'), [
    {
      type: 'node',
      name: 'p',
      children: [
        { type: 'text', text: '第一行' },
        { type: 'node', name: 'br' },
        { type: 'text', text: '第二行' }
      ]
    },
    { type: 'node', name: 'p', children: [{ type: 'text', text: '第二段' }] }
  ])
})

test('行内语法：粗体、斜体、删除线、行内代码、链接、图片', () => {
  const nodes = slice('**加粗** *斜体* ~~删除~~ `code` [官网](https://a.com) ![图](https://a.com/x.png)')
  const p = nodes[0]
  assert.equal(p.name, 'p')
  assert.equal(p.children[0].name, 'strong')
  assert.equal(p.children[2].name, 'em')
  assert.equal(p.children[4].name, 'del')
  assert.equal(p.children[6].name, 'code')
  assert.equal(p.children[6].children[0].text, 'code')
  assert.equal(p.children[8].name, 'a')
  assert.equal(p.children[8].attrs.href, 'https://a.com')
  assert.equal(p.children[10].name, 'img')
  assert.equal(p.children[10].attrs.src, 'https://a.com/x.png')
})

test('行内语法：下划线强调不误伤 snake_case', () => {
  const nodes = slice('file_name_here 和 _强调_')
  const p = nodes[0]
  assert.equal(p.children[0].text, 'file_name_here 和 ')
  assert.equal(p.children[1].name, 'em')
  assert.equal(p.children[1].children[0].text, '强调')
})

test('行内语法：反斜杠转义、嵌套粗斜体、未闭合标记按原文保留', () => {
  const escaped = slice('\\*不是斜体\\*')
  assert.deepEqual(escaped[0].children, [{ type: 'text', text: '*不是斜体*' }])

  const nested = slice('***重点***')
  assert.equal(nested[0].children[0].name, 'strong')
  assert.equal(nested[0].children[0].children[0].name, 'em')

  const unclosed = slice('**未闭合')
  assert.deepEqual(unclosed[0].children, [{ type: 'text', text: '**未闭合' }])
})

test('列表：无序、有序、嵌套与多段落', () => {
  const ul = slice('- 甲\n- 乙\n  - 乙一\n- 丙')
  assert.equal(ul.length, 1)
  assert.equal(ul[0].name, 'ul')
  assert.equal(ul[0].children.length, 3)
  const second = ul[0].children[1]
  assert.equal(second.name, 'li')
  assert.equal(second.children[1].name, 'ul')
  assert.equal(second.children[1].children[0].children[0].text, '乙一')

  const ol = slice('1. 第一步\n2. 第二步')
  assert.equal(ol[0].name, 'ol')
  assert.equal(ol[0].children.length, 2)

  // 列表后紧跟普通段落必须切分
  const tail = slice('- 项\n后续段落')
  assert.equal(tail.length, 2)
  assert.equal(tail[1].name, 'p')
})

test('引用与代码块：结构正确且代码块保留原始换行与特殊字符', () => {
  const quote = slice('> 引用 **内容**\n> 第二行')
  assert.equal(quote[0].name, 'blockquote')
  assert.equal(quote[0].children[0].name, 'p')
  assert.equal(quote[0].children[0].children[1].name, 'strong')

  const code = slice('```go\nif a < b && c > d {\n  return\n}\n```')
  assert.equal(code.length, 1)
  assert.equal(code[0].name, 'pre')
  assert.equal(code[0].children[0].name, 'code')
  assert.equal(code[0].children[0].children[0].text, 'if a < b && c > d {\n  return\n}')
  // 代码块内的 markdown 标记不得被解析
  const literal = slice('```\n**不是粗体**\n```')
  assert.equal(literal[0].children[0].children[0].text, '**不是粗体**')
})

test('分割线：三个及以上 - * _ 识别为 hr，普通短横线仍为列表', () => {
  assert.equal(slice('---')[0].name, 'hr')
  assert.equal(slice('***')[0].name, 'hr')
  assert.equal(slice('___')[0].name, 'hr')
  assert.equal(slice('- 文本')[0].name, 'ul')
  // 少于三个不是分割线
  assert.equal(slice('--')[0].name, 'p')
})

test('危险链接：javascript / data / 未知协议一律剔除，图片仅放行位图 data URI', () => {
  assert.equal(sanitizeMarkdownUrl('javascript:alert(1)'), '')
  assert.equal(sanitizeMarkdownUrl('JavaScript:alert(1)'), '')
  assert.equal(sanitizeMarkdownUrl('vbscript:msgbox'), '')
  assert.equal(sanitizeMarkdownUrl('data:text/html;base64,PHN2Zz4='), '')
  assert.equal(sanitizeMarkdownUrl('data:image/png;base64,AAAA', 'image'), 'data:image/png;base64,AAAA')
  assert.equal(sanitizeMarkdownUrl('data:image/svg+xml;base64,AAAA', 'image'), '')
  assert.equal(sanitizeMarkdownUrl('ftp://a.com/x'), '')
  assert.equal(sanitizeMarkdownUrl('https://a.com/x'), 'https://a.com/x')
  assert.equal(sanitizeMarkdownUrl('/pages/a'), '/pages/a')
  assert.equal(sanitizeMarkdownUrl('  https://a.com  '), 'https://a.com')

  const nodes = slice('[坏链接](javascript:alert(1))')
  // 危险链接降级为纯文本，不产出 a 节点
  assert.deepEqual(nodes[0].children, [{ type: 'text', text: '坏链接' }])

  const blockedImg = slice('![坏图](javascript:alert(1))')
  assert.deepEqual(blockedImg[0].children, [])
})

test('allowImages / allowLinks 关闭后降级为纯文本', () => {
  const noImg = slice('前 ![图](https://a.com/x.png) 后', { allowImages: false })
  // 图片整体丢弃后，前后文本合并为单条文本节点
  assert.deepEqual(noImg[0].children, [{ type: 'text', text: '前  后' }])

  const noLink = slice('[官网](https://a.com)', { allowLinks: false })
  assert.deepEqual(noLink[0].children, [{ type: 'text', text: '官网' }])
})

test('空输入与纯空白输入返回空数组', () => {
  assert.deepEqual(parseMarkdown(''), [])
  assert.deepEqual(parseMarkdown('   \n\n  '), [])
  assert.deepEqual(parseMarkdown(null as any), [])
})

test('连续文本节点合并，避免节点树碎片化', () => {
  const nodes = slice('纯文本没有标记')
  assert.deepEqual(nodes[0].children, [{ type: 'text', text: '纯文本没有标记' }])
})
