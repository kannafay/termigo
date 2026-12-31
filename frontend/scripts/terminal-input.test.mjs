import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { bindTerminalInput, selectText } from '../src/terminal/input.ts'
import { resetBindings, setBinding } from '../src/shortcuts.ts'

function pane(output = []) {
  const state = { id: 'first', selection: '', searches: 0, writes: [], copies: [], commands: [] }
  let clock = 1000
  let nextTimerId = 1
  const timers = new Map()
  const read = Promise.withResolvers()
  const hostWindow = new EventTarget()
  const ownerDocument = {
    focused: true,
    hasFocus: () => ownerDocument.focused,
    defaultView: hostWindow,
  }
  const textarea = Object.assign(new EventTarget(), { ownerDocument, value: '' })
  ownerDocument.activeElement = textarea
  let keydown, data, selectionChanged
  const terminal = {
    textarea,
    cols: 8,
    buffer: {
      active: {
        length: output.length,
        getLine(index) {
          const cells = output[index]
          return {
            length: cells.length,
            translateToString: (_trim, start, end) => cells.slice(start, end).join(''),
            getCell: (col) => ({
              getChars: () => cells[col],
              getWidth: () => (cells[col] === '界' ? 2 : 1),
            }),
          }
        },
      },
    },
    select: (...range) => (state.range = range),
    clearSelection: () => (state.range = null),
    onData: (handler) => (data = handler),
    onSelectionChange: (handler) => {
      selectionChanged = handler
      return { dispose() { selectionChanged = undefined } }
    },
    attachCustomKeyEventHandler: (handler) => (keydown = handler),
    getSelection: () => state.selection,
    hasSelection: () => !!state.selection,
    paste: (text) => data(text),
  }
  function advance(ms) {
    const target = clock + ms
    while (true) {
      let dueId = null
      let due = null
      for (const [id, item] of timers) {
        if (item.at <= target && (!due || item.at < due.at)) {
          dueId = id
          due = item
        }
      }
      if (!due) break
      timers.delete(dueId)
      clock = due.at
      due.fn()
    }
    clock = target
  }
  function setSelection(text) {
    state.selection = text
    selectionChanged?.()
  }
  const actions = bindTerminalInput(terminal, {
    session: () => state.id,
    send: (key, text) => state.writes.push([key, text]),
    search: () => state.searches++,
    snippets: () => state.commands.push('snippets'),
    split: (action) => state.commands.push(action),
    warn: assert.fail,
    clipboard: { Text: () => read.promise, SetText: async (text) => state.copies.push(text) },
    now: () => clock,
    schedule: (fn, ms) => {
      const id = nextTimerId++
      timers.set(id, { at: clock + ms, fn })
      return id
    },
    cancelSchedule: (id) => timers.delete(id),
  })
  function pressControl(gap = 30) {
    keydown({ type: 'keydown', key: 'Control', code: 'ControlLeft', ctrlKey: true, preventDefault() {} })
    advance(gap)
  }
  function releaseControl() {
    keydown({ type: 'keyup', key: 'Control', code: 'ControlLeft', ctrlKey: false, preventDefault() {} })
  }
  function press(code, options = {}) {
    const ctrlKey = options.ctrlKey ?? true
    if (ctrlKey && !options.skipControl && !options.repeat) {
      pressControl()
    }
    return keydown({ type: 'keydown', code, ctrlKey, preventDefault() {}, ...options })
  }
  return {
    state,
    press,
    pressControl,
    releaseControl,
    advance,
    setSelection,
    keydown,
    actions,
    data,
    read,
    textarea,
    terminal,
    ownerDocument,
    hostWindow,
  }
}

test('dragging in padding clears the selection and leaves Ctrl+C with the process', () => {
  const { terminal, state, press, actions } = pane([['p', 's'], [], [' '], []])
  for (const start of [
    { x: 3, y: 0 },
    { x: 0, y: 1 },
  ]) {
    state.range = 'unchanged'
    selectText(terminal, { start, end: { x: 1, y: 3 } })
    assert.equal(state.range, null)
  }
  state.selection = ' \r\n  '
  assert.equal(press('KeyC'), true)
  actions.copy()
  assert.deepEqual(state.copies, [])
})

test('mouse ranges keep intended indentation, interior blank lines, and complete wide glyphs', () => {
  const { terminal, state } = pane([['a'], [' ', 'b'], [], ['c', '界', ''], []])
  selectText(terminal, { start: { x: 4, y: 0 }, end: { x: 2, y: 4 } })
  assert.deepEqual(state.range, [0, 1, 19])
  selectText(terminal, { start: { x: 1, y: 1 }, end: { x: 7, y: 1 } })
  assert.deepEqual(state.range, [1, 1, 1])
  state.range = undefined
  selectText(terminal, { start: { x: 0, y: 3 }, end: { x: 1, y: 3 } })
  assert.equal(state.range, undefined)
})

test('select all keeps scrollback and inner blank lines, excluding unused rows and trailing cells', () => {
  const { state, press, actions } = pane([[], [' ', 'a'], [], ['é', '界', '', ' '], [' '], []])
  assert.equal(press('KeyA', { shiftKey: true }), false)
  assert.deepEqual(state.range, [0, 1, 19])
  state.range = null
  actions.selectAll()
  assert.deepEqual(state.range, [0, 1, 19])
  const empty = pane([[], [' ']])
  empty.actions.selectAll()
  assert.equal(empty.state.range, null)
})

test('terminal shortcuts preserve Ctrl+F and Ctrl+C without a selection', async () => {
  const { state, press, actions } = pane()
  assert.equal(press('KeyF'), true)
  assert.equal(press('KeyC'), true)
  assert.equal(press('KeyF', { shiftKey: true }), false)
  assert.equal(press('KeyF', { shiftKey: true, repeat: true }), false)
  assert.equal(press('KeyF', { shiftKey: true, isComposing: true }), true)
  assert.equal(press('F10', { ctrlKey: false, shiftKey: true }), false)
  assert.equal(state.searches, 1)
  state.selection = 'one'
  assert.equal(press('KeyC'), false)
  state.selection = 'two'
  actions.copy()
  await setImmediate()
  assert.deepEqual(state.copies, ['one', 'two'])
  assert.deepEqual(state.writes, [])
})

test('an open terminal picks up rebindings, ignores repeats and preserves the interrupt key', async (t) => {
  const { state, press } = pane()
  globalThis.localStorage = { setItem() {} }
  t.after(() => {
    resetBindings()
    delete globalThis.localStorage
  })
  assert.equal(setBinding('findOutput', 'Alt+R'), '')
  assert.equal(setBinding('copy', 'Ctrl+Shift+C'), '')
  assert.equal(press('KeyC'), true)
  state.selection = 'selected'
  assert.equal(press('KeyC', { shiftKey: true }), false)
  assert.equal(press('KeyF', { shiftKey: true }), true)
  assert.equal(press('KeyR', { ctrlKey: false, altKey: true }), false)
  for (const [id, code] of [['snippets', 'F1'], ['splitRight', 'F2'], ['splitDown', 'F3']]) {
    assert.equal(setBinding(id, code), '')
    assert.equal(press(code, { ctrlKey: false }), false)
    assert.equal(press(code, { ctrlKey: false, repeat: true }), false)
  }
  await setImmediate()
  assert.deepEqual(state.copies, ['selected'])
  assert.deepEqual(state.commands, ['snippets', 'splitRight', 'splitDown'])
  assert.equal(state.searches, 1)
})

test('a pending menu paste precedes the next keystroke', async () => {
  const { actions, data, read, state } = pane()
  actions.paste()
  data('\r')
  await setImmediate()
  assert.deepEqual(state.writes, [])
  read.resolve('text')
  await setImmediate()
  assert.deepEqual(state.writes, [
    ['first', 'text'],
    ['first', '\r'],
  ])
})

test('inserting a snippet uses the paste queue without reading the clipboard and optionally runs Enter', async () => {
  const { actions, state } = pane()
  actions.paste('git status')
  actions.paste('uptime', true)
  await setImmediate()
  assert.deepEqual(state.writes, [
    ['first', 'git status'],
    ['first', 'uptime'],
    ['first', '\r'],
  ])
})

test('a clipboard read cannot follow focus or a reconnect into a different session', async () => {
  for (const change of ['focus', 'session']) {
    const { press, textarea, state, read } = pane()
    assert.equal(press('KeyV'), false)
    await setImmediate()
    if (change === 'focus') textarea.ownerDocument.activeElement = null
    else state.id = 'second'
    read.resolve('text')
    await setImmediate()
    assert.deepEqual(state.writes, [])
  }
})

test('returning to the same terminal cannot revive pending or queued pastes', async () => {
  const { press, actions, textarea, read, state } = pane()
  press('KeyV')
  await setImmediate()
  actions.paste()
  textarea.dispatchEvent(new Event('blur'))
  textarea.dispatchEvent(new Event('focus'))
  read.resolve('stale')
  await setImmediate()
  assert.deepEqual(state.writes, [])
})

test('after blur, new input does not wait for the abandoned clipboard read', async () => {
  const { press, actions, data, textarea, read, state } = pane()
  press('KeyV')
  await setImmediate()
  textarea.dispatchEvent(new Event('blur'))
  textarea.dispatchEvent(new Event('focus'))
  data('a')
  actions.paste('fresh')
  data('\r')
  await setImmediate()
  assert.deepEqual(state.writes, [['first', 'a'], ['first', 'fresh'], ['first', '\r']])
  read.resolve('stale')
  await setImmediate()
  assert.equal(state.writes.length, 3)
})

test('ending a session releases its clipboard read even if the textarea stays focused', async () => {
  const { actions, state, press, data, read } = pane()
  press('KeyV')
  await setImmediate()
  actions.cancelPaste()
  state.id = 'second'
  data('fresh')
  await setImmediate()
  assert.deepEqual(state.writes, [['second', 'fresh']])
  read.reject(new Error('late clipboard failure'))
  await setImmediate()
  assert.deepEqual(state.writes, [['second', 'fresh']])
})

test('orphan keypress and leaked held repeats are blocked after focus changes', () => {
  const { keydown, press, textarea, hostWindow } = pane()
  let prevented = 0
  const event = (type, code, extra = {}) => ({
    type,
    code,
    ctrlKey: false,
    shiftKey: false,
    altKey: false,
    metaKey: false,
    preventDefault() {
      prevented++
    },
    ...extra,
  })

  // Focus landed on the terminal mid-keystroke: orphan Enter keypress must not fire.
  assert.equal(keydown(event('keypress', 'Enter', { key: 'Enter', charCode: 13 })), false)
  // A key already held before focus entered (Enter or Ctrl+C) must not leak repeat keydowns.
  assert.equal(keydown(event('keydown', 'Enter', { repeat: true })), false)
  assert.equal(keydown(event('keydown', 'KeyC', { ctrlKey: true, repeat: true })), false)
  assert.equal(prevented, 3)

  // A legitimate key press started inside the terminal allows its paired keypress and repeats.
  assert.equal(keydown(event('keydown', 'KeyA', { shiftKey: true, key: 'A' })), true)
  assert.equal(keydown(event('keypress', 'KeyA', { shiftKey: true, key: 'A', charCode: 65 })), true)
  assert.equal(keydown(event('keydown', 'Enter')), true)
  assert.equal(keydown(event('keydown', 'Enter', { repeat: true })), true)
  assert.equal(keydown(event('keyup', 'Enter')), true)
  assert.equal(keydown(event('keypress', 'Enter', { key: 'Enter', charCode: 13 })), false)

  // Holding Ctrl+C started inside the terminal without a selection still interrupts repeatedly.
  assert.equal(press('KeyC'), true)
  assert.equal(press('KeyC', { repeat: true }), true)

  // Blur (textarea or window) clears held-key tracking so returning focus cannot leak repeats.
  textarea.dispatchEvent(new Event('blur'))
  textarea.dispatchEvent(new Event('focus'))
  assert.equal(press('KeyC', { repeat: true }), false)

  assert.equal(keydown(event('keydown', 'Enter')), true)
  hostWindow.dispatchEvent(new Event('blur'))
  assert.equal(keydown(event('keydown', 'Enter', { repeat: true })), false)
})

test('spurious Ctrl+C from focus return, pre-held Ctrl, Ctrl+Alt+C, or post-mouseup SendInput is blocked', async () => {
  const { press, pressControl, releaseControl, advance, setSelection, keydown, textarea, hostWindow, state } = pane()

  // 1. Pre-held Ctrl (Control keydown happened in another app/overlay before focus entered): blocked.
  assert.equal(press('KeyC', { skipControl: true }), false)

  // 2. Ctrl+C forwarded right as window focus returns (<100ms): blocked.
  hostWindow.dispatchEvent(new Event('blur'))
  hostWindow.dispatchEvent(new Event('focus'))
  advance(20)
  pressControl(20)
  assert.equal(press('KeyC', { skipControl: true }), false)
  releaseControl()

  // After focus settles, normal human Ctrl+C works immediately.
  advance(120)
  assert.equal(press('KeyC'), true)
  releaseControl()

  // 3. Synthetic SendInput(Ctrl+C) bursts after selection+click (even with 15-25ms Sleep gaps
  //    or arriving between mousedown and mouseup) never send ^C, while still copying when selected.
  setSelection('selected line')
  hostWindow.dispatchEvent(new Event('mouseup'))
  advance(120)
  // User clicks inside terminal -> mousedown clears selection before delayed SendInput arrives.
  hostWindow.dispatchEvent(new Event('mousedown'))
  setSelection('')
  advance(20)
  pressControl(15)
  assert.equal(press('KeyC', { skipControl: true }), false)
  advance(15)
  keydown({ type: 'keyup', code: 'KeyC', key: 'c', ctrlKey: true, preventDefault() {} })
  advance(10)
  releaseControl()
  advance(100)
  await setImmediate()
  assert.deepEqual(state.writes, [])

  // 4. Synthetic SendInput with wScan=0 (empty event.code, keyCode=67):
  //    copies when text is selected, and never leaks ^C when selection is empty.
  setSelection('copied by helper')
  hostWindow.dispatchEvent(new Event('mouseup'))
  advance(40)
  keydown({ type: 'keydown', key: 'Control', code: '', keyCode: 17, ctrlKey: true, preventDefault() {} })
  advance(10)
  assert.equal(
    keydown({ type: 'keydown', key: 'c', code: '', keyCode: 67, ctrlKey: true, preventDefault() {} }),
    false,
  )
  keydown({ type: 'keyup', key: 'c', code: '', keyCode: 67, ctrlKey: true, preventDefault() {} })
  keydown({ type: 'keyup', key: 'Control', code: '', keyCode: 17, ctrlKey: false, preventDefault() {} })
  await setImmediate()
  assert.deepEqual(state.copies, ['copied by helper'])
  assert.deepEqual(state.writes, [])

  setSelection('')
  advance(3000)
  keydown({ type: 'keydown', key: 'Control', code: '', keyCode: 17, ctrlKey: true, preventDefault() {} })
  advance(15)
  assert.equal(
    keydown({ type: 'keydown', key: 'c', code: '', keyCode: 67, ctrlKey: true, preventDefault() {} }),
    false,
  )
  advance(10)
  keydown({ type: 'keyup', key: 'c', code: '', keyCode: 67, ctrlKey: true, preventDefault() {} })
  keydown({ type: 'keyup', key: 'Control', code: '', keyCode: 17, ctrlKey: false, preventDefault() {} })
  advance(100)
  await setImmediate()
  assert.deepEqual(state.writes, [])

  // 5. Real human Ctrl+C right after clicking the terminal (keys held normally past verification)
  //    delivers ^C reliably.
  hostWindow.dispatchEvent(new Event('mousedown'))
  hostWindow.dispatchEvent(new Event('mouseup'))
  advance(150)
  pressControl(40)
  assert.equal(press('KeyC', { skipControl: true }), false)
  advance(60)
  keydown({ type: 'keyup', code: 'KeyC', key: 'c', ctrlKey: true, preventDefault() {} })
  advance(40)
  releaseControl()
  await setImmediate()
  assert.deepEqual(state.writes, [['first', '\x03']])

  // 6. Blur or session end during deferral cancels pending ^C so it cannot leak.
  state.writes.length = 0
  hostWindow.dispatchEvent(new Event('mouseup'))
  advance(100)
  pressControl(40)
  assert.equal(press('KeyC', { skipControl: true }), false)
  advance(20)
  textarea.dispatchEvent(new Event('blur'))
  advance(100)
  await setImmediate()
  assert.deepEqual(state.writes, [])

  // 7. Ctrl+Alt+C (global hotkey) and composing Ctrl+C without selection never leak SIGINT.
  textarea.dispatchEvent(new Event('focus'))
  advance(2500)
  assert.equal(press('KeyC', { altKey: true }), false)
  releaseControl()
  assert.equal(press('KeyC', { isComposing: true }), false)
  releaseControl()
  assert.equal(press('KeyC'), true)
})

test('unfocused windows ignore terminal keys and composing Ctrl+C still copies selection', async () => {
  const { keydown, press, state, ownerDocument } = pane()
  ownerDocument.focused = false
  assert.equal(press('KeyC'), false)
  assert.equal(keydown({ type: 'keydown', code: 'Enter', preventDefault() {} }), false)
  assert.equal(keydown({ type: 'keypress', code: 'Enter', charCode: 13, preventDefault() {} }), false)

  ownerDocument.focused = true
  state.selection = 'copied during ime'
  assert.equal(press('KeyC', { isComposing: true }), false)
  await setImmediate()
  assert.deepEqual(state.copies, ['copied during ime'])
  assert.deepEqual(state.writes, [])
})
