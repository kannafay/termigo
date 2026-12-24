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
