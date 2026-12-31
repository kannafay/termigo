import assert from 'node:assert/strict'
import test from 'node:test'
import { disambiguateTabLabels } from '../src/composables/tabLabels.ts'
import { normalizeTabTitle, useTabs } from '../src/composables/useTabs.ts'

test('normalizeTabTitle trims whitespace, strips control chars and caps length', () => {
  assert.equal(normalizeTabTitle('  API Server \r\n\t '), 'API Server')
  assert.equal(normalizeTabTitle('   \u0000\u001b  '), '')
  assert.equal(normalizeTabTitle('a'.repeat(80)).length, 60)
})

test('rename updates local terminal tabs, resets on blank, and ignores remote/SFTP/editor tabs', () => {
  const { tabs, open, files, openRemoteFile, rename, restorePreset } = useTabs()

  open(null, undefined, false, 'wsl')
  const localKey = tabs.value[0].key
  assert.equal(tabs.value[0].title, 'WSL')
  assert.equal(tabs.value[0].customTitle, false)

  rename(localKey, '  后端服务  ')
  assert.equal(tabs.value[0].title, '后端服务')
  assert.equal(tabs.value[0].customTitle, true)

  // Blank input restores default shell label.
  rename(localKey, '   ')
  assert.equal(tabs.value[0].title, 'WSL')
  assert.equal(tabs.value[0].customTitle, false)

  // Remote SSH, SFTP and editor tabs ignore rename.
  const host = { id: 'h1', name: 'Prod-01', address: '10.0.0.1', port: 22, user: 'root' }
  open(host)
  files(host)
  openRemoteFile(host, { path: '/etc', name: 'hosts' })
  const [, sshTab, sftpTab, editorTab] = tabs.value
  rename(sshTab.key, 'Custom SSH')
  rename(sftpTab.key, 'Custom SFTP')
  rename(editorTab.key, 'Custom Editor')
  assert.equal(tabs.value[1].title, 'Prod-01')
  assert.equal(tabs.value[2].title, 'SFTP · Prod-01')
  assert.equal(tabs.value[3].title, 'hosts')

  // Restoring a preset preserves custom local terminal titles.
  const restored = restorePreset(
    {
      id: 'p1',
      name: 'Dev',
      updatedAt: 1,
      tabs: [{ kind: 'terminal', shell: 'gitbash', title: '前端构建' }],
    },
    [host],
  )
  assert.equal(restored, true)
  const restoredTab = tabs.value.at(-1)
  assert.equal(restoredTab.title, '前端构建')
  assert.equal(restoredTab.customTitle, true)
  assert.equal(restoredTab.shell, 'gitbash')
})

test('restorePreset skips duplicate forwards and setSftpPath updates current SFTP directory', () => {
  const { tabs, files, setSftpPath, restorePreset } = useTabs()
  const host = { id: 'h1', name: 'Prod-01', address: '10.0.0.1', port: 22, user: 'root' }

  files(host)
  setSftpPath(tabs.value[0].key, '/srv/app')
  assert.equal(tabs.value[0].initialPath, '/srv/app')

  restorePreset(
    {
      id: 'p2',
      name: 'Multi',
      updatedAt: 2,
      tabs: [
        { kind: 'terminal', hostId: 'h1' },
        { kind: 'terminal', hostId: 'h1' },
      ],
    },
    [host],
  )
  const terminals = tabs.value.filter((t) => t.kind === 'terminal')
  assert.equal(terminals.length, 2)
  assert.equal(terminals[0].skipForwards, false)
  assert.equal(terminals[1].skipForwards, true)
})

test('disambiguateTabLabels keeps host and SFTP names and numbers same-host duplicates sequentially', () => {
  const sameHost = disambiguateTabLabels([
    { baseLabel: '美国', discriminators: ['104.233.234.81', 'root@104.233.234.81:56103'] },
    { baseLabel: '美国', discriminators: ['104.233.234.81', 'root@104.233.234.81:56103'] },
    { baseLabel: 'SFTP · 美国', discriminators: ['104.233.234.81', 'root@104.233.234.81:56103'] },
    { baseLabel: 'SFTP · 美国', discriminators: ['104.233.234.81', 'root@104.233.234.81:56103'] },
    { baseLabel: 'PowerShell', discriminators: ['本地'] },
  ])
  assert.deepEqual(sameHost, [
    { label: '美国', badge: '1', duplicate: true },
    { label: '美国', badge: '2', duplicate: true },
    { label: 'SFTP · 美国', badge: '1', duplicate: true },
    { label: 'SFTP · 美国', badge: '2', duplicate: true },
    { label: 'PowerShell', badge: '', duplicate: false },
  ])

  // Single terminal + single SFTP of the same host are distinct and need no badge.
  const terminalAndSftp = disambiguateTabLabels([
    { baseLabel: '美国', discriminators: ['104.233.234.81', 'root@104.233.234.81:56103'] },
    { baseLabel: 'SFTP · 美国', discriminators: ['104.233.234.81', 'root@104.233.234.81:56103'] },
  ])
  assert.deepEqual(terminalAndSftp, [
    { label: '美国', badge: '', duplicate: false },
    { label: 'SFTP · 美国', badge: '', duplicate: false },
  ])
})

test('disambiguateTabLabels distinguishes different hosts sharing a name and editor duplicates', () => {
  const mixedHosts = disambiguateTabLabels([
    { baseLabel: 'Web', discriminators: ['10.0.0.1', 'root@10.0.0.1'] },
    { baseLabel: 'Web', discriminators: ['10.0.0.1', 'root@10.0.0.1'] },
    { baseLabel: 'Web', discriminators: ['10.0.0.2', 'root@10.0.0.2'] },
  ])
  assert.deepEqual(mixedHosts, [
    { label: 'Web · 10.0.0.1', badge: '1', duplicate: true },
    { label: 'Web · 10.0.0.1', badge: '2', duplicate: true },
    { label: 'Web · 10.0.0.2', badge: '', duplicate: true },
  ])

  const sameIpDifferentUsers = disambiguateTabLabels([
    { baseLabel: 'Web', discriminators: ['10.0.0.1', 'root@10.0.0.1'] },
    { baseLabel: 'Web', discriminators: ['10.0.0.1', 'deploy@10.0.0.1'] },
  ])
  assert.deepEqual(sameIpDifferentUsers, [
    { label: 'Web · root@10.0.0.1', badge: '', duplicate: true },
    { label: 'Web · deploy@10.0.0.1', badge: '', duplicate: true },
  ])

  const sameHostEditorPaths = disambiguateTabLabels([
    { baseLabel: 'nginx.conf', discriminators: ['美国', 'nginx', '/etc/nginx'] },
    { baseLabel: 'nginx.conf', discriminators: ['美国', 'app', '/srv/app'] },
  ])
  assert.deepEqual(sameHostEditorPaths, [
    { label: 'nginx.conf · nginx', badge: '', duplicate: true },
    { label: 'nginx.conf · app', badge: '', duplicate: true },
  ])

  // Additive discriminators retain host scope when deeper path disambiguation is needed.
  const crossHostEditorPaths = disambiguateTabLabels([
    { baseLabel: 'nginx.conf', discriminators: ['Prod', 'nginx', '/etc/nginx'], additive: true },
    { baseLabel: 'nginx.conf', discriminators: ['Prod', 'app', '/srv/app'], additive: true },
    { baseLabel: 'nginx.conf', discriminators: ['Staging', 'nginx', '/etc/nginx'], additive: true },
  ])
  assert.deepEqual(crossHostEditorPaths, [
    { label: 'nginx.conf · Prod · nginx', badge: '', duplicate: true },
    { label: 'nginx.conf · Prod · app', badge: '', duplicate: true },
    { label: 'nginx.conf · Staging', badge: '', duplicate: true },
  ])
})

test('setTarget resets previous SFTP initialPath and syncPath state', () => {
  const { tabs, openSftpAt, setTarget } = useTabs()
  const h1 = { id: 'h1', name: 'Prod-01', address: '10.0.0.1', port: 22, user: 'root' }
  const h2 = { id: 'h2', name: 'Prod-02', address: '10.0.0.2', port: 22, user: 'root' }
  openSftpAt(h1, '/var/log')
  openSftpAt(h1, '/etc/nginx')
  const key = tabs.value[0].key
  assert.equal(tabs.value[0].initialPath, '/var/log')
  assert.equal(tabs.value[0].syncPath?.path, '/etc/nginx')
  setTarget(key, h2)
  assert.equal(tabs.value[0].host?.id, 'h2')
  assert.equal(tabs.value[0].initialPath, undefined)
  assert.equal(tabs.value[0].syncPath, undefined)
})
