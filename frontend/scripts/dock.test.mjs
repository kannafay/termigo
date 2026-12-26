import assert from 'node:assert/strict'
import test from 'node:test'
import { nextSftpDock, parseSftpDock } from '../src/terminal/dock.ts'

test('parseSftpDock supports all 4 edges and nextSftpDock cycles right -> bottom -> left -> top', () => {
  assert.equal(parseSftpDock(null), 'right')
  assert.equal(parseSftpDock(''), 'right')
  assert.equal(parseSftpDock('invalid'), 'right')
  assert.equal(parseSftpDock('left'), 'left')
  assert.equal(parseSftpDock('right'), 'right')
  assert.equal(parseSftpDock('top'), 'top')
  assert.equal(parseSftpDock('bottom'), 'bottom')

  assert.equal(nextSftpDock('right'), 'bottom')
  assert.equal(nextSftpDock('bottom'), 'left')
  assert.equal(nextSftpDock('left'), 'top')
  assert.equal(nextSftpDock('top'), 'right')
})
