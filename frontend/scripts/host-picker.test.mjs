import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  allHostPickerItems,
  buildHostPickerSections,
  visibleHostPickerItems,
} from '../src/hosts/picker.ts'

const hosts = [
  { id: '1', name: 'Dev 01', group: '开发环境', address: '10.0.0.1', port: 22, user: 'dev' },
  { id: '2', name: 'Prod 01', group: '生产环境', address: '10.0.1.1', port: 22, user: 'root' },
  { id: '3', name: 'Home NAS', group: '', address: '192.168.1.2', port: 2222, user: 'nas' },
]

const extraSections = [
  {
    key: 'local',
    label: '本地终端',
    items: [
      { id: 'pwsh', label: 'PowerShell 7', detail: '本地终端', searchText: 'pwsh' },
      { id: 'wsl', label: 'WSL · Ubuntu', detail: '本地终端', searchText: 'wsl' },
    ],
  },
]

test('named host groups and extra sections collapse by default while ungrouped hosts stay visible', () => {
  const sections = buildHostPickerSections({
    hosts,
    query: '',
    extraSections,
    expanded: new Set(),
    searchCollapsed: new Set(),
  })
  assert.deepEqual(
    sections.map((s) => [s.key, s.collapsible, s.folded, s.items.length]),
    [
      ['group:开发环境', true, true, 1],
      ['group:生产环境', true, true, 1],
      ['ungrouped', false, false, 1],
      ['extra:local', true, true, 2],
    ],
  )
  assert.deepEqual(
    visibleHostPickerItems(sections).map((i) => i.key),
    ['host:3'],
  )
  assert.equal(allHostPickerItems(sections).length, 5)
})

test('expanding a group exposes its items in visibleHostPickerItems and search auto-expands matches', () => {
  const expanded = buildHostPickerSections({
    hosts,
    query: '',
    extraSections,
    expanded: new Set(['group:开发环境']),
    searchCollapsed: new Set(),
  })
  assert.deepEqual(
    visibleHostPickerItems(expanded).map((i) => i.key),
    ['host:1', 'host:3'],
  )

  const searched = buildHostPickerSections({
    hosts,
    query: 'prod',
    extraSections,
    expanded: new Set(),
    searchCollapsed: new Set(),
  })
  assert.deepEqual(
    searched.map((s) => [s.key, s.folded, s.items.length]),
    [['group:生产环境', false, 1]],
  )
  assert.deepEqual(
    visibleHostPickerItems(searched).map((i) => i.key),
    ['host:2'],
  )

  const manuallyFoldedSearch = buildHostPickerSections({
    hosts,
    query: 'ubuntu',
    extraSections,
    expanded: new Set(),
    searchCollapsed: new Set(['extra:local']),
  })
  assert.equal(manuallyFoldedSearch[0].folded, true)
  assert.deepEqual(visibleHostPickerItems(manuallyFoldedSearch), [])
})

test('defaultExpanded extra section starts unfolded until collapsed by the user', () => {
  const sections = buildHostPickerSections({
    hosts: [],
    query: '',
    extraSections: [{ ...extraSections[0], defaultExpanded: true }],
    expanded: new Set(),
    searchCollapsed: new Set(),
  })
  assert.equal(sections[0].folded, false)
  assert.equal(visibleHostPickerItems(sections).length, 2)

  const folded = buildHostPickerSections({
    hosts: [],
    query: '',
    extraSections: [{ ...extraSections[0], defaultExpanded: true }],
    expanded: new Set(),
    searchCollapsed: new Set(['extra:local']),
  })
  assert.equal(folded[0].folded, true)
  assert.equal(visibleHostPickerItems(folded).length, 0)
})
