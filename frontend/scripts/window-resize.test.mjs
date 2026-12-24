import assert from 'node:assert/strict'
import test from 'node:test'
import { isWindowResizeCursor, startWindowResizeGuard } from '../src/windowResize.ts'

function setupDocument(t, initialCursor = '') {
  const listeners = new Map()
  const doc = {
    body: { style: { cursor: initialCursor } },
    addEventListener(type, fn, capture) {
      assert.equal(capture, true)
      if (!listeners.has(type)) listeners.set(type, new Set())
      listeners.get(type).add(fn)
    },
    removeEventListener(type, fn, capture) {
      assert.equal(capture, true)
      listeners.get(type)?.delete(fn)
    },
  }
  const stops = []
  globalThis.document = doc
  t.after(() => {
    for (const stop of stops) stop()
    delete globalThis.document
  })
  function start(host) {
    const stop = startWindowResizeGuard(host)
    stops.push(stop)
    return stop
  }
  function dispatch(type, button = 0) {
    const event = {
      button,
      stopped: false,
      prevented: false,
      stopPropagation() {
        this.stopped = true
      },
      preventDefault() {
        this.prevented = true
      },
    }
    for (const fn of listeners.get(type) ?? []) fn(event)
    return event
  }
  return { doc, start, dispatch }
}

test('recognises Wails frameless window resize cursors only', () => {
  for (const cursor of ['ew-resize', 'ns-resize', 'nwse-resize', 'nesw-resize']) {
    assert.equal(isWindowResizeCursor(cursor), true)
  }
  for (const cursor of ['', 'auto', 'default', 'pointer', 'col-resize', 'row-resize']) {
    assert.equal(isWindowResizeCursor(cursor), false)
  }
})

test('blocks edge scrollbar/button capture without cancelling mousedown for Wails', (t) => {
  const { doc, start, dispatch } = setupDocument(t, 'ew-resize')
  start()

  const pointer = dispatch('pointerdown', 0)
  assert.equal(pointer.stopped, true)
  assert.equal(pointer.prevented, false)

  const mouse = dispatch('mousedown', 0)
  assert.equal(mouse.stopped, true)
  assert.equal(mouse.prevented, true)

  const click = dispatch('click', 0)
  assert.equal(click.stopped, true)
  assert.equal(click.prevented, true)

  // Secondary button and normal interior cursors pass through untouched.
  const rightPointer = dispatch('pointerdown', 2)
  assert.equal(rightPointer.stopped, false)

  doc.body.style.cursor = ''
  const interiorPointer = dispatch('pointerdown', 0)
  const interiorMouse = dispatch('mousedown', 0)
  assert.equal(interiorPointer.stopped, false)
  assert.equal(interiorMouse.stopped, false)
  assert.equal(interiorMouse.prevented, false)
})

test('disables edge resize while maximised and restores it afterwards', async (t) => {
  const { start, dispatch } = setupDocument(t, 'nesw-resize')
  let onMaximise = () => {}
  let onRestore = () => {}
  const calls = []
  start({
    isMaximised: () => Promise.resolve(false),
    onMaximise(fn) {
      onMaximise = fn
      return () => {}
    },
    onRestore(fn) {
      onRestore = fn
      return () => {}
    },
    setResizable(value) {
      calls.push(value)
    },
  })

  await Promise.resolve()
  assert.deepEqual(calls, [])

  onMaximise()
  assert.deepEqual(calls, [false])
  assert.equal(dispatch('pointerdown', 0).stopped, false)
  assert.equal(dispatch('click', 0).stopped, false)

  onRestore()
  assert.deepEqual(calls, [false, true])
  assert.equal(dispatch('pointerdown', 0).stopped, true)
})
