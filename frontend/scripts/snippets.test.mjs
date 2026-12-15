import assert from 'node:assert/strict'
import { test } from 'node:test'
import { validCommand, validSnippet } from '../src/terminal/snippets.ts'

test('only nonempty single-line commands may be inserted', () => {
  assert.ok(validSnippet({ name: '查看状态', command: 'git status --short' }))
  assert.equal(validSnippet({ name: ' ', command: 'ls' }), false)
  for (const text of [null, 0, '', '  ', 'a\rb', 'a\nb', 'x\x03', 'a\u2028b', 'a\x1b[A', 'x\t']) {
    assert.equal(validCommand(text), false)
  }
})
