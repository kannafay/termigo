export const hostGeneralIconIds = [
  '',
  'terminal',
  'database',
  'cloud',
  'boxes',
  'router',
  'shield',
  'hard-drive',
  'cpu',
  'flask',
  'globe',
  'home',
] as const

export const hostBrandIconIds = [
  'linux',
  'ubuntu',
  'debian',
  'centos',
  'rockylinux',
  'almalinux',
  'redhat',
  'fedora',
  'archlinux',
  'opensuse',
  'nixos',
  'freebsd',
  'windows',
  'macos',
  'kali',
  'raspberrypi',
  'docker',
  'kubernetes',
] as const

export const hostIconIds = [...hostGeneralIconIds, ...hostBrandIconIds] as const

export type HostGeneralIconId = (typeof hostGeneralIconIds)[number]
export type HostBrandIconId = (typeof hostBrandIconIds)[number]
export type HostIconId = (typeof hostIconIds)[number]

export const hostColorIds = ['', 'red', 'orange', 'green', 'cyan', 'blue', 'pink', 'gray'] as const

export type HostColorId = (typeof hostColorIds)[number]

const iconSet = new Set<string>(hostIconIds)
const brandIconSet = new Set<string>(hostBrandIconIds)
const colorSet = new Set<string>(hostColorIds)

export function normalizeHostIcon(value: unknown): HostIconId {
  if (typeof value !== 'string') return ''
  const trimmed = value.trim().toLowerCase()
  if (trimmed === 'server') return ''
  return iconSet.has(trimmed) ? (trimmed as HostIconId) : ''
}

export function isBrandHostIcon(value: unknown): boolean {
  return brandIconSet.has(normalizeHostIcon(value))
}

export function normalizeHostColor(value: unknown): HostColorId {
  if (typeof value !== 'string') return ''
  const trimmed = value.trim().toLowerCase()
  if (trimmed === 'default' || trimmed === 'purple') return ''
  return colorSet.has(trimmed) ? (trimmed as HostColorId) : ''
}

export function hostColorTokens(color?: string, icon?: string): { fg: string; bg: string } {
  const id = normalizeHostColor(color)
  if (id) {
    return {
      fg: `var(--host-color-${id})`,
      bg: `var(--host-color-${id}-soft)`,
    }
  }
  if (isBrandHostIcon(icon)) {
    return { fg: 'var(--ink)', bg: 'var(--host-brand-bg)' }
  }
  return { fg: 'var(--accent)', bg: 'var(--accent-soft)' }
}

export function hostBadgeStyle(color?: string, icon?: string): Record<string, string> {
  const { fg, bg } = hostColorTokens(color, icon)
  return { color: fg, backgroundColor: bg }
}

export function hostIconColorStyle(color?: string, icon?: string): Record<string, string> | undefined {
  const id = normalizeHostColor(color)
  if (id) return { color: `var(--host-color-${id})` }
  if (normalizeHostIcon(icon) === 'macos') return { color: 'var(--ink)' }
  return undefined
}
