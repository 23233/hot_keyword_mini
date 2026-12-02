// minifront/tests/pipes.test.mjs
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import test from 'node:test'
import ts from 'typescript'

function loadPipes() {
  const condExports = {}
  const condSource = readFileSync(new URL('../src/utils/condition.ts', import.meta.url), 'utf8')
  const condJs = ts.transpileModule(condSource, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 }
  }).outputText
  vm.runInNewContext(condJs, { exports: condExports, console })

  const exports = {}
  const source = readFileSync(new URL('../src/utils/pipes.ts', import.meta.url), 'utf8')
  const js = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 }
  }).outputText
  vm.runInNewContext(js, {
    exports,
    console,
    require: (id) => {
      if (id === './condition') return condExports
      throw new Error(`unexpected require: ${id}`)
    }
  })
  return exports
}

test('format_wan 正确格式化万/亿与小数边界', () => {
  const { applyPipe } = loadPipes()
  assert.equal(applyPipe(999, 'format_wan'), '999')
  assert.equal(applyPipe(10000, 'format_wan'), '1万')
  assert.equal(applyPipe(12500, 'format_wan'), '1.3万')
  assert.equal(applyPipe(12500, 'format_wan', '2'), '1.25万')
  assert.equal(applyPipe(150000000, 'format_wan'), '1.5亿')
  assert.equal(applyPipe(-23000, 'format_wan'), '-2.3万')
  assert.equal(applyPipe('not-a-num', 'format_wan'), 'not-a-num')
})

test('format_number 正确添加千分位与小数位', () => {
  const { applyPipe } = loadPipes()
  assert.equal(applyPipe(1234567, 'format_number'), '1,234,567')
  assert.equal(applyPipe(1234.5, 'format_number', 2), '1,234.50')
  assert.equal(applyPipe(null, 'format_number'), '')
})

test('format_date 兼容 ISO 与时间戳并支持自定义格式', () => {
  const { applyPipe } = loadPipes()
  assert.equal(applyPipe('2026-05-09T08:07:06', 'format_date'), '2026-05-09')
  assert.equal(applyPipe('2026-05-09T08:07:06', 'format_date', 'YYYY/MM/DD HH:mm:ss'), '2026/05/09 08:07:06')
  assert.equal(applyPipe('invalid', 'format_date'), 'invalid')
})

test('format_duration 正确转换 mm:ss 与 HH:mm:ss', () => {
  const { applyPipe } = loadPipes()
  assert.equal(applyPipe(0, 'format_duration'), '00:00')
  assert.equal(applyPipe(-10, 'format_duration'), '00:00')
  assert.equal(applyPipe(125, 'format_duration'), '02:05')
  assert.equal(applyPipe(3661, 'format_duration'), '01:01:01')
})

test('length / join / default / map_label / date_diff_days 行为正确', () => {
  const { applyPipe } = loadPipes()
  assert.equal(applyPipe([1, 2, 3], 'length'), 3)
  assert.equal(applyPipe('你好🚀', 'length'), 3)
  assert.equal(applyPipe({ a: 1, b: 2 }, 'length'), 2)
  assert.equal(applyPipe(null, 'length'), 0)

  assert.equal(applyPipe(['A', 'B', 'C'], 'join', ' / '), 'A / B / C')
  assert.equal(applyPipe(['A', null, 'B'], 'join'), 'A / B')

  assert.equal(applyPipe('', 'default', '暂无'), '暂无')
  assert.equal(applyPipe([], 'default', '空列表'), '空列表')
  assert.equal(applyPipe({}, 'default', '空对象'), '空对象')
  assert.equal(applyPipe(undefined, 'default', '0'), '0')
  assert.equal(applyPipe('已有值', 'default', '暂无'), '已有值')

  assert.equal(applyPipe('active', 'map_label', 'active=进行中,done=已完成'), '进行中')
  assert.equal(applyPipe('done', 'map_label', { active: '进行中', done: '已完成' }), '已完成')
  assert.equal(applyPipe('unknown', 'map_label', { active: '进行中' }), 'unknown')
  // 原型链键必须被阻断
  assert.equal(applyPipe('toString', 'map_label', { active: '进行中' }), 'toString')

  assert.equal(applyPipe('2026-11-01', 'date_diff_days', '2026-11-03'), 3)
  assert.equal(applyPipe('2026-11-01,2026-11-01', 'date_diff_days'), 1)
  assert.equal(applyPipe({ start_date: '2026-11-01', end_date: '2026-11-03' }, 'date_diff_days'), 3)
  assert.equal(applyPipe('invalid', 'date_diff_days', '2026-11-03'), 0)
})

test('applyPipes 与 evaluatePipeExpression 链式求值及未知管道安全兜底', () => {
  const { applyPipes, evaluatePipeExpression } = loadPipes()
  assert.equal(applyPipes(undefined, ['default:12500', 'format_wan']), '1.3万')
  assert.equal(applyPipes('ok', ['unknown_pipe', '__proto__']), 'ok')

  const data = { views: 25600, status: '' }
  const out1 = evaluatePipeExpression('$data.views | format_wan', (p) => (p === '$data.views' ? data.views : undefined))
  assert.equal(out1, '2.6万')
  const out2 = evaluatePipeExpression("$data.status | default:'未开始'", (p) => (p === '$data.status' ? data.status : undefined))
  assert.equal(out2, '未开始')
})

test('format_date 兼容 iOS 日期格式，resolvePipeArg 跳过带引号字面量且仅对 filter_eq 拆解 key=$path', () => {
  const { applyPipe, applyPipes } = loadPipes()
  assert.equal(applyPipe('2026-03-08 09:05:00', 'format_date', 'YYYY/MM/DD HH:mm'), '2026/03/08 09:05')

  const ctx = { '$state.tab': 'vip' }
  const resolve = (p) => ctx[p]
  assert.equal(applyPipes('', ["default:'$state.tab'"], resolve), '$state.tab')
  assert.equal(applyPipes('a', ['map_label:a=$state.tab'], resolve), '$state.tab')
  assert.deepEqual(
    applyPipes([{ type: 'vip', id: 1 }, { type: 'free', id: 2 }], ['filter_eq:type=$state.tab'], resolve),
    [{ type: 'vip', id: 1 }]
  )
  // 纯 YYYY-MM-DD 按本地时区解析，避免负时区跨日偏移
  assert.equal(applyPipe('2026-05-01', 'format_date', 'YYYY-MM-DD'), '2026-05-01')
  // 非法作用域未引号字面量（如 $99）不被误当路径求值
  assert.equal(applyPipes('', ['default:$99'], resolve), '$99')
})

test('SDUI 2.0 封板：新增 12 个安全管道（货币/相对时间/脱敏/字符串/四则/排序）', () => {
  const { applyPipe } = loadPipes()
  assert.equal(applyPipe(1234.5, 'format_currency'), '¥1,234.50')
  assert.equal(applyPipe(1234.5, 'format_currency', '$,0'), '$1,235')
  assert.equal(applyPipe('2026-01-01 10:00:00', 'relative_time', '2026-01-01 10:05:00'), '5分钟前')
  assert.equal(applyPipe('2026-01-01 10:00:00', 'relative_time', '2026-01-01 12:00:00'), '2小时前')
  assert.equal(applyPipe('2026-01-01 10:00:00', 'relative_time', '2026-01-04 10:00:00'), '3天前')
  assert.equal(applyPipe('13812345678', 'mask_phone'), '138****5678')
  assert.equal(applyPipe('  hello  ', 'trim'), 'hello')
  assert.equal(applyPipe('hello', 'upper'), 'HELLO')
  assert.equal(applyPipe('HELLO', 'lower'), 'hello')
  assert.equal(applyPipe('a-b-c', 'replace', '-,_'), 'a_b_c')
  assert.equal(applyPipe(10, 'add', 5), 15)
  assert.equal(applyPipe(10, 'sub', 3), 7)
  assert.equal(applyPipe(4, 'mul', 2.5), 10)
  assert.equal(applyPipe(10, 'div', 4), 2.5)
  assert.equal(applyPipe(10, 'div', 0), 0)
  const list = [{ id: 1, score: 20 }, { id: 2, score: 50 }, { id: 3, score: 10 }]
  assert.deepEqual(Array.from(applyPipe(list, 'sort_by', 'score,desc').map((x) => x.id)), [2, 1, 3])
  assert.deepEqual(list.map((x) => x.id), [1, 2, 3], 'sort_by 不得修改原数组')
})

test('R5 终验：format_currency:0 小数位解析、-0.00 归零与四则运算有限数兜底', () => {
  const { applyPipe, evaluatePipeExpression } = loadPipes()
  // format_currency:0 把无逗号纯数字串当作小数位数，保留默认货币符号 ¥
  assert.equal(applyPipe(1234.5, 'format_currency', '0'), '¥1,235')
  assert.equal(evaluatePipeExpression('$data.price | format_currency:0', () => 99.6), '¥100')
  // -0.00 / -0.004 归零不出现负零
  assert.equal(applyPipe(-0.004, 'format_currency'), '¥0.00')
  assert.equal(applyPipe(-0, 'format_currency', '0'), '¥0')
  // 四则运算溢出或非有限结果归零
  assert.equal(applyPipe(Number.MAX_VALUE, 'add', Number.MAX_VALUE), 0)
  assert.equal(applyPipe(-Number.MAX_VALUE, 'sub', Number.MAX_VALUE), 0)
  assert.equal(applyPipe(Number.MAX_VALUE, 'mul', 2), 0)
  assert.equal(applyPipe(Number.MAX_VALUE, 'div', 1e-308), 0)
})
