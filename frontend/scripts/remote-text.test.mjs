import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope, nextTick, shallowRef } from 'vue'
import { useRemoteText } from '../src/composables/useRemoteText.ts'
import { discardOpenDrafts, recoverDrafts } from '../src/composables/useDraftRecovery.ts'

const doc = { text: 'original', revision: 'v1', ending: 'LF', bom: false }

function editor(t, overrides = {}) {
  const file = shallowRef({ session: 'A', path: '/data', name: 'doc.txt' })
  const session = shallowRef('A')
  const changes = []
  const saves = []
  const scope = effectScope()
  t.after(() => scope.stop())
  const api = {
    ReadRemoteText: async () => doc,
    SaveRemoteText: async (id, edit) => {
      saves.push({ id, ...edit })
      return 'v' + (saves.length + 1)
    },
    ...overrides,
  }
  const state = scope.run(() =>
    useRemoteText(
      api,
      () => file.value,
      () => session.value,
      (target) => changes.push(target),
      true,
    ),
  )
  return { ...state, file, session, changes, saves }
}

test('reconnecting the standalone editor keeps the original version and never writes on reconnect', async (t) => {
  const state = editor(t)
  await setImmediate()
  state.draft.value = 'pending'
  state.session.value = ''
  state.session.value = 'B'
  state.file.value = { ...state.file.value, session: 'B' }
  await setImmediate()
  assert.equal(state.draft.value, 'pending')
  assert.equal(state.saves.length, 0)
  await state.save()
  assert.deepEqual(state.saves, [{ id: 'B', path: '/data', name: 'doc.txt', revision: 'v1', text: 'pending' }])
})

test('encrypted backups are opt-in, isolated and only recovered on request', async (t) => {
  const data = new Map()
  const sealed = new Map()
  const recovery = {
    host: { address: 'lab.test', user: 'dev', port: 22 },
    storage: { getItem: (key) => data.get(key) ?? null, setItem: (k, v) => data.set(k, v), removeItem: (k) => data.delete(k) },
    vault: {
      SealDraft(id, value) { sealed.set(id, value); return 'encrypted' },
      UnsealDraft(id) { return sealed.get(id) },
    },
  }
  const state = editor(t, { recovery })
  await setImmediate()
  state.draft.value = 'pending'
  assert.equal(recoverDrafts.value, false)
  assert.equal(data.size, 0)
  recoverDrafts.value = true
  t.after(() => { recoverDrafts.value = false })
  await t.waitFor(() => assert.equal(data.size, 1))
  const [key] = data.keys()
  assert(!key.includes('doc.txt'))
  assert.equal(data.get(key), 'encrypted')
  await state.save()
  await nextTick()
  assert.equal(data.size, 0)
  data.set(key, 'encrypted')
  const restored = editor(t, { recovery })
  await t.waitFor(() => assert(restored.recovery.available.value))
  assert.equal(restored.draft.value, doc.text)
  await restored.recovery.restore()
  assert.equal(restored.draft.value, 'pending')
  assert.equal(restored.saves.length, 0)
  await restored.save()
  await nextTick()
  assert.equal(data.size, 0)
  data.set(key, 'encrypted')
  const changed = editor(t, { recovery, ReadRemoteText: async () => ({ ...doc, revision: 'changed' }) })
  await t.waitFor(() => assert(changed.recovery.available.value))
  await changed.recovery.restore()
  assert.equal(changed.draft.value, 'pending')
  assert(!changed.canSave.value)
  assert(changed.notice.value.includes('远程版本已变化'))
  discardOpenDrafts()
  assert.equal(data.size, 0)
})

test('remote text saves once per change with the latest revision', async (t) => {
  const state = editor(t)
  await setImmediate()
  assert.equal(state.canSave.value, false)
  state.draft.value = 'first'
  await Promise.all([state.save(), state.save()])
  assert.equal(state.dirty.value, false)
  state.draft.value = 'second'
  await state.save()
  assert.deepEqual(state.saves, [
    { id: 'A', path: '/data', name: 'doc.txt', revision: 'v1', text: 'first' },
    { id: 'A', path: '/data', name: 'doc.txt', revision: 'v2', text: 'second' },
  ])
  assert.deepEqual(state.changes, [state.file.value, state.file.value])
})

test('failed save and failed reload preserve the draft and revision', async (t) => {
  let loaded = false
  const state = editor(t, {
    ReadRemoteText: async () => {
      if (loaded) throw Error('read failure')
      loaded = true
      return doc
    },
    SaveRemoteText: async () => {
      throw Error('conflict')
    },
  })
  await setImmediate()
  state.draft.value = 'modified'
  await state.save()
  assert.equal(state.error.value, 'conflict')
  await state.reload()
  assert.equal(state.error.value, 'read failure')
  assert.equal(state.draft.value, 'modified')
  assert.equal(state.source.value.revision, 'v1')
  assert.equal(state.dirty.value, true)
  assert.deepEqual(state.changes, [])
})

test('old read cannot replace the next file after closing and reopening', async (t) => {
  const first = Promise.withResolvers()
  let cancelled = false
  first.promise.cancel = () => {
    cancelled = true
  }
  const state = editor(t, {
    ReadRemoteText: (_session, _path, name) => (name === 'doc.txt' ? first.promise : Promise.resolve(doc)),
  })
  state.file.value = undefined
  await nextTick()
  assert.equal(cancelled, true)
  state.file.value = { session: 'A', path: '/', name: 'other.txt' }
  await setImmediate()
  state.draft.value = 'work in progress'
  first.resolve({ ...doc, text: 'stale' })
  await setImmediate()
  assert.equal(state.draft.value, 'work in progress')
  assert.equal(state.source.value.text, 'original')
})

test('read-only files and stale connections cannot be saved', async (t) => {
  for (const readOnly of ['', 'read only']) {
    const state = editor(t, { ReadRemoteText: async () => ({ ...doc, readOnly }) })
    await setImmediate()
    state.draft.value = 'new text'
    if (!readOnly) state.session.value = 'B'
    await state.save()
    assert.equal(state.canSave.value, false)
    assert.equal(state.draft.value, 'new text')
    assert.deepEqual(state.saves, [])
  }
})
