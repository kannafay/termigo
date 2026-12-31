// VS Code-style automatic HTML/XML closing tag insertion on typing '>'.

const HTML_VOID_TAGS = new Set([
  'area',
  'base',
  'br',
  'col',
  'embed',
  'hr',
  'img',
  'input',
  'link',
  'meta',
  'param',
  'source',
  'track',
  'wbr',
])

/**
 * Inspect text immediately before and after a newly inserted '>' and return the
 * matching closing tag name when an opening tag was just closed, or null otherwise.
 */
export function findAutoCloseTag(before: string, after: string, xml = false): string | null {
  if (!before.endsWith('>')) return null
  // Ignore self-closing '/>', HTML comments '-->', PHP/XML '?>', and arrow functions '=>'.
  if (before.endsWith('/>') || before.endsWith('-->') || before.endsWith('?>') || before.endsWith('=>')) {
    return null
  }

  // Scan backwards for the matching '<' outside quoted attribute strings.
  let quote: '"' | "'" | '' = ''
  let openIndex = -1
  const minIndex = Math.max(0, before.length - 512)
  for (let i = before.length - 2; i >= minIndex; i--) {
    const ch = before[i]!
    if (quote) {
      if (ch === quote) quote = ''
      continue
    }
    if (ch === '"' || ch === "'") {
      quote = ch
      continue
    }
    if (ch === '>') return null
    if (ch === '<') {
      openIndex = i
      break
    }
  }
  if (openIndex < 0 || quote) return null

  const inside = before.slice(openIndex + 1, -1)
  if (!inside || inside.startsWith('/') || inside.startsWith('!') || inside.startsWith('?')) {
    return null
  }

  const nameMatch = /^([a-zA-Z][a-zA-Z0-9:._-]*)(?:[\s]|$)/.exec(inside)
  if (!nameMatch) return null
  const tagName = nameMatch[1]!
  if (!xml && HTML_VOID_TAGS.has(tagName.toLowerCase())) return null

  // Do not duplicate if the cursor is already right before an identical closing tag.
  const escaped = tagName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  if (new RegExp(`^\\s*</${escaped}\\s*>`, xml ? '' : 'i').test(after)) {
    return null
  }
  return tagName
}
