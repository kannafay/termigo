import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createPaneLayout, FILES_PANE_KEY, resolvePaneDropTarget } from '../src/terminal/layout.ts'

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

test('files pane is a first-class peer in the split tree with top/bottom/left/right/swap and outer edge docking', () => {
  const layout = workspace(1001, 601)
  layout.split('y')
  assert.equal(layout.terminalCount, 2)

  // Attach files pane on top (full width above both terminals).
  layout.attachPane(FILES_PANE_KEY, 'top')
  assert.equal(layout.terminalCount, 2)
  assert.equal(layout.geometry.panes.length, 3)
  assert.equal(layout.current, 1)
  const filesRect = layout.geometry.panes.find((p) => p.key === FILES_PANE_KEY)
  assert.equal(filesRect.x, 0)
  assert.equal(filesRect.y, 0)
  assert.equal(filesRect.width, 1001)

  // Snapshot excludes the files pane so presets stay terminal-only.
  assert.deepEqual(layout.snapshot(), { axis: 'y', ratio: 0.5, first: 0, second: 1 })

  // Outer top/left/right/bottom perimeter hits resolve to full-span docking when 3+ panes exist.
  const outerTop = resolvePaneDropTarget({ x: 500, y: 10 }, layout.geometry.panes, 1, layout.bounds)
  assert.equal(outerTop?.targetKey, null)
  assert.equal(outerTop?.position, 'top')

  // Drag terminal pane 1 to swap directly with files pane!
  layout.movePane(1, FILES_PANE_KEY, 'swap')
  const swappedTerm = layout.geometry.panes.find((p) => p.key === 1)
  assert.equal(swappedTerm.y, 0)
  assert.equal(swappedTerm.width, 1001)
  assert.equal(layout.current, 1)

  // Drag files pane to outer left edge -> full-height left panel.
  layout.movePane(FILES_PANE_KEY, null, 'left')
  const leftFiles = layout.geometry.panes.find((p) => p.key === FILES_PANE_KEY)
  assert.equal(leftFiles.x, 0)
  assert.equal(leftFiles.y, 0)
  assert.equal(leftFiles.height, 601)

  // Detach files pane restores terminals cleanly without altering current terminal.
  layout.detachPane(FILES_PANE_KEY)
  assert.equal(layout.hasPane(FILES_PANE_KEY), false)
  assert.equal(layout.terminalCount, 2)
  assert.equal(layout.current, 1)
})

test('resolveDrop previews the exact post-drop geometry and suppresses no-op drops', () => {
  const layout = workspace(801, 601)
  layout.split('x')
  // Side-by-side: pane 0 on left (0..400), pane 1 on right (401..801).
  // Dragging pane 0 to bottom zone of pane 1 previews the FULL bottom half, not just right-bottom.
  const bottomDrop = layout.resolveDrop({ x: 600, y: 500 }, 0)
  assert.equal(bottomDrop?.targetKey, 1)
  assert.equal(bottomDrop?.position, 'bottom')
  assert.equal(bottomDrop?.preview.x, 4)
  assert.equal(bottomDrop?.preview.width, 793)
  assert.equal(bottomDrop?.preview.y, 305)

  // Dragging pane 0 to outer bottom edge even under pane 0 itself also previews the full bottom half.
  const outerBottom = layout.resolveDrop({ x: 150, y: 590 }, 0)
  assert.equal(outerBottom?.targetKey, null)
  assert.equal(outerBottom?.position, 'bottom')
  assert.equal(outerBottom?.preview.x, 4)
  assert.equal(outerBottom?.preview.width, 793)

  // Dragging pane 0 to left of pane 1 or outer left edge is a structural no-op -> returns null.
  assert.equal(layout.resolveDrop({ x: 430, y: 300 }, 0), null)
  assert.equal(layout.resolveDrop({ x: 10, y: 300 }, 0), null)

  // Swapping pane 0 onto center of pane 1 previews the right half.
  const swapDrop = layout.resolveDrop({ x: 600, y: 300 }, 0)
  assert.equal(swapDrop?.position, 'swap')
  assert.equal(swapDrop?.preview.x, 405)
  assert.equal(swapDrop?.preview.width, 392)
})

test('resolveExternalDrop and splitAt split any pane edge or outer edge for cross-host drag-drop', () => {
  const layout = workspace(801, 601)
  // Single pane: dropping near right edge splits pane 0 on the right.
  const rightDrop = layout.resolveExternalDrop({ x: 700, y: 300 })
  assert.equal(rightDrop?.targetKey, 0)
  assert.equal(rightDrop?.position, 'right')

  const key1 = layout.splitAt(0, 'right')
  assert.equal(typeof key1, 'number')
  assert.equal(layout.current, key1)
  assert.deepEqual(layout.leafKeys(), [0, key1])

  // Dropping on left edge of pane 0 inserts the new pane to the left of pane 0.
  const key2 = layout.splitAt(0, 'left')
  assert.equal(typeof key2, 'number')
  assert.deepEqual(layout.leafKeys(), [key2, 0, key1])

  // Dropping on outer bottom edge creates a full-width bottom pane.
  const outerBottom = layout.resolveExternalDrop({ x: 400, y: 590 })
  assert.equal(outerBottom?.targetKey, null)
  assert.equal(outerBottom?.position, 'bottom')
  const key3 = layout.splitAt(null, 'bottom')
  assert.equal(typeof key3, 'number')
  const bottomPane = layout.geometry.panes.find((p) => p.key === key3)
  assert.equal(bottomPane?.width, 801)
})
