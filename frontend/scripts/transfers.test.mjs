import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope, nextTick, shallowRef } from 'vue'
import { useTransfers } from '../src/composables/useTransfers.ts'
import { useFileSelection } from '../src/composables/useFileSelection.ts'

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
        CancelTransfer: async (id) => {
          cancellations.push(id)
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

test('capture the paths for a batch, reject duplicate starts, never navigate back on completion', async (t) => {
  const first = Promise.withResolvers()
  const w = workspace(t, () => first.promise)
  const batch = w.run(true, ['a', 'b'])
  await w.run(false, ['concurrent'])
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

test('cancel stops subsequent transfers and waits for cleanup; disconnect cancels pending decisions', async (t) => {
  const current = Promise.withResolvers()
  const w = workspace(t, () => current.promise)
  const batch = w.run(false, ['a', 'b'])
  w.cancel()
  w.cancel()
  assert.deepEqual(w.cancellations, ['original'])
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
