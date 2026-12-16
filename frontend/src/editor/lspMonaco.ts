import {
  editor,
  languages,
  KeyCode,
  MarkerSeverity,
  Range,
  type CancellationToken,
  type IPosition,
} from 'monaco-editor/editor'
import 'monaco-editor/features/hover/register'
import { validSpan, type Span, type EditorLanguage } from './lsp'

// Monaco providers are global. Use exact model identity, never a file name
// or URI, to resolve the active document on the correct host.
const services = new WeakMap<editor.ITextModel, EditorLanguage>()
const position = (at: IPosition) => ({ line: at.lineNumber - 1, character: at.column - 1 })
const range = ({ start, end }: Span) =>
  new Range(start.line + 1, start.character + 1, end.line + 1, end.character + 1)

async function query(
  model: editor.ITextModel,
  at: IPosition,
  kind: 'completion' | 'hover',
  token: CancellationToken,
) {
  const service = services.get(model)
  if (!service || token.isCancellationRequested) return
  const controller = new AbortController()
  const cancel = token.onCancellationRequested(() => controller.abort())
  const version = model.getVersionId()
  try {
    const result = await service.query(kind, position(at), controller.signal)
    if (
      !token.isCancellationRequested &&
      !model.isDisposed() &&
      model.getVersionId() === version &&
      services.has(model)
    )
      return result
  } finally {
    cancel.dispose()
  }
}

type Suggestion = {
  label: string
  detail?: string
  kind?: number
  insertText?: string
  insertTextFormat?: number
  textEdit?: { range?: Span; newText: string }
  sortText?: string
  filterText?: string
}

// LSP CompletionItemKind starts at 1 and differs from Monaco's enum.
const kinds = [
  'Text',
  'Text',
  'Method',
  'Function',
  'Constructor',
  'Field',
  'Variable',
  'Class',
  'Interface',
  'Module',
  'Property',
  'Unit',
  'Value',
  'Enum',
  'Keyword',
  'Snippet',
  'Color',
  'File',
  'Reference',
  'Folder',
  'EnumMember',
  'Constant',
  'Struct',
  'Event',
  'Operator',
  'TypeParameter',
] as const

export async function remoteCompletions(model: editor.ITextModel, at: IPosition, token: CancellationToken) {
  if (!services.has(model)) return
  const data = (await query(model, at, 'completion', token)) as
    Suggestion[] | { items: Suggestion[]; isIncomplete?: boolean } | undefined
  const entries = Array.isArray(data) ? data : data?.items
  if (!Array.isArray(entries)) return
  const word = model.getWordUntilPosition(at)
  const fallback = new Range(at.lineNumber, word.startColumn, at.lineNumber, at.column)
  const suggestions: languages.CompletionItem[] = []
  for (const entry of entries) {
    if (typeof entry?.label !== 'string' || entry.insertTextFormat === 2) continue
    const edit = entry.textEdit
    const span = edit?.range
    const insertText = edit?.newText ?? entry.insertText ?? entry.label
    if (typeof insertText !== 'string') continue
    if (
      edit &&
      (!validSpan(span) ||
        span.start.line !== at.lineNumber - 1 ||
        span.end.line !== span.start.line ||
        span.start.character >= at.column ||
        span.end.character < at.column - 1 ||
        span.end.character >= model.getLineMaxColumn(at.lineNumber))
    )
      continue
    // Accept only the single completion at the cursor. Never run commands,
    // insert snippets with local variables, or apply extra server edits.
    suggestions.push({
      label: entry.label,
      kind: languages.CompletionItemKind[kinds[typeof entry.kind === 'number' ? entry.kind : 0] ?? 'Text'],
      insertText,
      range: span ? range(span) : fallback,
      detail: typeof entry.detail === 'string' ? entry.detail : undefined,
      sortText: typeof entry.sortText === 'string' ? entry.sortText : undefined,
      filterText: typeof entry.filterText === 'string' ? entry.filterText : undefined,
    })
  }
  if (suggestions.length)
    return { suggestions, incomplete: !Array.isArray(data) && data?.isIncomplete === true }
}

languages.registerHoverProvider('*', {
  async provideHover(model, at, token) {
    type Content = string | { value: string }
    const hover = (await query(model, at, 'hover', token)) as { contents: Content | Content[] } | undefined
    if (!hover?.contents) return
    const values = Array.isArray(hover.contents) ? hover.contents : [hover.contents]
    const text = values
      .map((v) => (typeof v === 'string' ? v : v?.value))
      .filter((v) => typeof v === 'string')
      .join('\n\n')
      .trim()
    // Render remote documentation as literal text, including Markdown links.
    if (text)
      return {
        contents: [
          {
            value: text
              .split('\n')
              .map((line) => '    ' + line)
              .join('\n'),
            isTrusted: false,
          },
        ],
      }
  },
})

export function bindLanguage(view: editor.IStandaloneCodeEditor) {
  let previous: editor.ITextModel | null = null
  let jump: AbortController | undefined
  function clear() {
    jump?.abort()
    if (!previous) return
    services.delete(previous)
    if (!previous.isDisposed()) editor.setModelMarkers(previous, 'termigo-lsp', [])
    previous = null
  }
  view.onDidChangeModel(clear)
  view.onDidDispose(clear)
  view.onKeyDown((event) => {
    if (event.keyCode !== KeyCode.F12 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey)
      return
    const at = view.getPosition()
    const service = previous && services.get(previous)
    if (!service || !at) return
    event.preventDefault()
    event.stopPropagation()
    jump?.abort()
    jump = new AbortController()
    void service.query('definition', position(at), jump.signal)
  })
  const levels = [
    MarkerSeverity.Error,
    MarkerSeverity.Error,
    MarkerSeverity.Warning,
    MarkerSeverity.Info,
    MarkerSeverity.Hint,
  ]
  return (service?: EditorLanguage) => {
    const model = view.getModel()
    if (!model || !service) return clear()
    previous = model
    services.set(model, service)
    editor.setModelMarkers(
      model,
      'termigo-lsp',
      service.diagnostics.map((d) => ({
        ...range(d.range),
        message: d.message,
        severity: levels[d.severity ?? 1] ?? MarkerSeverity.Error,
      })),
    )
  }
}
