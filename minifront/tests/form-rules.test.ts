// minifront/tests/form-rules.test.ts
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  getFormValue,
  isEmptyFormValue,
  normalizeFieldRules,
  validateFormFields
} from '../src/utils/formRules.ts'

test('normalizeFieldRules 过滤非法规则并收敛字段类型', () => {
  const rules = normalizeFieldRules([
    { key: 'name', label: '昵称', required: true, max_length: '12' },
    { key: '', required: true },
    null,
    { key: '__proto__', required: true },
    { key: 'age', min: 1, max: 99, message: '年龄不合法' }
  ])
  assert.equal(rules.length, 2)
  assert.equal(rules[0].key, 'name')
  assert.equal(rules[0].max_length, 12)
  assert.equal(rules[0].label, '昵称')
  assert.equal(rules[1].min, 1)
  assert.equal(rules[1].max, 99)
  assert.equal(rules[1].message, '年龄不合法')

  // 非数组输入安全返回空规则
  assert.deepEqual(normalizeFieldRules(undefined), [])
  assert.deepEqual(normalizeFieldRules({ key: 'x' }), [])
})

test('isEmptyFormValue 覆盖字符串、数组、对象与数字 0', () => {
  assert.equal(isEmptyFormValue(undefined), true)
  assert.equal(isEmptyFormValue(null), true)
  assert.equal(isEmptyFormValue(''), true)
  assert.equal(isEmptyFormValue('   '), true)
  assert.equal(isEmptyFormValue([]), true)
  assert.equal(isEmptyFormValue('x'), false)
  assert.equal(isEmptyFormValue(0), false)
  assert.equal(isEmptyFormValue(false), false)
  assert.equal(isEmptyFormValue(['a']), false)
})

test('必填校验：空值与纯空白均拦截，非必填空值跳过后续规则', () => {
  const rules = normalizeFieldRules([
    { key: 'name', label: '昵称', required: true },
    { key: 'memo', label: '备注', min_length: 3 }
  ])
  const missing = validateFormFields(rules, {})
  assert.equal(missing.valid, false)
  assert.equal(missing.errors.name, '昵称不能为空')
  assert.equal(missing.errors.memo, undefined)

  const blank = validateFormFields(rules, { name: '   ' })
  assert.equal(blank.valid, false)

  // 非必填留空不报错
  assert.equal(validateFormFields(rules, { name: '小A' }).valid, true)
})

test('长度校验：按字符数（含 emoji 代理对）统计', () => {
  const rules = normalizeFieldRules([{ key: 'code', label: '邀请码', min_length: 2, max_length: 4 }])
  assert.equal(validateFormFields(rules, { code: 'A' }).errors.code, '邀请码至少 2 个字符')
  assert.equal(validateFormFields(rules, { code: 'ABCDE' }).errors.code, '邀请码最多 4 个字符')
  assert.equal(validateFormFields(rules, { code: '🎵🎵' }).valid, true)
  // 代理对按 1 个字符计算
  assert.equal(validateFormFields(rules, { code: '🎵' }).valid, false)
})

test('数值区间：非数字报错，越界报错，边界值通过', () => {
  const rules = normalizeFieldRules([{ key: 'count', label: '数量', type: 'number', min: 1, max: 99 }])
  assert.equal(validateFormFields(rules, { count: 'abc' }).errors.count, '数量必须是数字')
  assert.equal(validateFormFields(rules, { count: 0 }).errors.count, '数量不能小于 1')
  assert.equal(validateFormFields(rules, { count: 100 }).errors.count, '数量不能大于 99')
  assert.equal(validateFormFields(rules, { count: 1 }).valid, true)
  assert.equal(validateFormFields(rules, { count: '99' }).valid, true)
})

test('格式校验：内置 email / phone / url / integer 与自定义 pattern', () => {
  const rules = normalizeFieldRules([
    { key: 'mail', label: '邮箱', format: 'email' },
    { key: 'phone', label: '手机号', format: 'phone' },
    { key: 'site', label: '网址', format: 'url' },
    { key: 'num', label: '整数', format: 'integer' },
    { key: 'pwd', label: '密码', pattern: '^[A-Za-z0-9]{6,}$' }
  ])
  assert.equal(validateFormFields(rules, { mail: 'a@b.com' }).valid, true)
  assert.equal(validateFormFields(rules, { mail: 'a@b' }).errors.mail, '邮箱格式不正确')
  assert.equal(validateFormFields(rules, { phone: '13800138000' }).valid, true)
  assert.equal(validateFormFields(rules, { phone: '1380013800' }).errors.phone, '手机号格式不正确')
  assert.equal(validateFormFields(rules, { site: 'https://a.com/x' }).valid, true)
  assert.equal(validateFormFields(rules, { site: 'a.com' }).errors.site, '网址格式不正确')
  assert.equal(validateFormFields(rules, { num: '-12' }).valid, true)
  assert.equal(validateFormFields(rules, { num: '1.5' }).errors.num, '整数格式不正确')
  assert.equal(validateFormFields(rules, { pwd: 'abc123' }).valid, true)
  assert.equal(validateFormFields(rules, { pwd: 'abc' }).errors.pwd, '密码格式不正确')
})

test('自定义 message 覆盖默认文案，且非法正则不抛异常', () => {
  const rules = normalizeFieldRules([
    { key: 'a', label: '字段A', required: true, message: '请先填写字段A' },
    { key: 'b', label: '字段B', pattern: '([' }
  ])
  const result = validateFormFields(rules, { b: '任意' })
  assert.equal(result.errors.a, '请先填写字段A')
  // 正则无法编译时视为无约束，不得中断校验
  assert.equal(result.errors.b, undefined)
})

test('多字段错误按规则顺序返回，全部通过时 errors 为空对象', () => {
  const rules = normalizeFieldRules([
    { key: 'a', label: '甲', required: true },
    { key: 'b', label: '乙', required: true }
  ])
  const bad = validateFormFields(rules, {})
  assert.deepEqual(bad.list.map((item) => item.key), ['a', 'b'])
  assert.equal(bad.valid, false)

  const ok = validateFormFields(rules, { a: '1', b: '2' })
  assert.equal(ok.valid, true)
  assert.deepEqual(ok.errors, {})
  assert.deepEqual(ok.list, [])
})

test('getFormValue 支持点号路径且阻断原型链', () => {
  const state = { user: { name: '小A' }, plain: 'x' }
  assert.equal(getFormValue(state, 'user.name'), '小A')
  assert.equal(getFormValue(state, 'plain'), 'x')
  assert.equal(getFormValue(state, 'user.missing'), undefined)
  assert.equal(getFormValue(state, '__proto__.toString'), undefined)
  assert.equal(getFormValue(state, 'user.__proto__'), undefined)
  assert.equal(getFormValue(undefined, 'a'), undefined)
})
