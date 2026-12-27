import assert from 'node:assert/strict'
import { test } from 'node:test'
import { effectScope, nextTick, shallowRef } from 'vue'
import { useDirectory } from '../src/composables/useDirectory.ts'
import { useDirectoryActions } from '../src/composables/useDirectoryActions.ts'
import { useTransfers } from '../src/composables/useTransfers.ts'

const listing = (path) => ({ path, parent: '/', entries: [] })
const file = { name: 'app.go', kind: 'file' }

function setup(t) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const transfers = scope.run(() => useTransfers({}, () => true))

  async function pane(id, read = async (path) => listing(path)) {
    const session = shallowRef(id)
    const saving = shallowRef(false)
    const revealed = []
    const owner = scope.run(() => effectScope())
    const directory = owner.run(() => useDirectory(read))
    await directory.navigate('/repo')
    const actions = owner.run(() => useDirectoryActions(
      directory, transfers, session, saving, (...args) => revealed.push(args),
    ))
    return { directory, actions, session, saving, revealed, close: () => owner.stop() }
  }
  return { pane, transfers }
}

test('refresh preserves queued transfers and closing an old pane never detaches its replacement', async (t) => {
  const { pane, transfers } = setup(t)
  const local = await pane()
  const remote = await pane('one')
  assert.equal(transfers.ready.value, true)
  transfers.togglePause()
  await transfers.run(true, [file.name])
  const job = transfers.waiting.value[0]
  assert.equal(job.session, 'one')
  await remote.directory.refresh()
  await nextTick()
  assert.equal(transfers.waiting.value[0], job)
  assert.equal(transfers.ready.value, true)

  const replacement = await pane('two')
  assert.equal(job.state, 'failed')
  assert.equal(transfers.pending.value, 0)
  remote.close()
  assert.equal(transfers.remote.value.id, 'two')
  local.close()
  assert.equal(transfers.local.value, undefined)
  assert.equal(transfers.remoteReady.value, true)
  replacement.close()
  assert.equal(transfers.remote.value, undefined)
})

test('file changes refresh and reveal only on the original path and connection', async (t) => {
  const { pane } = setup(t)
  const pending = Promise.withResolvers()
  let calls = 0
  const { actions, directory, session, revealed } = await pane('one', async (path) => {
    if (++calls === 3) await pending.promise
    return listing(path)
  })
  actions.beginEdit('rename', [file], 3)
  assert.equal(actions.edit.value.session, 'one')
  await actions.changed('new.go')
  assert.deepEqual(revealed, [['new.go', 3]])

  actions.beginEdit('rename', [file], 1)
  const change = actions.changed('stale.go')
  session.value = 'two'
  pending.resolve()
  await change
  assert.deepEqual(revealed, [['new.go', 3]])

  actions.beginEdit('rename', [file], 0)
  await directory.navigate('/repo/src')
  await actions.changed('moved.go')
  assert.equal(calls, 4)
  assert.deepEqual(revealed, [['new.go', 3]])
})

test('a disconnected remote pane drops pending file dialogs without becoming a local pane', async (t) => {
  const { pane, transfers } = setup(t)
  const { actions, session, saving } = await pane('one')
  saving.value = true
  actions.openWith('/repo', file)
  assert.equal(actions.external.value, undefined)
  saving.value = false
  actions.openWith('/repo', file)
  assert.equal(actions.external.value.session, 'one')
  session.value = ''
  await nextTick()
  assert.equal(actions.external.value, undefined)
  actions.beginEdit('delete', [file], 1)
  assert.equal(actions.edit.value, undefined)
  assert.equal(transfers.local.value, undefined)
  assert.equal(transfers.remote.value, undefined)
  assert.equal(transfers.remoteReady.value, false)
  session.value = 'two'
  await nextTick()
  actions.beginEdit('delete', [file], 1)
  assert.equal(actions.edit.value.session, 'two')
  session.value = ''
  await nextTick()
  assert.equal(actions.edit.value, undefined)
})
