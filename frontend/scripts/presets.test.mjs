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
  ]
  const captured = capturePresetTabs(tabs)
  assert.equal(captured.length, 3)
  assert.equal(captured[0].hostId, 'h1')
  assert.equal(countSplitPanes(captured[0].layout), 2)
  assert.equal(captured[1].shell, 'pwsh')
  assert.equal(captured[1].title, 'Build Runner')
  assert.equal(captured[2].initialPath, '/var/log')

  const serialized = JSON.stringify([
    { id: 'p1', name: 'Prod Ops', tabs: captured, updatedAt: 100 },
    { id: 'bad', name: '  ', tabs: [] },
  ])
  const parsed = parsePresets(serialized)
  assert.equal(parsed.length, 1)
  assert.equal(parsed[0].name, 'Prod Ops')
  assert.equal(parsed[0].tabs[1].title, 'Build Runner')

  const info = describePreset(parsed[0], [{ id: 'h1', name: 'web-1' }])
  assert.equal(info.tabCount, 3)
  assert.equal(info.paneCount, 4)
  assert.equal(info.missingHosts, 1)
  assert.equal(info.availableTabs, 2)
  assert.ok(info.labels.includes('Build Runner'))
  assert.equal(info.entries.length, 2)
  assert.equal(info.entries[0].kind, 'host')
  assert.equal(info.entries[1].kind, 'local')

  const defaultShellInfo = describePreset(
    { id: 'p2', name: 'Local', tabs: [{ kind: 'terminal', shell: 'powershell' }], updatedAt: 200 },
    [],
  )
  assert.deepEqual(defaultShellInfo.labels, ['PowerShell'])
  assert.equal(defaultShellInfo.entries[0].shell, 'powershell')
})

test('presets capture, parse, and describe mixed-host split tabs', () => {
  const layout = createPaneLayout()
  layout.bounds = { x: 0, y: 0, width: 1200, height: 800 }
  const secondKey = layout.split('x')
  const h1 = { id: 'h1', name: 'web-1' }
  const h2 = { id: 'h2', name: 'db-1' }
  const captured = capturePresetTabs([
    {
      key: 1,
      kind: 'terminal',
      host: h1,
      title: 'web-1',
      layout,
      paneTargets: { [secondKey]: { host: h2 } },
      skipForwards: false,
    },
  ])
  assert.equal(captured.length, 1)
  assert.deepEqual(captured[0].paneTargets, { 1: { hostId: 'h2' } })

  const parsed = parsePresets(JSON.stringify([{ id: 'p-mix', name: 'Cluster', tabs: captured, updatedAt: 1 }]))
  assert.equal(parsed.length, 1)
  assert.deepEqual(parsed[0].tabs[0].paneTargets, { 1: { hostId: 'h2' } })

  const info = describePreset(parsed[0], [h1, h2])
  assert.deepEqual(info.labels, ['web-1 + db-1'])
  assert.equal(info.paneCount, 2)
})

test('3+ pane mixed-host preset preserves sequential leaf keys, handles closed pane 0, and counts missing secondary hosts', () => {
  const layout = createPaneLayout()
  layout.bounds = { x: 0, y: 0, width: 1200, height: 800 }
  const k1 = layout.split('x')
  const k2 = layout.split('y')
  layout.close(0)
  const k3 = layout.split('x')
  const h1 = { id: 'h1', name: 'web-1' }
  const h2 = { id: 'h2', name: 'db-1' }
  const h3 = { id: 'h3', name: 'cache-1' }

  const captured = capturePresetTabs([
    {
      key: 1,
      kind: 'terminal',
      host: h1,
      title: 'web-1',
      layout,
      paneTargets: {
        [k1]: { host: h2 },
        [k2]: { host: h3 },
        [k3]: { host: null, shell: 'pwsh' },
      },
      skipForwards: false,
    },
  ])
  assert.equal(captured.length, 1)
  // Pane 0 was closed, so first live leaf (k1 -> h2) becomes the primary target.
  assert.equal(captured[0].hostId, 'h2')
  assert.deepEqual(captured[0].paneTargets, {
    1: { hostId: 'h3' },
    2: { shell: 'pwsh' },
  })

  // Restoring the 3-pane snapshot assigns sequential leaf keys 0, 1, 2 matching paneTargets.
  const restored = createPaneLayout(captured[0].layout)
  assert.deepEqual(restored.leafKeys(), [0, 1, 2])

  // Local primary tab with secondary remote pane counts missing hosts accurately.
  const localWithRemote = describePreset(
    {
      id: 'p-local-mix',
      name: 'Local+Remote',
      updatedAt: 1,
      tabs: [{ kind: 'terminal', shell: 'pwsh', layout: captured[0].layout, paneTargets: { 1: { hostId: 'missing-id' } } }],
    },
    [h2],
  )
  assert.equal(localWithRemote.missingHosts, 1)
  assert.equal(localWithRemote.entries.length, 1)
})
