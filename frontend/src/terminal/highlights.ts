import { shallowRef } from 'vue'
import type { IBufferLine, IDecoration, IDisposable, IMarker, Terminal } from '@xterm/xterm'
import type { Theme } from '../appearance.ts'
import { t } from '../i18n.ts'

export const highlightColors = ['red', 'yellow', 'green', 'blue', 'cyan', 'magenta'] as const
export type HighlightColor = (typeof highlightColors)[number]

export type HighlightRule = {
  id: string
  pattern: string
  color: HighlightColor
  regex?: boolean
  caseSensitive?: boolean
  enabled: boolean
}

export type HighlightSettings = {
  enabled: boolean
  rules: HighlightRule[]
}

export const maxPatternLength = 200
export const maxHighlightRules = 50
const storageKey = 'terminalHighlights'
const maxMatchesPerLine = 32
const maxDecorationsPerViewport = 300

const palette: Record<Theme, Record<HighlightColor, { backgroundColor: string; foregroundColor: string }>> = {
  dark: {
    red: { backgroundColor: '#4c1d27', foregroundColor: '#ff98aa' },
    yellow: { backgroundColor: '#463615', foregroundColor: '#ffd278' },
    green: { backgroundColor: '#183b2a', foregroundColor: '#7be4a9' },
    blue: { backgroundColor: '#1c3152', foregroundColor: '#8ac4ff' },
    cyan: { backgroundColor: '#143b44', foregroundColor: '#7be2ee' },
    magenta: { backgroundColor: '#3d2252', foregroundColor: '#d4a8ff' },
  },
  light: {
    red: { backgroundColor: '#fde2e6', foregroundColor: '#a61b39' },
    yellow: { backgroundColor: '#fef1cc', foregroundColor: '#8a5300' },
    green: { backgroundColor: '#daf4e5', foregroundColor: '#0e6b3f' },
    blue: { backgroundColor: '#dcebff', foregroundColor: '#1552a8' },
    cyan: { backgroundColor: '#d6f3f7', foregroundColor: '#0b6675' },
    magenta: { backgroundColor: '#efe3ff', foregroundColor: '#6532b5' },
  },
}

export function highlightPalette(theme: Theme, color: HighlightColor) {
  return palette[theme][color]
}

export function defaultHighlightRules(): HighlightRule[] {
  return [
    {
      id: 'error',
      pattern: '\\b(?:ERROR|FATAL|CRITICAL|PANIC|EXCEPTION)\\b',
      color: 'red',
      regex: true,
      enabled: true,
    },
    {
      id: 'warn',
      pattern: '\\b(?:WARN|WARNING|DEPRECATED)\\b',
      color: 'yellow',
      regex: true,
      enabled: true,
    },
    {
      id: 'ipv4',
      pattern: '\\b(?:\\d{1,3}\\.){3}\\d{1,3}\\b',
      color: 'cyan',
      regex: true,
      enabled: true,
    },
  ]
}

function escapeRegExp(text: string) {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function parseQuantifier(pattern: string, index: number): { min: number; max: number | null; end: number } | null {
  const ch = pattern[index]
  if (ch === '*') return { min: 0, max: null, end: index + 1 }
  if (ch === '+') return { min: 1, max: null, end: index + 1 }
  if (ch === '?') return { min: 0, max: 1, end: index + 1 }
  if (ch === '{') {
    const match = /^\{(\d+)(?:,(\d*))?\}/.exec(pattern.slice(index))
    if (!match) return null
    const min = Number(match[1])
    const max = match[2] === undefined ? min : match[2] === '' ? null : Number(match[2])
    return { min, max, end: index + match[0].length }
  }
  return null
}

// Reject regular expressions with catastrophic backtracking shapes (nested
// quantifiers, overlapping repeated alternations, or repeated backreferences)
// while allowing bounded patterns such as the built-in IPv4 rule.
export function isUnsafeHighlightRegex(pattern: string): boolean {
  type Frame = {
    hasUnbounded: boolean
    hasVariable: boolean
    hasBackref: boolean
    hasAlternation: boolean
    overlappingAlt: boolean
    branchStarted: boolean
    seenStarts: Set<string>
  }
  const newFrame = (): Frame => ({
    hasUnbounded: false,
    hasVariable: false,
    hasBackref: false,
    hasAlternation: false,
    overlappingAlt: false,
    branchStarted: false,
    seenStarts: new Set<string>(),
  })
  const stack: Frame[] = [newFrame()]
  let inClass = false
  let i = 0

  const recordBranchStart = (frame: Frame, token: string) => {
    if (frame.branchStarted) return
    frame.branchStarted = true
    if (token === '*' || frame.seenStarts.has('*') || frame.seenStarts.has(token)) {
      frame.overlappingAlt = true
    }
    frame.seenStarts.add(token)
  }

  while (i < pattern.length) {
    const ch = pattern[i]!
    const frame = stack[stack.length - 1]!

    let isBackref = false
    if (inClass) {
      if (ch === '\\') {
        i += 2
        continue
      }
      i++
      if (ch !== ']') continue
      inClass = false
    } else if (ch === '\\') {
      const next = pattern[i + 1]
      if (next && /[1-9]/.test(next)) {
        frame.hasBackref = true
        isBackref = true
      }
      const token = next && /[dDsSwWbB]/.test(next) ? '*' : `lit:${next ?? ''}`
      recordBranchStart(frame, token)
      i += next ? 2 : 1
    } else if (ch === '[') {
      recordBranchStart(frame, '*')
      inClass = true
      i++
      if (pattern[i] === '^') i++
      if (pattern[i] === ']') i++
      continue
    } else if (ch === '(') {
      recordBranchStart(frame, '*')
      stack.push(newFrame())
      i++
      if (pattern[i] === '?') {
        i++
        if (pattern[i] === ':' || pattern[i] === '=' || pattern[i] === '!') i++
        else if (pattern[i] === '<') {
          i++
          if (pattern[i] === '=' || pattern[i] === '!') i++
          else {
            while (i < pattern.length && pattern[i] !== '>') i++
            if (pattern[i] === '>') i++
          }
        }
      }
      continue
    } else if (ch === ')') {
      i++
      if (stack.length <= 1) continue
      const closed = stack.pop()!
      if (!closed.branchStarted && closed.hasAlternation) closed.overlappingAlt = true
      const parent = stack[stack.length - 1]!
      const q = parseQuantifier(pattern, i)
      if (q) {
        i = q.end
        if (pattern[i] === '?' || pattern[i] === '+') i++
        const repeats = q.max === null || q.max > 1
        const largeOrUnbounded = q.max === null || q.max > 10
        if (repeats) {
          if (closed.hasUnbounded && (q.max === null || q.max > 5)) return true
          if (closed.hasVariable && largeOrUnbounded) return true
          if (closed.hasBackref && largeOrUnbounded) return true
          if (closed.hasAlternation && closed.overlappingAlt && largeOrUnbounded) return true
        }
        if (q.max === null) parent.hasUnbounded = true
        if (q.max === null || q.max !== q.min) parent.hasVariable = true
      }
      if (closed.hasUnbounded) parent.hasUnbounded = true
      if (closed.hasVariable) parent.hasVariable = true
      if (closed.hasBackref) parent.hasBackref = true
      continue
    } else if (ch === '|') {
      if (!frame.branchStarted) frame.overlappingAlt = true
      frame.hasAlternation = true
      frame.branchStarted = false
      i++
      continue
    } else if (ch === '^' || ch === '$') {
      i++
      continue
    } else {
      recordBranchStart(frame, ch === '.' ? '*' : `lit:${ch}`)
      i++
    }

    const q = parseQuantifier(pattern, i)
    if (q) {
      i = q.end
      if (pattern[i] === '?' || pattern[i] === '+') i++
      if (isBackref && (q.max === null || q.max > 5)) return true
      if (q.max === null) frame.hasUnbounded = true
      if (q.max === null || q.max !== q.min) frame.hasVariable = true
    }
  }
  return false
}

export function compileHighlightRule(rule: Pick<HighlightRule, 'pattern' | 'regex' | 'caseSensitive'>): RegExp | null {
  if (!rule.pattern || rule.pattern.length > maxPatternLength) return null
  if (rule.regex && isUnsafeHighlightRegex(rule.pattern)) return null
  const flags = rule.caseSensitive ? 'g' : 'gi'
  try {
    return new RegExp(rule.regex ? rule.pattern : escapeRegExp(rule.pattern), flags)
  } catch {
    return null
  }
}

export function validHighlightRule(item: unknown): item is HighlightRule {
  if (!item || typeof item !== 'object') return false
  const candidate = item as Record<string, unknown>
  if (typeof candidate.id !== 'string' || !candidate.id || candidate.id.length > 64) return false
  if (typeof candidate.pattern !== 'string' || !candidate.pattern.trim() || candidate.pattern.length > maxPatternLength)
    return false
  if (!highlightColors.includes(candidate.color as HighlightColor)) return false
  if (typeof candidate.enabled !== 'boolean') return false
  if (candidate.regex !== undefined && typeof candidate.regex !== 'boolean') return false
  if (candidate.caseSensitive !== undefined && typeof candidate.caseSensitive !== 'boolean') return false
  return compileHighlightRule({
    pattern: candidate.pattern,
    regex: Boolean(candidate.regex),
    caseSensitive: Boolean(candidate.caseSensitive),
  }) !== null
}

function cloneRule(rule: HighlightRule): HighlightRule {
  return {
    id: rule.id,
    pattern: rule.pattern,
    color: rule.color,
    ...(rule.regex ? { regex: true } : {}),
    ...(rule.caseSensitive ? { caseSensitive: true } : {}),
    enabled: rule.enabled,
  }
}

export function parseHighlights(raw: string | null): HighlightSettings {
  if (!raw) return { enabled: false, rules: defaultHighlightRules() }
  let data: unknown
  try {
    data = JSON.parse(raw)
  } catch {
    return { enabled: false, rules: defaultHighlightRules() }
  }
  if (!data || typeof data !== 'object') return { enabled: false, rules: defaultHighlightRules() }
  const record = data as Record<string, unknown>
  if (typeof record.enabled !== 'boolean' || !Array.isArray(record.rules)) {
    return { enabled: false, rules: defaultHighlightRules() }
  }
  const seen = new Set<string>()
  const rules: HighlightRule[] = []
  for (const item of record.rules) {
    if (rules.length >= maxHighlightRules) break
    if (!validHighlightRule(item) || seen.has(item.id)) continue
    seen.add(item.id)
    rules.push(cloneRule(item))
  }
  return { enabled: record.enabled, rules }
}

function load(): HighlightSettings {
  try {
    return parseHighlights(localStorage.getItem(storageKey))
  } catch {
    return { enabled: false, rules: defaultHighlightRules() }
  }
}

const initial = load()
export const highlightsEnabled = shallowRef<boolean>(initial.enabled)
export const highlightRules = shallowRef<readonly HighlightRule[]>(initial.rules)
export const highlightError = shallowRef('')

function persist(enabled: boolean, rules: readonly HighlightRule[]) {
  const normalized = rules.slice(0, maxHighlightRules).map(cloneRule)
  try {
    localStorage.setItem(storageKey, JSON.stringify({ enabled, rules: normalized }))
    highlightsEnabled.value = enabled
    highlightRules.value = normalized
    highlightError.value = ''
    return true
  } catch {
    highlightError.value = t('无法保存关键词高亮规则，请检查本地存储空间')
    return false
  }
}

export function refreshTerminalHighlights() {
  const loaded = load()
  highlightsEnabled.value = loaded.enabled
  highlightRules.value = loaded.rules
  highlightError.value = ''
}

export function setHighlightsEnabled(enabled: boolean) {
  return persist(enabled, highlightRules.value)
}

export function saveHighlightRules(rules: readonly HighlightRule[], enable?: boolean) {
  return persist(enable ?? highlightsEnabled.value, rules)
}

export function resetHighlightRules() {
  return persist(highlightsEnabled.value, defaultHighlightRules())
}

export type HighlightMatch = {
  start: number
  end: number
  color: HighlightColor
}

type CompiledRule = {
  regex: RegExp
  color: HighlightColor
}

export function compileActiveRules(rules: readonly HighlightRule[]): CompiledRule[] {
  const compiled: CompiledRule[] = []
  for (const rule of rules) {
    if (!rule.enabled) continue
    const regex = compileHighlightRule(rule)
    if (regex) compiled.push({ regex, color: rule.color })
  }
  return compiled
}

// Find non-overlapping matches on a single line, letting earlier rules win on ties.
export function findLineHighlights(line: string, compiled: readonly CompiledRule[]): HighlightMatch[] {
  if (!line || !compiled.length) return []
  const candidates: (HighlightMatch & { order: number })[] = []
  const maxZeroWidth = maxMatchesPerLine * 4
  for (let order = 0; order < compiled.length; order++) {
    const { regex, color } = compiled[order]!
    regex.lastIndex = 0
    let count = 0
    let zeroWidth = 0
    let match: RegExpExecArray | null
    while ((match = regex.exec(line)) !== null) {
      if (match[0].length === 0) {
        if (++zeroWidth > maxZeroWidth || regex.lastIndex >= line.length) break
        const cp = line.codePointAt(regex.lastIndex)
        regex.lastIndex += cp !== undefined && cp > 0xffff ? 2 : 1
        continue
      }
      candidates.push({ start: match.index, end: match.index + match[0].length, color, order })
      if (++count >= maxMatchesPerLine) break
    }
  }
  if (!candidates.length) return []
  candidates.sort((a, b) => a.start - b.start || a.order - b.order)
  const result: HighlightMatch[] = []
  let cursor = 0
  for (const item of candidates) {
    if (item.start < cursor) continue
    result.push({ start: item.start, end: item.end, color: item.color })
    cursor = item.end
    if (result.length >= maxMatchesPerLine) break
  }
  return result
}

// Map UTF-16 character offsets in translateToString(true) to xterm cell columns.
export function cellSpanForRange(
  line: Pick<IBufferLine, 'length' | 'getCell'>,
  start: number,
  end: number,
): { x: number; width: number } | null {
  let offset = 0
  let x = -1
  let right = -1
  for (let col = 0; col < line.length; col++) {
    const cell = line.getCell(col)
    if (!cell) break
    const cellWidth = cell.getWidth()
    if (cellWidth === 0) continue
    const chars = cell.getChars() || ' '
    const nextOffset = offset + chars.length
    if (x < 0 && nextOffset > start) x = col
    if (nextOffset >= end) {
      right = col + cellWidth
      break
    }
    offset = nextOffset
  }
  if (x < 0 || right <= x) return null
  return { x, width: right - x }
}

export function attachTerminalHighlights(
  terminal: Terminal,
  getRules: () => readonly HighlightRule[],
  getTheme: () => Theme,
) {
  let disposed = false
  let frame: number | undefined
  let cachedRules: readonly HighlightRule[] | undefined
  let cachedCompiled: CompiledRule[] = []
  const active: (IDecoration | IMarker)[] = []

  function clear() {
    while (active.length) {
      active.pop()?.dispose()
    }
  }

  function render() {
    frame = undefined
    if (disposed) return
    clear()
    const buffer = terminal.buffer.active
    if (buffer.type !== 'normal') return
    const rules = getRules()
    if (rules !== cachedRules) {
      cachedRules = rules
      cachedCompiled = compileActiveRules(rules)
    }
    const compiled = cachedCompiled
    if (!compiled.length) return
    const theme = getTheme()
    const cursorAbs = buffer.baseY + buffer.cursorY
    const startRow = buffer.viewportY
    const endRow = Math.min(buffer.length, startRow + terminal.rows)
    let count = 0

    for (let row = startRow; row < endRow && count < maxDecorationsPerViewport; row++) {
      const line = buffer.getLine(row)
      if (!line) continue
      const text = line.translateToString(true)
      if (!text.trim()) continue
      const matches = findLineHighlights(text, compiled)
      for (const match of matches) {
        if (count >= maxDecorationsPerViewport) break
        const span = cellSpanForRange(line, match.start, match.end)
        if (!span) continue
        const marker = terminal.registerMarker(row - cursorAbs)
        if (!marker || marker.isDisposed) continue
        const colors = highlightPalette(theme, match.color)
        const decoration = terminal.registerDecoration({
          marker,
          x: span.x,
          width: span.width,
          backgroundColor: colors.backgroundColor,
          foregroundColor: colors.foregroundColor,
          layer: 'bottom',
        })
        if (!decoration) {
          marker.dispose()
          continue
        }
        active.push(decoration, marker)
        count++
      }
    }
  }

  function schedule() {
    if (disposed || frame !== undefined) return
    frame = window.requestAnimationFrame(render)
  }

  const listeners: IDisposable[] = [
    terminal.onWriteParsed(schedule),
    terminal.onScroll(schedule),
    terminal.onResize(schedule),
    terminal.buffer.onBufferChange(schedule),
  ]

  return {
    refresh: schedule,
    dispose() {
      disposed = true
      if (frame !== undefined) {
        window.cancelAnimationFrame(frame)
        frame = undefined
      }
      for (const listener of listeners) listener.dispose()
      clear()
    },
  }
}
