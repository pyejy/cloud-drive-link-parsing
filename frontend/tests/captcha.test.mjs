import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'

// 执行生产 TypeScript，沿用项目已有编译器，不引入测试依赖。
const source = readFileSync(new URL('../src/captcha.ts', import.meta.url), 'utf8')
const js = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } }).outputText
const { CaptchaInbox } = await import(`data:text/javascript;base64,${Buffer.from(js).toString('base64')}`)
const prompt = (id) => ({ id, provider: 'baidu', prompt: id, image: 'data:image/png;base64,fixture', expiresAt: Date.now() + 10000 })
const state = () => ({ pending: [], code: '', error: '', busy: false })
function deferred() {
  let resolve
  const promise = new Promise((r) => { resolve = r })
  return { promise, resolve }
}

test('轮询保留当前输入，切换请求清空旧验证码', async () => {
  const s = state()
  let pending = [prompt('a'), prompt('b')]
  const api = { PendingCaptchas: async () => pending, SubmitCaptcha: async (id, code) => {
    assert.equal(id, 'a'); assert.equal(code, 'ABC'); pending = [prompt('b')]
  } }
  const inbox = new CaptchaInbox(api, s, String)
  await inbox.poll()
  s.code = ' ABC '
  await inbox.poll()
  assert.equal(s.code, ' ABC ')
  await inbox.answer()
  assert.equal(s.pending[0].id, 'b')
  assert.equal(s.code, '')
})

test('并发旧轮询不能把已经提交的弹窗重新显示', async () => {
  const s = state(); s.pending = [prompt('a')]; s.code = 'ABC'
  const stale = deferred()
  let polls = 0; let submits = 0
  const inbox = new CaptchaInbox({
    PendingCaptchas: () => ++polls === 1 ? stale.promise : Promise.resolve([]),
    SubmitCaptcha: async () => { submits++ },
  }, s, String)
  const poll = inbox.poll()
  await inbox.answer()
  stale.resolve([prompt('a')])
  await poll
  assert.equal(submits, 1)
  assert.deepEqual(s.pending, [])
})

test('提交中不会重复提交或误取消；取消精确针对当前请求', async () => {
  const s = state(); s.pending = [prompt('a'), prompt('b')]; s.code = 'ABC'
  const submit = deferred(); const canceled = []; let submits = 0
  const inbox = new CaptchaInbox({
    PendingCaptchas: async () => s.pending,
    SubmitCaptcha: () => { submits++; return submit.promise },
    CancelCaptcha: async (id) => { canceled.push(id) },
  }, s, String)
  const first = inbox.answer()
  await inbox.answer()
  await inbox.answer(true)
  assert.equal(submits, 1); assert.deepEqual(canceled, [])
  submit.resolve(); await first
  await inbox.answer(true)
  assert.deepEqual(canceled, ['b'])
  assert.deepEqual(s.pending, [])
})

test('无效输入不发送；后端失效错误可显示；卸载后忽略迟到的轮询', async () => {
  const s = state(); s.pending = [prompt('a')]
  const late = deferred(); let submits = 0
  const inbox = new CaptchaInbox({
    PendingCaptchas: () => late.promise,
    SubmitCaptcha: async () => { submits++; throw new Error('验证码已失效') },
  }, s, (e) => e.message)
  await inbox.answer(); assert.equal(submits, 0); assert.match(s.error, /请输入/)
  s.code = 'ABC'
  const answer = inbox.answer()
  // answer 会尝试新轮询；等待微任务让它进入该阶段。
  await Promise.resolve(); await Promise.resolve()
  assert.equal(s.error, '验证码已失效')
  inbox.stop()
  late.resolve([prompt('late')]); await answer
  assert.equal(s.pending[0].id, 'a')
})
