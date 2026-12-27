import assert from 'node:assert/strict'
import { test } from 'node:test'
import { shallowRef } from 'vue'
import { useAppDialogs } from '../src/composables/useAppDialogs.ts'
import { emptyHost, useHosts } from '../src/composables/useHosts.ts'

const host = { ...emptyHost(), id: 'dev', name: 'Dev', group: 'Work' }

function setup(t, api) {
  const body = {}
  const storage = new Map()
  globalThis.document = { body, activeElement: body }
  globalThis.localStorage = {
    getItem: (k) => storage.get(k) ?? null,
    setItem: (k, v) => storage.set(k, String(v)),
    removeItem: (k) => storage.delete(k),
  }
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

test('renaming and deleting groups update hosts, preserve order, and never leave ghost empty folders', async (t) => {
  let current = [
    { ...emptyHost(), id: 'a', name: 'A', group: 'Prod' },
    { ...emptyHost(), id: 'b', name: 'B', group: 'Staging' },
  ]
  const { store, dialogs } = setup(t, {
    Reorder: async (order) => {
      const byId = new Map(current.map((item) => [item.id, item]))
      current = order.map((entry) => ({ ...byId.get(entry.id), group: entry.group }))
      return current
    },
  })
  store.restore(current)
  store.createGroup('Empty')
  store.reorderGroups(['Prod', 'Empty', 'Staging'])
  assert.deepEqual(store.groups.value, ['Prod', 'Empty', 'Staging'])

  // Rename non-empty group in place without leaving 'Prod' behind.
  dialogs.openRenameGroup('Prod')
  assert.equal(dialogs.modal.value, 'renameGroup')
  assert.equal(dialogs.groupTarget.value, 'Prod')
  await dialogs.saveGroup('Production')
  assert.equal(dialogs.modal.value, undefined)
  assert.deepEqual(store.groups.value, ['Production', 'Empty', 'Staging'])
  assert.equal(store.hosts.value.find((h) => h.id === 'a')?.group, 'Production')

  // Rename empty group in place.
  dialogs.openRenameGroup('Empty')
  await dialogs.saveGroup('Sandbox')
  assert.deepEqual(store.groups.value, ['Production', 'Sandbox', 'Staging'])

  // Deleting an empty group removes it immediately without opening a confirmation modal.
  dialogs.openDeleteGroup('Sandbox')
  assert.equal(dialogs.modal.value, undefined)
  assert.deepEqual(store.groups.value, ['Production', 'Staging'])

  // Deleting a non-empty group requires confirmation and moves its hosts to Ungrouped.
  dialogs.openDeleteGroup('Production')
  assert.equal(dialogs.modal.value, 'deleteGroup')
  await dialogs.confirmDeleteGroup()
  assert.equal(dialogs.modal.value, undefined)
  assert.deepEqual(store.groups.value, ['Staging'])
  assert.equal(store.hosts.value.find((h) => h.id === 'a')?.group, '')
})

test('reorderHosts preserves a group as an empty folder when dragging its last host out', async (t) => {
  let current = [
    { ...emptyHost(), id: 'a', name: 'A', group: 'Alpha' },
    { ...emptyHost(), id: 'b', name: 'B', group: 'Beta' },
  ]
  const { store } = setup(t, {
    Reorder: async (order) => {
      const byId = new Map(current.map((item) => [item.id, item]))
      current = order.map((entry) => ({ ...byId.get(entry.id), group: entry.group }))
      return current
    },
  })
  store.restore(current)
  const ok = await store.reorderHosts([
    { id: 'a', group: 'Beta' },
    { id: 'b', group: 'Beta' },
  ])
  assert.equal(ok, true)
  assert.equal(store.hosts.value.find((h) => h.id === 'a')?.group, 'Beta')
  assert.deepEqual(store.groups.value, ['Alpha', 'Beta'])
})
