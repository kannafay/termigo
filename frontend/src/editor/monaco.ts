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
import 'monaco-editor/features/contextmenu/register'
import 'monaco-editor/features/cursorUndo/register'
import 'monaco-editor/features/find/register'
import 'monaco-editor/features/folding/register'
import 'monaco-editor/features/gotoLine/register'
import 'monaco-editor/features/indentation/register'
import 'monaco-editor/features/linesOperations/register'
import 'monaco-editor/features/multicursor/register'
import 'monaco-editor/features/quickCommand/register'
import 'monaco-editor/features/smartSelect/register'
import 'monaco-editor/features/toggleTabFocusMode/register'
import 'monaco-editor/features/wordHighlighter/register'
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
import { accentColor, activeTheme, themeColor, type Theme } from '../appearance'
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

export type EditorCursor = { line: number; column: number; selected: number }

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
  const light = theme === 'light'
  editor.defineTheme('termigo', {
    base: light ? 'vs' : 'vs-dark',
    inherit: true,
    rules: [
      { token: 'keyword', foreground: light ? '7c3aed' : 'c4a7ff' },
      { token: 'keyword.flow', foreground: light ? 'a21caf' : 'e879f9' },
      { token: 'tag', foreground: light ? '0369a1' : '7dd3fc' },
      { token: 'metatag', foreground: light ? '0369a1' : '7dd3fc' },
      { token: 'type', foreground: light ? '0f766e' : '5eead4' },
      { token: 'type.identifier', foreground: light ? '0f766e' : '5eead4' },
      { token: 'attribute.name', foreground: light ? '0369a1' : '93c5fd' },
      { token: 'key', foreground: light ? '0369a1' : '93c5fd' },
      { token: 'variable', foreground: light ? 'b45309' : 'fcd34d' },
      { token: 'variable.predefined', foreground: light ? 'b45309' : 'fbbf24' },
      { token: 'string', foreground: light ? '15803d' : '86efac' },
      { token: 'string.key.json', foreground: light ? '0369a1' : '93c5fd' },
      { token: 'string.value.json', foreground: light ? '15803d' : '86efac' },
      { token: 'regexp', foreground: light ? 'be123c' : 'fda4af' },
      { token: 'number', foreground: light ? 'c2410c' : 'fdba74' },
      { token: 'constant', foreground: light ? 'c2410c' : 'fdba74' },
      { token: 'operator', foreground: light ? '475569' : 'cbd5e1' },
      { token: 'delimiter', foreground: light ? '64748b' : '94a3b8' },
      { token: 'comment', foreground: token('muted'), fontStyle: 'italic' },
    ],
    colors: {
      'editor.background': token('input'),
      'editor.foreground': token('ink'),
      'editorCursor.foreground': token('accent'),
      'editorLineNumber.foreground': token('muted'),
      'editorLineNumber.activeForeground': token('accent'),
      'editor.lineHighlightBackground': token('hover'),
      'editor.selectionBackground': token('accent') + '38',
      'editor.inactiveSelectionBackground': token('highlight'),
      'editor.wordHighlightBackground': token('accent') + '22',
      'editor.wordHighlightStrongBackground': token('accent') + '34',
      'editorIndentGuide.background1': light ? '#18181b12' : '#ffffff12',
      'editorIndentGuide.activeBackground1': token('accent') + '66',
      'editorWidget.background': token('panel'),
      'editorWidget.foreground': token('ink'),
      'editorWidget.border': token('input-border'),
      'widget.border': token('border'),
      'editorHoverWidget.background': token('panel'),
      'editorHoverWidget.border': token('border'),
      'editorHoverWidget.foreground': token('ink'),
      'editorSuggestWidget.background': token('panel'),
      'editorSuggestWidget.border': token('input-border'),
      'editorSuggestWidget.foreground': token('ink'),
      'editorSuggestWidget.selectedBackground': token('highlight'),
      'editorSuggestWidget.selectedForeground': token('ink'),
      'editorSuggestWidget.highlightForeground': token('accent'),
      'editorSuggestWidget.focusHighlightForeground': token('accent-hover'),
      'menu.background': token('panel'),
      'menu.foreground': token('ink'),
      'menu.selectionBackground': token('highlight'),
      'menu.selectionForeground': token('ink'),
      'menu.separatorBackground': token('group-divider'),
      'menu.border': token('input-border'),
      'quickInput.background': token('panel'),
      'quickInput.foreground': token('ink'),
      'quickInputList.focusBackground': token('highlight'),
      'quickInputList.focusForeground': token('ink'),
      'minimap.background': token('input'),
      'input.background': token('input'),
      'input.foreground': token('ink'),
      'input.border': token('input-border'),
      'input.placeholderForeground': token('placeholder'),
      'inputOption.activeBackground': token('accent-soft'),
      'inputOption.activeBorder': token('accent'),
      'inputOption.activeForeground': token('accent'),
      'inputOption.hoverBackground': token('hover'),
      'toolbar.hoverBackground': token('hover'),
      'icon.foreground': token('label'),
      focusBorder: token('accent'),
      'editor.findMatchBackground': token('accent') + '60',
      'editor.findMatchHighlightBackground': token('accent-soft'),
    },
  })
}

const stopTheme = watch([activeTheme, accentColor], ([theme]) => applyTheme(theme), { immediate: true })
if (import.meta.hot) import.meta.hot.dispose(stopTheme)

export function createEditor(
  host: HTMLElement,
  scroll: HTMLElement,
  change: (text: string) => void,
  breakpoints: (lines: number[]) => void = () => {},
  callbacks?: {
    onCursor?: (cursor: EditorCursor) => void
    onLanguage?: (langId: string) => void
  },
) {
  const view = editor.create(host, {
    model: null,
    theme: 'termigo',
    ariaLabel: t('远程文件内容'),
    automaticLayout: true,
    fontFamily: getComputedStyle(host).getPropertyValue('--mono').trim(),
    fontSize: 13.5,
    lineHeight: 22,
    glyphMargin: false,
    lineNumbersMinChars: 3,
    lineDecorationsWidth: 16,
    padding: { top: 10, bottom: 16 },
    minimap: { enabled: false },
    stickyScroll: { enabled: false },
    scrollBeyondLastLine: false,
    smoothScrolling: true,
    overviewRulerLanes: 0,
    scrollbar: {
      vertical: 'hidden',
      horizontal: 'hidden',
      horizontalScrollbarSize: 0,
      verticalScrollbarSize: 0,
      useShadows: false,
    },
    contextmenu: true,
    links: false,
    dragAndDrop: false,
    dropIntoEditor: { enabled: false },
    find: { addExtraSpaceOnTop: true },
    renderLineHighlight: 'all',
    renderWhitespace: 'selection',
    matchBrackets: 'always',
    bracketPairColorization: { enabled: true },
    guides: { bracketPairs: 'active', indentation: true },
    occurrencesHighlight: 'singleFile',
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

  const reportCursor = () => {
    if (!callbacks?.onCursor) return
    const pos = view.getPosition() ?? { lineNumber: 1, column: 1 }
    const model = view.getModel()
    const selection = view.getSelection()
    const selected = model && selection && !selection.isEmpty() ? model.getValueInRange(selection).length : 0
    callbacks.onCursor({ line: pos.lineNumber, column: pos.column, selected })
  }
  const reportLanguage = () => {
    const model = view.getModel()
    if (model && callbacks?.onLanguage) callbacks.onLanguage(model.getLanguageId())
  }
  const cursorSub = view.onDidChangeCursorSelection(reportCursor)
  const modelSub = view.onDidChangeModel(() => {
    reportLanguage()
    reportCursor()
  })
  const langSub = view.onDidChangeModelLanguage(reportLanguage)
  view.onDidDispose(() => {
    cursorSub.dispose()
    modelSub.dispose()
    langSub.dispose()
  })

  // Anonymous models keep identical remote paths on different hosts isolated.
  const language = bindLanguage(view)
  const document = bindDocument(
    view,
    (text, name) => editor.createModel(text, languageFor(name, text, definitions)),
    change,
  )

  return {
    ...document,
    language,
    debug: bindDebug(view, breakpoints),
    setLanguage(langId: string) {
      const model = view.getModel()
      if (!model || !langId || model.getLanguageId() === langId) return
      editor.setModelLanguage(model, langId)
    },
    getLanguage() {
      return view.getModel()?.getLanguageId() ?? 'plaintext'
    },
    setWordWrap(enabled: boolean) {
      view.updateOptions({ wordWrap: enabled ? 'on' : 'off' })
    },
    setMinimap(enabled: boolean) {
      view.updateOptions({ minimap: { enabled } })
    },
    openFind() {
      view.focus()
      const action = view.getAction('actions.find')
      if (action) void action.run()
      else view.trigger('toolbar', 'actions.find', null)
    },
    openReplace() {
      view.focus()
      const action = view.getAction('editor.action.startFindReplaceAction')
      if (action) void action.run()
      else view.trigger('toolbar', 'editor.action.startFindReplaceAction', null)
    },
  }
}
