// Official Emmet v2 (the same engine bundled in VS Code) adapted for Monaco
// with prefix-matched snippet/tag discovery and formatted preview documentation.
import expandAbbreviation, { extract, resolveConfig, type Config } from 'emmet'
import { t } from '../i18n.ts'

export type EmmetCompletion = {
  label: string
  detail: string
  summary: string
  snippet: string
  preview: string
  /** Lower sorts first in Monaco's suggest widget. */
  sortText: string
}

export type EmmetResult = {
  abbr: string
  /** 1-based start column on the current line. */
  start: number
  items: EmmetCompletion[]
}

const HTML_TAGS = new Set([
  'a',
  'abbr',
  'address',
  'area',
  'article',
  'aside',
  'audio',
  'b',
  'base',
  'bdi',
  'bdo',
  'blockquote',
  'body',
  'br',
  'button',
  'canvas',
  'caption',
  'cite',
  'code',
  'col',
  'colgroup',
  'data',
  'datalist',
  'dd',
  'del',
  'details',
  'dfn',
  'dialog',
  'div',
  'dl',
  'dt',
  'em',
  'embed',
  'fieldset',
  'figcaption',
  'figure',
  'footer',
  'form',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'head',
  'header',
  'hgroup',
  'hr',
  'html',
  'i',
  'iframe',
  'img',
  'input',
  'ins',
  'kbd',
  'label',
  'legend',
  'li',
  'link',
  'main',
  'map',
  'mark',
  'menu',
  'meta',
  'meter',
  'nav',
  'noscript',
  'object',
  'ol',
  'optgroup',
  'option',
  'output',
  'p',
  'param',
  'picture',
  'pre',
  'progress',
  'q',
  'rp',
  'rt',
  'ruby',
  's',
  'samp',
  'script',
  'search',
  'section',
  'select',
  'slot',
  'small',
  'source',
  'span',
  'strong',
  'style',
  'sub',
  'summary',
  'sup',
  'svg',
  'table',
  'tbody',
  'td',
  'template',
  'textarea',
  'tfoot',
  'th',
  'thead',
  'time',
  'title',
  'tr',
  'track',
  'u',
  'ul',
  'var',
  'video',
  'wbr',
])

function formatField(index: number, placeholder: string): string {
  if (!placeholder) return `$${index}`
  const escaped = placeholder.replace(/\\/g, '\\\\').replace(/\$/g, '\\$').replace(/\}/g, '\\}')
  return `\${${index}:${escaped}}`
}

const htmlConfig: Config = resolveConfig({
  type: 'markup',
  syntax: 'html',
  snippets: {
    'script:module': 'script[type=module]',
  },
  options: {
    'output.field': formatField,
    'output.indent': '\t',
    'output.baseIndent': '',
  },
})

const cssConfigs = new Map<string, Config>()
function getCssConfig(syntax: string): Config {
  const key = syntax === 'scss' || syntax === 'less' ? syntax : 'css'
  let cfg = cssConfigs.get(key)
  if (!cfg) {
    cfg = resolveConfig({
      type: 'stylesheet',
      syntax: key,
      snippets: {
        df: 'display:flex',
        dif: 'display:inline-flex',
        dg: 'display:grid',
        dig: 'display:inline-grid',
        fdc: 'flex-direction:column',
        fdr: 'flex-direction:row',
        jcc: 'justify-content:center',
        jcsb: 'justify-content:space-between',
        jcsa: 'justify-content:space-around',
        jcse: 'justify-content:space-evenly',
        aic: 'align-items:center',
        aifs: 'align-items:flex-start',
        aife: 'align-items:flex-end',
        posr: 'position:relative',
        posa: 'position:absolute',
        posf: 'position:fixed',
        poss: 'position:sticky',
        bsb: 'box-sizing:border-box',
        cp: 'cursor:pointer',
        wsn: 'white-space:nowrap',
        usn: 'user-select:none',
        pen: 'pointer-events:none',
      },
      options: {
        'output.field': formatField,
        'output.indent': '\t',
        'output.baseIndent': '',
      },
    })
    cssConfigs.set(key, cfg)
  }
  return cfg
}

export function previewEmmetSnippet(snippet: string): string {
  return snippet
    .replace(/\$\{\d+:([^}]*)\}/g, '$1')
    .replace(/\$\d+/g, '')
    .replace(/\t/g, '  ')
    .replace(/\n[ ]+\n/g, '\n\n')
    .trimEnd()
}

function safeExpand(abbr: string, config: Config): string | null {
  try {
    const out = expandAbbreviation(abbr, config)
    return out || null
  } catch {
    return null
  }
}

// Precompute the sorted catalog of all HTML tags + official Emmet HTML snippets.
const HTML_SNIPPET_KEYS = new Set(Object.keys(htmlConfig.snippets))
const HTML_CATALOG: readonly string[] = [...new Set([...HTML_TAGS, ...HTML_SNIPPET_KEYS])].sort((a, b) =>
  a.localeCompare(b),
)

// Extract all legitimate CSS property names & at-rules known to Emmet so random
// words (like "hello") are never falsely expanded into "hello: ;".
const KNOWN_CSS_PROPERTIES = new Set<string>()
const baseCssConfig = getCssConfig('css')
const CSS_SNIPPET_KEYS = Object.keys(baseCssConfig.snippets).sort((a, b) => a.localeCompare(b))
const CSS_SNIPPET_SET = new Set(CSS_SNIPPET_KEYS)
for (const raw of Object.values(baseCssConfig.snippets)) {
  const head = raw.split(/[:\s]/)[0]?.trim()
  if (head) KNOWN_CSS_PROPERTIES.add(head)
}

function isValidDynamicHtmlAbbr(abbr: string): boolean {
  if (!abbr || abbr.length > 100) return false
  if (HTML_SNIPPET_SET_HAS(abbr) || /^lorem\d*$/i.test(abbr)) return true
  if (abbr.startsWith('.') || abbr.startsWith('#') || abbr.startsWith('(') || abbr.startsWith('[')) {
    return true
  }
  const lead = /^([a-zA-Z][a-zA-Z0-9:-]*)/.exec(abbr)?.[1]
  if (!lead) return false
  const lower = lead.toLowerCase()
  return HTML_TAGS.has(lower) || HTML_SNIPPET_KEYS.has(lower) || lead.includes('-')
}

function HTML_SNIPPET_SET_HAS(abbr: string): boolean {
  return HTML_SNIPPET_KEYS.has(abbr) || HTML_SNIPPET_KEYS.has(abbr.toLowerCase())
}

export function summarizeEmmetPreview(preview: string): string {
  const collapsed = preview.replace(/\s+/g, ' ').trim()
  return collapsed.length > 52 ? `${collapsed.slice(0, 51)}…` : collapsed
}

const PRIORITY_HTML_SNIPPETS: ReadonlyMap<string, string> = new Map([
  ['!', '0001'],
  ['html:5', '0001'],
  ['meta:vp', '0001'],
  ['meta:utf', '0002'],
  ['meta:desc', '0003'],
  ['link:css', '0001'],
  ['link:favicon', '0002'],
  ['script:src', '0001'],
  ['script:module', '0002'],
  ['input:text', '0001'],
  ['input:password', '0002'],
  ['input:email', '0003'],
  ['input:number', '0004'],
  ['input:checkbox', '0005'],
  ['input:radio', '0006'],
  ['input:submit', '0007'],
  ['a:link', '0001'],
  ['form:post', '0001'],
  ['form:get', '0002'],
  ['btn:s', '0001'],
])

function makeHtmlItem(label: string, snippet: string, rank: string): EmmetCompletion {
  const preview = previewEmmetSnippet(snippet)
  return {
    label,
    detail: t('Emmet 缩写'),
    summary: summarizeEmmetPreview(preview),
    snippet,
    preview,
    sortText: rank,
  }
}

/**
 * Returns VS Code-style HTML Emmet completions for the cursor position:
 * - Prefix-matches all 200+ official Emmet snippets and 110+ HTML5 tags
 *   (e.g. typing "html" suggests html, html:5, html5, html:xml; typing "h" lists h1..h6, head, header, hr, html, html:5...)
 * - Dynamically expands complex Emmet abbreviations (div.card>ul>li*3, .box, #app, !, lorem10)
 * - Stays silent inside open tag markup (<div ...) and on ordinary prose words (hello, example.com)
 */
export function htmlEmmetCompletions(line: string, column: number): EmmetResult | null {
  const before = line.slice(0, column - 1)
  // Do not compete with Monaco's HTML language service inside <tag ... attributes or closing tags.
  const lastOpen = before.lastIndexOf('<')
  const lastClose = before.lastIndexOf('>')
  if (lastOpen > lastClose) return null

  const extracted = extract(line, column - 1, { type: 'markup', lookAhead: false })
  if (!extracted) return null
  const abbr = extracted.abbreviation
  if (!abbr || abbr.length > 100) return null

  // Do not treat trailing lone punctuation or whitespace-separated prose as Emmet.
  if (/^[.#>+*^[\]{}()]$/.test(abbr)) return null

  const start = extracted.start + 1
  const lower = abbr.toLowerCase()
  const hasComplexOp = /[.>#*+[\]{}^()]/.test(abbr)
  const items: EmmetCompletion[] = []
  const seen = new Set<string>()

  const pushExpanded = (key: string, rank: string) => {
    if (seen.has(key)) return
    const expanded = safeExpand(key, htmlConfig)
    if (!expanded) return
    seen.add(key)
    items.push(makeHtmlItem(key, expanded, rank))
  }

  // 1. Dynamic expansion of the exact typed abbreviation (e.g. div.card>h2+p, !, html:5, lorem10).
  // Skip incomplete trailing operators like "html:", "div.", "div>" so bogus tags never appear.
  const endsWithIncompleteOp = /[.#>*+:\^]$/.test(abbr) && !HTML_SNIPPET_KEYS.has(abbr)
  if (!endsWithIncompleteOp && isValidDynamicHtmlAbbr(abbr)) {
    pushExpanded(abbr, '0000')
  }

  // 2. Prefix-match official Emmet snippets & HTML tags when not inside a complex tree expression.
  if (!hasComplexOp) {
    let idx = 1
    for (const key of HTML_CATALOG) {
      if (seen.has(key)) continue
      const keyLower = key.toLowerCase()
      if (!keyLower.startsWith(lower)) continue
      // Prioritize commonly used snippets (html:5, meta:vp, meta:utf, link:css, etc.) right after exact match.
      const priority = PRIORITY_HTML_SNIPPETS.get(key) ?? String(10 + idx++).padStart(4, '0')
      pushExpanded(key, priority)
      if (items.length >= 28) break
    }
  }

  return items.length ? { abbr, start, items } : null
}

/**
 * Returns VS Code-style CSS/SCSS/Less Emmet completions at the cursor position.
 * Only emits valid CSS properties/at-rules so unknown words never become "foo: ;".
 */
export function cssEmmetCompletions(line: string, column: number, syntax = 'css'): EmmetResult | null {
  const before = line.slice(0, column - 1)
  // If we're clearly typing a value after a full property name + colon (e.g. "display: fl"),
  // let the CSS language service / value completer handle property values cleanly.
  const colonMatch = /([a-zA-Z-]+)\s*:\s*[^;{}]*$/.exec(before)
  if (colonMatch) {
    const propName = colonMatch[1]!
    // Allow Emmet colon shorthands like "d:f" or "pos:a" where the prefix is an Emmet key,
    // not a full CSS property name followed by a space.
    if (!CSS_SNIPPET_SET.has(propName) || /:\s+/.test(colonMatch[0])) {
      return null
    }
  }

  const extracted = extract(line, column - 1, { type: 'stylesheet', lookAhead: false })
  if (!extracted) return null
  const abbr = extracted.abbreviation
  if (!abbr || abbr.length > 40) return null
  // Do not trigger on CSS selectors (.foo, #bar) or bare punctuation.
  if (/^[.#@:]/.test(abbr) && !abbr.startsWith('@')) return null

  const start = extracted.start + 1
  const config = getCssConfig(syntax)
  const items: EmmetCompletion[] = []
  const seen = new Set<string>()

  const isRealCssExpansion = (expanded: string) => {
    const prop = expanded.trim().split(/[:\s]/)[0]?.trim()
    return Boolean(prop && KNOWN_CSS_PROPERTIES.has(prop))
  }

  const pushCss = (key: string, rank: string) => {
    if (seen.has(key)) return
    const expanded = safeExpand(key, config)
    if (!expanded || !isRealCssExpansion(expanded)) return
    seen.add(key)
    const preview = previewEmmetSnippet(expanded)
    items.push({
      label: key,
      detail: preview,
      summary: summarizeEmmetPreview(preview),
      snippet: expanded,
      preview,
      sortText: rank,
    })
  }

  // 1. Live fuzzy/numeric/color expansion of the exact typed abbreviation (df, p10-20, bd1-s-#ccc, bg#fff...).
  if (!/[-:#.]$/.test(abbr)) {
    pushCss(abbr, '0000')
  }

  // 2. Prefix-match official CSS Emmet snippets when typing alphabetic prefixes (e.g. "bg", "pos", "jc", "d").
  if (/^[a-zA-Z@][a-zA-Z:-]*$/.test(abbr)) {
    const lower = abbr.toLowerCase()
    let idx = 1
    for (const key of CSS_SNIPPET_KEYS) {
      if (seen.has(key)) continue
      if (!key.toLowerCase().startsWith(lower)) continue
      pushCss(key, String(10 + idx++).padStart(4, '0'))
      if (items.length >= 24) break
    }
  }

  return items.length ? { abbr, start, items } : null
}
