import assert from 'node:assert/strict'
import test from 'node:test'
import { createTerminalResizer } from '../src/terminal/resize.ts'

function createFakeClock() {
  let time = 0
  let nextId = 1
  const rafs = new Map()
  const timers = new Map()

  return {
    now: () => time,
    raf(cb) {
      const id = nextId++
      rafs.set(id, cb)
      return id
    },
    cancelRaf(id) {
      rafs.delete(id)
    },
    setTimer(cb, ms) {
      const id = nextId++
      timers.set(id, { at: time + ms, cb })
      return id
    },
    clearTimer(id) {
      timers.delete(id)
    },
    flushRaf() {
      const batch = [...rafs.entries()]
      rafs.clear()
      for (const [, cb] of batch) cb()
    },
    advance(ms) {
      time += ms
      for (const [id, entry] of [...timers.entries()]) {
        if (entry.at <= time) {
          timers.delete(id)
          entry.cb()
        }
      }
    },
  }
}

test('SSH terminal fits on every animation frame while dragging and coalesces remote PTY resizes', async () => {
  const clock = createFakeClock()
  let size = { cols: 80, rows: 24 }
  let target = { cols: 80, rows: 24 }
  let fitCount = 0
  const sent = []
  let active = true

  const resizer = createTerminalResizer({
    conpty: () => false,
    canFit: () => active,
    session: () => 'ssh-1',
    size: () => size,
    fit: () => {
      fitCount++
      size = { ...target }
    },
    sendResize: async (_session, cols, rows) => {
      sent.push([cols, rows])
    },
    onError: () => assert.fail('unexpected error'),
    remoteThrottleMs: 32,
    raf: clock.raf,
    cancelRaf: clock.cancelRaf,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
    now: clock.now,
  })
  resizer.resetSession('ssh-1', 80, 24)

  // Frame 1: fits immediately and sends leading remote resize.
  target = { cols: 90, rows: 24 }
  resizer.schedule()
  resizer.schedule()
  clock.flushRaf()
  assert.equal(fitCount, 1)
  assert.deepEqual(sent, [[90, 24]])

  // Frame 2 (16ms later): fits live on the next frame, coalesces remote RPC.
  clock.advance(16)
  target = { cols: 100, rows: 24 }
  resizer.schedule()
  clock.flushRaf()
  assert.equal(fitCount, 2)
  assert.deepEqual(sent, [[90, 24]])

  // Frame 3 (24ms): fits live again; once throttle window completes, sends final size.
  clock.advance(8)
  target = { cols: 112, rows: 26 }
  resizer.schedule()
  clock.flushRaf()
  assert.equal(fitCount, 3)
  assert.deepEqual(sent, [[90, 24]])

  clock.advance(10)
  await Promise.resolve()
  assert.deepEqual(sent, [
    [90, 24],
    [112, 26],
  ])

  // Disposing cancels any pending work.
  resizer.dispose()
  target = { cols: 120, rows: 30 }
  resizer.schedule()
  clock.flushRaf()
  assert.equal(fitCount, 3)
})

test('ConPTY waits for repaint before next shrink and resumes immediately on output', async () => {
  const clock = createFakeClock()
  let size = { cols: 80, rows: 24 }
  let target = { cols: 80, rows: 24 }
  let fitCount = 0
  const sent = []

  const resizer = createTerminalResizer({
    conpty: () => true,
    canFit: () => true,
    session: () => 'local-1',
    size: () => size,
    fit: () => {
      fitCount++
      size = { ...target }
    },
    sendResize: async (_session, cols, rows) => {
      sent.push([cols, rows])
    },
    onError: () => assert.fail('unexpected error'),
    conptyRepaintTimeoutMs: 140,
    raf: clock.raf,
    cancelRaf: clock.cancelRaf,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
    now: clock.now,
  })
  resizer.resetSession('local-1', 80, 24)

  // First resize fits and arms repaint guard.
  target = { cols: 70, rows: 24 }
  resizer.schedule()
  clock.flushRaf()
  await Promise.resolve()
  assert.equal(fitCount, 1)
  assert.deepEqual(sent, [[70, 24]])

  // Dragging again before ConPTY repaints defers fit so scrollback stays intact.
  clock.advance(16)
  target = { cols: 60, rows: 24 }
  resizer.schedule()
  clock.flushRaf()
  assert.equal(fitCount, 1)

  // As soon as ConPTY delivers its repaint output, pending resize runs on next frame.
  resizer.onOutput()
  clock.flushRaf()
  await Promise.resolve()
  assert.equal(fitCount, 2)
  assert.deepEqual(sent, [
    [70, 24],
    [60, 24],
  ])

  // If a quiet shell never outputs after resize, fallback timeout unblocks within 140ms.
  clock.advance(20)
  target = { cols: 55, rows: 24 }
  resizer.schedule()
  clock.flushRaf()
  assert.equal(fitCount, 2)

  clock.advance(140)
  clock.flushRaf()
  await Promise.resolve()
  assert.equal(fitCount, 3)
  assert.deepEqual(sent, [
    [70, 24],
    [60, 24],
    [55, 24],
  ])
})
