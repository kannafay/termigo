import assert from 'node:assert/strict'
import test from 'node:test'
import { diagnostic, startDiagnostics } from '../src/crash.ts'

const origin = 'http://localhost:9245'

test('diagnostics keep only local module locations and known exception types', () => {
  const error = new TypeError('private text')
  error.stack = [
    'TypeError: private text',
    '    at View (http://localhost:9245/src/components/HomeView.vue?t=secret:123:8)',
    '    at http://localhost:9245/assets/app-ABcd.js:34:19',
    '    at https://other.test/src/secret.ts:2:9',
    '    at file:///D:/secret.js:16:22',
    '    at http://localhost:9245/data/secret.ts:2:9',
    '    at http://localhost:9245/src/secret%20data.ts:2:9',
  ].join('\n')
  assert.deepEqual(diagnostic(error, origin), {
    kind: 'TypeError',
    frames: ['HomeView.vue:123:8', 'app-ABcd.js:34:19'],
  })
  error.name = 'private name'
  error.stack = 'ignored\n' + ('    at ' + origin + '/src/file.ts:34:19\n').repeat(50)
  assert.deepEqual(diagnostic(error, origin), { kind: 'Error', frames: Array(16).fill('file.ts:34:19') })
  for (const reason of [null, 'secret', { stack: 'some text' }]) {
    assert.deepEqual(diagnostic(reason, origin), { kind: 'Error', frames: [] })
  }
})

test('browser, Vue and startup errors are rate limited and handlers detach on reload', ctx => {
  ctx.mock.timers.enable({ apis: ['Date'], now: 10000 })
  globalThis.window = new EventTarget()
  globalThis.location = { origin }
  const reports = []
  const handlers = startDiagnostics(async (...args) => { reports.push(args) })
  ctx.after(() => {
    handlers.stop()
    delete globalThis.window
    delete globalThis.location
  })
  const app = { config: {} }
  handlers.install(app)
  const script = () => window.dispatchEvent(Object.assign(new Event('error'), { error: new Error('secret') }))
  const rejection = () => window.dispatchEvent(Object.assign(new Event('unhandledrejection'), { reason: 'secret' }))
  handlers.startup(new SyntaxError('secret'))
  script()
  ctx.mock.timers.tick(1000)
  script()
  rejection()
  ctx.mock.timers.tick(1000)
  app.config.errorHandler(new TypeError('secret'))
  ctx.mock.timers.tick(1000)
  rejection()
  handlers.stop()
  ctx.mock.timers.tick(1000)
  script()
  rejection()
  assert.deepEqual(reports, [
    ['startup', 'SyntaxError', []], ['script', 'Error', []],
    ['vue', 'TypeError', []], ['promise', 'Error', []],
  ])
})
