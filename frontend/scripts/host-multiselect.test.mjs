import test from 'node:test'
import assert from 'node:assert/strict'
import {
  applyMarqueeSelection,
  orderHostsForDeletion,
  pruneHostSelection,
  rectsIntersect,
  selectHostRange,
  toggleHostSelection,
} from '../src/hosts/multiSelect.ts'

test('toggleHostSelection and selectHostRange manage host IDs cleanly', () => {
  const visible = ['a', 'b', 'c', 'd', 'e']
  let sel = toggleHostSelection(new Set(), 'b')
  assert.deepEqual([...sel], ['b'])

  sel = selectHostRange(visible, sel, 'b', 'd', true)
  assert.deepEqual([...sel], ['b', 'c', 'd'])

  sel = toggleHostSelection(sel, 'c')
  assert.deepEqual([...sel], ['b', 'd'])

  sel = pruneHostSelection(sel, new Set(['a', 'b', 'e']))
  assert.deepEqual([...sel], ['b'])
})

test('rectsIntersect and applyMarqueeSelection handle replace, add, and toggle modes', () => {
  assert.equal(
    rectsIntersect({ left: 0, top: 0, right: 100, bottom: 50 }, { left: 50, top: 40, right: 120, bottom: 80 }),
    true,
  )
  assert.equal(
    rectsIntersect({ left: 0, top: 0, right: 100, bottom: 50 }, { left: 0, top: 50, right: 100, bottom: 90 }),
    false,
  )
  assert.equal(
    rectsIntersect({ left: 0, top: 0, right: 0, bottom: 50 }, { left: 0, top: 10, right: 100, bottom: 40 }),
    false,
  )

  const base = new Set(['a', 'b'])
  const hits = new Set(['b', 'c'])
  assert.deepEqual([...applyMarqueeSelection(base, hits, 'replace')], ['b', 'c'])
  assert.deepEqual([...applyMarqueeSelection(base, hits, 'add')], ['a', 'b', 'c'])
  assert.deepEqual([...applyMarqueeSelection(base, hits, 'toggle')], ['a', 'c'])
})

test('orderHostsForDeletion removes dependent hosts before jump hosts', () => {
  const bastion = { id: 'bastion' }
  const app = { id: 'app', jumpId: 'bastion' }
  const db = { id: 'db', jumpIds: ['bastion', 'app'] }
  const ordered = orderHostsForDeletion([bastion, app, db]).map((h) => h.id)
  assert.ok(ordered.indexOf('db') < ordered.indexOf('app'))
  assert.ok(ordered.indexOf('app') < ordered.indexOf('bastion'))
})
