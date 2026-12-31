import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope, nextTick, shallowRef } from 'vue'
import { droppedSource, useTransfers } from '../src/composables/useTransfers.ts'
import { useFileSelection } from '../src/composables/useFileSelection.ts'
import { language } from '../src/i18n.ts'

function workspace(t, transfer) {
  const calls = []
  const refresh = []
  const cancellations = []
  const scope = effectScope()
  t.after(() => scope.stop())
  const active = shallowRef(true)
  const state = scope.run(() =>
    useTransfers(
      {
        Transfer: async (id, req) => {
          calls.push({ id, ...req })
          return transfer ? transfer(req) : { name: req.name }
        },
        TransferProgress: async () => ({ ready: true, total: 100, bytes: 40 }),
        CancelTransfer: async (id, task) => {
          cancellations.push({ id, task })
        },
      },
      () => active.value,
    ),
  )
  state.local.value = { path: 'C:\\work', blocked: false, refresh: () => refresh.push('local') }
  state.remote.value = {
    path: '/home',
    id: 'original',
    blocked: false,
    refresh: () => refresh.push('remote'),
  }
  return { ...state, active, calls, refresh, cancellations }
}

test('multi-selection follows names across refresh and excludes links and devices from select all', async (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  const items = shallowRef(
    ['file', 'link', 'directory', 'file', 'drive'].map((kind, i) => ({ kind, name: String(i) })),
  )
  const list = scope.run(() => useFileSelection(items))
  list.choose(0)
  list.choose(2, false, true)
  assert.deepEqual(list.names.value, ['0', '2'])
  list.choose(0, false, true)
  list.choose(3, true)
  assert.deepEqual(list.names.value, ['0', '2', '3'])
  list.choose(1)
  assert.equal(list.canSend.value, false)
  list.all()
  assert.deepEqual(list.names.value, ['0', '2', '3'])
  items.value = items.value.slice(2).reverse()
  await nextTick()
  assert.deepEqual(list.names.value, ['3', '2'])
  list.clear()
  assert.equal(list.canSend.value, false)
})

test('Enter has no file target after clearing, toggling off or removing the current row', async (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  const items = shallowRef([{ name: 'src', kind: 'directory' }, { name: 'app.txt', kind: 'file' }])
  const list = scope.run(() => useFileSelection(items))
  assert.equal(list.selectedEntry.value, undefined)
  list.choose(1)
  assert.equal(list.selectedEntry.value.name, 'app.txt')
  list.clear()
  assert.equal(list.selectedEntry.value, undefined)
  list.choose(1)
  list.choose(1, false, true)
  assert.equal(list.selectedEntry.value, undefined)
  list.choose(1)
  items.value = items.value.slice(0, 1)
  await nextTick()
  assert.equal(list.selectedEntry.value, undefined)
})

test('capture the paths for a batch, reject duplicate starts, never navigate back on completion', async (t) => {
  const first = Promise.withResolvers()
  const w = workspace(t, () => first.promise)
  const batch = w.run(true, ['a', 'b'])
  await w.run(true, ['a', 'b'])
  w.local.value = { ...w.local.value, path: 'D:\\' }
  w.remote.value = { ...w.remote.value, path: '/srv' }
  first.resolve({ name: 'a' })
  await batch
  assert.deepEqual(
    w.calls.map(({ local, remote, name }) => [local, remote, name]),
    [
      ['C:\\work', '/home', 'a'],
      ['C:\\work', '/home', 'b'],
    ],
  )
  assert.deepEqual(w.refresh, [])
  await w.run(false, ['remote.txt'], 'folder')
  assert.equal(w.calls.at(-1).local, 'D:\\folder')
  await w.run(false, ['remote.txt'])
  assert.deepEqual(w.refresh, ['local'])
})

test('conflicts only retry after a decision, skip never overwrites', async (t) => {
  const w = workspace(t, (req) => (req.conflict ? { name: req.name } : { conflict: true, canReplace: true }))
  const batch = w.run(true, ['a', 'b', 'c'])
  for (const action of ['skip', 'replace', 'keep']) {
    await setImmediate()
    assert.equal(w.prompt.value.canReplace, true)
    w.answer(action)
  }
  await batch
  assert.deepEqual(
    w.calls.map(({ name, conflict }) => [name, conflict]),
    [
      ['a', undefined],
      ['b', undefined],
      ['b', 'replace'],
      ['c', undefined],
      ['c', 'keep'],
    ],
  )
  assert.deepEqual(w.refresh, ['remote'])
  assert.match(w.status.value.text, /已上传 2 项，已跳过 1 项/)
})

test('workspaces sharing one connection never reuse progress and cancellation IDs', async (t) => {
  const first = workspace(t)
  const second = workspace(t)
  await first.run(false, ['a'])
  await second.run(false, ['b'])
  assert.equal(first.calls[0].id, second.calls[0].id)
  assert.notEqual(first.calls[0].task, second.calls[0].task)
})

test('cancel stops subsequent transfers and waits for cleanup; disconnect cancels pending decisions', async (t) => {
  const current = Promise.withResolvers()
  const w = workspace(t, () => current.promise)
  const batch = w.run(false, ['a', 'b'])
  w.cancel()
  w.cancel()
  assert.deepEqual(w.cancellations, [{ id: 'original', task: w.calls[0].task }])
  assert.equal(w.busy.value, true)
  current.reject(Error('cancelled'))
  await batch
  assert.equal(w.calls.length, 1)
  assert.equal(w.status.value.text, '已取消')
  const x = workspace(t, () => ({ conflict: true }))
  const next = x.run(true, ['c', 'd'])
  await setImmediate()
  assert.ok(x.prompt.value)
  x.remote.value = { ...x.remote.value, id: 'replacement' }
  await next
  assert.equal(x.prompt.value, undefined)
  assert.equal(x.calls.length, 1)
  assert.equal(x.status.value.error, true)
})

test('Explorer drops require confirmation and an active remote destination', async (t) => {
  const w = workspace(t)
  await nextTick()
  w.active.value = false
  await w.run(true, ['D:\\file.txt'], '', true)
  assert.equal(w.prompt.value, undefined)
  w.active.value = true
  w.local.value = { ...w.local.value, path: '此电脑' }
  await w.run(false, ['file.txt'])
  const canceled = w.run(true, ['D:\\file.txt'], '', true)
  w.answer('cancel')
  await canceled
  assert.equal(w.calls.length, 0)
  const transfer = w.run(true, ['D:\\file.txt', 'C:\\docs\\记录.txt'], 'public', true)
  assert.match(w.prompt.value.description, /\/home\/public/)
  w.answer('upload')
  await transfer
  assert.deepEqual(
    w.calls.map(({ local, remote, name }) => [local, remote, name]),
    [
      ['D:\\', '/home/public', 'file.txt'],
      ['C:\\docs\\', '/home/public', '记录.txt'],
    ],
  )
})

test('append both directions, pause after current, cancel pending and retry with captured paths', async (t) => {
  const first = Promise.withResolvers()
  const w = workspace(t, (req) => (req.name === 'one' ? first.promise : { name: req.name, bytes: 8 }))
  const batch = w.run(true, ['one', 'two'])
  void w.run(false, ['three'])
  w.togglePause()
  assert.equal(w.waiting.value.length, 2)
  const pending = w.waiting.value[0]
  w.cancel(pending)
  assert.equal(w.cancellations.length, 0)
  w.local.value = { ...w.local.value, path: 'D:\\dest' }
  w.remote.value = { ...w.remote.value, path: '/dest' }
  first.resolve({ name: 'one', bytes: 12 })
  await batch
  assert.equal(w.calls.length, 1)
  assert.equal(w.busy.value, true)
  await w.togglePause()
  await w.retry(pending)
  assert.deepEqual(
    w.calls.map((c) => c.name),
    ['one', 'three', 'two'],
  )
  assert.ok(w.calls.every((c) => c.local === 'C:\\work' && c.remote === '/home'))
  assert.equal(w.history.value[0].bytes, 8)
  assert.equal(w.history.value.length, 3)
  w.clear()
  assert.equal(w.history.value.length, 0)
})

test('a completed batch follows language changes and preserves literal file names', async (t) => {
  t.after(() => { language.value = 'zh-CN' })
  const w = workspace(t, ({ name }) => {
    if (name === 'private') throw Error('没有权限执行此操作')
    return { name }
  })
  await w.run(true, ['已取消', 'private'])
  assert.equal(w.status.value.text, '已上传 已取消，没有权限执行此操作')
  language.value = 'en'
  assert.equal(w.status.value.text, 'Uploaded 已取消, Permission denied.')
  language.value = 'zh-CN'
  assert.equal(w.status.value.text, '已上传 已取消，没有权限执行此操作')
  assert.equal(w.calls.length, 2)
})

test('an error does not stop subsequent files, retries never reuse overwrite decisions', async (t) => {
  let fail = true
  const w = workspace(t, (req) => {
    if (req.name === 'bad' && !req.conflict) return { conflict: true, canReplace: true }
    if (fail && req.name === 'bad') throw Error('denied')
    return { name: req.name, bytes: 0 }
  })
  const batch = w.run(true, ['bad', 'good'])
  await setImmediate()
  w.answer('replace')
  await batch
  const failed = w.history.value.find((j) => j.state === 'failed')
  assert.equal(failed.error, 'denied')
  assert.equal(w.history.value[0].state, 'done')
  fail = false
  const retry = w.retry(failed)
  await setImmediate()
  assert.equal(w.prompt.value.canReplace, true)
  w.answer('keep')
  await retry
  assert.equal(w.history.value[0].state, 'done')
  assert.equal(w.calls.at(-1).conflict, 'keep')
})

test('reconnect fails waiting jobs and never retries them on the replacement session', async (t) => {
  const first = Promise.withResolvers()
  const w = workspace(t, () => first.promise)
  const run = w.run(false, ['first', 'next'])
  w.remote.value = { ...w.remote.value, id: 'different' }
  first.reject(Error('disconnected'))
  await run
  assert.equal(w.waiting.value.length, 0)
  assert.equal(w.history.value.length, 2)
  for (const job of w.history.value) {
    assert.equal(job.state, 'failed')
    await w.retry(job)
  }
  assert.equal(w.calls.length, 1)
})

test('uploadPaths and downloadTo work without a paired local pane and normalize trailing slashes', async (t) => {
  assert.deepEqual(droppedSource('C:\\Users\\admin\\dist\\'), { local: 'C:\\Users\\admin\\', name: 'dist' })
  assert.deepEqual(droppedSource('C:\\'), { local: '', name: '' })

  const w = workspace(t)
  w.local.value = undefined
  assert.equal(w.ready.value, false)
  assert.equal(w.remoteReady.value, true)

  await w.uploadPaths(['C:\\Users\\admin\\app.conf', 'C:\\Users\\admin\\dist\\', 'C:\\'], 'deploy')
  assert.equal(w.prompt.value, undefined)
  assert.deepEqual(
    w.calls.map(({ upload, local, remote, name }) => [upload, local, remote, name]),
    [
      [true, 'C:\\Users\\admin\\', '/home/deploy', 'app.conf'],
      [true, 'C:\\Users\\admin\\', '/home/deploy', 'dist'],
    ],
  )

  await w.downloadTo('D:\\Downloads', ['report.log'])
  assert.deepEqual(
    w.calls.slice(2).map(({ upload, local, remote, name }) => [upload, local, remote, name]),
    [[false, 'D:\\Downloads', '/home', 'report.log']],
  )

  // Captured origin keeps the pre-dialog remote path and aborts if the session changes.
  const capturedOrigin = { sessionId: 'original', basePath: '/home' }
  w.remote.value = { ...w.remote.value, path: '/var/log' }
  await w.uploadPaths(['C:\\Users\\admin\\late.txt'], '', capturedOrigin)
  assert.equal(w.calls.at(-1).remote, '/home')

  w.remote.value = { ...w.remote.value, id: 'reconnected', path: '/home' }
  const countBefore = w.calls.length
  await w.downloadTo('D:\\Downloads', ['stale.log'], capturedOrigin)
  assert.equal(w.calls.length, countBefore)
})
