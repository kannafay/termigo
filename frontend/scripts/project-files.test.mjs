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
  return { ...state, open, session, changes, saves, dispose: () => scope.stop() }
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

test('save all submits only writable changes, once per path, even from the directory view', async (t) => {
  const files = workspace(t, {
    ReadRemoteText: async (_id, path, name) => ({
      ...doc,
      revision: path + '/' + name,
      readOnly: name === 'locked' ? '仅可查看' : '',
    }),
  })
  const a = files.open('main.go')
  const b = files.open('main.go', '/test')
  const c = files.open('empty')
  const locked = files.open('locked')
  files.open('clean')
  await setImmediate()
  files.select()
  assert.equal(files.canSaveAll.value, false)
  await files.saveAll()
  a.draft.value = 'a'
  b.draft.value = 'b'
  c.draft.value = ''
  locked.draft.value = 'not writable'
  assert.equal(files.canSaveAll.value, true)
  await files.saveAll()
  assert.deepEqual(files.saves, [
    { id: 'A', name: 'main.go', path: '/src', revision: '/src/main.go', text: 'a' },
    { id: 'A', name: 'main.go', path: '/test', revision: '/test/main.go', text: 'b' },
    { id: 'A', name: 'empty', path: '/src', revision: '/src/empty', text: '' },
  ])
  assert.deepEqual(
    files.changes.map(({ path }) => path),
    ['/src', '/test'],
  )
  assert.equal(files.selected.value, undefined)
  assert.equal(files.canSaveAll.value, false)
  assert.equal(locked.dirty.value, true)
})

test('save all serializes snapshots and keeps later typing, selection and new files untouched', async (t) => {
  const writes = []
  const files = workspace(t, {
    SaveRemoteText(id, edit) {
      const pending = Promise.withResolvers()
      writes.push({ id, edit, ...pending })
      return pending.promise
    },
  })
  const a = files.open('a')
  const b = files.open('b')
  await setImmediate()
  a.draft.value = 'first'
  b.draft.value = 'second'
  const batch = files.saveAll()
  await files.saveAll()
  await b.save()
  await b.reload()
  files.close(b, true)
  assert.equal(files.tabs.value.length, 2)
  assert.equal(files.saving.value, true)
  assert.equal(files.canSaveAll.value, false)
  assert.deepEqual(files.progress.value, { current: 1, total: 2 })
  assert.equal(writes.length, 1)
  a.draft.value = 'later'
  b.draft.value = 'also later'
  const c = files.open('c')
  await setImmediate()
  c.draft.value = 'new'
  writes[0].resolve('rev-a')
  await setImmediate()
  assert.deepEqual(files.progress.value, { current: 2, total: 2 })
  assert.equal(files.changes.length, 0)
  assert.equal(writes[1].edit.text, 'second')
  writes[1].resolve('rev-b')
  await batch
  assert.equal(writes.length, 2)
  assert.equal(files.selected.value, c)
  assert.equal(files.progress.value, undefined)
  assert.equal(files.saving.value, false)
  assert.equal(files.dirty.value, 3)
  assert.equal(a.source.value.text, 'first')
  assert.equal(a.draft.value, 'later')
  assert.equal(b.source.value.text, 'second')
  assert.equal(b.draft.value, 'also later')
  assert.equal(files.changes.length, 1)
  assert.deepEqual(files.failures.value, [])
  const save = b.save()
  assert.equal(writes[2].edit.revision, 'rev-b')
  assert.equal(writes[2].edit.text, 'also later')
  await files.saveAll()
  assert.equal(writes.length, 3)
  writes[2].resolve('v3')
  await save
  assert.equal(files.dirty.value, 2)
})

test('partial failures retain their revisions and retry excludes successes and new changes', async (t) => {
  const writes = []
  const files = workspace(t, {
    async SaveRemoteText(_id, edit) {
      writes.push(edit)
      if (edit.name === 'a') throw Error('conflict')
      if (edit.name === 'b' && writes.length < 3) throw Error('temporary')
      return 'saved'
    },
  })
  const a = files.open('a')
  const b = files.open('b')
  const c = files.open('c')
  await setImmediate()
  for (const file of [a, b, c]) file.draft.value = file.name
  await files.saveAll()
  assert.deepEqual(files.failures.value, [a, b])
  assert.equal(a.error.value, 'conflict')
  assert.equal(b.error.value, 'temporary')
  assert.equal(c.dirty.value, false)
  assert.equal(files.selected.value, c)
  c.draft.value = 'unrelated'
  b.draft.value = 'fixed'
  await files.retryFailed()
  assert.deepEqual(
    writes.map(({ name }) => name),
    ['a', 'b', 'c', 'a', 'b'],
  )
  assert.equal(writes[3].revision, 'v1')
  assert.equal(writes[4].text, 'fixed')
  assert.deepEqual(files.failures.value, [a])
  assert.equal(a.draft.value, 'a')
  assert.equal(a.source.value.revision, 'v1')
  assert.equal(c.dirty.value, true)
  await a.reload()
  assert.equal(files.failures.value.length, 0)
  await files.retryFailed()
  assert.equal(writes.length, 5)
})

test('reconnection never resumes an old batch or accepts its late results', async (t) => {
  const pending = Promise.withResolvers()
  const writes = []
  const files = workspace(t, {
    async SaveRemoteText(id, edit) {
      writes.push([id, edit.name, edit.revision])
      return id === 'A' ? pending.promise : 'v3'
    },
  })
  const a = files.open('a')
  const b = files.open('b')
  await setImmediate()
  a.draft.value = 'change a'
  b.draft.value = 'change b'
  const batch = files.saveAll()
  files.session.value = ''
  files.session.value = 'B'
  pending.resolve('old')
  await batch
  assert.deepEqual(writes, [['A', 'a', 'v1']])
  assert.equal(files.dirty.value, 2)
  assert.equal(files.saving.value, false)
  assert.deepEqual(files.failures.value, [a, b])
  assert.deepEqual(files.changes, [])
  assert.match(b.error.value, /连接已中断/)
  await files.retryFailed()
  assert.deepEqual(writes, [
    ['A', 'a', 'v1'],
    ['B', 'a', 'v1'],
    ['B', 'b', 'v1'],
  ])
  assert.equal(files.failures.value.length, 0)
  assert.equal(files.dirty.value, 0)
  assert.equal(files.changes.length, 1)
  assert.equal(files.changes[0].session, 'B')
})

test('discarding a failed tab never retries its reopened copy or a different workspace', async (t) => {
  const files = workspace(t, {
    SaveRemoteText: async () => {
      throw Error('conflict')
    },
  })
  const other = workspace(t)
  const before = files.open('a')
  const different = other.open('a')
  await setImmediate()
  before.draft.value = 'mine'
  different.draft.value = 'unrelated'
  await files.saveAll()
  assert.deepEqual(files.failures.value, [before])
  files.close(before, true)
  const after = files.open('a')
  await setImmediate()
  after.draft.value = 'new'
  await files.retryFailed()
  assert.equal(files.failures.value.length, 0)
  assert.equal(after.error.value, '')
  assert.equal(other.dirty.value, 1)
  assert.deepEqual(other.saves, [])
})

test('disposing the workspace stops queued writes and refreshes', async (t) => {
  const pending = Promise.withResolvers()
  let writes = 0
  const files = workspace(t, {
    SaveRemoteText: () => {
      writes++
      return pending.promise
    },
  })
  const a = files.open('a')
  const b = files.open('b')
  await setImmediate()
  a.draft.value = 'one'
  b.draft.value = 'two'
  const batch = files.saveAll()
  files.dispose()
  pending.resolve('new')
  await batch
  assert.equal(writes, 1)
  assert.deepEqual(files.changes, [])
  assert.equal(a.source.value.revision, 'v1')
  assert.equal(b.saving.value, false)
})

test('undo, clipboard errors and read failures cannot enqueue drafts for a retry', async (t) => {
  let writes = 0
  let failRead = false
  const files = workspace(t, {
    async SaveRemoteText() {
      writes++
      throw Error('write conflict')
    },
    async ReadRemoteText() {
      if (failRead) throw Error('cannot reload')
      return doc
    },
  })
  const a = files.open('a')
  const b = files.open('b')
  await setImmediate()
  a.draft.value = 'reverted'
  await files.saveAll()
  assert.deepEqual(files.failures.value, [a])
  a.draft.value = 'original'
  a.draft.value = 'new work'
  b.draft.value = 'keep'
  a.reportError(Error('cannot copy'))
  failRead = true
  await b.reload()
  assert.equal(a.error.value, 'cannot copy')
  assert.equal(b.error.value, 'cannot reload')
  assert.deepEqual(files.failures.value, [])
  await files.retryFailed()
  assert.equal(writes, 1)
  assert.equal(files.dirty.value, 2)
})

test('an in-flight failure after undo cannot mark a later edit as retryable', async (t) => {
  const pending = Promise.withResolvers()
  const files = workspace(t, { SaveRemoteText: () => pending.promise })
  const file = files.open('a')
  await setImmediate()
  file.draft.value = 'attempt'
  const saving = files.saveAll()
  file.draft.value = doc.text
  pending.reject(Error('late failure'))
  await saving
  assert.equal(file.error.value, '')
  file.draft.value = 'future'
  assert.deepEqual(files.failures.value, [])
})
