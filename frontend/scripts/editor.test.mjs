import assert from 'node:assert/strict'
import test from 'node:test'
import { bindDocument } from '../src/editor/document.ts'

function setup() {
  const calls = []
  let listener
  let model
  const released = []
  const restored = []
  const view = {
    onDidChangeModelContent(fn) {
      listener = fn
      return {
        dispose: () => {
          listener = undefined
        },
      }
    },
    setModel(next) {
      model = next
    },
    saveViewState() {
      return { file: model.name }
    },
    restoreViewState(state) {
      restored.push(state)
    },
    getValue(options) {
      assert.deepEqual(options, { lineEnding: '\n', preserveBOM: true })
      return model.text.replaceAll('\r\n', '\n')
    },
    setValue(next) {
      calls.push(['replace', next])
      model.text = next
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
  const binding = bindDocument(
    view,
    (text, name) => ({
      name,
      text,
      dispose: () => released.push(name),
    }),
    (text) => calls.push(['edit', text]),
  )
  binding.select(1, 'a.txt', 'original')
  return {
    binding,
    calls,
    released,
    restored,
    content: () => model?.text,
    type(next) {
      model.text = next
      listener?.({ isFlush: false })
    },
  }
}

test('typing, saving and undo do not feed the draft back through setValue', () => {
  const { binding, type, calls } = setup()
  type('\uFEFF第一行\r\n第二行')
  binding.select(1, 'a.txt', '\uFEFF第一行\n第二行')
  binding.setReadOnly(true)
  binding.setReadOnly(false)
  type('original')
  binding.select(1, 'a.txt', 'original')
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
  binding.select(1, 'a.txt', 'original')
  binding.select(1, 'a.txt', 'original')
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

test('switching tabs or browsing restores the right model without replacing its text', () => {
  const { binding, content, type, calls, released, restored } = setup()
  type('draft')
  binding.select(2, 'b.go', 'second')
  assert.equal(content(), 'second')
  binding.select(null, '', '')
  assert.equal(content(), undefined)
  binding.select(1, 'a.txt', 'draft')
  assert.equal(content(), 'draft')
  assert.deepEqual(restored, [{ file: 'a.txt' }])
  assert.deepEqual(calls, [['edit', 'draft']])
  binding.keep([1])
  assert.deepEqual(released, ['b.go'])
  binding.dispose()
  assert.deepEqual(released, ['b.go', 'a.txt'])
})
