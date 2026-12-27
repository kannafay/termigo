import assert from 'node:assert/strict'
import test from 'node:test'
import {
  combineStartupCommands,
  isPathInsideRoot,
  localCdCommand,
  parseOsc7Path,
  parseTitlePath,
  parseWindowsOsc7Path,
  shellCdCommand,
  shellQuotePosix,
  wslUncPath,
} from '../src/terminal/cwd.ts'

test('POSIX shell quoting and cd commands safely handle spaces, quotes and metacharacters', () => {
  assert.equal(shellQuotePosix("/srv/my app/$(id); 'x'"), `'/srv/my app/$(id); '\\''x'\\'''`)
  assert.equal(shellCdCommand('/srv/app/'), `cd -- '/srv/app'`)
  assert.equal(shellCdCommand('/'), `cd -- '/'`)
  assert.equal(shellCdCommand('relative/path'), '')
  assert.equal(shellCdCommand('/bad\npath'), '')
})

test('OSC 7 and title parsers extract clean absolute POSIX directories', () => {
  assert.equal(parseOsc7Path('file://prod-01/srv/my%20app/src/'), '/srv/my app/src')
  assert.equal(parseOsc7Path('file:///'), '/')
  assert.equal(parseOsc7Path('https://example.com/a'), null)
  assert.equal(parseTitlePath('ops@prod-01: /var/log/nginx/'), '/var/log/nginx')
  assert.equal(parseTitlePath('ops@prod-01:~/app'), null)
  assert.equal(parseTitlePath('vim main.go'), null)
})

test('isPathInsideRoot and combineStartupCommands work cleanly', () => {
  assert.equal(isPathInsideRoot('/srv/app/cmd', '/srv/app'), true)
  assert.equal(isPathInsideRoot('/srv/app', '/srv/app'), true)
  assert.equal(isPathInsideRoot('/srv/app2', '/srv/app'), false)
  assert.equal(isPathInsideRoot('/etc', '/'), true)
  assert.equal(combineStartupCommands('/srv/app', 'ls -la'), `cd -- '/srv/app'\nls -la`)
  assert.equal(combineStartupCommands('/srv/app', ''), `cd -- '/srv/app'`)
  assert.equal(combineStartupCommands('', 'tmux a'), 'tmux a')
})

test('localCdCommand, wslUncPath and parseWindowsOsc7Path handle Windows shells and WSL', () => {
  assert.equal(wslUncPath('Ubuntu'), '\\\\wsl.localhost\\Ubuntu')
  assert.equal(wslUncPath('Ubuntu', '/etc/nginx/'), '\\\\wsl.localhost\\Ubuntu\\etc\\nginx')
  assert.equal(wslUncPath('Ubuntu', '/'), '\\\\wsl.localhost\\Ubuntu')

  assert.equal(localCdCommand("C:\\Users\\kanna's", 'powershell'), "Set-Location -LiteralPath 'C:\\Users\\kanna''s'")
  assert.equal(localCdCommand('D:\\Work\\app', 'cmd'), 'cd /d "D:\\Work\\app"')
  assert.equal(localCdCommand('D:\\Work\\my app', 'gitbash'), `cd -- '/d/Work/my app'`)
  assert.equal(localCdCommand('C:\\Users\\kanna', 'wsl'), `cd -- '/mnt/c/Users/kanna'`)
  assert.equal(localCdCommand('\\\\wsl.localhost\\Ubuntu\\etc\\nginx', 'wsl:Ubuntu'), `cd -- '/etc/nginx'`)
  assert.equal(localCdCommand('\\\\wsl.localhost\\Debian\\etc\\nginx', 'wsl:Ubuntu'), '')
  assert.equal(localCdCommand('\\\\wsl.localhost\\Ubuntu\\etc\\nginx', 'wsl', 'Ubuntu'), `cd -- '/etc/nginx'`)
  assert.equal(localCdCommand('\\\\wsl.localhost\\Debian\\etc\\nginx', 'wsl', 'Ubuntu'), '')
  assert.equal(localCdCommand('\\\\wsl.localhost\\Ubuntu', 'wsl'), `cd -- '/'`)
  assert.equal(localCdCommand('此电脑', 'powershell'), '')

  assert.equal(parseWindowsOsc7Path('file:///C:/Users/kanna/my%20app/'), 'C:\\Users\\kanna\\my app')
  assert.equal(parseWindowsOsc7Path('file:///C:/'), 'C:\\')
  assert.equal(parseWindowsOsc7Path('file://host/root'), null)
})
