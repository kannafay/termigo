import assert from 'node:assert/strict'
import test from 'node:test'
import {
  applyConfig,
  exportClientBundle,
  exportConfig,
  isEncryptedConfig,
  isPlainBundleConfig,
  mergeSnippets,
  readClientBundle,
  readConfig,
  resetConfigStorage,
} from '../src/configuration.ts'

function storage() {
  const data = new Map([
    ['hostFolders', '["Existing"]'], ['hostGroupOrder', '["Production","Empty"]'], ['theme', 'light'], ['accent', 'blue'], ['language', 'en'], ['fontSize', '18'], ['shortcuts', '{"local":"Alt+T"}'],
    ['rememberConnections', 'false'], ['localShell', 'gitbash'], ['terminalSnippets', 'SECRET'], ['recentConnections', 'SECRET'],
  ])
  return {
    data,
    get length() { return data.size },
    key: (index) => [...data.keys()][index] ?? null,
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
  const proxied = { id: 'c', proxy: { type: 'node', address: '', port: 0, user: '', nodeId: 'node-42' } }
  const raw = exportConfig([host, jump, proxied], ['Production', 'Empty'], storage())
  assert.doesNotMatch(raw, /SECRET|hasSecret|sealed|identityFile|password|keyFingerprint/)
  const { hosts, groups, preferences } = readConfig(raw)
  assert.deepEqual(groups, ['Production', 'Empty'])
  assert.equal(hosts[0].jumpId, hosts[1].id)
  assert.deepEqual(hosts[0].jumpIds, ['b', 'c'])
  assert.equal(hosts[0].startupCommand, 'cd /srv/app')
  assert.equal(hosts[0].forwards[0].listenPort, 8080)
  assert.equal(hosts[1].proxy.type, 'http')
  assert.equal(hosts[2].proxy.type, 'node')
  assert.equal(hosts[2].proxy.nodeId, 'node-42')
  assert.equal(preferences.language, 'en')
  assert.equal(preferences.accent, 'blue')
  assert.equal(preferences.rememberConnections, false)
  assert.equal(preferences.fileOpenMode, 'tab')
  assert.equal(preferences.localShell, 'gitbash')
  assert.equal(preferences.terminalAppearance.size, 18)
  assert.deepEqual(preferences.hostGroupOrder, ['Production', 'Empty'])
  assert.equal(preferences.shortcuts.local, 'Alt+T')
})

test('invalid backup data fails before any writes and unknown keys do not reach storage', async () => {
  const store = storage()
  const raw = exportConfig([], [], store)
  assert.throws(() => readConfig('{'))
  for (const mutate of [
    d => d.version++, d => d.preferences.language = 'fr', d => d.preferences.accent = 'neon', d => d.groups.push(' '), d => d.preferences.shortcuts.local = 'Ctrl+K',
    d => d.preferences.sidebarWidth = 2000, d => d.preferences.terminalAppearance.size = '12px',
    d => d.preferences.localShell = 'C:\\bad.exe',
    d => d.preferences.fileOpenMode = 'popup',
    d => d.preferences.terminalHighlights = { enabled: 'yes', rules: [] },
  ]) {
    const d = JSON.parse(raw)
    mutate(d)
    assert.throws(() => readConfig(JSON.stringify(d)))
  }
  const data = JSON.parse(raw)
  delete data.preferences.accent
  data.preferences.recentConnections = 'foreign'
  const { preferences } = readConfig(JSON.stringify(data))
  assert.equal(preferences.accent, 'purple')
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

test('encrypted client bundle exports and merges valid command snippets cleanly', async () => {
  const store = storage()
  store.setItem('terminalSnippets', JSON.stringify([{ name: 'Disk', command: 'df -h', group: 'Ops' }]))
  const rawBundle = exportClientBundle(['Prod'], store)
  const parsed = readClientBundle(rawBundle)
  assert.deepEqual(parsed.groups, ['Prod'])
  assert.equal(parsed.snippets.length, 1)
  assert.equal(parsed.snippets[0].name, 'Disk')
  assert.equal(isEncryptedConfig('{"format":"termigo-encrypted","version":1}'), true)
  assert.equal(isEncryptedConfig('{"format":"termigo","version":1}'), false)
  assert.equal(isPlainBundleConfig('{"format":"termigo","version":2}'), true)
  assert.equal(isPlainBundleConfig('{"format":"termigo","version":1}'), false)
  assert.equal(isPlainBundleConfig('{"format":"termigo-encrypted","version":1}'), false)

  const merged = mergeSnippets(
    [{ name: 'Disk', command: 'df -h' }],
    [
      { name: 'Disk', command: 'df -h' },
      { name: 'Logs', command: 'tail -f /var/log/syslog', autoRun: true },
    ],
  )
  assert.equal(merged.length, 2)
  await applyConfig(store, ['Prod'], undefined, async () => {}, merged)
  assert.equal(JSON.parse(store.getItem('terminalSnippets')).length, 2)
})

test('resetConfigStorage selectively clears only chosen categories and encrypted draft keys', () => {
  const store = storage()
  store.setItem('sessionPresets', '[{"id":"p1"}]')
  store.setItem('hostCollapsedGroups', '["Prod"]')
  store.setItem('serverMonitorBar', 'true')
  store.setItem('recoverDrafts', 'true')
  store.setItem('autoReconnect', 'true')
  store.setItem('fileOpenMode', 'window')
  store.setItem('dismissedPasswordPrompts', '["h1"]')
  store.setItem('termigo.proxyCorePrerelease', '1')
  store.setItem('draft.abc', 'sealed-1')
  store.setItem('draft.def', 'sealed-2')

  // 1) Preferences only keeps hosts, drafts, snippets, presets, and recent connections.
  resetConfigStorage(store, { preferences: true, hosts: false, snippets: false, history: false })
  assert.equal(store.getItem('theme'), null)
  assert.equal(store.getItem('accent'), null)
  assert.equal(store.getItem('language'), null)
  assert.equal(store.getItem('shortcuts'), null)
  assert.equal(store.getItem('serverMonitorBar'), null)
  assert.equal(store.getItem('recoverDrafts'), null)
  assert.equal(store.getItem('autoReconnect'), null)
  assert.equal(store.getItem('fileOpenMode'), null)
  assert.equal(store.getItem('hostCollapsedGroups'), null)
  assert.equal(store.getItem('termigo.proxyCorePrerelease'), null)
  assert.equal(store.getItem('hostFolders'), '["Existing"]')
  assert.equal(store.getItem('draft.abc'), 'sealed-1')
  assert.equal(store.getItem('terminalSnippets'), 'SECRET')
  assert.equal(store.getItem('sessionPresets'), '[{"id":"p1"}]')
  assert.equal(store.getItem('recentConnections'), 'SECRET')

  // 2) Hosts scope clears host folders and all draft.* entries while keeping snippets & history.
  resetConfigStorage(store, { preferences: false, hosts: true, snippets: false, history: false })
  assert.equal(store.getItem('hostFolders'), null)
  assert.equal(store.getItem('draft.abc'), null)
  assert.equal(store.getItem('draft.def'), null)
  assert.equal(store.getItem('terminalSnippets'), 'SECRET')
  assert.equal(store.getItem('recentConnections'), 'SECRET')

  // 3) Snippets & history clear independently.
  resetConfigStorage(store, { preferences: false, hosts: false, snippets: true, history: false })
  assert.equal(store.getItem('terminalSnippets'), null)
  assert.equal(store.getItem('sessionPresets'), null)
  assert.equal(store.getItem('recentConnections'), 'SECRET')

  resetConfigStorage(store, { preferences: false, hosts: false, snippets: false, history: true })
  assert.equal(store.getItem('recentConnections'), null)
})
