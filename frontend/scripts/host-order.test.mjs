import assert from 'node:assert/strict'
import test from 'node:test'
import {
  computeGroupReorder,
  computeHostReorder,
  parseCollapsedGroups,
  parseGroupOrder,
  sortGroups,
} from '../src/hosts/order.ts'

test('parseGroupOrder validates, deduplicates and filters invalid group names', () => {
  assert.deepEqual(
    parseGroupOrder(JSON.stringify(['Prod', 'Dev', 'Prod', '', ' spaced ', 'bad\n', 'x'.repeat(41), 123])),
    ['Prod', 'Dev'],
  )
  assert.deepEqual(parseGroupOrder('not-json'), [])
  assert.deepEqual(parseGroupOrder(null), [])
})

test('parseCollapsedGroups preserves empty string for Ungrouped while filtering invalid entries', () => {
  assert.deepEqual(
    parseCollapsedGroups(JSON.stringify(['Prod', '', 'Prod', '', ' spaced ', 'bad\n', 'x'.repeat(41), 42])),
    ['Prod', ''],
  )
  assert.deepEqual(parseCollapsedGroups('invalid'), [])
  assert.deepEqual(parseCollapsedGroups(null), [])
})

test('sortGroups honours saved custom order and sorts remaining groups by locale', () => {
  const sorted = sortGroups(['Beta', 'Prod', 'Alpha', 'Dev', ''], ['Prod', 'Dev'], 'en')
  assert.deepEqual(sorted, ['Prod', 'Dev', 'Alpha', 'Beta'])
})

test('computeGroupReorder moves groups cleanly and returns null on no-op drops', () => {
  const groups = ['Prod', 'Dev', 'Lab']
  assert.equal(computeGroupReorder(groups, 'Prod', 0), null)
  assert.equal(computeGroupReorder(groups, 'Prod', 1), null)
  assert.deepEqual(computeGroupReorder(groups, 'Prod', 2), ['Dev', 'Prod', 'Lab'])
  assert.deepEqual(computeGroupReorder(groups, 'Prod', 3), ['Dev', 'Lab', 'Prod'])
  assert.deepEqual(computeGroupReorder(groups, 'Lab', 0), ['Lab', 'Prod', 'Dev'])
})

test('computeHostReorder handles within-group, cross-group, empty/collapsed group and favorites', () => {
  const hosts = [
    { id: 'a', group: 'Prod' },
    { id: 'b', group: 'Prod' },
    { id: 'c', group: 'Dev' },
    { id: 'd', group: '' },
  ]

  // Same-group reorder.
  assert.deepEqual(computeHostReorder(hosts, 'b', { kind: 'before', hostId: 'a', group: 'Prod' }), [
    { id: 'b', group: 'Prod' },
    { id: 'a', group: 'Prod' },
    { id: 'c', group: 'Dev' },
    { id: 'd', group: '' },
  ])

  // No-op drop in same slot.
  assert.equal(computeHostReorder(hosts, 'a', { kind: 'before', hostId: 'b', group: 'Prod' }), null)

  // Cross-group move before another host.
  assert.deepEqual(computeHostReorder(hosts, 'd', { kind: 'before', hostId: 'c', group: 'Dev' }), [
    { id: 'a', group: 'Prod' },
    { id: 'b', group: 'Prod' },
    { id: 'd', group: 'Dev' },
    { id: 'c', group: 'Dev' },
  ])

  // Drop into collapsed or empty group (end / start).
  assert.deepEqual(computeHostReorder(hosts, 'd', { kind: 'into-group', group: 'Prod', position: 'end' }), [
    { id: 'a', group: 'Prod' },
    { id: 'b', group: 'Prod' },
    { id: 'd', group: 'Prod' },
    { id: 'c', group: 'Dev' },
  ])
  assert.deepEqual(computeHostReorder(hosts, 'd', { kind: 'into-group', group: 'Prod', position: 'start' }), [
    { id: 'd', group: 'Prod' },
    { id: 'a', group: 'Prod' },
    { id: 'b', group: 'Prod' },
    { id: 'c', group: 'Dev' },
  ])
  assert.deepEqual(computeHostReorder(hosts, 'a', { kind: 'into-group', group: 'EmptyGroup' }), [
    { id: 'b', group: 'Prod' },
    { id: 'c', group: 'Dev' },
    { id: 'd', group: '' },
    { id: 'a', group: 'EmptyGroup' },
  ])

  // Favorites reorder preserves each host's original group.
  assert.deepEqual(computeHostReorder(hosts, 'd', { kind: 'before', hostId: 'a', group: '' }, true), [
    { id: 'd', group: '' },
    { id: 'a', group: 'Prod' },
    { id: 'b', group: 'Prod' },
    { id: 'c', group: 'Dev' },
  ])
})
