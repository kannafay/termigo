import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, nextTick } from 'vue'
import { useUpdates } from '../src/composables/useUpdates.ts'

function setup(t, values = {}) {
  const calls = []
  const scope = effectScope()
  const api = {
    async Check() { calls.push('check'); return '1.2.3' },
    async Download(version) { calls.push('download ' + version) },
    async DownloadReady() { return false },
    async Install(version) { calls.push('install ' + version) },
  }
  const store = { getItem: k => values[k] ?? null, setItem: (k, v) => { values[k] = v } }
  let saving = false
  const ui = scope.run(() => useUpdates(api, store, () => saving))
  t.after(() => scope.stop())
  return { ui, calls, api, scope, setSaving: v => { saving = v } }
}

test('do not poll in dev, after opt-out or more than once a day', async t => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: 1_000_000_000 })
  const dev = setup(t)
  const recent = setup(t, { updateCheckedAt: String(Date.now()) })
  const off = setup(t, { autoUpdate: 'false' })
  dev.ui.start('dev')
  off.ui.start('1.0.0')
  recent.ui.start('1.0.0')
  t.mock.timers.tick(86_399_999)
  assert.deepEqual(recent.calls, [])
  t.mock.timers.tick(1)
  assert.deepEqual(recent.calls, ['check'])
  await dev.ui.check()
  assert.deepEqual(dev.calls, [])
  assert.deepEqual(off.calls, [])
  await off.ui.check()
  assert.deepEqual(off.calls, ['check'])
})

test('automatic downloads stop before restart and respect unsaved work', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { ui, calls, setSaving } = setup(t, { downloadUpdates: 'true' })
  ui.start('1.0.0')
  t.mock.timers.tick(0)
  await nextTick()
  await nextTick()
  assert.equal(ui.phase.value, 'ready')
  setSaving(true)
  await ui.install()
  assert.deepEqual(calls, ['check', 'download 1.2.3'])
  setSaving(false)
  await Promise.all([ui.install(), ui.install()])
  assert.deepEqual(calls, ['check', 'download 1.2.3', 'install 1.2.3'])
})

test('manual checks, retries and progress do not bypass the pending version', async t => {
  const { ui, api, calls } = setup(t)
  ui.start('1.0.0')
  await Promise.all([ui.check(), ui.check()])
  assert.deepEqual(calls, ['check'])
  api.Download = async () => { throw Error('invalid hash') }
  await ui.download()
  assert.equal(ui.failure.value, 'invalid hash')
  await ui.install()
  assert.deepEqual(calls, ['check'])
  let reject
  api.Download = () => Object.assign(new Promise((_, fail) => { reject = fail }), {
    cancel: () => reject(Error('cancelled')),
  })
  const waiting = ui.download()
  ui.progress({ written: 15, total: 20 })
  assert.equal(ui.percent.value, 75)
  ui.cancel()
  await waiting
  assert.equal(ui.phase.value, 'available')
  assert.equal(ui.failure.value, '')
  api.Check = async () => ''
  await ui.check()
  assert.equal(ui.phase.value, 'current')
  assert.equal(ui.offered.value, '')
})

for (const staged of [false, true]) {
  test(`cancellation waits for the backend before offering ${staged ? 'install' : 'retry'}`, async t => {
    const { ui, api, calls } = setup(t)
    ui.start('1.0.0')
    await ui.check()
    const original = api.Download
    const result = Promise.withResolvers()
    const settled = Promise.withResolvers()
    api.Download = () => Object.assign(result.promise, {
      cancel() {
        calls.push('cancel')
        // Wails rejects locally even if Go finished staging the update.
        result.reject(Error('cancelled'))
      },
    })
    api.DownloadReady = version => {
      calls.push('state ' + version)
      return settled.promise
    }
    const job = ui.download()
    ui.progress({ written: 100, total: 100 })
    ui.cancel()
    ui.cancel()
    await nextTick()
    assert.equal(ui.phase.value, 'cancelling')
    assert.equal(ui.disabled.value, true)
    api.Download = original
    await Promise.all([ui.check(), ui.download(), ui.install()])
    assert.deepEqual(calls, ['check', 'cancel', 'state 1.2.3'])
    settled.resolve(staged)
    await job
    assert.equal(ui.phase.value, staged ? 'ready' : 'available')
    assert.equal(ui.percent.value, staged ? 100 : 0)
    assert.equal(ui.failure.value, '')
    await ui.download()
    assert.equal(calls.filter(call => call.startsWith('download')).length, staged ? 0 : 1)
    await ui.install()
    assert.equal(calls.at(-1), 'install 1.2.3')
  })
}

test('failed state recovery leaves a retry and disposal never queries a closing service', async t => {
  const { ui, api, scope } = setup(t)
  ui.start('1.0.0')
  await ui.check()
  let queries = 0
  api.DownloadReady = async () => {
    queries++
    throw Error('status unavailable')
  }
  api.Download = () => {
    const job = Promise.withResolvers()
    return Object.assign(job.promise, { cancel: () => job.reject(Error('cancelled')) })
  }
  const initial = ui.download()
  ui.cancel()
  await initial
  assert.equal(ui.phase.value, 'available')
  assert.equal(ui.failure.value, 'status unavailable')
  const retry = ui.download()
  scope.stop()
  await retry
  assert.equal(queries, 1)
})
