import assert from 'node:assert/strict'
import { test } from 'node:test'
import { effectScope, nextTick, shallowRef } from 'vue'
import { useEditorActions, useEditorCopy, useEditorFocus } from '../src/composables/useEditorActions.ts'
import { useRemoteText } from '../src/composables/useRemoteText.ts'

function editorFocus(t) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const doc = { activeElement: null }
  const panel = shallowRef({ ownerDocument: doc, focus: () => (doc.activeElement = panel.value) })
  const editor = shallowRef(null)
  const focus = scope.run(() => useEditorFocus(panel, editor))
  function load(ready) {
    editor.value = { ready, focus: () => (doc.activeElement = editor.value) }
  }
  return { doc, panel, editor, focus, load }
}

test('an explicit editor focus waits for both the document and Monaco', async (t) => {
  const { doc, panel, editor, focus, load } = editorFocus(t)
  focus()
  load(false)
  await nextTick()
  assert.equal(doc.activeElement, panel.value)
  load(true)
  await nextTick()
  assert.equal(doc.activeElement, editor.value)
})

test('a later focus choice survives the first read, lazy editor import and subsequent document switches', async (t) => {
  for (const stage of ['read', 'import', 'switch']) {
    const { doc, editor, focus, load } = editorFocus(t)
    const search = {}
    if (stage === 'switch') {
      load(true)
      await nextTick()
      load(false)
      await nextTick()
    }
    focus()
    if (stage === 'import') {
      load(false)
      await nextTick()
    }
    doc.activeElement = search
    load(true)
    await nextTick()
    assert.equal(doc.activeElement, search, stage)
    focus()
    assert.equal(doc.activeElement, editor.value)
  }
})

async function openFile(t) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const reads = []
  const closed = []
  const session = shallowRef('first')
  const target = shallowRef({ session: 'first', path: '/', name: 'main.go' })
  const file = scope.run(() =>
    useRemoteText(
      {
        async ReadRemoteText(id, path, name) {
          reads.push([id, path, name])
          return { text: 'original', revision: '1', ending: 'LF', bom: true }
        },
        SaveRemoteText: async () => ({ text: 'original', revision: '2', ending: 'LF', bom: true }),
      },
      () => target.value,
      () => session.value,
      () => {},
    ),
  )
  await Promise.resolve()
  const actions = useEditorActions((item) => closed.push(item))
  return { scope, file, target, session, reads, closed, actions }
}

test('close and reload confirm dirty changes and discard cleanly', async (t) => {
  const { file, reads, closed, actions } = await openFile(t)
  assert.equal(file.format.value, 'UTF-8 BOM · LF')
  file.draft.value = 'pending'
  actions.request(file, 'reload')
  assert.equal(actions.confirm.value.file, file)
  assert.equal(actions.confirm.value.action, 'reload')
  actions.confirm.value = undefined
  assert.equal(reads.length, 1)
  assert.equal(file.draft.value, 'pending')
  actions.request(file, 'reload')
  actions.discard()
  await Promise.resolve()
  assert.deepEqual(reads.at(-1), ['first', '/', 'main.go'])
  assert.equal(file.dirty.value, false)
  file.draft.value = 'changed'
  actions.request(file)
  actions.discard()
  assert.deepEqual(closed, [file])
})

test('an offline reload or a close while saving never discards the draft', async (t) => {
  const { file, session, actions, reads } = await openFile(t)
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
  assert.equal(reads.length, 1)
  assert.equal(file.draft.value, 'edited')
  actions.request(file)
  assert.equal(actions.confirm.value.action, 'close')
})

test('late clipboard completions cannot mark a different file or revision as copied', async (t) => {
  const { file, target, scope } = await openFile(t)
  const selected = shallowRef(file)
  const writes = []
  const { copy, copied } = scope.run(() => useEditorCopy(selected, (text) => {
    const pending = Promise.withResolvers()
    writes.push({ text, ...pending })
    return pending.promise
  }))
  const first = copy()
  file.draft.value = 'new'
  writes[0].resolve()
  await first
  assert.equal(copied.value, false)
  const second = copy()
  file.draft.value = 'newer'
  writes[1].reject(Error('stale error'))
  await second
  assert.equal(file.error.value, '')
  const last = copy()
  assert.equal(writes[2].text, 'newer')
  writes[2].resolve()
  await last
  assert.equal(copied.value, true)
  target.value = { session: 'first', path: '/src', name: 'other.go' }
  await Promise.resolve()
  assert.equal(copied.value, false)
  const failed = copy()
  writes[3].reject(Error('clipboard unavailable'))
  await failed
  assert.equal(file.notice.value, 'clipboard unavailable')
  assert.equal(file.dirty.value, false)
})
