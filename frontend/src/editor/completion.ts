// Cache only static language data. File identifiers belong to one request.
type Hint = {
  label: string
  kind: 'Keyword' | 'Function' | 'Method' | 'Property' | 'Snippet' | 'Module' | 'Text'
  snippet?: string
}

type Grammar = {
  keywords?: string[]
  typeKeywords?: string[]
  phpKeywords?: string[]
  builtins?: string[]
  builtinFunctions?: string[]
}

// The bundled Monaco definitions expose the same lazy module used for
// highlighting. Custom languages like JSON may have no Monarch loader.
type Definition = { id: string; loader?: () => Promise<{ language?: Grammar }> }

const web = {
  console: 'log warn error info debug table time timeEnd trace',
  JSON: 'parse stringify',
  Math: 'abs ceil floor max min pow random round sqrt trunc',
  Object: 'assign create entries fromEntries freeze keys values hasOwn',
  Array: 'from isArray of',
  Promise: 'all allSettled any race reject resolve',
  document: 'createElement getElementById querySelector querySelectorAll addEventListener',
}
const members: Record<string, Record<string, string>> = {
  javascript: web,
  typescript: web,
  go: {
    fmt: 'Errorf Fprint Fprintf Fprintln Print Printf Println Scan Scanf Scanln Sprint Sprintf Sprintln',
    strings: 'Contains HasPrefix HasSuffix Join ReplaceAll Split ToLower ToUpper TrimSpace',
    json: 'Marshal MarshalIndent Unmarshal NewDecoder NewEncoder',
    time: 'After Date Now Parse Since Sleep Until',
    os: 'Create Getenv LookupEnv Open ReadDir ReadFile Stat WriteFile',
    log: 'Print Printf Println Fatal Fatalf Fatalln',
  },
  python: {
    os: 'getenv getcwd listdir makedirs mkdir stat walk',
    json: 'dump dumps load loads',
    sys: 'exit getsizeof',
    math: 'ceil floor log pow sqrt',
  },
}
const functions: Record<string, string> = {
  go: 'append cap clear close complex copy delete imag len make max min new panic print println real recover',
  python:
    'abs all any bool bytes dict enumerate filter float input int len list map max min open print range repr reversed set sorted str sum tuple type zip',
  php: 'array_filter array_keys array_map array_merge count explode implode in_array json_decode json_encode printf sprintf strlen strpos trim',
  rust: 'Some Ok Err',
  lua: 'assert error ipairs pairs print require setmetatable tonumber tostring type',
}

const cssValues: Record<string, string> = {
  display: 'block flex grid inline inline-block inline-flex inline-grid none contents',
  position: 'absolute fixed relative static sticky',
  overflow: 'auto hidden scroll visible clip',
  'align-items': 'center stretch flex-start flex-end baseline',
  'justify-content': 'center space-between space-evenly space-around flex-start flex-end',
  'flex-direction': 'column column-reverse row row-reverse',
}
const properties = [
  ...Object.keys(cssValues),
  ...'background background-color border border-radius box-shadow box-sizing color cursor flex font-family font-size font-weight gap grid-template-columns height line-height margin max-width min-width opacity padding text-align transform transition width z-index'.split(
    ' ',
  ),
]
const tags =
  'a article aside body button code div footer form h1 h2 h3 head header html label li link main meta nav ol option p pre script section select span strong style table tbody td template textarea th thead title tr ul img input br hr'.split(
    ' ',
  )
const voidTags = new Set(['link', 'meta', 'img', 'input', 'br', 'hr'])
const keywords: Record<string, string> = {
  dockerfile:
    'FROM WORKDIR COPY ADD RUN CMD ENV ARG ENTRYPOINT EXPOSE HEALTHCHECK LABEL SHELL STOPSIGNAL USER VOLUME ONBUILD',
  json: 'true false null',
  ini: 'true false',
}

const scripts = {
  log: 'console.log(${1:value})$0',
  forof: 'for (const ${1:item} of ${2:items}) {\n\t$0\n}',
  fn: 'function ${1:name}(${2}) {\n\t$0\n}',
  asyncfn: 'async function ${1:name}(${2}) {\n\t$0\n}',
}
const templates: Record<string, Record<string, string>> = {
  go: {
    func: 'func ${1:name}(${2}) {\n\t$0\n}',
    main: 'func main() {\n\t$0\n}',
    iferr: 'if err != nil {\n\t${1:return err}\n}$0',
    forrange: 'for ${1:i}, ${2:item} := range ${3:items} {\n\t$0\n}',
  },
  javascript: scripts,
  typescript: scripts,
  python: {
    def: 'def ${1:name}(${2}):\n\t$0',
    forin: 'for ${1:item} in ${2:items}:\n\t$0',
    main: 'if __name__ == "__main__":\n\t$0',
  },
  shell: {
    if: 'if [ ${1:condition} ]; then\n\t$0\nfi',
    for: 'for ${1:item} in ${2:items}; do\n\t$0\ndone',
  },
  php: { fn: 'function ${1:name}(${2}) {\n\t$0\n}' },
  rust: { fn: 'fn ${1:name}(${2}) {\n\t$0\n}' },
  sql: { selectfrom: 'SELECT ${1:*} FROM ${2:table_name}$0' },
}

function words(list: string | undefined, kind: Hint['kind']): Hint[] {
  return list ? list.split(' ').map((label) => ({ label, kind })) : []
}

// Merge only the text supplied by the active model. Avoid duplicate keywords
// and never keep document identifiers in the shared vocabulary.
function withIdentifiers(hints: Hint[], text: string, word: string, owner?: string): Hint[] {
  const seen = new Set(hints.map((hint) => hint.label))
  const result = [...hints]
  for (const match of text.matchAll(/[$_\p{L}][$_\p{L}\p{M}\p{N}]*/gu)) {
    const label = match[0]
    if (owner) {
      const dot = match.index - (text[match.index - 2] === '?' ? 2 : 1)
      if (
        text[match.index - 1] !== '.' ||
        !text.endsWith(owner, dot) ||
        /[$\w]/.test(text[dot - owner.length - 1] ?? '')
      )
        continue
    }
    if (label === word || label.length < 2 || label.length > 80 || seen.has(label)) continue
    seen.add(label)
    result.push({ label, kind: 'Text' })
    if (result.length - hints.length >= 512) break
  }
  return result
}

function vocabulary(id: string, grammar?: Grammar) {
  const result = new Map<string, Hint>()
  function add(hints: Hint[]) {
    for (const hint of hints) result.set(hint.label, hint)
  }
  for (const entries of [grammar?.keywords, grammar?.typeKeywords, grammar?.phpKeywords]) {
    if (Array.isArray(entries)) add(entries.map((label) => ({ label, kind: 'Keyword' })))
  }
  for (const entries of [grammar?.builtins, grammar?.builtinFunctions]) {
    if (Array.isArray(entries)) add(entries.map((label) => ({ label, kind: 'Function' })))
  }
  add(words(keywords[id], 'Keyword'))
  add(words(functions[id], 'Function'))
  add(Object.keys(members[id] ?? {}).map((label) => ({ label, kind: 'Module' })))
  add(Object.entries(templates[id] ?? {}).map(([label, snippet]) => ({ label, kind: 'Snippet', snippet })))
  return [...result.values()]
}

const styleLanguages = new Set(['css', 'less', 'scss'])

type Word = { startColumn: number; endColumn: number; word: string }

// CSS tokenization treats the colon in "display:fl" as part of ":fl".
// The colon belongs to the declaration and must survive accepting a value.
export function completionTarget(id: string, line: string, column: number, word: Word | null) {
  let start = word?.startColumn ?? column
  const end = word?.endColumn ?? column
  if (styleLanguages.has(id) && word?.word.startsWith(':') && column > start) start++
  const before = line.slice(Math.max(0, start - 129), start - 1)
  return { start, end, before, after: line.charAt(end - 1), word: line.slice(start - 1, end - 1) }
}

type Context = { before?: string; after?: string; word?: string; text?: string; trigger?: string }

export function createCompletions(definitions: readonly Definition[]) {
  const cache = new Map<string, Promise<Hint[]>>()
  return async function complete(
    id: string,
    { before = '', after = '', trigger, text = '', word = '' }: Context,
  ): Promise<Hint[]> {
    if (before.endsWith('.')) {
      const owner = /([$_\p{L}][$_\p{L}\p{N}]*)\??\.$/u.exec(before)?.[1]
      if (!owner) return []
      const modules = members[id]
      const methods = modules && Object.hasOwn(modules, owner) ? modules[owner] : undefined
      const hints = words(methods, 'Method').map((hint) =>
        after === '(' ? hint : { ...hint, snippet: hint.label + '($0)' },
      )
      return withIdentifiers(hints, text, word, owner)
    }
    if (id === 'html' && before.endsWith('<')) {
      return tags.map((label) => ({
        label,
        kind: 'Snippet',
        snippet: after === '>' ? label : voidTags.has(label) ? label + '>$0' : label + '>$0</' + label + '>',
      }))
    }
    if (styleLanguages.has(id)) {
      const property = /([\w-]+)\s*:\s*$/.exec(before)?.[1]
      if (property)
        return words(Object.hasOwn(cssValues, property) ? cssValues[property] : undefined, 'Keyword')
      if (trigger) return []
      return properties.map((label) => ({
        label,
        kind: 'Property',
        snippet: after === ':' ? label : label + ': $0;',
      }))
    }
    if (trigger) return []
    let pending = cache.get(id)
    if (!pending) {
      const definition = definitions.find((item) => item.id === id)
      pending = Promise.resolve(definition?.loader?.()).then(
        (module) => vocabulary(id, module?.language),
        () => vocabulary(id),
      )
      cache.set(id, pending)
    }
    return withIdentifiers(await pending, text, word)
  }
}
