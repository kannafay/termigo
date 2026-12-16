import assert from 'node:assert/strict'
import test from 'node:test'
import { bindDocument } from '../src/editor/document.ts'

function setup() {
  const calls = []
  let listener
  let content = 'original'
  const view = {
    onDidChangeModelContent(fn) {
      listener = fn
      return {
        dispose: () => {
          listener = undefined
        },
      }
    },
    getValue(options) {
      assert.deepEqual(options, { lineEnding: '\n', preserveBOM: true })
      return content.replaceAll('\r\n', '\n')
    },
    setValue(next) {
      calls.push(['replace', next])
      content = next
      listener?.({ isFlush: true })
    },
    setPosition(position) {
      calls.push(position)
    },
    setScrollPosition(position) {
      calls.push(position)
    },
    updateOptions(options) {
      calls.push(options)
    },
    dispose() {
      calls.push('disposed')
    },
  }
  const binding = bindDocument(view, content, (text) => calls.push(['edit', text]))
  return {
    binding,
    calls,
    type(next) {
      content = next
      listener?.({ isFlush: false })
    },
  }
}

test('typing, saving and undo do not feed the draft back through setValue', () => {
  const { binding, type, calls } = setup()
  type('\uFEFF第一行\r\n第二行')
  binding.setText('\uFEFF第一行\n第二行')
  binding.setReadOnly(true)
  binding.setReadOnly(false)
  type('original')
  binding.setText('original')
  assert.deepEqual(calls, [
    ['edit', '\uFEFF第一行\n第二行'],
    { readOnly: true },
    { readOnly: false },
    ['edit', 'original'],
  ])
})

test('discard and reload restore the remote text and cursor without creating a new edit', () => {
  const { binding, type, calls } = setup()
  type('draft')
  binding.setText('original')
  binding.setText('original')
  assert.deepEqual(calls, [
    ['edit', 'draft'],
    ['replace', 'original'],
    { lineNumber: 1, column: 1 },
    { scrollTop: 0, scrollLeft: 0 },
  ])
})

test('closing the file releases the editor and ignores late changes', () => {
  const { binding, type, calls } = setup()
  binding.dispose()
  type('stale')
  assert.deepEqual(calls, ['disposed'])
})
