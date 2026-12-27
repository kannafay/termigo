import assert from 'node:assert/strict'
import test from 'node:test'
import {
  combineStartupCommands,
  isPathInsideRoot,
  localCdCommand,
  msysPathToWindows,
  normalizeWindowsPath,
  parseGitBashTitlePath,
  parseOsc7Path,
  parseOsc99Path,
  parseTerminalPromptPath,
  parseTitlePath,
  parseWindowsOsc7Path,
  resolveHomeTildePath,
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
  assert.equal(parseWindowsOsc7Path('file://DESKTOP/d/phpstudy_pro/WWW', 'gitbash'), 'D:\\phpstudy_pro\\WWW')
  assert.equal(parseWindowsOsc7Path('file://wsl.localhost/Ubuntu/etc/nginx'), '\\\\wsl.localhost\\Ubuntu\\etc\\nginx')
})

test('OSC 9;9, Git Bash title, tilde expansion and prompt fallback parsers track CWD across shells', () => {
  assert.equal(parseOsc99Path('9;D:\\phpstudy_pro\\WWW\\'), 'D:\\phpstudy_pro\\WWW')
  assert.equal(parseOsc99Path('9;"C:\\Program Files\\App"'), 'C:\\Program Files\\App')
  assert.equal(parseOsc99Path('9;C:\\'), 'C:\\')
  assert.equal(parseOsc99Path('4;1;50'), null)

  assert.equal(parseGitBashTitlePath('MINGW64:/d/phpstudy_pro/WWW'), 'D:\\phpstudy_pro\\WWW')
  assert.equal(parseGitBashTitlePath('MINGW64:~'), '~')
  assert.equal(parseGitBashTitlePath('MSYS:~/projects/app'), '~/projects/app')
  assert.equal(parseGitBashTitlePath('vim main.go'), null)
  assert.equal(msysPathToWindows('/c/Users/kanna/'), 'C:\\Users\\kanna')
  assert.equal(normalizeWindowsPath('d:/foo/bar/'), 'D:\\foo\\bar')
  assert.equal(normalizeWindowsPath('\\\\wsl.localhost\\Ubuntu\\'), '\\\\wsl.localhost\\Ubuntu')

  assert.equal(resolveHomeTildePath('~', 'C:\\Users\\kanna', true), 'C:\\Users\\kanna')
  assert.equal(resolveHomeTildePath('~/Desktop/demo', 'C:\\Users\\kanna', true), 'C:\\Users\\kanna\\Desktop\\demo')
  assert.equal(resolveHomeTildePath('~/app/src', '/home/dev', false), '/home/dev/app/src')
  assert.equal(resolveHomeTildePath('~', '/root', false), '/root')

  assert.equal(parseTitlePath('ops@prod-01:~/app', { allowTilde: true }), '~/app')
  assert.equal(parseTitlePath('kanna@DESKTOP:~/app', { allowTilde: true, wsl: true }), '/home/kanna/app')
  assert.equal(parseTitlePath('root@DESKTOP:~', { allowTilde: true, wsl: true }), '/root')

  // PowerShell single-line, wrapped (ConPTY hard-wrapped), and UNC paths.
  assert.equal(
    parseTerminalPromptPath(
      [{ raw: 'PS C:\\Users\\kanna> ', trimmed: 'PS C:\\Users\\kanna>', wrapped: false }],
      { kind: 'powershell', cols: 80 },
    ),
    'C:\\Users\\kanna',
  )
  assert.equal(
    parseTerminalPromptPath(
      [
        {
          raw: 'PS D:\\phpstudy_pro\\WWW\\freshia.local\\wp-content\\themes\\wp-theme-freshia',
          trimmed: 'PS D:\\phpstudy_pro\\WWW\\freshia.local\\wp-content\\themes\\wp-theme-freshia',
          wrapped: false,
        },
        { raw: '>                                                                      ', trimmed: '>', wrapped: false },
      ],
      { kind: 'powershell', cols: 71 },
    ),
    'D:\\phpstudy_pro\\WWW\\freshia.local\\wp-content\\themes\\wp-theme-freshia',
  )
  assert.equal(
    parseTerminalPromptPath(
      [
        { raw: 'PS D:\\My Very Long ', trimmed: 'PS D:\\My Very Long', wrapped: true },
        { raw: 'Folder Name>       ', trimmed: 'Folder Name>', wrapped: true },
      ],
      { kind: 'powershell', cols: 19 },
    ),
    'D:\\My Very Long Folder Name',
  )
  assert.equal(
    parseTerminalPromptPath(
      [
        {
          raw: 'PS Microsoft.PowerShell.Core\\FileSystem::\\\\wsl.localhost\\Ubuntu\\etc\\nginx> ',
          trimmed: 'PS Microsoft.PowerShell.Core\\FileSystem::\\\\wsl.localhost\\Ubuntu\\etc\\nginx>',
          wrapped: false,
        },
      ],
      { kind: 'powershell', cols: 100 },
    ),
    '\\\\wsl.localhost\\Ubuntu\\etc\\nginx',
  )

  // CMD prompts.
  assert.equal(
    parseTerminalPromptPath(
      [{ raw: 'D:\\phpstudy_pro\\WWW> ', trimmed: 'D:\\phpstudy_pro\\WWW>', wrapped: false }],
      { kind: 'cmd', cols: 80 },
    ),
    'D:\\phpstudy_pro\\WWW',
  )

  // Git Bash 2-line prompt.
  assert.equal(
    parseTerminalPromptPath(
      [
        { raw: 'kanna@DESKTOP-5PGCNNL MINGW64 /d/phpstudy_pro/WWW (main)', trimmed: 'kanna@DESKTOP-5PGCNNL MINGW64 /d/phpstudy_pro/WWW (main)', wrapped: false },
        { raw: '$ ', trimmed: '$', wrapped: false },
      ],
      { kind: 'gitbash', cols: 80 },
    ),
    'D:\\phpstudy_pro\\WWW',
  )

  // SSH and WSL POSIX prompts.
  assert.equal(
    parseTerminalPromptPath(
      [{ raw: 'root@N8VWWYZBQ2YTDP:/etc/nginx# ', trimmed: 'root@N8VWWYZBQ2YTDP:/etc/nginx#', wrapped: false }],
      { kind: 'posix', cols: 80 },
    ),
    '/etc/nginx',
  )
  assert.equal(
    parseTerminalPromptPath(
      [{ raw: '[dev@prod /var/log]$ ', trimmed: '[dev@prod /var/log]$', wrapped: false }],
      { kind: 'posix', cols: 80 },
    ),
    '/var/log',
  )
  assert.equal(
    parseTerminalPromptPath(
      [{ raw: 'kanna@DESKTOP:~/work$ ', trimmed: 'kanna@DESKTOP:~/work$', wrapped: false }],
      { kind: 'posix', cols: 80, wsl: true },
    ),
    '/home/kanna/work',
  )
  // Ordinary output without a prompt is ignored.
  assert.equal(
    parseTerminalPromptPath(
      [{ raw: '<div>hello world</div>', trimmed: '<div>hello world</div>', wrapped: false }],
      { kind: 'powershell', cols: 80 },
    ),
    null,
  )
})
