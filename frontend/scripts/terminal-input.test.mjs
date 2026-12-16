import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { bindTerminalInput } from '../src/terminal/input.ts'

function pane(output = []) {
  const state = { id: 'first', selection: '', searches: 0, writes: [], copies: [] }
  const read = Promise.withResolvers()
  const textarea = { ownerDocument: {} }
  textarea.ownerDocument.activeElement = textarea
  let keydown, data
  const actions = bindTerminalInput(
    {
      textarea,
      cols: 8,
      buffer: {
        active: {
          length: output.length,
          getLine(index) {
            const cells = output[index]
            return {
              length: cells.length,
              translateToString: () => cells.join(''),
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
      attachCustomKeyEventHandler: (handler) => (keydown = handler),
      getSelection: () => state.selection,
      hasSelection: () => !!state.selection,
      paste: (text) => data(text),
    },
    {
      session: () => state.id,
      send: (key, text) => state.writes.push([key, text]),
      search: () => state.searches++,
      warn: assert.fail,
      clipboard: { Text: () => read.promise, SetText: async (text) => state.copies.push(text) },
    },
  )
  function press(code, options = {}) {
    return keydown({ type: 'keydown', code, ctrlKey: true, preventDefault() {}, ...options })
  }
  return { state, press, actions, data, read, textarea }
}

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

test('inserting a snippet uses the paste queue without reading the clipboard or adding Enter', async () => {
  const { actions, state } = pane()
  actions.paste('git status')
  await setImmediate()
  assert.deepEqual(state.writes, [['first', 'git status']])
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
