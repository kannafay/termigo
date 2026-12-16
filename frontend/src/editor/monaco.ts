// Load the locale before Monaco registers command labels. Only import features
// used by the single-file editor; language tokenizers are loaded on demand.
import 'monaco-editor/nls/lang/zh-cn'
import { editor, languages } from 'monaco-editor/editor'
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
import EditorWorker from 'monaco-editor/editor/editor.worker?worker'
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

function languageFor(name: string) {
  const file = name.toLowerCase()
  if (file.endsWith('.vue')) return 'html'
  if (['.bashrc', '.zshrc', '.profile'].includes(file)) return 'shell'
  return (
    languages
      .getLanguages()
      .find(
        ({ extensions, filenames }) =>
          extensions?.some((ext) => file.endsWith(ext)) || filenames?.some((n) => n.toLowerCase() === file),
      )?.id ?? 'plaintext'
  )
}

export function createEditor(
  host: HTMLElement,
  scroll: HTMLElement,
  name: string,
  value: string,
  readOnly: boolean,
  change: (text: string) => void,
) {
  const style = getComputedStyle(host)
  const token = (key: string) => style.getPropertyValue('--' + key).trim()
  editor.defineTheme('termigo', {
    base: 'vs-dark',
    inherit: true,
    rules: [],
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
      'input.background': token('input'),
      focusBorder: token('accent'),
      'editor.findMatchBackground': token('accent') + '60',
      'editor.findMatchHighlightBackground': token('accent-soft'),
    },
  })
  // The editor owns this anonymous model. Closing the file releases its text
  // and undo history, even when the same path exists on another server.
  const view = editor.create(host, {
    value,
    readOnly,
    language: languageFor(name),
    theme: 'termigo',
    ariaLabel: '远程文件内容',
    automaticLayout: true,
    fontFamily: token('mono'),
    fontSize: 14,
    lineHeight: 22,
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
  })
  view.onDidDispose(bindScrollbars(view, scroll))
  return bindDocument(view, value, change)
}
