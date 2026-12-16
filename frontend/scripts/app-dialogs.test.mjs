import assert from 'node:assert/strict'
import { test } from 'node:test'
import { shallowRef } from 'vue'
import { useAppDialogs } from '../src/composables/useAppDialogs.ts'
import { emptyHost, useHosts } from '../src/composables/useHosts.ts'

const host = { ...emptyHost(), id: 'dev', name: 'Dev', group: 'Work' }

function setup(t, api) {
  const body = {}
  globalThis.document = { body, activeElement: body }
  globalThis.localStorage = { getItem: () => null, setItem() {} }
  t.after(() => {
    delete globalThis.document
    delete globalThis.localStorage
  })
  const store = useHosts(api)
  store.restore([host])
  const sidebar = shallowRef(false)
  const calls = []
  const library = shallowRef({
    focus: () => calls.push('focus'),
    reveal: (...args) => calls.push(args),
  })
  const dialogs = useAppDialogs(store, library, sidebar)
  return { store, sidebar, calls, dialogs }
}

test('saving a host keeps the current draft until persistence succeeds, then reveals the host', async (t) => {
  const response = Promise.withResolvers()
  const { store, dialogs, calls, sidebar } = setup(t, {
    SaveCredential: () => response.promise,
    Save: async (item) => [item],
  })
  dialogs.show('editor', host)
  assert.notEqual(dialogs.draft.value, host)
  const saving = dialogs.saveHost(host, { action: 'store' })
  assert.equal(store.busy.value, true)
  dialogs.dismiss()
  dialogs.show('settings')
  assert.equal(dialogs.modal.value, 'editor')
  response.reject(Error('save failed'))
  await saving
  assert.equal(store.error.value, 'save failed')
  assert.equal(dialogs.modal.value, 'editor')
  assert.equal(sidebar.value, false)
  assert.deepEqual(calls, [])

  await dialogs.saveHost({ ...host, favorite: true })
  assert.equal(store.hosts.value[0].favorite, true)
  assert.equal(dialogs.modal.value, undefined)
  assert.equal(store.error.value, '')
  assert.equal(sidebar.value, true)
  assert.deepEqual(calls, [['Work', true], 'focus'])
})

test('new groups, host moves, favorites and deletion preserve the library focus rules', async (t) => {
  const { store, dialogs, calls } = setup(t, {
    Save: async (item) => [item],
    Delete: async (id) => {
      assert.equal(id, host.id)
      return []
    },
  })
  dialogs.show('group')
  dialogs.saveGroup('Test')
  assert.deepEqual(calls, [['Test']])
  document.activeElement = {}
  dialogs.show('group', host)
  await dialogs.saveGroup('Test')
  await dialogs.toggleFavorite(store.hosts.value[0])
  assert.equal(store.hosts.value[0].group, 'Test')
  assert.equal(store.hosts.value[0].favorite, true)
  assert.deepEqual(calls, [['Test'], ['Test', false]])
  dialogs.show('delete', store.hosts.value[0])
  await dialogs.deleteHost()
  assert.deepEqual(store.hosts.value, [])
  assert.equal(dialogs.modal.value, undefined)
  assert.equal(calls.at(-1), 'focus')
})
