export const hostIconIds = [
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

export type HostIconId = (typeof hostIconIds)[number]

export const hostColorIds = ['', 'red', 'orange', 'green', 'cyan', 'blue', 'pink', 'gray'] as const

export type HostColorId = (typeof hostColorIds)[number]

const iconSet = new Set<string>(hostIconIds)
const colorSet = new Set<string>(hostColorIds)

export function normalizeHostIcon(value: unknown): HostIconId {
  if (typeof value !== 'string') return ''
  const trimmed = value.trim().toLowerCase()
  if (trimmed === 'server') return ''
  return iconSet.has(trimmed) ? (trimmed as HostIconId) : ''
}

export function normalizeHostColor(value: unknown): HostColorId {
  if (typeof value !== 'string') return ''
  const trimmed = value.trim().toLowerCase()
  if (trimmed === 'default' || trimmed === 'purple') return ''
  return colorSet.has(trimmed) ? (trimmed as HostColorId) : ''
}

export function hostColorTokens(color?: string): { fg: string; bg: string } {
  const id = normalizeHostColor(color)
  if (!id) return { fg: 'var(--accent)', bg: 'var(--accent-soft)' }
  return {
    fg: `var(--host-color-${id})`,
    bg: `var(--host-color-${id}-soft)`,
  }
}

export function hostBadgeStyle(color?: string): Record<string, string> {
  const { fg, bg } = hostColorTokens(color)
  return { color: fg, backgroundColor: bg }
}

export function hostIconColorStyle(color?: string): Record<string, string> | undefined {
  const id = normalizeHostColor(color)
  return id ? { color: `var(--host-color-${id})` } : undefined
}
