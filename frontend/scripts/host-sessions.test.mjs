import assert from 'node:assert/strict'
import test from 'node:test'
import { groupTabsByHost, pickHostTabToActivate } from '../src/hosts/sessions.ts'

const hostA = { id: 'h-a', name: 'Prod API', address: '10.0.0.1', port: 22, user: 'root', group: '', favorite: false, auth: '', identityFile: '' }
const hostB = { id: 'h-b', name: 'Staging', address: '10.0.0.2', port: 22, user: 'dev', group: '', favorite: false, auth: '', identityFile: '' }

test('groupTabsByHost groups terminal, SFTP and editor sessions per saved host with active state', () => {
  const grouped = groupTabsByHost(
    [
      { key: 1, kind: 'terminal', host: hostA, title: 'Prod API', panes: 2 },
      { key: 2, kind: 'terminal', host: null, title: 'PowerShell', panes: 1 },
      { key: 3, kind: 'sftp', host: hostA, title: 'SFTP · Prod API' },
      { key: 4, kind: 'terminal', host: hostA, title: 'Prod API', panes: 1 },
      { key: 5, kind: 'editor', host: hostB, title: 'nginx.conf' },
    ],
    3,
  )

  assert.deepEqual(Object.keys(grouped).sort(), ['h-a', 'h-b'])
  assert.deepEqual(grouped['h-a'], [
    { key: 1, kind: 'terminal', label: '终端 1 · 2 屏', active: false, panes: 2 },
    { key: 3, kind: 'sftp', label: 'SFTP', active: true, panes: 1 },
    { key: 4, kind: 'terminal', label: '终端 2', active: false, panes: 1 },
  ])
  assert.deepEqual(grouped['h-b'], [
    { key: 5, kind: 'editor', label: 'nginx.conf', active: false, panes: 1 },
  ])
})

test('pickHostTabToActivate prefers terminal tab first and cycles across open tabs of the same host', () => {
  const tabs = [
    { key: 1, kind: 'sftp', host: hostA },
    { key: 2, kind: 'terminal', host: hostA },
    { key: 3, kind: 'editor', host: hostA },
    { key: 4, kind: 'terminal', host: hostB },
  ]

  assert.equal(pickHostTabToActivate(tabs, 'missing', 0), null)
  assert.equal(pickHostTabToActivate(tabs, 'h-a', 0), 2)
  assert.equal(pickHostTabToActivate(tabs, 'h-a', 4), 2)
  assert.equal(pickHostTabToActivate(tabs, 'h-a', 2), 3)
  assert.equal(pickHostTabToActivate(tabs, 'h-a', 3), 1)
  assert.equal(pickHostTabToActivate(tabs, 'h-a', 1), 2)
  assert.equal(pickHostTabToActivate(tabs, 'h-b', 4), 4)
})

test('groupTabsByHost and pickHostTabToActivate include secondary hosts in mixed-host split tabs', () => {
  const tabs = [
    { key: 1, kind: 'terminal', host: hostA, hosts: [hostA, hostB], title: 'Prod API', panes: 2 },
  ]
  const grouped = groupTabsByHost(tabs, 1)
  assert.deepEqual(Object.keys(grouped).sort(), ['h-a', 'h-b'])
  assert.equal(grouped['h-a']?.[0]?.active, true)
  assert.equal(grouped['h-b']?.[0]?.active, true)
  assert.equal(pickHostTabToActivate(tabs, 'h-b', 0), 1)
})

test('tabHostIds ignores closed primary host when explicit live hosts list is provided', () => {
  const tabs = [
    { key: 1, kind: 'terminal', host: hostA, hosts: [hostB], title: 'Staging', panes: 1 },
  ]
  const grouped = groupTabsByHost(tabs, 1)
  assert.deepEqual(Object.keys(grouped), ['h-b'])
  assert.equal(pickHostTabToActivate(tabs, 'h-a', 0), null)
  assert.equal(pickHostTabToActivate(tabs, 'h-b', 0), 1)
})
