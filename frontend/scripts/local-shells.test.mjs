import assert from 'node:assert/strict'
import test from 'node:test'
import {
  defaultLocalShell,
  loadLocalShells,
  localShellError,
  localShellName,
  parseLocalShell,
  refreshLocalShell,
  setDefaultLocalShell,
} from '../src/terminal/shells.ts'
import { useTabs } from '../src/composables/useTabs.ts'
import {
  CmdIcon,
  DebianIcon,
  GitBashIcon,
  PowerShellIcon,
  PwshIcon,
  UbuntuIcon,
  WslIcon,
  shellIcon,
} from '../src/components/shellIcon.ts'

test('local shell IDs are validated, persisted, and resolved with fallback names', async (t) => {
  const store = new Map()
  globalThis.localStorage = {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, v),
    removeItem: (k) => store.delete(k),
  }
  t.after(() => {
    setDefaultLocalShell('')
    delete globalThis.localStorage
  })

  assert.equal(parseLocalShell('pwsh'), 'pwsh')
  assert.equal(parseLocalShell('wsl:Ubuntu-24.04'), 'wsl:Ubuntu-24.04')
  assert.equal(parseLocalShell('C:\\Windows\\calc.exe'), '')
  assert.equal(parseLocalShell('bad shell'), '')

  await loadLocalShells(async () => [
    { id: 'powershell', name: 'PowerShell', path: 'C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe' },
    { id: 'pwsh', name: 'PowerShell 7', path: 'C:\\Program Files\\PowerShell\\7\\pwsh.exe' },
    { id: 'gitbash', name: 'Git Bash', path: 'C:\\Program Files\\Git\\bin\\bash.exe' },
    { id: 'wsl:Ubuntu', name: 'WSL · Ubuntu', path: 'C:\\Windows\\System32\\wsl.exe' },
  ])

  assert.equal(defaultLocalShell.value.id, 'powershell')
  assert.equal(setDefaultLocalShell('gitbash'), '')
  assert.equal(store.get('localShell'), 'gitbash')
  assert.equal(defaultLocalShell.value.name, 'Git Bash')
  assert.equal(localShellName('wsl:Debian'), 'WSL · Debian')

  store.set('localShell', 'pwsh')
  refreshLocalShell()
  assert.equal(defaultLocalShell.value.id, 'pwsh')

  const tabs = useTabs()
  tabs.open(null)
  assert.equal(tabs.tabs.value[0].shell, 'pwsh')
  assert.equal(tabs.tabs.value[0].title, 'PowerShell 7')
  tabs.open(null, undefined, false, 'gitbash')
  assert.equal(tabs.tabs.value[1].shell, 'gitbash')
  assert.equal(tabs.tabs.value[1].title, 'Git Bash')
  tabs.duplicate(tabs.tabs.value[1].key)
  assert.equal(tabs.tabs.value[2].shell, 'gitbash')
  assert.equal(tabs.tabs.value[2].title, 'Git Bash')

  delete globalThis.localStorage
  assert.match(setDefaultLocalShell('powershell'), /本地终端设置/)
  assert.ok(localShellError.value)
})

test('shellIcon maps each shell and WSL distribution to a distinct icon', () => {
  assert.equal(shellIcon('powershell'), PowerShellIcon)
  assert.equal(shellIcon('pwsh'), PwshIcon)
  assert.equal(shellIcon('gitbash'), GitBashIcon)
  assert.equal(shellIcon('cmd'), CmdIcon)
  assert.equal(shellIcon('wsl', 'WSL · Ubuntu'), UbuntuIcon)
  assert.equal(shellIcon('wsl:Debian'), DebianIcon)
  assert.equal(shellIcon('wsl', 'WSL'), WslIcon)
})
