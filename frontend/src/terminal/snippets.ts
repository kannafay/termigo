export type Snippet = {
  name: string
  command: string
  group?: string
  autoRun?: boolean
}

export const maxSnippetLength = 16 * 1024
export const ungroupedFilter = '__ungrouped__'

// Allow normal newlines and tabs for scripts, while still blocking terminal
// control codes (ESC, Ctrl+C, NUL, etc.) and Unicode line separators.
const forbiddenControl = /[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f\u2028\u2029]/

export function normalizeCommand(text: string) {
  return text.replace(/\r\n?/g, '\n')
}

export function prepareSnippetInput(command: string, execute: boolean) {
  const normalized = normalizeCommand(command)
  return execute ? normalized.replace(/\n+$/, '') : normalized
}

export function hasForbiddenControl(text: string) {
  return forbiddenControl.test(normalizeCommand(text))
}

export function validCommand(text: unknown): text is string {
  if (typeof text !== 'string') return false
  const normalized = normalizeCommand(text)
  return !!normalized.trim() && normalized.length <= maxSnippetLength && !forbiddenControl.test(normalized)
}

export function validGroup(group: unknown): group is string | undefined {
  if (group === undefined || group === '') return true
  return (
    typeof group === 'string' &&
    group === group.trim() &&
    [...group].length <= 40 &&
    !/\p{Cc}/u.test(group)
  )
}

export function validSnippet(item: Snippet) {
  return (
    typeof item?.name === 'string' &&
    !!item.name.trim() &&
    [...item.name.trim()].length <= 80 &&
    !/\p{Cc}/u.test(item.name) &&
    validCommand(item.command) &&
    validGroup(item.group) &&
    (item.autoRun === undefined || typeof item.autoRun === 'boolean')
  )
}

export function snippetGroups(items: readonly Snippet[]) {
  const unique = new Set<string>()
  for (const item of items) {
    const group = item.group?.trim()
    if (group) unique.add(group)
  }
  return [...unique].sort((a, b) => a.localeCompare(b))
}

export function filterSnippets(items: readonly Snippet[], query: string, group = '') {
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  return items.filter((item) => {
    const itemGroup = item.group?.trim() ?? ''
    if (group === ungroupedFilter && itemGroup) return false
    if (group && group !== ungroupedFilter && itemGroup !== group) return false
    if (!terms.length) return true
    const haystack = `${item.name}\n${itemGroup}\n${item.command}`.toLowerCase()
    return terms.every((term) => haystack.includes(term))
  })
}

export function commandPreview(command: string) {
  const lines = normalizeCommand(command).split('\n')
  const first = lines.find((line) => line.trim()) ?? lines[0] ?? ''
  return { firstLine: first.trim(), extraLines: Math.max(0, lines.length - 1) }
}
