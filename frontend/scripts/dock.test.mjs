import assert from 'node:assert/strict'
import test from 'node:test'
import { nextSftpDock, parseSftpDock, resolveDockDropZone } from '../src/terminal/dock.ts'

test('parseSftpDock normalizes stored values and nextSftpDock cycles right -> bottom -> left', () => {
  assert.equal(parseSftpDock(null), 'right')
  assert.equal(parseSftpDock(''), 'right')
  assert.equal(parseSftpDock('top'), 'right')
  assert.equal(parseSftpDock('left'), 'left')
  assert.equal(parseSftpDock('bottom'), 'bottom')
  assert.equal(parseSftpDock('right'), 'right')

  assert.equal(nextSftpDock('right'), 'bottom')
  assert.equal(nextSftpDock('bottom'), 'left')
  assert.equal(nextSftpDock('left'), 'right')
})

test('resolveDockDropZone maps left, right, bottom, edge gutter, and far-out cancellation', () => {
  const bounds = { left: 200, top: 100, width: 1000, height: 600 }

  // Top & mid left/right halves snap cleanly to left or right.
  assert.equal(resolveDockDropZone({ x: 350, y: 250 }, bounds), 'left')
  assert.equal(resolveDockDropZone({ x: 1050, y: 250 }, bounds), 'right')
  assert.equal(resolveDockDropZone({ x: 650, y: 200 }, bounds), 'left')
  assert.equal(resolveDockDropZone({ x: 750, y: 200 }, bounds), 'right')

  // Lower-center area snaps to bottom; extreme bottom-left/right corners follow 45-degree diagonal.
  assert.equal(resolveDockDropZone({ x: 700, y: 550 }, bounds), 'bottom')
  assert.equal(resolveDockDropZone({ x: 500, y: 660 }, bounds), 'bottom')
  assert.equal(resolveDockDropZone({ x: 250, y: 520 }, bounds), 'left')
  assert.equal(resolveDockDropZone({ x: 1150, y: 520 }, bounds), 'right')

  // Dragging slightly past the window edge still stays snapped.
  assert.equal(resolveDockDropZone({ x: 170, y: 300 }, bounds), 'left')
  assert.equal(resolveDockDropZone({ x: 700, y: 740 }, bounds), 'bottom')

  // Dragging far outside cancels drop.
  assert.equal(resolveDockDropZone({ x: 50, y: 300 }, bounds), null)
  assert.equal(resolveDockDropZone({ x: 700, y: 0 }, bounds), null)
  assert.equal(resolveDockDropZone({ x: 700, y: 800 }, bounds), null)
})
