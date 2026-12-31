import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope, shallowRef, watch } from 'vue'
import { closeImpact, useExitProtection, watchEdits } from '../src/composables/useExitProtection.ts'
import { useRemoteText } from '../src/composables/useRemoteText.ts'
import { confirmCloseTab, setConfirmCloseTab, useTabActions } from '../src/composables/useTabActions.ts'
import { useTabs } from '../src/composables/useTabs.ts'
import { useTransfers } from '../src/composables/useTransfers.ts'

const host = { id: 'A', name: 'Server' }

function setup(t, confirmClose = false) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const busy = shallowRef(false)
  const dialog = shallowRef(false)
  const finished = []
  const state = useTabs()
  const tabs = () => state.tabs.value
  const exit = useExitProtection(tabs, () => busy.value, () => dialog.value, (action) => finished.push(action))
  const actions = useTabActions(
    tabs,
    state.close,
    () => {},
    state.duplicate,
    state.files,
    undefined,
    () => confirmClose,
  )
  return { ...state, tabs, actions, exit, busy, dialog, finished, scope }
}

test('tray quit, restart and update all protect a standalone draft, even when saving fails', async (t) => {
  const { files, tabs, scope, exit, finished } = setup(t)
  files(host)
  const { activity } = tabs()[0]
  const file = shallowRef({ session: 'A', path: '/', name: 'demo.txt' })
  const writing = Promise.withResolvers()
  const editor = scope.run(() => {
    const model = useRemoteText({
      ReadRemoteText: async () => ({ text: 'original', revision: '1' }),
      SaveRemoteText: () => writing.promise,
    }, () => file.value, () => 'A', () => {})
    watchEdits(model, (value) => { activity.edits = value })
    return model
  })
  await setImmediate()
  assert.equal(exit.impact.value.needsConfirmation, false)
  editor.draft.value = 'keep me'
  for (const action of ['quit', 'restart', 'update']) {
    exit.request(action)
    assert.equal(exit.pending.value, action)
    assert.match(exit.description.value, /1 个文件/)
    exit.pending.value = undefined
    exit.confirm()
    assert.equal(editor.draft.value, 'keep me')
  }
  const saving = editor.save()
  exit.request('quit')
  exit.confirm()
  assert.equal(exit.impact.value.blocked, true)
  assert.deepEqual(finished, [])
  writing.reject(Error('conflict'))
  await saving
  assert.equal(exit.impact.value.blocked, false)
  assert.equal(exit.impact.value.dirty, 1)
  exit.pending.value = undefined
  file.value = undefined
  exit.request('quit')
  assert.deepEqual(finished, ['quit'])
})

test('count running, paused and conflicting jobs once, ignore history and preserve work on cancel', async (t) => {
  const { files, tabs, scope, exit, actions, finished } = setup(t)
  files(host)
  const { key, activity } = tabs()[0]
  const copy = Promise.withResolvers()
  const queue = scope.run(() => {
    const state = useTransfers({
      Transfer: () => copy.promise,
      TransferProgress: async () => null,
      CancelTransfer: async () => assert.fail('dismissal must not cancel any transfer'),
    }, () => true)
    watch(state.pending, (count) => { activity.transfers = count }, { flush: 'sync' })
    return state
  })
  queue.local.value = { path: 'local' }
  queue.remote.value = { id: 'A', path: '/' }
  const running = queue.run(true, ['one', 'two'])
  queue.togglePause()
  actions.closeOne(key)
  assert.equal(actions.confirming.value, true)
  assert.match(actions.description.value, /2 项未完成/)
  actions.confirming.value = false
  actions.confirmClose()
  assert.equal(tabs().length, 1)
  copy.resolve({ conflict: true })
  await setImmediate()
  assert.equal(queue.current.value.state, 'conflict')
  exit.request('quit')
  assert.match(exit.description.value, /2 项未完成/)
  exit.pending.value = undefined
  queue.answer('skip')
  await running
  assert.equal(queue.paused.value, true)
  for (const action of ['quit', 'restart', 'update']) {
    exit.request(action)
    assert.match(exit.description.value, /1 项未完成/)
    exit.pending.value = undefined
  }
  assert.deepEqual(finished, [])
  queue.cancel()
  assert.equal(queue.history.value.length, 2)
  assert.equal(exit.impact.value.needsConfirmation, false)
  actions.closeOne(key)
  assert.equal(tabs().length, 0)
})

test('batch close uses the original targets and rechecks writes, including background editors', (t) => {
  const { open, files, openRemoteFile, tabs, duplicate, actions, exit } = setup(t)
  files(host)
  const source = tabs()[0]
  openRemoteFile(host, { path: '/etc', name: 'hosts' })
  const editor = tabs()[1]
  editor.activity.edits = { dirty: 2, saving: false }
  editor.activity.transfers = 1
  duplicate(editor.key)
  assert.equal(tabs().length, 2)
  source.activity.transfers = 3
  duplicate(source.key)
  assert.equal(closeImpact(tabs()).dirty, 2)
  assert.equal(closeImpact(tabs()).transfers, 4)
  open(null)
  actions.actions(source.key, source.title, 0).find((a) => a.label === '关闭右边').run()
  assert.match(actions.description.value, /2 个文件/)
  assert.match(actions.description.value, /1 项未完成/)
  assert.equal(exit.impact.value.transfers, 4)
  files(host)
  const late = tabs().at(-1)
  late.activity.edits = { dirty: 1, saving: true }
  editor.activity.edits = { dirty: 2, saving: true }
  actions.confirmClose()
  assert.equal(tabs().length, 5)
  editor.activity.edits = { dirty: 0, saving: false }
  assert.doesNotMatch(actions.description.value, /未保存/)
  actions.confirmClose()
  assert.deepEqual(tabs(), [source, late])
  assert.equal(exit.impact.value.blocked, true)
})

test('clean single tabs close directly, restart and update confirmations cannot be replayed or replaced', (t) => {
  const { open, tabs, actions, busy, dialog, exit, finished } = setup(t)
  open(null)
  exit.request('restart')
  assert.equal(exit.pending.value, 'restart')
  exit.pending.value = undefined
  actions.closeOne(tabs()[0].key)
  assert.equal(tabs().length, 0)
  dialog.value = true
  exit.request('restart')
  assert.equal(exit.pending.value, 'restart')
  exit.pending.value = undefined
  dialog.value = false
  exit.request('update')
  exit.request('quit')
  busy.value = true
  exit.confirm()
  assert.deepEqual(finished, [])
  busy.value = false
  exit.confirm()
  exit.confirm()
  assert.deepEqual(finished, ['update'])
  busy.value = true
  exit.request('quit')
  exit.confirm()
  assert.equal(exit.pending.value, 'quit')
  assert.deepEqual(finished, ['update'])
})

test('terminal tabs protect embedded SFTP activity, focus existing host sessions, and sync host edits', (t) => {
  const { openOrFocusHost, syncHosts, files, tabs, active, actions } = setup(t)
  const server = { id: 'H1', name: 'Old Name', address: '10.0.0.1', port: 22, user: 'root', group: 'Prod', favorite: false, auth: '', identityFile: '' }
  assert.equal(openOrFocusHost(server, false), false)
  assert.equal(tabs().length, 1)
  const termKey = tabs()[0].key

  // Re-clicking same host focuses existing tab instead of duplicating.
  active.value = 0
  assert.equal(openOrFocusHost(server, false), true)
  assert.equal(active.value, termKey)
  assert.equal(tabs().length, 1)

  // Opening a second parallel session sets skipForwards to avoid port collisions.
  assert.equal(openOrFocusHost(server, true), false)
  assert.equal(tabs().length, 2)
  assert.equal(tabs()[1].skipForwards, true)

  // Live host edits update both cosmetic metadata and connection fields (e.g. proxy) for reconnect.
  files(server)
  syncHosts([{ ...server, name: 'Renamed API', icon: 'debian', color: 'blue', proxy: { type: 'direct', address: '', port: 0, user: '' } }])
  assert.equal(tabs()[0].title, 'Renamed API')
  assert.equal(tabs()[0].host.icon, 'debian')
  assert.equal(tabs()[0].host.proxy.type, 'direct')
  assert.equal(tabs()[2].title, 'SFTP · Renamed API')
  assert.equal(tabs()[2].host.proxy.type, 'direct')

  // Embedded SFTP drawer unsaved edits inside a terminal tab trigger close protection.
  tabs()[0].activity.edits = { dirty: 1, saving: false }
  actions.closeOne(termKey)
  assert.equal(actions.confirming.value, true)
  assert.match(actions.description.value, /1 个文件/)
})

test('remote file editor tabs deduplicate by host and path and protect unsaved drafts', (t) => {
  const { openRemoteFile, tabs, active, actions } = setup(t)
  const server = { id: 'H1', name: 'Prod', address: '10.0.0.1', port: 22, user: 'root', group: '', favorite: false, auth: '', identityFile: '' }

  openRemoteFile(server, { path: '/root', name: '.bash_history' })
  assert.equal(tabs().length, 1)
  const firstKey = tabs()[0].key
  assert.equal(tabs()[0].kind, 'editor')
  assert.equal(tabs()[0].title, '.bash_history')

  // Opening a different file adds a second editor tab.
  openRemoteFile(server, { path: '/etc/nginx', name: 'nginx.conf' })
  assert.equal(tabs().length, 2)
  assert.equal(active.value, tabs()[1].key)

  // Re-opening the first file focuses its existing tab instead of duplicating.
  openRemoteFile(server, { path: '/root', name: '.bash_history' })
  assert.equal(tabs().length, 2)
  assert.equal(active.value, firstKey)

  // Unsaved edits in an editor tab trigger close confirmation titled "关闭文件".
  tabs()[0].activity.edits = { dirty: 1, saving: false }
  actions.closeOne(firstKey)
  assert.equal(actions.confirming.value, true)
  assert.equal(actions.request.value.title, '关闭文件')
  assert.match(actions.description.value, /1 个文件/)

  // Local editor tabs (host: null) also deduplicate cleanly without colliding with remote tabs.
  openRemoteFile(null, { path: 'C:\\Users\\kanna', name: 'notes.md' })
  assert.equal(tabs().length, 3)
  const localKey = tabs()[2].key
  openRemoteFile(null, { path: 'C:\\Users\\kanna', name: 'notes.md' })
  assert.equal(tabs().length, 3)
  assert.equal(active.value, localKey)
})

test('tab close confirmation protects terminal, split and SFTP tabs while clean editor tabs close directly', (t) => {
  const { open, files, openRemoteFile, tabs, actions } = setup(t, true)
  open(null)
  const term = tabs()[0]
  term.layout.bounds = { x: 0, y: 0, width: 800, height: 600 }
  term.layout.split('y')

  actions.closeOne(term.key)
  assert.equal(actions.confirming.value, true)
  assert.match(actions.description.value, /2 个分屏会话/)
  assert.equal(tabs().length, 1)
  actions.confirmClose()
  assert.equal(tabs().length, 0)

  files(host)
  const sftpKey = tabs()[0].key
  actions.closeOne(sftpKey)
  assert.equal(actions.confirming.value, true)
  assert.match(actions.description.value, /SFTP 连接/)
  actions.confirming.value = false

  openRemoteFile(null, { path: 'C:\\Users\\kanna', name: 'readme.md' })
  const editorKey = tabs()[1].key
  actions.closeOne(editorKey)
  assert.equal(actions.confirming.value, false)
  assert.equal(tabs().length, 1)

  // Checking "不再提醒" disables future session close confirmations, but never bypasses unsaved edits.
  setConfirmCloseTab(true)
  t.after(() => setConfirmCloseTab(true))
  const sftpTab = tabs()[0]
  sftpTab.activity.edits = { dirty: 1, saving: false }
  actions.closeOne(sftpTab.key)
  assert.equal(actions.request.value.canSuppress, false)
  actions.confirmClose(true)
  assert.equal(confirmCloseTab.value, true)

  open(null)
  const cleanTerm = tabs()[0]
  actions.closeOne(cleanTerm.key)
  assert.equal(actions.request.value.canSuppress, true)
  actions.confirmClose(true)
  assert.equal(confirmCloseTab.value, false)
})

test('exit protection accounts for standalone editor windows and editor tab popout action', (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  const state = useTabs()
  const finished = []
  const popped = []
  const external = shallowRef({ open: 1, dirty: 0, saving: 0 })
  const exit = useExitProtection(
    () => state.tabs.value,
    () => false,
    () => false,
    (action) => finished.push(action),
    () => external.value,
  )
  const actions = useTabActions(
    () => state.tabs.value,
    state.close,
    () => {},
    state.duplicate,
    state.files,
    undefined,
    () => false,
    (key) => popped.push(key),
  )

  // Clean open editor window triggers restart confirmation but allows quit.
  exit.request('restart')
  assert.equal(exit.pending.value, 'restart')
  exit.pending.value = undefined
  exit.request('quit')
  assert.deepEqual(finished, ['quit'])

  // Dirty/transferring standalone windows block silent quit and block confirmation while saving.
  external.value = { open: 1, dirty: 1, saving: 1, transfers: 2 }
  exit.request('quit')
  assert.equal(exit.pending.value, 'quit')
  assert.match(exit.description.value, /1 个文件/)
  assert.match(exit.description.value, /2 项未完成的传输/)
  assert.equal(exit.impact.value.blocked, true)
  exit.confirm()
  assert.deepEqual(finished, ['quit'])
  external.value = { open: 1, dirty: 1, saving: 0, transfers: 0 }
  exit.confirm()
  assert.deepEqual(finished, ['quit', 'quit'])

  // All tab types expose "移到新窗口" and invoke popout callback.
  state.openRemoteFile(null, { path: 'D:\\WWW', name: 'wp-cron.php' })
  state.open(null)
  state.files(null)
  for (let i = 0; i < state.tabs.value.length; i++) {
    const tab = state.tabs.value[i]
    const popoutItem = actions.actions(tab.key, tab.title, i).find((a) => a.label === '移到新窗口')
    assert.ok(popoutItem, `expected popout action for ${tab.kind}`)
    popoutItem.run()
  }
  assert.deepEqual(
    popped,
    state.tabs.value.map((t) => t.key),
  )
})
