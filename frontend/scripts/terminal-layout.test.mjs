import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createPaneLayout } from '../src/terminal/layout.ts'

function workspace(width = 808, height = 608) {
  const layout = createPaneLayout()
  layout.bounds = { x: 0, y: 0, width, height }
  return layout
}

test('nested splits preserve keys and closing a branch only expands its sibling', () => {
  const layout = workspace()
  layout.split('x')
  layout.split('y')
  assert.deepEqual(layout.geometry.panes, [
    { key: 0, x: 0, y: 0, width: 400, height: 608 },
    { key: 1, x: 408, y: 0, width: 400, height: 300 },
    { key: 2, x: 408, y: 308, width: 400, height: 300 },
  ])
  assert.equal(layout.current, 2)
  layout.close(1)
  assert.equal(layout.current, 2)
  assert.equal(layout.geometry.panes[1].height, 608)
  layout.close(2)
  assert.equal(layout.current, 0)
  layout.close(0)
  assert.deepEqual(layout.geometry.panes, [{ key: 0, ...layout.bounds }])
  layout.split('y')
  assert.equal(layout.current, 3)
})

test('preview, cancel, resize and reset preserve the proportions across window sizes', () => {
  const layout = workspace()
  layout.split('x')
  const divider = () => layout.geometry.dividers[0]
  layout.preview = { key: divider().split.key, size: 200 }
  assert.equal(divider().size, 200)
  layout.preview = undefined
  assert.equal(divider().size, 400)
  layout.resize(divider(), 200)
  layout.bounds = { ...layout.bounds, width: 208 }
  assert.equal(divider().size, 100)
  assert.equal(layout.canSplit('x'), false)
  layout.bounds = { ...layout.bounds, width: 1008 }
  assert.equal(divider().size, 250)
  layout.resize(divider())
  assert.equal(divider().size, 500)
})

test('ignore missing panes and enforce the minimum along each axis', () => {
  const layout = workspace(328, 215)
  layout.split('x', 100)
  layout.split('x')
  layout.split('x')
  layout.split('y')
  layout.close(100)
  assert.equal(layout.geometry.panes.length, 2)
  assert.equal(layout.current, 1)
  layout.bounds = { ...layout.bounds, height: 216 }
  layout.split('y', 0)
  assert.equal(layout.current, 2)
  assert.deepEqual(
    layout.geometry.panes.map((p) => p.key),
    [0, 2, 1],
  )
})
