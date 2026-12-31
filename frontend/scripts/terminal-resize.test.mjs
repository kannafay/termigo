import assert from 'node:assert/strict'
import test from 'node:test'
import { stabilizeTerminalCellMetrics } from '../src/terminal/cellMetrics.ts'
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

test('stabilizeTerminalCellMetrics keeps row height invariant across row-count changes at fractional DPI', () => {
  const rowEl = { style: {} }
  const screenEl = { style: {} }
  const bufferService = { cols: 80, rows: 31 }
  let spacingCalls = 0
  const renderer = {
    _coreBrowserService: { dpr: 1.25 },
    _bufferService: bufferService,
    _rowElements: [rowEl],
    _screenElement: screenEl,
    dimensions: {
      device: { cell: { width: 11, height: 24 }, canvas: { width: 0, height: 0 } },
      css: { cell: { width: 0, height: 0 }, canvas: { width: 0, height: 0 } },
    },
    _updateDimensions() {
      // Simulate xterm 6's rounding formula that leaks row count into cell height.
      const { device, css } = this.dimensions
      device.canvas.width = device.cell.width * bufferService.cols
      device.canvas.height = device.cell.height * bufferService.rows
      css.canvas.width = Math.round(device.canvas.width / 1.25)
      css.canvas.height = Math.round(device.canvas.height / 1.25)
      css.cell.width = css.canvas.width / bufferService.cols
      css.cell.height = css.canvas.height / bufferService.rows
      rowEl.style.height = `${css.cell.height}px`
      rowEl.style.lineHeight = `${css.cell.height}px`
    },
    _setDefaultSpacing() {
      spacingCalls++
    },
  }
  const terminal = {
    get cols() {
      return bufferService.cols
    },
    get rows() {
      return bufferService.rows
    },
    _core: { _renderService: { _renderer: { value: renderer } } },
  }

  assert.equal(stabilizeTerminalCellMetrics(terminal), true)
  assert.equal(spacingCalls, 1)
  assert.equal(renderer.dimensions.css.cell.height, 19.2)
  assert.equal(rowEl.style.height, '19.2px')
  assert.equal(rowEl.style.lineHeight, '19.2px')

  for (const rows of [29, 30, 32, 33, 34]) {
    bufferService.rows = rows
    renderer._updateDimensions()
    assert.equal(renderer.dimensions.css.cell.height, 19.2)
    assert.equal(rowEl.style.height, '19.2px')
    assert.equal(rowEl.style.lineHeight, '19.2px')
    assert.equal(screenEl.style.height, `${19.2 * rows}px`)
  }
})

test('reconnecting while a previous resize RPC is in flight still syncs the replacement session', async () => {
  const clock = createFakeClock()
  let currentSession = 'ssh-1'
  let size = { cols: 80, rows: 24 }
  const sent = []
  const firstRpc = Promise.withResolvers()

  const resizer = createTerminalResizer({
    conpty: () => false,
    canFit: () => true,
    session: () => currentSession,
    size: () => size,
    fit: () => {},
    sendResize: async (session, cols, rows) => {
      sent.push([session, cols, rows])
      if (session === 'ssh-1') await firstRpc.promise
    },
    onError: () => assert.fail('unexpected error'),
    remoteThrottleMs: 0,
    raf: clock.raf,
    cancelRaf: clock.cancelRaf,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
    now: clock.now,
  })
  resizer.resetSession('ssh-1', 80, 24)
  size = { cols: 100, rows: 30 }
  resizer.immediate()
  assert.deepEqual(sent, [['ssh-1', 100, 30]])

  // Reconnect while ssh-1 resize is still pending.
  currentSession = 'ssh-2'
  resizer.resetSession('ssh-2', 80, 24)
  size = { cols: 120, rows: 32 }
  resizer.immediate()
  // Blocked by in-flight ssh-1 RPC until it resolves.
  assert.deepEqual(sent, [['ssh-1', 100, 30]])

  firstRpc.resolve()
  await Promise.resolve()
  await Promise.resolve()
  assert.deepEqual(sent, [
    ['ssh-1', 100, 30],
    ['ssh-2', 120, 32],
  ])
})
