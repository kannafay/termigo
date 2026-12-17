import { remotePath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import type { Directory, TextDocument } from '../desktop'
import type { TextAPI } from '../composables/useRemoteText'
import type { ProjectFile } from '../composables/useProjectFiles'

export type Query = { term: string; matchCase: boolean; wholeWord: boolean }
export type Match = {
  offset: number
  line: number
  column: number
  value: string
  before: string
  after: string
}
export type Result = {
  path: string
  name: string
  relative: string
  revision: string
  readOnly?: string
  draft?: { id: number; text: string }
  matches: Match[]
}

export type DirectoryReader = (id: string, path: string) => Promise<Directory> & { cancel?: () => unknown }
export type SearchSource = {
  list: (path: string) => Promise<Directory>
  read: (path: string, name: string) => Promise<TextDocument>
  lookup: (path: string, name: string) => ProjectFile | undefined
  stopped: () => boolean
}

export const resultLimit = 1000
const maxBytes = 2 * 1024 * 1024

function pattern({ term, matchCase, wholeWord }: Query) {
  if (!term || /[\r\n]/.test(term)) throw Error(t('请输入单行搜索内容'))
  const literal = term.replace(/[.*+?^$()|[\]\\]/g, '\\$&')
  const word = '[\\p{L}\\p{M}\\p{N}_]'
  const source = wholeWord ? '(?<!' + word + ')' + literal + '(?!' + word + ')' : literal
  return new RegExp(source, matchCase ? 'gu' : 'giu')
}

// Columns and offsets use UTF-16 to agree with Monaco, including non-BMP text.
function find(text: string, regex: RegExp, limit: number) {
  const hits: Match[] = []
  let line = 1
  let start = 0
  let newline = text.indexOf('\n')
  for (const match of text.matchAll(regex)) {
    const offset = match.index
    while (newline !== -1 && newline < offset) {
      line++
      start = newline + 1
      newline = text.indexOf('\n', start)
    }
    const end = offset + match[0].length
    hits.push({
      offset,
      line,
      column: offset - start + 1,
      value: match[0],
      before: text.slice(Math.max(start, offset - 40), offset),
      after: text.slice(end, Math.min(newline < 0 ? text.length : newline, end + 80)),
    })
    if (hits.length >= limit) break
  }
  // Detach short preview strings so they cannot retain the entire file in memory.
  return hits.length ? structuredClone(hits) : hits
}

export async function searchProject(
  root: string,
  query: Query,
  source: SearchSource,
  progress: (files: number, hits: number) => void,
) {
  const regex = pattern(query)
  const dirs = [root]
  const prefix = remotePath(root, '')
  const results: Result[] = []
  let skipped = 0
  let count = 0
  let scanned = 0
  let limited = false
  for (const path of dirs) {
    if (source.stopped()) break
    let dir: Directory
    try {
      dir = await source.list(path)
      if (dir.path !== path) throw Error(t('目录已变化，请重新打开项目'))
    } catch (error) {
      if (path === root) throw error
      skipped++
      continue
    }
    const seen = new Set<string>()
    for (const { name, kind, size } of dir.entries ?? []) {
      if (source.stopped()) break
      if (!name || name === '.' || name === '..' || /[\\/\0]/.test(name)) continue
      if (seen.has(name)) continue
      seen.add(name)
      const full = remotePath(path, name)
      if (kind === 'directory') {
        if (name !== '.git') dirs.push(full)
        continue
      }
      if (kind !== 'file') continue
      const tab = source.lookup(path, name)
      if ((!tab && size > maxBytes) || tab?.loading.value || tab?.saving.value) {
        skipped++
        continue
      }
      let doc: TextDocument
      try {
        doc = tab?.source.value ?? (await source.read(path, name))
      } catch {
        skipped++
        continue
      }
      if (source.stopped()) break
      const draft = tab?.dirty.value ? { id: tab.id, text: tab.draft.value } : undefined
      const matches = find(draft?.text ?? doc.text, regex, resultLimit + 1 - count)
      if (matches.length + count > resultLimit) {
        limited = true
        matches.pop()
      }
      if (matches.length) {
        count += matches.length
        results.push({
          path,
          name,
          relative: full.slice(prefix.length),
          revision: doc.revision,
          readOnly: doc.readOnly,
          draft,
          matches,
        })
      }
      progress(++scanned, count)
      if (limited) break
    }
    if (limited) break
  }
  return { results, skipped, limited, scanned, count }
}

export function substitute(text: string, hits: Match[], replacement: string) {
  const parts: string[] = []
  let offset = 0
  // Never interpret replacement text as a replacement pattern (e.g. $&).
  let length = text.length
  for (const hit of hits) {
    if (hit.offset < offset || !text.startsWith(hit.value, hit.offset))
      throw Error(t('匹配内容已改变，请重新搜索'))
    length += replacement.length - hit.value.length
    parts.push(text.slice(offset, hit.offset), replacement)
    offset = hit.offset + hit.value.length
  }
  if (length > maxBytes) throw Error(t('替换后文件超过 2 MiB'))
  const result = parts.join('') + text.slice(offset)
  if (new TextEncoder().encode(result).length > maxBytes) throw Error(t('替换后文件超过 2 MiB'))
  return result
}

export type Replacement = { result: Result; hits: Match[] }
export type ReplaceContext = {
  api: TextAPI
  session: string
  lookup: SearchSource['lookup']
  connected: () => boolean
  edited: (id: number, text: string) => void
}

// Only clean files are written through the normal version-checked save API.
// A pre-existing draft stays local until the user explicitly saves it.
export async function replaceFile(
  { result, hits }: Replacement,
  replacement: string,
  context: ReplaceContext,
) {
  const { api, session, lookup, connected, edited } = context
  const { name, path, revision, draft } = result
  const tab = lookup(path, name)
  const stale = t('文件已变化，请重新搜索')
  if (!connected() || tab?.loading.value || tab?.saving.value || result.readOnly) throw Error(stale)
  if (draft) {
    if (
      !tab ||
      tab.id !== draft.id ||
      tab.draft.value !== draft.text ||
      tab.source.value?.revision !== revision ||
      !tab.canSave.value
    )
      throw Error(stale)
    const text = substitute(draft.text, hits, replacement)
    edited(tab.id, text)
    tab.draft.value = text
    return tab.dirty.value ? 'draft' : 'reverted'
  }
  const doc = tab?.source.value ?? (await api.ReadRemoteText(session, path, name))
  if (
    doc.readOnly ||
    doc.revision !== revision ||
    !connected() ||
    tab !== lookup(path, name) ||
    tab?.dirty.value
  )
    throw Error(stale)
  const text = substitute(doc.text, hits, replacement)
  const updated = await api.SaveRemoteText(session, { path, name, text, revision })
  if (!connected()) throw Error(t('连接已中断，请核对远程版本'))
  if (tab && tab === lookup(path, name) && tab.source.value === doc && !tab.dirty.value) {
    edited(tab.id, text)
    tab.source.value = { ...doc, text, revision: updated }
    tab.draft.value = text
  }
  return 'saved'
}
