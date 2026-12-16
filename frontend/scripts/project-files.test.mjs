import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope, shallowRef } from 'vue'
import { useProjectFiles } from '../src/composables/useProjectFiles.ts'

const doc = { text: 'original', revision: 'v1', ending: 'LF', bom: false }

function workspace(t, overrides = {}) {
  const session = shallowRef('A')
  const changes = []
  const saves = []
  const scope = effectScope()
  t.after(() => scope.stop())
  const api = {
    ReadRemoteText: async () => doc,
    SaveRemoteText: async (id, edit) => {
      saves.push({ id, ...edit })
      return 'v2'
    },
    ...overrides,
  }
  const state = scope.run(() =>
    useProjectFiles(
      api,
      () => session.value,
      (file) => changes.push(file),
    ),
  )
  function open(name, path = '/src') {
    state.open({ session: session.value, path, name })
    return state.selected.value
  }
  return { ...state, open, session, changes, saves }
}

test('tabs are unique by path within a project and tolerate out-of-order reads', async (t) => {
  const pending = Promise.withResolvers()
  let reads = 0
  const files = workspace(t, {
    ReadRemoteText(_id, path) {
      reads++
      return path === '/src' ? pending.promise : Promise.resolve(doc)
    },
  })
  const first = files.open('index.ts')
  assert.equal(files.open('index.ts'), first)
  const second = files.open('index.ts', '/')
  assert.equal(second.fullPath, '/index.ts')
  await setImmediate()
  second.draft.value = 'second'
  pending.resolve({ ...doc, text: 'first' })
  await setImmediate()
  assert.equal(first.draft.value, 'first')
  assert.equal(files.selected.value, second)
  assert.equal(second.draft.value, 'second')
  assert.equal(files.open('index.ts', '/'), second)
  assert.equal(reads, 2)
  assert.equal(files.dirty.value, 1)
  const copy = workspace(t).open('index.ts', '/')
  await setImmediate()
  assert.equal(copy.draft.value, doc.text)
})

test('browsing and cycling keep drafts, and closing a tab prefers its right neighbor', async (t) => {
  const files = workspace(t)
  const a = files.open('a')
  const b = files.open('b')
  const c = files.open('c')
  await setImmediate()
  a.draft.value = 'dirty'
  files.select()
  assert.equal(files.selected.value, undefined)
  files.cycle(-1)
  assert.equal(files.selected.value, c)
  files.cycle(1)
  assert.equal(files.selected.value, a)
  files.close(a)
  assert.equal(files.tabs.value.length, 3)
  files.select(b)
  files.close(b)
  assert.equal(files.selected.value, c)
  files.close(c)
  assert.equal(files.selected.value, a)
  files.close(a, true)
  assert.equal(files.selected.value, undefined)
  assert.equal(files.tabs.value.length, 0)
  assert.equal(files.dirty.value, 0)
})

test('closing cancels only the pending read and isolates a reopened file from late failures', async (t) => {
  let cancelled = 0
  const pending = Promise.withResolvers()
  pending.promise.cancel = () => cancelled++
  const files = workspace(t, { ReadRemoteText: () => (cancelled ? Promise.resolve(doc) : pending.promise) })
  const previous = files.open('a')
  files.close(previous)
  const current = files.open('a')
  pending.reject(Error('cancelled'))
  await setImmediate()
  assert.equal(cancelled, 1)
  assert.notEqual(previous.id, current.id)
  assert.equal(current.error.value, '')
  assert.equal(current.draft.value, doc.text)
})

test('a pending save blocks closure and keeps errors on the originating tab', async (t) => {
  const pending = Promise.withResolvers()
  const files = workspace(t, { SaveRemoteText: () => pending.promise })
  const file = files.open('main.go')
  await setImmediate()
  file.draft.value = 'local'
  const saving = file.save()
  const second = files.open('readme.md')
  files.close(file, true)
  assert.equal(files.saving.value, true)
  assert.equal(files.tabs.value.length, 2)
  pending.reject(Error('conflict'))
  await saving
  assert.equal(files.saving.value, false)
  assert.equal(files.selected.value, second)
  assert.equal(file.error.value, 'conflict')
  assert.equal(file.draft.value, 'local')
  assert.equal(file.source.value.revision, 'v1')
  assert.equal(second.error.value, '')
  assert.equal(files.dirty.value, 1)
  assert.deepEqual(files.changes, [])
})

test('reconnect retains drafts and requires an explicit save with the original revision', async (t) => {
  const files = workspace(t)
  const file = files.open('index.ts')
  await setImmediate()
  file.draft.value = 'work'
  files.session.value = ''
  assert.equal(file.canSave.value, false)
  await file.save()
  files.session.value = 'B'
  await setImmediate()
  assert.equal(file.draft.value, 'work')
  assert.equal(file.canSave.value, true)
  assert.equal(files.saves.length, 0)
  await file.save()
  assert.deepEqual(files.saves, [{ id: 'B', name: 'index.ts', path: '/src', revision: 'v1', text: 'work' }])
  assert.equal(files.dirty.value, 0)
})

test('a lost session can neither replace a new read nor acknowledge a pending save', async (t) => {
  const read = Promise.withResolvers()
  const write = Promise.withResolvers()
  const files = workspace(t, {
    ReadRemoteText: (id, _path, name) =>
      id === 'A' && name === 'slow' ? read.promise : Promise.resolve(doc),
    SaveRemoteText: () => write.promise,
  })
  const pending = files.open('slow')
  const file = files.open('a')
  await setImmediate()
  file.draft.value = 'changed'
  const saving = file.save()
  files.session.value = ''
  files.session.value = 'B'
  read.resolve({ ...doc, text: 'stale' })
  write.resolve('v2')
  await saving
  await setImmediate()
  assert.equal(pending.draft.value, doc.text)
  assert.equal(file.source.value.revision, 'v1')
  assert.equal(file.dirty.value, true)
  assert.deepEqual(files.changes, [])
})
