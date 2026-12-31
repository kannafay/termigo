export type PaletteCategory = 'tab' | 'host' | 'action' | 'snippet' | 'preset'

export type PaletteItem = {
  id: string
  category: PaletteCategory
  title: string
  subtitle?: string
  keywords?: string
  shortcut?: string
  secondaryHint?: string
  badge?: string
  active?: boolean
  iconName?: string
  hostIcon?: string
  hostColor?: string
  shell?: string
  run: (secondary?: boolean) => void
}

const prefixMap: Record<string, PaletteCategory> = {
  '#': 'tab',
  '@': 'host',
  '>': 'action',
  '!': 'snippet',
  $: 'preset',
}

export function parsePaletteQuery(raw: string): { category: PaletteCategory | null; term: string } {
  const trimmed = raw.trimStart()
  if (!trimmed) return { category: null, term: '' }
  const first = trimmed[0]!
  const category = prefixMap[first]
  if (category) {
    return { category, term: trimmed.slice(1).trim() }
  }
  return { category: null, term: trimmed.trim() }
}

function isWordBoundary(text: string, index: number): boolean {
  if (index <= 0) return true
  const prev = text[index - 1]!
  return /[\s\-_./:@()[\]]/.test(prev)
}

export function fuzzyScore(candidate: string, query: string): number {
  if (!query) return 1
  if (!candidate) return -1
  const text = candidate.toLowerCase()
  const needle = query.toLowerCase()
  if (text === needle) return 1000
  if (text.startsWith(needle)) return 820 - Math.min(200, text.length - needle.length)

  const sub = text.indexOf(needle)
  if (sub >= 0) {
    const boundaryBonus = isWordBoundary(text, sub) ? 140 : 0
    return 560 + boundaryBonus - Math.min(200, sub * 2)
  }

  let qi = 0
  let score = 0
  let streak = 0
  let firstMatch = -1
  for (let i = 0; i < text.length && qi < needle.length; i++) {
    if (text[i] === needle[qi]) {
      if (firstMatch < 0) firstMatch = i
      streak++
      score += 14 + streak * 6 + (isWordBoundary(text, i) ? 18 : 0)
      qi++
    } else {
      streak = 0
    }
  }
  if (qi < needle.length) return -1
  const spanPenalty = Math.min(120, text.length - firstMatch - needle.length)
  return Math.max(1, 200 + score - spanPenalty)
}

export function scorePaletteItem(item: Pick<PaletteItem, 'title' | 'subtitle' | 'keywords'>, term: string): number {
  if (!term) return 1
  const tokens = term.split(/\s+/).filter(Boolean)
  if (!tokens.length) return 1
  let total = 0
  for (const token of tokens) {
    const titleScore = fuzzyScore(item.title, token)
    const subtitleScore = item.subtitle ? fuzzyScore(item.subtitle, token) * 0.72 : -1
    const keywordScore = item.keywords ? fuzzyScore(item.keywords, token) * 0.55 : -1
    const best = Math.max(titleScore, subtitleScore, keywordScore)
    if (best < 0) return -1
    total += best
  }
  return total
}

const categoryOrder: Record<PaletteCategory, number> = {
  tab: 0,
  host: 1,
  action: 2,
  snippet: 3,
  preset: 4,
}

export function filterPaletteItems<T extends Pick<PaletteItem, 'id' | 'category' | 'title' | 'subtitle' | 'keywords'>>(
  items: readonly T[],
  rawQuery: string,
  limit = 60,
): T[] {
  const { category, term } = parsePaletteQuery(rawQuery)
  const scoped = category ? items.filter((item) => item.category === category) : items
  if (!term) {
    return scoped.slice(0, limit)
  }
  const scored: { item: T; score: number; index: number }[] = []
  for (let i = 0; i < scoped.length; i++) {
    const item = scoped[i]!
    const score = scorePaletteItem(item, term)
    if (score >= 0) scored.push({ item, score, index: i })
  }
  scored.sort((a, b) => {
    if (b.score !== a.score) return b.score - a.score
    const catDiff = categoryOrder[a.item.category] - categoryOrder[b.item.category]
    if (catDiff !== 0) return catDiff
    return a.index - b.index
  })
  return scored.slice(0, limit).map((entry) => entry.item)
}
