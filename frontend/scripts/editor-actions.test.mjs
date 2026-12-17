import assert from 'node:assert/strict'
import { test } from 'node:test'
import { effectScope, shallowRef } from 'vue'
import { useEditorActions, useEditorCopy } from '../src/composables/useEditorActions.ts'
import { useProjectFiles } from '../src/composables/useProjectFiles.ts'

async function workspace(t) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const reads = []
  const session = shallowRef('first')
  const files = scope.run(() => useProjectFiles({
    async ReadRemoteText(id, path, name) {
      reads.push([id, path, name])
      return { text: 'original', revision: '1', ending: 'LF', bom: true }
    },
  }, () => session.value, () => {}))
  files.open({ session: session.value, path: '/', name: 'main.go' })
  files.open({ session: session.value, path: '/src', name: 'main.go' })
  await Promise.resolve()
  return { scope, files, session, reads, actions: useEditorActions(files.close) }
}

test('close and reload keep the requested tab even when a different file is active', async (t) => {
  const { files, actions, reads } = await workspace(t)
  const [other, active] = files.tabs.value
  assert.equal(other.fullPath, '/main.go')
  assert.equal(active.fullPath, '/src/main.go')
  assert.equal(other.format.value, 'UTF-8 BOM · LF')
  other.draft.value = 'pending'
  actions.request(other, 'reload')
  actions.request(active)
  assert.equal(actions.confirm.value.file, other)
  assert.equal(actions.confirm.value.action, 'reload')
  actions.confirm.value = undefined
  assert.equal(reads.length, 2)
  assert.equal(other.draft.value, 'pending')
  actions.request(other, 'reload')
  actions.discard()
  await Promise.resolve()
  assert.deepEqual(reads.at(-1), ['first', '/', 'main.go'])
  assert.equal(other.dirty.value, false)
  assert.equal(files.selected.value, active)
  other.draft.value = 'changed'
  actions.request(other)
  actions.discard()
  assert.deepEqual(files.tabs.value, [active])
  actions.request(active)
  assert.equal(files.tabs.value.length, 0)
})

test('an offline reload or a close while saving never discards the draft', async (t) => {
  const { files, session, actions, reads } = await workspace(t)
  const file = files.selected.value
  file.draft.value = 'edited'
  file.saving.value = true
  actions.request(file)
  assert.equal(actions.confirm.value, undefined)
  file.saving.value = false
  actions.request(file, 'reload')
  session.value = ''
  actions.discard()
  actions.request(file, 'reload')
  assert.equal(actions.confirm.value, undefined)
  assert.equal(reads.length, 2)
  assert.equal(file.draft.value, 'edited')
  actions.request(file)
  assert.equal(actions.confirm.value.action, 'close')
})

test('late clipboard completions cannot mark a different file or revision as copied', async (t) => {
  const { files, scope } = await workspace(t)
  const [one, two] = files.tabs.value
  const writes = []
  const { copy, copied } = scope.run(() => useEditorCopy(files.selected, (text) => {
    const pending = Promise.withResolvers()
    writes.push({ text, ...pending })
    return pending.promise
  }))
  const first = copy()
  files.select(one)
  writes[0].resolve()
  await first
  assert.equal(copied.value, false)
  const second = copy()
  one.draft.value = 'new'
  writes[1].reject(Error('stale error'))
  await second
  assert.equal(one.error.value, '')
  const last = copy()
  assert.equal(writes[2].text, 'new')
  writes[2].resolve()
  await last
  assert.equal(copied.value, true)
  files.select(two)
  assert.equal(copied.value, false)
  const failed = copy()
  writes[3].reject(Error('clipboard unavailable'))
  await failed
  assert.equal(two.notice.value, 'clipboard unavailable')
  assert.equal(two.dirty.value, false)
})
