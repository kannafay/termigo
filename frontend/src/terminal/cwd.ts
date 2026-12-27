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

export function normalizeTildePosixPath(raw: string): string | null {
  if (!raw || forbiddenPathControl.test(raw)) return null
  if (raw === '~' || raw === '~/') return '~'
  if (raw.startsWith('~/')) {
    const rest = normalizePosixPath(raw.slice(1))
    return rest && rest !== '/' ? '~' + rest : '~'
  }
  return normalizePosixPath(raw)
}

export function normalizeWindowsPath(raw: string): string | null {
  if (!raw || forbiddenPathControl.test(raw)) return null
  const trimmed = raw.trim()
  if (!trimmed) return null

  const wslMatch = /^\\\\(wsl\.localhost|wsl\$)\\([^\\]+)(?:\\(.*))?$/i.exec(trimmed.replaceAll('/', '\\'))
  if (wslMatch) {
    const prefix = `\\\\${wslMatch[1]}\\${wslMatch[2]}`
    const rest = (wslMatch[3] ?? '').replace(/\\+/g, '\\').replace(/^\\+|\\+$/g, '')
    return rest ? `${prefix}\\${rest}` : prefix
  }

  const driveMatch = /^([A-Za-z]):(?:[\\/](.*))?$/.exec(trimmed)
  if (!driveMatch) return null
  const drive = driveMatch[1]!.toUpperCase()
  const rest = (driveMatch[2] ?? '').replaceAll('/', '\\').replace(/\\+/g, '\\').replace(/^\\+|\\+$/g, '')
  return rest ? `${drive}:\\${rest}` : `${drive}:\\`
}

export function msysPathToWindows(raw: string): string | null {
  if (!raw || forbiddenPathControl.test(raw)) return null
  const trimmed = raw.trim()
  if (trimmed === '~' || trimmed === '~/') return '~'
  if (trimmed.startsWith('~/')) {
    const rest = normalizePosixPath(trimmed.slice(1))
    return rest && rest !== '/' ? '~' + rest : '~'
  }
  const driveMatch = /^\/([A-Za-z])(?:\/(.*))?$/.exec(trimmed)
  if (!driveMatch) return null
  const drive = driveMatch[1]!.toUpperCase()
  const rest = (driveMatch[2] ?? '').replace(/\/+/g, '/').replace(/^\/+|\/+$/g, '').replaceAll('/', '\\')
  return rest ? `${drive}:\\${rest}` : `${drive}:\\`
}

export function resolveHomeTildePath(cwd: string, homeDir: string, windows: boolean): string {
  if (!cwd) return ''
  if (cwd === '~') return homeDir
  if (!cwd.startsWith('~/')) return cwd
  if (!homeDir) return ''
  const rel = cwd.slice(2)
  if (windows) {
    const base = homeDir.replace(/[\\/]+$/, '')
    const sub = rel.replaceAll('/', '\\').replace(/^\\+|\\+$/g, '')
    return sub ? `${base}\\${sub}` : homeDir
  }
  const base = homeDir === '/' ? '' : homeDir.replace(/\/+$/, '')
  const sub = rel.replace(/\/+/g, '/').replace(/^\/+|\/+$/g, '')
  return sub ? `${base}/${sub}` : homeDir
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

// Parse Windows OSC 7 payload such as file:///C:/Users/kanna or MSYS file://host/c/Users/kanna
export function parseWindowsOsc7Path(data: string, shell = ''): string | null {
  if (!data || !/^file:\/\//i.test(data)) return null
  try {
    const parsed = new URL(data)
    if (parsed.protocol !== 'file:') return null
    const decoded = decodeURIComponent(parsed.pathname)
    if (/^wsl\.localhost$/i.test(parsed.hostname) || /^wsl\$$/i.test(parsed.hostname)) {
      const unc = `\\\\${parsed.hostname}${decoded.replaceAll('/', '\\')}`
      return normalizeWindowsPath(unc)
    }
    const match = /^\/([A-Za-z]:\/.*)$/.exec(decoded)
    if (match) return normalizeWindowsPath(match[1]!)
    if (shell === 'gitbash') return msysPathToWindows(decoded)
    return null
  } catch {
    return null
  }
}

// Parse Windows Terminal / ConPTY OSC 9;9 payload: "9;C:\Users\kanna"
export function parseOsc99Path(data: string): string | null {
  if (!data || !data.startsWith('9;')) return null
  let raw = data.slice(2).trim()
  if (raw.length >= 2 && raw.startsWith('"') && raw.endsWith('"')) {
    raw = raw.slice(1, -1)
  }
  return normalizeWindowsPath(raw)
}

function expandWslUserTilde(path: string, user: string): string {
  if (path !== '~' && !path.startsWith('~/')) return path
  const home = user === 'root' ? '/root' : user ? `/home/${user}` : ''
  return home ? resolveHomeTildePath(path, home, false) : path
}

// Fallback parser for common POSIX shell titles such as "user@host: /srv/app"
// or "user@host:~/app".
export function parseTitlePath(
  title: string,
  options?: { allowTilde?: boolean; wsl?: boolean },
): string | null {
  if (!title || forbiddenPathControl.test(title)) return null
  const trimmed = title.trim()
  const match = /^([^:@\s]+)@[^:\s]+:\s*(\/[^\r\n]*|~(?:\/[^\r\n]*)?)$/.exec(trimmed)
  if (!match) return null
  const user = match[1]!
  const raw = match[2]!.trim()
  if (raw.startsWith('~')) {
    if (!options?.allowTilde) return null
    const normalized = normalizeTildePosixPath(raw)
    if (!normalized) return null
    return options.wsl ? expandWslUserTilde(normalized, user) : normalized
  }
  return normalizePosixPath(raw)
}

// Parse Git Bash / MSYS2 window titles such as "MINGW64:/d/phpstudy_pro/WWW" or "MINGW64:~"
export function parseGitBashTitlePath(title: string): string | null {
  if (!title || forbiddenPathControl.test(title)) return null
  const match = /^(?:MINGW64|MINGW32|MSYS|UCRT64|CLANG64|CLANG32|CLANGARM64):(\/[^\r\n]*|~(?:\/[^\r\n]*)?)$/.exec(
    title.trim(),
  )
  if (!match) return null
  return msysPathToWindows(match[1]!)
}

export type PromptShellKind = 'powershell' | 'cmd' | 'gitbash' | 'posix'

export type PromptLine = {
  raw: string
  trimmed: string
  wrapped: boolean
}

function joinWrappedRows(rows: readonly PromptLine[], cols: number): string {
  let out = ''
  for (let i = 0; i < rows.length; i++) {
    const row = rows[i]!
    const next = rows[i + 1]
    if (!next) {
      out += row.trimmed
    } else if (next.wrapped) {
      out += row.raw
    } else {
      const endsWithBoundarySpace =
        cols > 0 &&
        row.trimmed.length === cols - 1 &&
        row.raw.length >= cols &&
        row.raw[cols - 1] === ' ' &&
        next.trimmed.length > 0 &&
        !next.trimmed.startsWith('>') &&
        !next.trimmed.startsWith('\\')
      out += endsWithBoundarySpace ? row.trimmed + ' ' : row.trimmed
    }
  }
  return out
}

function looksLikeWindowsPromptStart(trimmed: string, kind: 'powershell' | 'cmd'): boolean {
  if (kind === 'powershell') {
    return /^(?:\([^)]+\)\s+)?PS\s+(?:Microsoft\.PowerShell\.Core\\FileSystem::)?(?:[A-Za-z]:\\|\\\\(?:wsl\.localhost|wsl\$)\\)/i.test(
      trimmed,
    )
  }
  return /^(?:[A-Za-z]:\\|\\\\(?:wsl\.localhost|wsl\$)\\)/i.test(trimmed)
}

function assembleWindowsPrompt(rows: readonly PromptLine[], cols: number, kind: 'powershell' | 'cmd'): string {
  if (!rows.length) return ''
  // Walk upward from the cursor row across either xterm-marked wrapped rows or
  // ConPTY hard-wrapped prompt continuations (e.g. "PS D:\very\long\path" + "> ").
  const tailHasClose = rows[rows.length - 1]!.trimmed.includes('>')
  let start = rows.length - 1
  while (start > 0) {
    const cur = rows[start]!
    if (cur.wrapped) {
      start--
      continue
    }
    const prev = rows[start - 1]!
    if (looksLikeWindowsPromptStart(cur.trimmed, kind)) break
    const prevHasClose = prev.trimmed.includes('>')
    const prevLooksLikeStart = looksLikeWindowsPromptStart(prev.trimmed, kind)
    const prevNearFullWidth = cols > 0 && prev.trimmed.length >= Math.max(1, cols - 4)
    if (!prevHasClose && (prevLooksLikeStart || (prevNearFullWidth && tailHasClose))) {
      start--
      if (prevLooksLikeStart) break
      continue
    }
    break
  }
  return joinWrappedRows(rows.slice(start), cols)
}

// Parse the active prompt near the terminal cursor as a fallback when a shell
// does not emit OSC 7 or OSC 9;9 (e.g. default PowerShell, CMD, Git Bash, SSH).
export function parseTerminalPromptPath(
  rows: readonly PromptLine[],
  options: { kind: PromptShellKind; cols: number; wsl?: boolean },
): string | null {
  if (!rows.length) return null
  const { kind, cols, wsl } = options

  if (kind === 'powershell') {
    const line = assembleWindowsPrompt(rows, cols, 'powershell')
    const match =
      /^(?:\([^)]+\)\s+)?PS\s+(?:Microsoft\.PowerShell\.Core\\FileSystem::)?((?:[A-Za-z]:\\|\\\\(?:wsl\.localhost|wsl\$)\\)[^\r\n>]*?)>(?:\s|$)/i.exec(
        line,
      )
    return match ? normalizeWindowsPath(match[1]!) : null
  }

  if (kind === 'cmd') {
    const line = assembleWindowsPrompt(rows, cols, 'cmd')
    const match = /^((?:[A-Za-z]:\\|\\\\(?:wsl\.localhost|wsl\$)\\)[^\r\n>]*?)>(?:\s|$)/i.exec(line)
    return match ? normalizeWindowsPath(match[1]!) : null
  }

  if (kind === 'gitbash') {
    const last = rows[rows.length - 1]!
    let headerRowIndex = rows.length - 1
    if (/^[$#](?:\s|$)/.test(last.trimmed) && rows.length >= 2) {
      headerRowIndex = rows.length - 2
    }
    let start = headerRowIndex
    while (start > 0 && rows[start]!.wrapped) start--
    const header = joinWrappedRows(rows.slice(start, headerRowIndex + 1), cols)
    const match =
      /^\S+@\S+\s+(?:MINGW64|MINGW32|MSYS|UCRT64|CLANG64|CLANG32|CLANGARM64)\s+(\/[^\r\n]*?|~(?:\/[^\r\n]*?)?)(?:\s+\([^)]+\))?\s*$/.exec(
        header,
      )
    return match ? msysPathToWindows(match[1]!) : null
  }

  // POSIX (SSH / WSL): join wrapped cursor line and match standard bash/zsh prompts.
  let start = rows.length - 1
  while (start > 0 && rows[start]!.wrapped) start--
  const line = joinWrappedRows(rows.slice(start), cols)

  const colonPrompt =
    /^(?:\([^)]+\)\s+)?([^@\s]+)@[^:\s]+:(\/[^\r\n$#%]*|~(?:\/[^\r\n$#%]*)?)[$#%](?:\s|$)/.exec(line)
  if (colonPrompt) {
    const user = colonPrompt[1]!
    const raw = colonPrompt[2]!.trim()
    const normalized = normalizeTildePosixPath(raw)
    if (!normalized) return null
    return wsl ? expandWslUserTilde(normalized, user) : normalized
  }

  const bracketPrompt =
    /^(?:\([^)]+\)\s+)?\[([^@\s]+)@[^\s\]]+\s+(\/[^\r\n\]]*|~(?:\/[^\r\n\]]*)?)\][$#%](?:\s|$)/.exec(line)
  if (bracketPrompt) {
    const user = bracketPrompt[1]!
    const raw = bracketPrompt[2]!.trim()
    const normalized = normalizeTildePosixPath(raw)
    if (!normalized) return null
    return wsl ? expandWslUserTilde(normalized, user) : normalized
  }

  return null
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
