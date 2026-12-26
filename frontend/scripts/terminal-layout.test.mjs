import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createPaneLayout, resolvePaneDropTarget } from '../src/terminal/layout.ts'

function workspace(width = 801, height = 601) {
  const layout = createPaneLayout()
  layout.bounds = { x: 0, y: 0, width, height }
  return layout
}

test('nested splits preserve keys and closing a branch only expands its sibling', () => {
  const layout = workspace()
  layout.split('x')
  layout.split('y')
  assert.deepEqual(layout.geometry.panes, [
    { key: 0, x: 0, y: 0, width: 400, height: 601 },
    { key: 1, x: 401, y: 0, width: 400, height: 300 },
    { key: 2, x: 401, y: 301, width: 400, height: 300 },
  ])
  assert.equal(layout.current, 2)
  layout.close(1)
  assert.equal(layout.current, 2)
  assert.equal(layout.geometry.panes[1].height, 601)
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
  layout.bounds = { ...layout.bounds, width: 201 }
  assert.equal(divider().size, 100)
  assert.equal(layout.canSplit('x'), false)
  layout.bounds = { ...layout.bounds, width: 1001 }
  assert.equal(divider().size, 250)
  layout.resize(divider())
  assert.equal(divider().size, 500)
})

test('ignore missing panes and enforce the minimum along each axis', () => {
  const layout = workspace(321, 208)
  layout.split('x', 100)
  layout.split('x')
  layout.split('x')
  layout.split('y')
  layout.close(100)
  assert.equal(layout.geometry.panes.length, 2)
  assert.equal(layout.current, 1)
  layout.bounds = { ...layout.bounds, height: 209 }
  layout.split('y', 0)
  assert.equal(layout.current, 2)
  assert.deepEqual(
    layout.geometry.panes.map((p) => p.key),
    [0, 2, 1],
  )
})

test('movePane swaps panes and rearranges stacked splits into side-by-side splits without losing keys', () => {
  const layout = workspace(801, 601)
  layout.split('y')
  assert.deepEqual(
    layout.geometry.panes.map((p) => [p.key, p.x, p.y, p.width, p.height]),
    [
      [0, 0, 0, 801, 300],
      [1, 0, 301, 801, 300],
    ],
  )

  // Drag bottom pane (1) to center of top pane (0) -> swaps positions.
  layout.movePane(1, 0, 'swap')
  assert.deepEqual(
    layout.geometry.panes.map((p) => [p.key, p.x, p.y]),
    [
      [1, 0, 0],
      [0, 0, 301],
    ],
  )
  assert.equal(layout.current, 1)

  // Drag pane 0 to right of pane 1 -> converts stacked split into side-by-side split.
  layout.movePane(0, 1, 'right')
  assert.deepEqual(
    layout.geometry.panes.map((p) => [p.key, p.x, p.y, p.width, p.height]),
    [
      [1, 0, 0, 400, 601],
      [0, 401, 0, 400, 601],
    ],
  )
  assert.equal(layout.current, 0)

  // Drag pane 0 to left of pane 1 -> places pane 0 on the left.
  layout.movePane(0, 1, 'left')
  assert.deepEqual(
    layout.geometry.panes.map((p) => p.key),
    [0, 1],
  )
})

test('resolvePaneDropTarget resolves center swap, 4 directional edges, and ignores source pane', () => {
  const panes = [
    { key: 0, x: 0, y: 0, width: 400, height: 600 },
    { key: 1, x: 401, y: 0, width: 400, height: 600 },
  ]
  assert.equal(resolvePaneDropTarget({ x: 200, y: 300 }, panes, 0), null)
  assert.equal(resolvePaneDropTarget({ x: 600, y: 300 }, panes, 0)?.position, 'swap')
  assert.equal(resolvePaneDropTarget({ x: 440, y: 300 }, panes, 0)?.position, 'left')
  assert.equal(resolvePaneDropTarget({ x: 760, y: 300 }, panes, 0)?.position, 'right')
  assert.equal(resolvePaneDropTarget({ x: 600, y: 60 }, panes, 0)?.position, 'top')
  assert.equal(resolvePaneDropTarget({ x: 600, y: 540 }, panes, 0)?.position, 'bottom')
})
