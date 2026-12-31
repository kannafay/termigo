import { t } from '../i18n.ts'
import { message } from '../errors.ts'
// Only import features used by the editors; locale is loaded on demand by
// CodeEditor before this module is evaluated. Language tokenizers are loaded on demand.
import { editor, languages, Range } from 'monaco-editor/editor'
import 'monaco-editor/editor/browser/coreCommands'
import 'monaco-editor/features/codicon/register'
import 'monaco-editor/features/clipboard/register'
import 'monaco-editor/features/bracketMatching/register'
import 'monaco-editor/features/colorPicker/register'
import 'monaco-editor/features/comment/register'
import 'monaco-editor/features/contextmenu/register'
import 'monaco-editor/features/cursorUndo/register'
import 'monaco-editor/features/find/register'
import 'monaco-editor/features/folding/register'
import 'monaco-editor/features/format/register'
import 'monaco-editor/features/gotoError/register'
import 'monaco-editor/features/gotoLine/register'
import 'monaco-editor/features/hover/register'
import 'monaco-editor/features/indentation/register'
import 'monaco-editor/features/linesOperations/register'
import 'monaco-editor/features/linkedEditing/register'
import 'monaco-editor/features/multicursor/register'
import 'monaco-editor/features/parameterHints/register'
import 'monaco-editor/features/quickCommand/register'
import 'monaco-editor/features/rename/register'
import 'monaco-editor/features/smartSelect/register'
import 'monaco-editor/features/toggleTabFocusMode/register'
import 'monaco-editor/features/wordHighlighter/register'
import 'monaco-editor/features/wordOperations/register'
import 'monaco-editor/features/tokenization/register'
// The standalone suggest entry only registers inline completions. Register
// the popup controller explicitly before the first editor is created.
import 'monaco-editor/editor/contrib/suggest/browser/suggestController'
import 'monaco-editor/features/snippet/register'
// Register official built-in language services (each lazily starts its worker
// only when a document of that language is opened).
import { jsonDefaults } from 'monaco-editor/languages/features/json/register'
import 'monaco-editor/languages/features/css/register'
import 'monaco-editor/languages/features/html/register'
import {
  javascriptDefaults,
  JsxEmit,
  ModuleKind,
  ModuleResolutionKind,
  ScriptTarget,
  typescriptDefaults,
} from 'monaco-editor/languages/features/typescript/register'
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
import JsonWorker from 'monaco-editor/languages/features/json/json.worker?worker'
import CssWorker from 'monaco-editor/languages/features/css/css.worker?worker'
import HtmlWorker from 'monaco-editor/languages/features/html/html.worker?worker'
import TsWorker from 'monaco-editor/languages/features/typescript/ts.worker?worker'
import { findAutoCloseTag } from './autoCloseTag'
import { createCompletions, completionTarget, languageSnippets } from './completion'
import { cssEmmetCompletions, htmlEmmetCompletions } from './emmet'
import { languageFor } from './language'
import { watch } from 'vue'
import { accentColor, activeTheme, themeColor, type Theme } from '../appearance'
import { bindDocument } from './document'
import { bindScrollbars } from './scroll'

self.MonacoEnvironment = {
  getWorker(_moduleId: string, label: string) {
    if (label === 'json') return new JsonWorker()
    if (label === 'css' || label === 'scss' || label === 'less') return new CssWorker()
    if (label === 'html' || label === 'handlebars' || label === 'razor') return new HtmlWorker()
    if (label === 'typescript' || label === 'javascript') return new TsWorker()
    return new EditorWorker()
  },
}

jsonDefaults.setDiagnosticsOptions({
  validate: true,
  allowComments: true,
  comments: 'ignore',
  trailingCommas: 'warning',
  schemas: [],
  enableSchemaRequest: false,
})

javascriptDefaults.setCompilerOptions({
  target: ScriptTarget.ESNext,
  module: ModuleKind.ESNext,
  moduleResolution: ModuleResolutionKind.NodeJs,
  allowJs: true,
  allowNonTsExtensions: true,
  jsx: JsxEmit.Preserve,
})
javascriptDefaults.setDiagnosticsOptions({
  noSemanticValidation: true,
  noSyntaxValidation: false,
})

typescriptDefaults.setCompilerOptions({
  target: ScriptTarget.ESNext,
  module: ModuleKind.ESNext,
  moduleResolution: ModuleResolutionKind.NodeJs,
  allowNonTsExtensions: true,
  jsx: JsxEmit.Preserve,
})
// Remote files open standalone without local node_modules; keep syntax checks
// while avoiding noisy unresolved-import errors.
typescriptDefaults.setDiagnosticsOptions({
  noSemanticValidation: true,
  noSyntaxValidation: false,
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

export type EditorFindState = {
  open: boolean
  replaceOpen: boolean
  query: string
  replace: string
  matchCase: boolean
  wholeWord: boolean
  regex: boolean
  preserveCase: boolean
  inSelection: boolean
  matchIndex: number
  matchCount: number
}

export type EditorFindActions = {
  setQuery: (query: string) => void
  setReplace: (replace: string) => void
  setReplaceOpen: (open: boolean) => void
  toggleMatchCase: () => void
  toggleWholeWord: () => void
  toggleRegex: () => void
  togglePreserveCase: () => void
  toggleInSelection: () => void
  next: () => void
  prev: () => void
  replaceOne: () => void
  replaceAll: () => void
  close: () => void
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
const styleLanguages = new Set(['css', 'scss', 'less'])
const scriptLanguages = new Set(['javascript', 'typescript'])

const monacoGlobal = globalThis as unknown as { __termigoMonacoCompletionProvider?: { dispose(): void } }
monacoGlobal.__termigoMonacoCompletionProvider?.dispose()

const completionProvider = languages.registerCompletionItemProvider('*', {
  triggerCharacters: ['.', '<', ':', '!', '>', '+', '*', '#', '@'],
  async provideCompletionItems(model, position, context, cancellation) {
    const { lineNumber, column } = position
    const tokens = (model as TokenizedModel).tokenization
    tokens?.tokenizeIfCheap(lineNumber)
    const parts = tokens?.getLineTokens(lineNumber)
    const index = parts?.findTokenIndexAtOffset(Math.max(0, column - 2)) ?? 0
    const tokenType = parts?.getStandardTokenType(index) ?? 0
    // Skip static/Emmet completion inside comments, strings, and regex literals
    // while letting Monaco's built-in HTML/CSS/JSON/TS services suggest values.
    if (tokenType !== 0) return

    const modelLang = model.getLanguageId()
    const tokenLang = parts?.getLanguageId(index) ?? modelLang
    const lineContent = model.getLineContent(lineNumber)

    // Built-in JSON service handles JSON completely.
    if (modelLang === 'json') return

    // HTML markup (including .html, .vue, .svelte, and HTML sections of .php):
    // Monaco's htmlWorker handles <tag, attributes, and attribute values;
    // official Emmet handles bare tags, prefix-matched snippets (html:5, link:css,
    // input:text, !), and dynamic Emmet trees (div.card>ul>li*3).
    if ((modelLang === 'html' || modelLang === 'php') && tokenLang === 'html') {
      const emmetResult = htmlEmmetCompletions(lineContent, column)
      if (!emmetResult) return
      const range = new Range(lineNumber, emmetResult.start, lineNumber, column)
      return {
        incomplete: true,
        suggestions: emmetResult.items.map((item) => ({
          label: { label: item.label, description: item.summary },
          filterText: item.label,
          detail: item.detail,
          documentation: { value: '```html\n' + item.preview + '\n```' },
          kind: languages.CompletionItemKind.Snippet,
          range,
          insertText: item.snippet,
          insertTextRules: languages.CompletionItemInsertTextRule.InsertAsSnippet,
          sortText: item.sortText,
        })),
      }
    }

    // Standalone JS/TS: Monaco's tsWorker handles API/type/member completion;
    // keep only concise snippet shortcuts to avoid duplicate keywords.
    if (scriptLanguages.has(modelLang) && scriptLanguages.has(tokenLang)) {
      if (context.triggerCharacter) return
      const target = completionTarget(modelLang, lineContent, column, model.getWordAtPosition(position))
      if (target.before.endsWith('.')) return
      const range = {
        insert: new Range(lineNumber, target.start, lineNumber, column),
        replace: new Range(lineNumber, target.start, lineNumber, target.end),
      }
      return {
        suggestions: languageSnippets(modelLang).map(({ label, kind, snippet, detail }) => ({
          label,
          detail: detail ? message(detail) : undefined,
          kind: languages.CompletionItemKind[kind],
          range,
          insertText: snippet ?? label,
          insertTextRules: snippet ? languages.CompletionItemInsertTextRule.InsertAsSnippet : undefined,
        })),
      }
    }

    // CSS / SCSS / Less (both standalone files and <style> inside HTML).
    if (styleLanguages.has(tokenLang)) {
      const target = completionTarget(tokenLang, lineContent, column, model.getWordAtPosition(position))
      const suggestions: languages.CompletionItem[] = []

      const cssEmmet = cssEmmetCompletions(lineContent, column, tokenLang)
      if (cssEmmet) {
        const abbrRange = new Range(lineNumber, cssEmmet.start, lineNumber, column)
        for (const item of cssEmmet.items) {
          suggestions.push({
            label: { label: item.label, description: item.summary },
            filterText: item.label,
            detail: item.detail,
            documentation: { value: '```css\n' + item.preview + '\n```' },
            kind: languages.CompletionItemKind.Snippet,
            range: abbrRange,
            insertText: item.snippet,
            insertTextRules: languages.CompletionItemInsertTextRule.InsertAsSnippet,
            sortText: item.sortText,
          })
        }
      }

      // Standalone CSS/SCSS/Less uses Monaco's cssWorker for properties/values.
      // Embedded <style> inside HTML falls back to our rich CSS dictionary.
      if (!styleLanguages.has(modelLang)) {
        const options = await complete(tokenLang, {
          ...target,
          text: nearbyText(model, position),
          trigger: context.triggerCharacter,
        })
        if (cancellation.isCancellationRequested || model.isDisposed()) return
        const range = {
          insert: new Range(lineNumber, target.start, lineNumber, column),
          replace: new Range(lineNumber, target.start, lineNumber, target.end),
        }
        for (const { label, kind, snippet, detail } of options) {
          suggestions.push({
            label,
            detail: detail ? message(detail) : undefined,
            kind: languages.CompletionItemKind[kind],
            range,
            insertText: snippet ?? label,
            insertTextRules: snippet ? languages.CompletionItemInsertTextRule.InsertAsSnippet : undefined,
          })
        }
      }
      return suggestions.length ? { incomplete: Boolean(cssEmmet), suggestions } : undefined
    }

    // Ignore Emmet-only trigger characters on non-HTML/CSS languages.
    if (context.triggerCharacter && !['.', '<', ':'].includes(context.triggerCharacter)) return

    const target = completionTarget(
      tokenLang,
      lineContent,
      column,
      model.getWordAtPosition(position),
    )
    const options = await complete(tokenLang, {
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
      suggestions: options.map(({ label, kind, snippet, detail }) => ({
        label,
        detail: detail ? message(detail) : undefined,
        kind: languages.CompletionItemKind[kind],
        range,
        insertText: snippet ?? label,
        insertTextRules: snippet ? languages.CompletionItemInsertTextRule.InsertAsSnippet : undefined,
      })),
    }
  },
})
monacoGlobal.__termigoMonacoCompletionProvider = completionProvider

// Monaco shares one theme service across all project and SFTP editors.
// Redefining the active theme repaints them without replacing any models.
function applyTheme(theme: Theme) {
  const style = getComputedStyle(document.documentElement)
  const token = (key: string) => themeColor(style, key)
  const light = theme === 'light'
  // Official VS Code 2026 default themes (2026-light.json / 2026-dark.json + Modern inheritance).
  editor.defineTheme('termigo', {
    base: light ? 'vs' : 'vs-dark',
    inherit: true,
    rules: [
      { token: '', foreground: light ? '202020' : 'bbbebf' },
      { token: 'invalid', foreground: light ? '82071e' : 'ffa198', fontStyle: 'italic' },
      { token: 'comment', foreground: light ? '6e7781' : '8b949e' },
      { token: 'keyword', foreground: light ? 'cf222e' : 'ff7b72' },
      { token: 'keyword.flow', foreground: light ? 'af00db' : 'c586c0' },
      { token: 'keyword.json', foreground: light ? '0550ae' : '79c0ff' },
      { token: 'tag', foreground: light ? '116329' : '7ee787' },
      { token: 'tag.css', foreground: light ? '800000' : 'd7ba7d' },
      { token: 'tag.scss', foreground: light ? '800000' : 'd7ba7d' },
      { token: 'tag.less', foreground: light ? '800000' : 'd7ba7d' },
      { token: 'metatag', foreground: light ? '6e7781' : '808080' },
      { token: 'metatag.html', foreground: light ? '6e7781' : '808080' },
      { token: 'metatag.xml', foreground: light ? '6e7781' : '808080' },
      { token: 'metatag.content.html', foreground: light ? '6e7781' : '808080' },
      { token: 'type', foreground: light ? '267f99' : '4ec9b0' },
      { token: 'type.identifier', foreground: light ? '267f99' : '4ec9b0' },
      { token: 'attribute.name', foreground: light ? 'e50000' : '9cdcfe' },
      { token: 'attribute.value', foreground: light ? '0451a5' : 'ce9178' },
      { token: 'attribute.value.html', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'attribute.value.xml', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'attribute.value.css', foreground: light ? '0451a5' : 'ce9178' },
      { token: 'attribute.value.scss', foreground: light ? '0451a5' : 'ce9178' },
      { token: 'attribute.value.less', foreground: light ? '0451a5' : 'ce9178' },
      { token: 'attribute.value.hex', foreground: light ? '0451a5' : 'ce9178' },
      { token: 'attribute.value.hex.css', foreground: light ? '0451a5' : 'ce9178' },
      { token: 'attribute.value.number', foreground: light ? '098658' : 'b5cea8' },
      { token: 'attribute.value.number.css', foreground: light ? '098658' : 'b5cea8' },
      { token: 'attribute.value.unit', foreground: light ? '098658' : 'b5cea8' },
      { token: 'attribute.value.unit.css', foreground: light ? '098658' : 'b5cea8' },
      { token: 'key', foreground: light ? '0550ae' : '79c0ff' },
      { token: 'variable', foreground: light ? '953800' : 'ffa657' },
      { token: 'variable.predefined', foreground: light ? '0550ae' : '79c0ff' },
      { token: 'variable.parameter', foreground: light ? '1f2328' : 'c9d1d9' },
      { token: 'string', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'string.html', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'string.sql', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'string.yaml', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'string.key.json', foreground: light ? '116329' : '7ee787' },
      { token: 'string.value.json', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'regexp', foreground: light ? '0a3069' : 'a5d6ff' },
      { token: 'number', foreground: light ? '098658' : 'b5cea8' },
      { token: 'number.hex', foreground: light ? '098658' : 'b5cea8' },
      { token: 'constant', foreground: light ? '0550ae' : '79c0ff' },
      { token: 'operator', foreground: light ? '202020' : 'bbbebf' },
      { token: 'delimiter', foreground: light ? '202020' : 'bbbebf' },
      { token: 'delimiter.html', foreground: light ? '57606a' : '808080' },
      { token: 'delimiter.xml', foreground: light ? '57606a' : '808080' },
    ],
    colors: {
      'editor.background': token('input'),
      'editor.foreground': light ? '#202020' : '#bbbebf',
      'editorCursor.foreground': token('accent'),
      'editorLineNumber.foreground': light ? '#606060' : '#858889',
      'editorLineNumber.activeForeground': light ? '#202020' : '#bbbebf',
      'editor.lineHighlightBackground': light ? '#eaeaea40' : '#242526',
      'editor.selectionBackground': light ? '#0069cc40' : '#276782dd',
      'editor.inactiveSelectionBackground': light ? '#0069cc1a' : '#27678260',
      'editor.wordHighlightBackground': light ? '#0069cc26' : '#27678250',
      'editor.wordHighlightStrongBackground': light ? '#0069cc26' : '#27678280',
      'editorIndentGuide.background1': light ? '#e5e7eb' : '#8384854d',
      'editorIndentGuide.activeBackground1': light ? '#c4c7cc' : '#838485',
      'editorBracketHighlight.foreground1': light ? '#0431fa' : '#ffd700',
      'editorBracketHighlight.foreground2': light ? '#319331' : '#da70d6',
      'editorBracketHighlight.foreground3': light ? '#7b3814' : '#179fff',
      'editorBracketPairGuide.background1': light ? '#e5e7eb80' : '#83848540',
      'editorBracketPairGuide.activeBackground1': light ? '#0431fa66' : '#ffd70066',
      'editorBracketPairGuide.activeBackground2': light ? '#31933166' : '#da70d666',
      'editorBracketPairGuide.activeBackground3': light ? '#7b381466' : '#179fff66',
      'editor.snippetTabstopHighlightBackground': token('accent') + '1c',
      'editor.snippetFinalTabstopHighlightBorder': '#00000000',
      'editorWidget.background': token('panel'),
      'editorWidget.foreground': token('ink'),
      'editorWidget.border': token('border'),
      'widget.border': token('border'),
      'sash.hoverBorder': token('accent'),
      'scrollbar.shadow': '#00000000',
      'scrollbarSlider.background': token('muted') + '4d',
      'scrollbarSlider.hoverBackground': token('muted') + 'cc',
      'scrollbarSlider.activeBackground': token('accent'),
      'textCodeBlock.background': token('group-surface'),
      'editorHoverWidget.background': token('panel'),
      'editorHoverWidget.border': token('border'),
      'editorHoverWidget.foreground': token('ink'),
      'editorSuggestWidget.background': token('panel'),
      'editorSuggestWidget.border': token('border'),
      'editorSuggestWidget.foreground': token('ink'),
      'editorSuggestWidget.selectedBackground': token('accent-soft'),
      'editorSuggestWidget.selectedForeground': token('ink'),
      'editorSuggestWidget.selectedIconForeground': token('accent'),
      'editorSuggestWidget.highlightForeground': token('accent'),
      'editorSuggestWidget.focusHighlightForeground': token('accent-hover'),
      'editorSuggestWidgetStatus.foreground': token('muted'),
      'editorError.foreground': token('error'),
      'editorWarning.foreground': token('broadcast'),
      'editorInfo.foreground': token('accent'),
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
if (import.meta.hot) {
  import.meta.hot.dispose(() => {
    stopTheme()
    completionProvider.dispose()
    delete monacoGlobal.__termigoMonacoCompletionProvider
  })
}

export function createEditor(
  host: HTMLElement,
  scroll: HTMLElement,
  change: (text: string) => void,
  callbacks?: {
    flush?: boolean
    onCursor?: (cursor: EditorCursor) => void
    onLanguage?: (langId: string) => void
    onFindState?: (state: EditorFindState) => void
    onFindFocus?: (target: 'find' | 'replace') => void
  },
) {
  const confined = !!callbacks?.flush
  const view = editor.create(host, {
    model: null,
    theme: 'termigo',
    ariaLabel: t('远程文件内容'),
    automaticLayout: false,
    allowOverflow: !confined,
    fontFamily: getComputedStyle(host).getPropertyValue('--mono').trim(),
    fontSize: 14,
    lineHeight: 20,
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
    find: { addExtraSpaceOnTop: false },
    renderLineHighlight: 'all',
    renderWhitespace: 'selection',
    matchBrackets: 'always',
    bracketPairColorization: { enabled: true },
    guides: { bracketPairs: 'active', bracketPairsHorizontal: false, indentation: true },
    unicodeHighlight: {
      ambiguousCharacters: false,
      invisibleCharacters: true,
    },
    occurrencesHighlight: 'singleFile',
    wordBasedSuggestions: 'off',
    autoClosingBrackets: 'always',
    autoClosingQuotes: 'always',
    snippetSuggestions: 'inline',
    quickSuggestions: { other: true, comments: false, strings: true },
    quickSuggestionsDelay: 60,
    suggestOnTriggerCharacters: true,
    acceptSuggestionOnEnter: 'on',
    tabCompletion: 'on',
    hover: { enabled: 'on', delay: 300 },
    parameterHints: { enabled: true },
    colorDecorators: true,
    linkedEditing: true,
    suggestFontSize: 13,
    suggestLineHeight: 24,
    suggest: {
      insertMode: 'replace',
      showInlineDetails: true,
      showStatusBar: false,
      showWords: false,
      localityBonus: true,
      preview: true,
      selectionMode: 'always',
      snippetsPreventQuickSuggestions: false,
    },
  })
  view.onDidDispose(bindScrollbars(view, scroll))

  // Keep the suggest widget and its details overlay compact and strictly inside
  // the editor viewport (so they never cover the editor toolbar or title bar).
  type DimLike = { width: number; height: number; constructor: new (w: number, h: number) => DimLike }
  type SuggestWidgetInternal = {
    _state?: number
    _list?: { contentHeight: number }
    _contentWidget?: { setPreference(pref: number): void }
    _layout?: (size: unknown) => void
    _resize?: (width: number, height: number) => void
    element?: { size: DimLike; maxSize: DimLike }
    getLayoutInfo?: () => {
      itemHeight: number
      statusBarHeight: number
      borderHeight: number
      verticalPadding: number
      horizontalPadding: number
      defaultSize: DimLike
    }
    _details?: {
      _topLeft?: { left: number; top: number }
      _resizable?: { size: DimLike; layout(h: number, w: number): void }
      widget?: { _size?: DimLike; layout(w: number, h: number): void }
      _placeAtAnchor?: (anchor: HTMLElement, preferAlignAtTop: boolean) => void
      _applyTopLeft?: (pos: { left: number; top: number }) => void
    }
  }
  let widgetConfigured = false
  const suggestCtrl = view.getContribution('editor.contrib.suggestController') as {
    model?: { onDidTrigger?: (cb: () => void) => { dispose(): void } }
    widget?: { value?: SuggestWidgetInternal }
  } | null
  const suggestDetailsSub = suggestCtrl?.model?.onDidTrigger?.(() => {
    if (widgetConfigured) return
    const widget = suggestCtrl.widget?.value
    if (!widget?.getLayoutInfo) return
    widgetConfigured = true

    const origGetLayoutInfo = widget.getLayoutInfo.bind(widget)
    widget.getLayoutInfo = () => {
      const info = origGetLayoutInfo()
      const Dim = info.defaultSize.constructor
      return {
        ...info,
        verticalPadding: 8,
        horizontalPadding: 10,
        defaultSize: new Dim(316, info.statusBarHeight + 8 * info.itemHeight),
      }
    }

    if (confined && widget._layout && widget._resize && widget.element) {
      const origLayout = widget._layout.bind(widget)
      widget._layout = (size: unknown) => {
        origLayout(size)
        if (widget._state !== 3 && widget._state !== 4 && widget._state !== 5) return
        const pos = view.getPosition()
        const cursorBox = pos ? view.getScrolledVisiblePosition(pos) : null
        if (!cursorBox || !widget.element || !widget.getLayoutInfo || !widget._resize) return
        const editorLayout = view.getLayoutInfo()
        const info = widget.getLayoutInfo()
        const pad = 8
        const spaceBelow = Math.max(0, editorLayout.height - (cursorBox.top + cursorBox.height) - pad)
        const spaceAbove = Math.max(0, cursorBox.top - pad)
        const listHeight = widget._list?.contentHeight ?? widget.element.size.height
        const fullHeight = info.statusBarHeight + listHeight + info.borderHeight
        const maxDefaultHeight = info.defaultSize.height + info.borderHeight
        const wantedHeight = Math.min(fullHeight, maxDefaultHeight)
        const preferAbove = spaceBelow < wantedHeight && spaceAbove > spaceBelow
        const availHeight = Math.max(info.itemHeight + info.borderHeight, preferAbove ? spaceAbove : spaceBelow)
        const clampedHeight = Math.min(wantedHeight, availHeight)
        const availWidth = Math.max(220, editorLayout.width - pad * 2)
        const clampedWidth = Math.min(widget.element.size.width || info.defaultSize.width, availWidth)
        const Dim = info.defaultSize.constructor
        widget.element.maxSize = new Dim(availWidth, availHeight)
        widget._contentWidget?.setPreference(preferAbove ? 1 : 2)
        widget._resize(clampedWidth, clampedHeight)
      }
    }

    const details = widget._details
    if (details?.widget?._size) {
      const Dim = details.widget._size.constructor
      details.widget._size = new Dim(300, 0)
    }
    if (confined && details?._placeAtAnchor && details._resizable && details.widget && details._applyTopLeft) {
      const origPlace = details._placeAtAnchor.bind(details)
      details._placeAtAnchor = (anchor: HTMLElement, preferAlignAtTop: boolean) => {
        origPlace(anchor, preferAlignAtTop)
        const editorLayout = view.getLayoutInfo()
        const pad = 8
        const maxH = Math.max(72, editorLayout.height - pad * 2)
        const maxW = Math.max(200, editorLayout.width - pad * 2)
        const cur = details._resizable!.size
        const nextH = Math.min(cur.height, maxH)
        const nextW = Math.min(cur.width, maxW)
        if (nextH !== cur.height || nextW !== cur.width) {
          details._resizable!.layout(nextH, nextW)
          details.widget!.layout(details._resizable!.size.width, details._resizable!.size.height)
        }
        const pos = details._topLeft
        if (pos) {
          const size = details._resizable!.size
          const top = Math.max(pad, Math.min(pos.top, editorLayout.height - size.height - pad))
          const left = Math.max(pad, Math.min(pos.left, editorLayout.width - size.width - pad))
          if (top !== pos.top || left !== pos.left) {
            details._applyTopLeft!({ left, top })
          }
        }
      }
    }
  })

  let autoClosingTag = false
  const autoCloseSub = view.onDidChangeModelContent((event) => {
    if (autoClosingTag || event.isUndoing || event.isRedoing || event.isFlush || event.changes.length !== 1) return
    const changeItem = event.changes[0]
    if (!changeItem || changeItem.text !== '>') return
    const model = view.getModel()
    if (!model) return
    const langId = model.getLanguageId()
    if (langId !== 'html' && langId !== 'xml') return

    const lineNumber = changeItem.range.startLineNumber
    const column = changeItem.range.startColumn + 1
    if (langId === 'html') {
      const tokens = (model as TokenizedModel).tokenization
      tokens?.tokenizeIfCheap(lineNumber)
      const parts = tokens?.getLineTokens(lineNumber)
      const tokenIdx = parts?.findTokenIndexAtOffset(Math.max(0, column - 2)) ?? 0
      const tokenLang = parts?.getLanguageId(tokenIdx) ?? langId
      if (tokenLang !== 'html') return
    }

    const pos = { lineNumber, column }
    const offset = model.getOffsetAt(pos)
    const before = model.getValueInRange(Range.fromPositions(model.getPositionAt(Math.max(0, offset - 512)), pos))
    const lineRest = model.getLineContent(lineNumber).slice(column - 1)
    const tagName = findAutoCloseTag(before, lineRest, langId === 'xml')
    if (!tagName) return

    autoClosingTag = true
    try {
      const insertPos = new Range(lineNumber, column, lineNumber, column)
      view.executeEdits('auto-close-tag', [{ range: insertPos, text: `</${tagName}>`, forceMoveMarkers: false }])
      view.setPosition(pos)
    } finally {
      autoClosingTag = false
    }
  })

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
  // Drive Monaco's native FindModel via our Termigo-styled EditorSearch widget
  // instead of mounting Monaco's raw DOM FindWidget (and its clipped tooltips).
  type FindStateInternal = {
    searchString: string
    replaceString: string
    isRevealed: boolean
    isReplaceRevealed: boolean
    matchCase: boolean
    wholeWord: boolean
    isRegex: boolean
    preserveCase: boolean
    searchScope: unknown
    matchesPosition: number
    matchesCount: number
    change: (next: Record<string, unknown>, moveCursor: boolean, updateHistory?: boolean) => void
    onFindReplaceStateChange: (cb: () => void) => { dispose(): void }
  }
  type FindControllerInternal = {
    _createFindWidget?: () => void
    highlightFindOptions?: () => void
    _start?: (opts: { shouldFocus?: number } & Record<string, unknown>, newState?: Record<string, unknown>) => Promise<void>
    getState: () => FindStateInternal
    moveToNextMatch: () => boolean
    moveToPrevMatch: () => boolean
    replace: () => boolean
    replaceAll: () => boolean
    closeFindWidget: () => void
    toggleCaseSensitive: () => void
    toggleWholeWords: () => void
    toggleRegex: () => void
    togglePreserveCase: () => void
    toggleSearchScope: () => void
  }
  const findCtrl = view.getContribution('editor.contrib.findController') as FindControllerInternal | null
  const snapshotFind = (): EditorFindState => {
    const st = findCtrl?.getState()
    return {
      open: !!st?.isRevealed,
      replaceOpen: !!st?.isReplaceRevealed,
      query: st?.searchString ?? '',
      replace: st?.replaceString ?? '',
      matchCase: !!st?.matchCase,
      wholeWord: !!st?.wholeWord,
      regex: !!st?.isRegex,
      preserveCase: !!st?.preserveCase,
      inSelection: !!st?.searchScope,
      matchIndex: st?.matchesPosition ?? 0,
      matchCount: st?.matchesCount ?? 0,
    }
  }
  const emitFind = () => callbacks?.onFindState?.(snapshotFind())
  let findStateSub: { dispose(): void } | undefined
  if (findCtrl) {
    findCtrl._createFindWidget = () => {}
    findCtrl.highlightFindOptions = () => {}
    if (typeof findCtrl._start === 'function') {
      const origStart = findCtrl._start.bind(findCtrl)
      findCtrl._start = async (opts, newState) => {
        await origStart(opts, newState)
        emitFind()
        if (opts?.shouldFocus === 2) callbacks?.onFindFocus?.('replace')
        else if (opts?.shouldFocus === 1) callbacks?.onFindFocus?.('find')
      }
    }
    findStateSub = findCtrl.getState().onFindReplaceStateChange(emitFind)
    emitFind()
  }
  const findActions: EditorFindActions = {
    setQuery: (query) => findCtrl?.getState().change({ searchString: query }, true),
    setReplace: (replace) => findCtrl?.getState().change({ replaceString: replace }, false),
    setReplaceOpen: (open) => findCtrl?.getState().change({ isReplaceRevealed: open }, false),
    toggleMatchCase: () => findCtrl?.toggleCaseSensitive(),
    toggleWholeWord: () => findCtrl?.toggleWholeWords(),
    toggleRegex: () => findCtrl?.toggleRegex(),
    togglePreserveCase: () => findCtrl?.togglePreserveCase(),
    toggleInSelection: () => findCtrl?.toggleSearchScope(),
    next: () => {
      findCtrl?.moveToNextMatch()
    },
    prev: () => {
      findCtrl?.moveToPrevMatch()
    },
    replaceOne: () => {
      findCtrl?.replace()
    },
    replaceAll: () => {
      findCtrl?.replaceAll()
    },
    close: () => {
      findCtrl?.closeFindWidget()
      emitFind()
    },
  }

  const cursorSub = view.onDidChangeCursorSelection(reportCursor)
  const modelSub = view.onDidChangeModel(() => {
    reportLanguage()
    reportCursor()
  })
  const langSub = view.onDidChangeModelLanguage(reportLanguage)
  view.onDidDispose(() => {
    findStateSub?.dispose()
    suggestDetailsSub?.dispose()
    autoCloseSub.dispose()
    cursorSub.dispose()
    modelSub.dispose()
    langSub.dispose()
  })

  // Anonymous models keep identical remote paths on different hosts isolated.
  const document = bindDocument(
    view,
    (text, name) => editor.createModel(text, languageFor(name, text, definitions)),
    change,
  )

  return {
    ...document,
    find: findActions,
    layout(dimension?: { width: number; height: number }) {
      view.layout(dimension)
    },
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
