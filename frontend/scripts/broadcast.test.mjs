import assert from 'node:assert/strict'
import test from 'node:test'
import { createBroadcastController, isTerminalResponse } from '../src/composables/useBroadcast.ts'
import { shallowRef } from 'vue'

function makePane(tabKey, paneKey, title = `Tab ${tabKey}`) {
  const ready = shallowRef(true)
  const writes = []
  return {
    ready,
    writes,
    target: {
      id: `${tabKey}:${paneKey}`,
      tabKey,
      paneKey,
      title,
      detail: '',
      ready: () => ready.value,
      write: (text) => writes.push(text),
    },
  }
}

test('automated terminal protocol responses never broadcast while user keys and Ctrl+C do', () => {
  for (const reply of ['\x1b[24;1R', '\x1b[?62;22c', '\x1b[>0;276;0c', '\x1b[I', '\x1b[O', '\x1b]10;rgb:ffff/ffff/ffff\x07', '\x1b[0n']) {
    assert.equal(isTerminalResponse(reply), true, JSON.stringify(reply))
  }
  for (const input of ['ls -la\r', '\x03', '\x1b[A', '\x1b[B', '\t', 'echo 1']) {
    assert.equal(isTerminalResponse(input), false, JSON.stringify(input))
  }
})

test('tab broadcast syncs only the scoped tab splits and auto-stops when reduced below 2 panes', () => {
  const controller = createBroadcastController()
  const a0 = makePane(1, 0)
  const a1 = makePane(1, 1)
  const b0 = makePane(2, 0)
  controller.register(a0.target)
  controller.register(a1.target)
  controller.register(b0.target)

  assert.equal(controller.setTabBroadcast(2), false)
  assert.equal(controller.setTabBroadcast(1), true)
  assert.equal(controller.isTabBroadcasting(1), true)
  assert.equal(controller.isTabBroadcasting(2), false)

  controller.dispatch('1:0', 'uptime\r', () => a0.writes.push('uptime\r'))
  assert.deepEqual(a0.writes, ['uptime\r'])
  assert.deepEqual(a1.writes, ['uptime\r'])
  assert.deepEqual(b0.writes, [])

  // Typing in another tab never leaks into the broadcast group.
  controller.dispatch('2:0', 'local\r', () => b0.writes.push('local\r'))
  assert.deepEqual(a0.writes, ['uptime\r'])
  assert.deepEqual(a1.writes, ['uptime\r'])
  assert.deepEqual(b0.writes, ['local\r'])

  // Automated terminal reply stays strictly in the originating pane.
  controller.dispatch('1:0', '\x1b[12;5R', () => a0.writes.push('\x1b[12;5R'))
  assert.deepEqual(a0.writes, ['uptime\r', '\x1b[12;5R'])
  assert.deepEqual(a1.writes, ['uptime\r'])

  // Closing a split below 2 panes automatically turns off tab broadcast.
  controller.unregister('1:1')
  assert.equal(controller.mode.value, 'off')
  assert.equal(controller.activeCount.value, 0)
})

test('selected broadcast skips disconnected targets and stops when all selected targets close', () => {
  const controller = createBroadcastController()
  const a = makePane(1, 0, 'prod-1')
  const b = makePane(2, 0, 'prod-2')
  const c = makePane(3, 0, 'local')
  controller.register(a.target)
  controller.register(b.target)
  controller.register(c.target)

  assert.equal(controller.setSelectedBroadcast(['1:0', '2:0']), true)
  assert.equal(controller.activeCount.value, 2)
  assert.equal(controller.isTargetActive('1:0'), true)
  assert.equal(controller.isTargetActive('3:0'), false)

  controller.dispatch('1:0', 'df -h\r', () => a.writes.push('df -h\r'))
  assert.deepEqual(a.writes, ['df -h\r'])
  assert.deepEqual(b.writes, ['df -h\r'])
  assert.deepEqual(c.writes, [])

  // Disconnecting prod-2 skips writing to it without crashing.
  b.ready.value = false
  assert.equal(controller.activeCount.value, 1)
  controller.dispatch('1:0', 'free -m\r', () => a.writes.push('free -m\r'))
  assert.deepEqual(a.writes, ['df -h\r', 'free -m\r'])
  assert.deepEqual(b.writes, ['df -h\r'])

  controller.unregister('1:0')
  controller.unregister('2:0')
  assert.equal(controller.mode.value, 'off')
})

test('broadcast filters mouse reports, unwraps bracketed paste per target, and skips unready selections', () => {
  for (const mouse of ['\x1b[<0;12;5M', '\x1b[<35;12;5m', '\x1b[M !#']) {
    assert.equal(isTerminalResponse(mouse), true, JSON.stringify(mouse))
  }

  const controller = createBroadcastController()
  const a = makePane(1, 0, 'prod-1')
  const b = makePane(2, 0, 'prod-2')
  const c = makePane(3, 0, 'down')
  c.ready.value = false
  const bPasted = []
  b.target.paste = (text) => bPasted.push(text)

  controller.register(a.target)
  controller.register(b.target)
  controller.register(c.target)

  assert.equal(controller.setSelectedBroadcast(['1:0', '2:0', '3:0']), true)
  assert.equal(controller.isTargetActive('3:0'), false)

  controller.dispatch('1:0', '\x1b[200~echo hello\x1b[201~', () => a.writes.push('paste-self'))
  assert.deepEqual(a.writes, ['paste-self'])
  assert.deepEqual(b.writes, [])
  assert.deepEqual(bPasted, ['echo hello'])
})
