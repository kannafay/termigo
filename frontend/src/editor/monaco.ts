import { t } from '../i18n.ts'
// Load the locale before Monaco registers command labels. Only import features
// used by the editors. Language tokenizers are loaded on demand.
import 'monaco-editor/nls/lang/zh-cn'
import { editor, languages, Range } from 'monaco-editor/editor'
import 'monaco-editor/editor/browser/coreCommands'
import 'monaco-editor/features/codicon/register'
import 'monaco-editor/features/clipboard/register'
import 'monaco-editor/features/bracketMatching/register'
import 'monaco-editor/features/comment/register'
import 'monaco-editor/features/find/register'
import 'monaco-editor/features/folding/register'
import 'monaco-editor/features/linesOperations/register'
import 'monaco-editor/features/multicursor/register'
import 'monaco-editor/features/toggleTabFocusMode/register'
import 'monaco-editor/features/wordOperations/register'
import 'monaco-editor/features/tokenization/register'
// The standalone suggest entry only registers inline completions. Register
// the popup controller explicitly before the first editor is created.
import 'monaco-editor/editor/contrib/suggest/browser/suggestController'
import 'monaco-editor/features/snippet/register'
import 'monaco-editor/languages/definitions/go/register'
import 'monaco-editor/languages/definitions/typescript/register'
import 'monaco-editor/languages/definitions/javascript/register'
import 'monaco-editor/languages/definitions/html/register'
import 'monaco-editor/languages/definitions/css/register'
import 'monaco-editor/languages/definitions/shell/register'
import 'monaco-editor/languages/definitions/powershell/register'
import 'monaco-editor/languages/definitions/ini/register'
import 'monaco-editor/languages/definitions/yaml/register'
import 'monaco-editor/languages/definitions/dockerfile/register'
import 'monaco-editor/languages/definitions/markdown/register'
import 'monaco-editor/languages/definitions/php/register'
import 'monaco-editor/languages/definitions/python/register'
import 'monaco-editor/languages/definitions/sql/register'
import 'monaco-editor/languages/definitions/rust/register'
import 'monaco-editor/languages/definitions/cpp/register'
import 'monaco-editor/languages/definitions/java/register'
import 'monaco-editor/languages/definitions/csharp/register'
import 'monaco-editor/languages/definitions/lua/register'
import 'monaco-editor/languages/definitions/ruby/register'
import 'monaco-editor/languages/definitions/scss/register'
import 'monaco-editor/languages/definitions/xml/register'
import 'monaco-editor/languages/definitions/bat/register'
import 'monaco-editor/languages/definitions/hcl/register'
import 'monaco-editor/languages/definitions/less/register'
import EditorWorker from 'monaco-editor/editor/editor.worker?worker'
import { createCompletions, completionTarget } from './completion'
import { languageFor } from './language'
import { bindDebug } from './debugMonaco'
import { bindLanguage, remoteCompletions } from './lspMonaco'
import { watch } from 'vue'
import { activeTheme, themeColor, type Theme } from '../appearance'
import { bindDocument } from './document'
import { bindScrollbars } from './scroll'

self.MonacoEnvironment = { getWorker: () => new EditorWorker() }

// Register only JSON tokenization. Loading the full JSON service after the
// first editor registers unrelated editor contributions too late.
languages.register({ id: 'json', extensions: ['.json', '.jsonc'], aliases: ['JSON'] })
languages.setLanguageConfiguration('json', {
  brackets: [
    ['{', '}'],
    ['[', ']'],
  ],
  autoClosingPairs: ['{}', '[]', '""'].map((pair) => ({
    open: pair.charAt(0),
    close: pair.charAt(1),
    notIn: ['string'],
  })),
})
languages.registerTokensProviderFactory('json', {
  async create() {
    const { createTokenizationSupport } = await import('monaco-editor/languages/features/json/tokenization')
    return createTokenizationSupport(true)
  },
})

// Use the current token, including embedded script/style blocks, when the
// standalone model exposes it. Fall back to the document language otherwise.
type TokenizedModel = editor.ITextModel & {
  tokenization?: {
    tokenizeIfCheap(line: number): void
    getLineTokens(line: number): {
      findTokenIndexAtOffset(offset: number): number
      getStandardTokenType(index: number): number
      getLanguageId(index: number): string
    }
  }
}

function nearbyText(model: editor.ITextModel, position: { lineNumber: number; column: number }) {
  const offset = model.getOffsetAt(position)
  // Bound per-keystroke work for large files and single-line bundles.
  return model.getValueInRange(
    Range.fromPositions(
      model.getPositionAt(Math.max(0, offset - 32768)),
      model.getPositionAt(Math.min(model.getValueLength(), offset + 32768)),
    ),
  )
}

const definitions = languages.getLanguages()
const complete = createCompletions(definitions)
languages.registerCompletionItemProvider('*', {
  triggerCharacters: ['.', '<', ':'],
  async provideCompletionItems(model, position, context, cancellation) {
    const { lineNumber, column } = position
    const tokens = (model as TokenizedModel).tokenization
    tokens?.tokenizeIfCheap(lineNumber)
    const parts = tokens?.getLineTokens(lineNumber)
    const index = parts?.findTokenIndexAtOffset(Math.max(0, column - 2)) ?? 0
    // Punctuation triggers bypass Monaco's normal quickSuggestions checks.
    if (context.triggerCharacter && parts?.getStandardTokenType(index)) return
    const remote = await remoteCompletions(model, position, cancellation)
    if (cancellation.isCancellationRequested || model.isDisposed()) return
    if (remote) return remote
    const language = parts?.getLanguageId(index) ?? model.getLanguageId()
    const target = completionTarget(
      language,
      model.getLineContent(lineNumber),
      column,
      model.getWordAtPosition(position),
    )
    const options = await complete(language, {
      ...target,
      text: nearbyText(model, position),
      trigger: context.triggerCharacter,
    })
    if (cancellation.isCancellationRequested || model.isDisposed()) return
    const { start, end } = target
    const range = {
      insert: new Range(lineNumber, start, lineNumber, column),
      replace: new Range(lineNumber, start, lineNumber, end),
    }
    return {
      suggestions: options.map(({ label, kind, snippet }) => ({
        label,
        kind: languages.CompletionItemKind[kind],
        range,
        insertText: snippet ?? label,
        insertTextRules: snippet ? languages.CompletionItemInsertTextRule.InsertAsSnippet : undefined,
      })),
    }
  },
})

// Monaco shares one theme service across all project and SFTP editors.
// Redefining the active theme repaints them without replacing any models.
function applyTheme(theme: Theme) {
  const style = getComputedStyle(document.documentElement)
  const token = (key: string) => themeColor(style, key)
  editor.defineTheme('termigo', {
    base: theme === 'light' ? 'vs' : 'vs-dark',
    inherit: true,
    rules: [
      { token: 'keyword', foreground: token('accent-hover') },
      { token: 'tag', foreground: token('accent-hover') },
      { token: 'type', foreground: token('code-type') },
      { token: 'attribute.name', foreground: token('code-type') },
      { token: 'key', foreground: token('code-type') },
      { token: 'string', foreground: token('code-string') },
      { token: 'number', foreground: token('code-number') },
      { token: 'comment', foreground: token('muted') },
    ],
    colors: {
      'editor.background': token('input'),
      'editor.foreground': token('ink'),
      'editorCursor.foreground': token('accent'),
      'editorLineNumber.foreground': token('muted'),
      'editorLineNumber.activeForeground': token('accent'),
      'editor.lineHighlightBackground': token('hover'),
      'editor.selectionBackground': token('accent') + '45',
      'editor.inactiveSelectionBackground': token('highlight'),
      'editorWidget.background': token('panel'),
      'editorWidget.border': token('input-border'),
      'editorSuggestWidget.background': token('panel'),
      'editorSuggestWidget.border': token('input-border'),
      'editorSuggestWidget.foreground': token('ink'),
      'editorSuggestWidget.selectedBackground': token('highlight'),
      'editorSuggestWidget.selectedForeground': token('ink'),
      'editorSuggestWidget.highlightForeground': token('accent'),
      'editorSuggestWidget.focusHighlightForeground': token('accent-hover'),
      'input.background': token('input'),
      focusBorder: token('accent'),
      'editor.findMatchBackground': token('accent') + '60',
      'editor.findMatchHighlightBackground': token('accent-soft'),
    },
  })
}

const stopTheme = watch(activeTheme, applyTheme, { immediate: true })
if (import.meta.hot) import.meta.hot.dispose(stopTheme)

export function createEditor(
  host: HTMLElement,
  scroll: HTMLElement,
  change: (text: string) => void,
  breakpoints: (lines: number[]) => void = () => {},
) {
  const view = editor.create(host, {
    model: null,
    theme: 'termigo',
    ariaLabel: t('远程文件内容'),
    automaticLayout: true,
    fontFamily: getComputedStyle(host).getPropertyValue('--mono').trim(),
    fontSize: 14,
    lineHeight: 22,
    glyphMargin: false,
    lineNumbersMinChars: 2,
    lineDecorationsWidth: 18,
    padding: { top: 10, bottom: 2 },
    minimap: { enabled: false },
    stickyScroll: { enabled: false },
    scrollBeyondLastLine: false,
    overviewRulerLanes: 0,
    scrollbar: {
      vertical: 'hidden',
      horizontal: 'hidden',
      horizontalScrollbarSize: 0,
      verticalScrollbarSize: 0,
      useShadows: false,
    },
    contextmenu: false,
    links: false,
    dragAndDrop: false,
    dropIntoEditor: { enabled: false },
    find: { addExtraSpaceOnTop: false },
    renderLineHighlight: 'all',
    renderWhitespace: 'selection',
    matchBrackets: 'always',
    wordBasedSuggestions: 'off',
    quickSuggestions: { other: true, comments: false, strings: false },
    quickSuggestionsDelay: 100,
    suggestOnTriggerCharacters: true,
    acceptSuggestionOnEnter: 'smart',
    suggestFontSize: 13,
    suggestLineHeight: 22,
    suggest: { insertMode: 'replace', showStatusBar: false, selectionMode: 'always' },
  })
  view.onDidDispose(bindScrollbars(view, scroll))
  // Anonymous models keep identical remote paths on different hosts isolated.
  const language = bindLanguage(view)
  const document = bindDocument(
    view,
    (text, name) => editor.createModel(text, languageFor(name, text, definitions)),
    change,
  )
  return { ...document, language, debug: bindDebug(view, breakpoints) }
}
