import assert from 'node:assert/strict'
import test from 'node:test'
import { applyConfig, exportConfig, readConfig } from '../src/configuration.ts'

function storage() {
  const data = new Map([
    ['hostFolders', '["Existing"]'], ['theme', 'light'], ['language', 'en'], ['fontSize', '18'], ['shortcuts', '{"local":"Alt+T"}'],
    ['rememberConnections', 'false'], ['localShell', 'gitbash'], ['terminalSnippets', 'SECRET'], ['recentConnections', 'SECRET'],
  ])
  return {
    data,
    getItem: (key) => data.get(key) ?? null,
    setItem: (key, value) => data.set(key, String(value)),
    removeItem: (key) => data.delete(key),
  }
}

test('versioned backups carry public host fields and normalized preferences only', () => {
  const host = {
    id: 'a', user: 'dev', address: 'a.test', port: 22, favorite: true, group: 'Production',
    name: 'node', jumpId: 'b', jumpIds: ['b', 'c'], startupCommand: 'cd /srv/app', auth: 'key', identityFile: 'SECRET', keyFingerprint: 'SECRET', hasSecret: true,
    sealed: 'SECRET', forwards: [{ direction: 'local', address: 'localhost', port: 80, listenPort: 8080, unknown: 'SECRET' }],
  }
  const jump = { id: 'b', proxy: { type: 'http', address: 'p.test', port: 8080, password: 'SECRET' } }
  const raw = exportConfig([host, jump], ['Production', 'Empty'], storage())
  assert.doesNotMatch(raw, /SECRET|hasSecret|sealed|identityFile|password|keyFingerprint/)
  const { hosts, groups, preferences } = readConfig(raw)
  assert.deepEqual(groups, ['Production', 'Empty'])
  assert.equal(hosts[0].jumpId, hosts[1].id)
  assert.deepEqual(hosts[0].jumpIds, ['b', 'c'])
  assert.equal(hosts[0].startupCommand, 'cd /srv/app')
  assert.equal(hosts[0].forwards[0].listenPort, 8080)
  assert.equal(hosts[1].proxy.type, 'http')
  assert.equal(preferences.language, 'en')
  assert.equal(preferences.rememberConnections, false)
  assert.equal(preferences.localShell, 'gitbash')
  assert.equal(preferences.terminalAppearance.size, 18)
  assert.equal(preferences.shortcuts.local, 'Alt+T')
})

test('invalid backup data fails before any writes and unknown keys do not reach storage', async () => {
  const store = storage()
  const raw = exportConfig([], [], store)
  assert.throws(() => readConfig('{'))
  for (const mutate of [
    d => d.version++, d => d.preferences.language = 'fr', d => d.groups.push(' '), d => d.preferences.shortcuts.local = 'Ctrl+K',
    d => d.preferences.sidebarWidth = 2000, d => d.preferences.terminalAppearance.size = '12px',
    d => d.preferences.localShell = 'C:\\bad.exe',
    d => d.preferences.terminalHighlights = { enabled: 'yes', rules: [] },
  ]) {
    const d = JSON.parse(raw)
    mutate(d)
    assert.throws(() => readConfig(JSON.stringify(d)))
  }
  const data = JSON.parse(raw)
  data.preferences.recentConnections = 'foreign'
  const { preferences } = readConfig(JSON.stringify(data))
  await applyConfig(store, ['New'], preferences, async () => {})
  assert.equal(store.getItem('recentConnections'), 'SECRET')
  assert.equal(store.getItem('hostFolders'), '["New"]')
})

test('a failed host merge or storage write restores every staged key', async () => {
  const store = storage()
  const before = new Map(store.data)
  const { preferences } = readConfig(exportConfig([], [], store))
  preferences.theme = 'dark'
  await assert.rejects(applyConfig(store, [], preferences, async () => { throw Error('disk') }), /disk/)
  assert.deepEqual(store.data, before)
  const set = store.setItem
  store.setItem = (key, value) => {
    if (key === 'terminalAppearance') throw Error('quota')
    set(key, value)
  }
  await assert.rejects(applyConfig(store, [], preferences, assert.fail), /quota/)
  assert.deepEqual(store.data, before)
  await applyConfig(store, ['Only groups'], undefined, async () => {})
  assert.equal(store.getItem('theme'), 'light')
})
