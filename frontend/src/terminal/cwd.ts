const forbiddenPathControl = /[\x00-\x1f\x7f-\x9f]/

export function shellQuotePosix(value: string): string {
  return "'" + value.replaceAll("'", "'\\''") + "'"
}

export function normalizePosixPath(raw: string): string | null {
  if (!raw || forbiddenPathControl.test(raw)) return null
  if (!raw.startsWith('/')) return null
  const collapsed = raw.replace(/\/+/g, '/')
  return collapsed.length > 1 ? collapsed.replace(/\/+$/, '') : '/'
}

export function shellCdCommand(dir: string): string {
  const clean = normalizePosixPath(dir)
  if (!clean) return ''
  return `cd -- ${shellQuotePosix(clean)}`
}

export function wslUncPath(distro: string, posixPath = ''): string {
  const cleanDistro = distro.trim()
  if (!cleanDistro || /[\\/:"<>|?*]/.test(cleanDistro)) return ''
  const base = `\\\\wsl.localhost\\${cleanDistro}`
  const clean = normalizePosixPath(posixPath)
  if (!clean || clean === '/') return base
  return base + clean.replaceAll('/', '\\')
}

export function localCdCommand(dir: string, shell = '', wslDistro = ''): string {
  if (!dir || dir === '此电脑' || forbiddenPathControl.test(dir)) return ''
  const isWsl = shell === 'wsl' || shell.startsWith('wsl:')
  const isGitBash = shell === 'gitbash'
  const isCmd = shell === 'cmd'

  const wslMatch = /^\\\\(?:wsl\.localhost|wsl\$)\\([^\\]+)(?:\\(.*))?$/i.exec(dir)
  if (wslMatch) {
    if (isWsl) {
      const targetDistro = wslMatch[1]!
      const activeDistro = shell.startsWith('wsl:') ? shell.slice(4) : wslDistro
      if (activeDistro && targetDistro.toLowerCase() !== activeDistro.toLowerCase()) {
        return ''
      }
      const rest = (wslMatch[2] ?? '').replaceAll('\\', '/')
      const posix = normalizePosixPath('/' + rest)
      return posix ? `cd -- ${shellQuotePosix(posix)}` : ''
    }
    if (isCmd) {
      if (dir.includes('"')) return ''
      return `pushd "${dir}"`
    }
    if (isGitBash) return ''
    return `Set-Location -LiteralPath '${dir.replaceAll("'", "''")}'`
  }

  const driveMatch = /^([A-Za-z]):(?:\\(.*))?$/.exec(dir)
  if (driveMatch) {
    const drive = driveMatch[1]!.toLowerCase()
    const rest = (driveMatch[2] ?? '').replaceAll('\\', '/').replace(/^\/+|\/+$/g, '')
    if (isWsl) {
      const posix = rest ? `/mnt/${drive}/${rest}` : `/mnt/${drive}`
      return `cd -- ${shellQuotePosix(posix)}`
    }
    if (isGitBash) {
      const posix = rest ? `/${drive}/${rest}` : `/${drive}`
      return `cd -- ${shellQuotePosix(posix)}`
    }
    if (isCmd) {
      if (dir.includes('"')) return ''
      return `cd /d "${dir}"`
    }
    return `Set-Location -LiteralPath '${dir.replaceAll("'", "''")}'`
  }

  if (isWsl || isGitBash) {
    return shellCdCommand(dir)
  }
  return ''
}

// Parse OSC 7 payload: file://hostname/encoded/path
export function parseOsc7Path(data: string): string | null {
  if (!data || !/^file:\/\//i.test(data)) return null
  try {
    const parsed = new URL(data)
    if (parsed.protocol !== 'file:') return null
    const decoded = decodeURIComponent(parsed.pathname)
    return normalizePosixPath(decoded)
  } catch {
    return null
  }
}

// Parse Windows OSC 7 payload such as file:///C:/Users/kanna
export function parseWindowsOsc7Path(data: string): string | null {
  if (!data || !/^file:\/\//i.test(data)) return null
  try {
    const parsed = new URL(data)
    if (parsed.protocol !== 'file:') return null
    const decoded = decodeURIComponent(parsed.pathname)
    const match = /^\/([A-Za-z]:\/.*)$/.exec(decoded)
    if (!match) return null
    const win = match[1]!.replaceAll('/', '\\').replace(/\\+$/, '')
    if (forbiddenPathControl.test(win)) return null
    return win.length === 2 ? win + '\\' : win
  } catch {
    return null
  }
}

// Fallback parser for common POSIX shell titles such as "user@host: /srv/app"
// or "user@host:/var/log".
export function parseTitlePath(title: string): string | null {
  if (!title || forbiddenPathControl.test(title)) return null
  const trimmed = title.trim()
  const match = /^[^:\s]+@[^:\s]+:\s*(\/[^\r\n]*)$/.exec(trimmed)
  if (!match) return null
  return normalizePosixPath(match[1]!.trim())
}

export function isPathInsideRoot(target: string, root: string): boolean {
  const cleanTarget = normalizePosixPath(target)
  const cleanRoot = normalizePosixPath(root)
  if (!cleanTarget || !cleanRoot) return false
  if (cleanRoot === '/') return true
  return cleanTarget === cleanRoot || cleanTarget.startsWith(cleanRoot + '/')
}

export function combineStartupCommands(initialPath?: string, startupCommand?: string): string {
  const cd = initialPath ? shellCdCommand(initialPath) : ''
  const extra = startupCommand?.trim() ? startupCommand : ''
  if (cd && extra) return `${cd}\n${extra}`
  return cd || extra
}
