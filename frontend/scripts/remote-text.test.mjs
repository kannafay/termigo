import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope, nextTick, shallowRef } from 'vue'
import { useRemoteText } from '../src/composables/useRemoteText.ts'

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
    ),
  )
  return { ...state, file, session, changes, saves }
}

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
