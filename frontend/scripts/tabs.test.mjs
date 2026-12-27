import assert from 'node:assert/strict'
import test from 'node:test'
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
