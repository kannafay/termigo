import type { editor } from 'monaco-editor/editor'

// The remote API accepts LF and restores the original separators and BOM.
// Preserve any additional leading U+FEFF that is part of the file's text.
export function bindDocument(
  view: editor.IStandaloneCodeEditor,
  text: string,
  change: (text: string) => void,
) {
  const subscription = view.onDidChangeModelContent((event) => {
    if (event.isFlush) return
    text = view.getValue({ lineEnding: '\n', preserveBOM: true })
    change(text)
  })
  return {
    focus: () => view.focus(),
    setReadOnly: (readOnly: boolean) => view.updateOptions({ readOnly }),
    setText(next: string) {
      // Echoes from v-model and successful saves must not clear the undo stack.
      if (next === text) return
      text = next
      view.setValue(next)
      view.setPosition({ lineNumber: 1, column: 1 })
      view.setScrollPosition({ scrollTop: 0, scrollLeft: 0 })
    },
    dispose() {
      subscription.dispose()
      view.dispose()
    },
  }
}
