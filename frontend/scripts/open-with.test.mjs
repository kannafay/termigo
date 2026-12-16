import assert from 'node:assert/strict'
import { test } from 'node:test'
import { effectScope, shallowRef } from 'vue'
import { openTarget } from '../src/composables/fileActions.ts'
import { useOpenWith } from '../src/composables/useOpenWith.ts'
import { useTransfers } from '../src/composables/useTransfers.ts'

const item = { name: 'demo.txt', kind: 'file' }
const remote = openTarget('/srv/work', item, 'first')

function setup(t, target, transfer) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const launches = []
  const downloads = []
  const cancellations = []
  const current = shallowRef(target)
  const api = {
    async Open(...args) { launches.push(args); return true },
    async PickProgram() { return { id: 'picked', path: 'C:\\Apps\\Editor.exe' } },
    async Transfer(session, req) {
      downloads.push({ session, ...req })
      return transfer ? transfer(req) : { name: 'demo (1).txt', bytes: 100 }
    },
    async TransferProgress() { return null },
    async CancelTransfer(...args) { cancellations.push(args) },
  }
  const queue = scope.run(() => useTransfers(api, () => false))
  queue.remote.value = { id: 'first', path: '/other', blocked: false }
  const ui = scope.run(() => useOpenWith(
    () => current.value, queue, api, async () => 'C:\\Downloads', () => { current.value = undefined },
  ))
  return { ui, queue, api, current, launches, downloads, cancellations, scope }
}

test('only a single ordinary file or directory can be opened', () => {
  for (const kind of ['link', 'drive', 'other']) assert.equal(openTarget('/dir', { ...item, kind }, 's'), undefined)
  for (const name of ['', '.', '..', '../file', 'path\\file']) {
    assert.equal(openTarget('/dir', { ...item, name }, 's'), undefined)
  }
  assert.equal(openTarget('此电脑', item), undefined)
  assert.equal(openTarget('/dir', item, ''), undefined)
})

test('a local directory opens directly and a cancelled program picker keeps the previous choice', async t => {
  const { ui, api, launches, downloads } = setup(t, openTarget('C:\\', { name: 'Docs', kind: 'directory' }))
  assert.equal(ui.program.value, 'explorer')
  await ui.browse(true)
  api.PickProgram = async () => ({ id: '', path: '' })
  await ui.browse(true)
  await ui.open()
  assert.deepEqual(launches, [['C:\\', 'Docs', 'directory', 'picked']])
  assert.deepEqual(downloads, [])
})

test('a project without a local pane opens the actual downloaded name, reusing it on picker cancellation', async t => {
  const { ui, queue, current, launches, downloads, api } = setup(t, remote)
  const open = api.Open
  api.Open = async () => false
  await ui.browse(false)
  await ui.open()
  assert.equal(current.value, remote)
  assert.equal(ui.saved.value, 'demo (1).txt')
  assert.equal(queue.history.value[0].state, 'done')
  api.Open = open
  ui.program.value = 'notepad'
  await ui.open()
  assert.equal(current.value, undefined)
  assert.deepEqual(downloads, [{
    session: 'first', remote: '/srv/work', local: 'C:\\Downloads', name: item.name, kind: 'file',
    upload: false, conflict: 'keep', task: queue.history.value[0].id,
  }])
  assert.deepEqual(launches, [['C:\\Downloads', 'demo (1).txt', 'file', 'notepad']])
})

test('no external launch on transfer failure or an unavailable session', async t => {
  const { ui, launches, downloads, queue } = setup(t, remote, () => { throw Error('denied') })
  await ui.browse(false)
  await ui.open()
  assert.equal(ui.error.value, 'denied')
  queue.remote.value = undefined
  await ui.open()
  assert.match(ui.error.value, /断开/)
  assert.equal(downloads.length, 1)
  assert.deepEqual(launches, [])
})

test('a late completed transfer cannot launch after cancellation, tab disposal or reconnection', async t => {
  for (const action of ['cancel', 'close', 'reconnect']) {
    const work = Promise.withResolvers()
    const { ui, launches, downloads, queue, scope, cancellations } = setup(t, remote, () => work.promise)
    await ui.browse(false)
    const opening = ui.open()
    await ui.open()
    if (action === 'cancel') ui.cancel()
    else if (action === 'close') scope.stop()
    else queue.remote.value = { id: 'replacement', path: '/srv/work' }
    work.resolve({ name: item.name, bytes: 16 })
    await opening
    assert.equal(downloads.length, 1)
    if (action !== 'reconnect') assert.deepEqual(cancellations, [['first', downloads[0].task]])
    assert.deepEqual(launches, [])
  }
})
