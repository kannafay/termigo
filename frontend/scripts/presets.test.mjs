import assert from 'node:assert/strict'
import test from 'node:test'
import { countSplitPanes, createPaneLayout, sanitizeSplitSnapshot } from '../src/terminal/layout.ts'
import { capturePresetTabs, describePreset, parsePresets } from '../src/workspace/presets.ts'

test('pane layout snapshot and hydration preserve split axes, ratios and pane counts', () => {
  const layout = createPaneLayout()
  layout.bounds = { x: 0, y: 0, width: 1200, height: 800 }
  layout.split('x')
  layout.split('y')
  const snap = layout.snapshot()
  assert.equal(countSplitPanes(snap), 3)

  const restored = createPaneLayout(snap)
  restored.bounds = { x: 0, y: 0, width: 1200, height: 800 }
  assert.equal(restored.geometry.panes.length, 3)
  assert.deepEqual(restored.snapshot(), snap)

  // Corrupt or excessive snapshots are sanitized safely.
  assert.equal(sanitizeSplitSnapshot({ axis: 'z', ratio: 9, first: 0, second: 1 }), 0)
  const clamped = sanitizeSplitSnapshot({ axis: 'x', ratio: 0.99, first: 0, second: 1 })
  assert.equal(clamped.ratio, 0.85)
})

test('preset capture, parsing and description filter unsaved hosts and track missing hosts', () => {
  const splitLayout = createPaneLayout()
  splitLayout.bounds = { x: 0, y: 0, width: 1200, height: 800 }
  splitLayout.split('x')

  const tabs = [
    { key: 1, kind: 'terminal', host: { id: 'h1', name: 'web-1' }, title: 'web-1', layout: splitLayout, skipForwards: false },
    { key: 2, kind: 'terminal', host: { id: '', name: 'quick' }, title: 'quick', layout: createPaneLayout(), skipForwards: false },
    { key: 3, kind: 'terminal', host: null, shell: 'pwsh', title: 'Build Runner', customTitle: true, layout: createPaneLayout(), skipForwards: false },
    { key: 4, kind: 'sftp', host: { id: 'h2', name: 'db-1' }, title: 'SFTP · db-1', initialPath: '/var/log', activity: { transfers: 0 } },
    { key: 5, kind: 'project', host: { id: 'h1', name: 'web-1' }, title: 'app', project: { root: '/srv/app' }, activity: { transfers: 0 } },
  ]
  const captured = capturePresetTabs(tabs)
  assert.equal(captured.length, 4)
  assert.equal(captured[0].hostId, 'h1')
  assert.equal(countSplitPanes(captured[0].layout), 2)
  assert.equal(captured[1].shell, 'pwsh')
  assert.equal(captured[1].title, 'Build Runner')
  assert.equal(captured[2].initialPath, '/var/log')
  assert.equal(captured[3].root, '/srv/app')

  const serialized = JSON.stringify([
    { id: 'p1', name: 'Prod Ops', tabs: captured, updatedAt: 100 },
    { id: 'bad', name: '  ', tabs: [] },
  ])
  const parsed = parsePresets(serialized)
  assert.equal(parsed.length, 1)
  assert.equal(parsed[0].name, 'Prod Ops')
  assert.equal(parsed[0].tabs[1].title, 'Build Runner')

  const info = describePreset(parsed[0], [{ id: 'h1', name: 'web-1' }])
  assert.equal(info.tabCount, 4)
  assert.equal(info.paneCount, 5)
  assert.equal(info.missingHosts, 1)
  assert.equal(info.availableTabs, 3)
  assert.ok(info.labels.includes('Build Runner'))
})
