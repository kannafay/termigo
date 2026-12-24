import assert from 'node:assert/strict'
import test from 'node:test'
import {
  computeMenuPosition,
  isTextInputType,
  sanitizePasteText,
  supportsSelectionRange,
} from '../src/textEdit.ts'

test('input type classification matches editable inputs and selectionRange support', () => {
  for (const type of ['text', 'password', 'search', 'url', 'tel', 'email', 'number', '']) {
    assert.equal(isTextInputType(type), true, type)
  }
  for (const type of ['checkbox', 'radio', 'range', 'color', 'file', 'button', 'submit', 'hidden']) {
    assert.equal(isTextInputType(type), false, type)
  }
  assert.equal(supportsSelectionRange('TEXTAREA'), true)
  assert.equal(supportsSelectionRange('INPUT', 'text'), true)
  assert.equal(supportsSelectionRange('INPUT', 'password'), true)
  assert.equal(supportsSelectionRange('INPUT', 'number'), false)
  assert.equal(supportsSelectionRange('INPUT', 'email'), false)
})

test('sanitizePasteText strips newlines for single-line inputs and enforces maxLength', () => {
  assert.equal(sanitizePasteText('hello\r\nworld\n!', false, -1, 0, 0), 'helloworld!')
  assert.equal(sanitizePasteText('line1\r\nline2\rline3', true, -1, 0, 0), 'line1\nline2\nline3')
  assert.equal(sanitizePasteText('abcdef', false, 8, 5, 1), 'abcd')
  assert.equal(sanitizePasteText('abcdef', false, 5, 5, 0), '')
})

test('computeMenuPosition flips and clamps context menu inside viewport bounds', () => {
  assert.deepEqual(computeMenuPosition(100, 120, 160, 180, 1000, 800), { left: 100, top: 120 })
  assert.deepEqual(computeMenuPosition(950, 750, 160, 180, 1000, 800), { left: 790, top: 570 })
  assert.deepEqual(computeMenuPosition(2, 4, 160, 180, 1000, 800), { left: 10, top: 10 })
})
