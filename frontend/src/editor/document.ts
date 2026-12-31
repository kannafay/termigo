import type { editor } from 'monaco-editor/editor'

type Buffer = {
  model: editor.ITextModel
  state: editor.ICodeEditorViewState | null
  text: string
}

// The remote API accepts LF and restores the original separators and BOM.
// Preserve any additional leading U+FEFF that is part of the file's text.
export function bindDocument(
  view: editor.IStandaloneCodeEditor,
  createModel: (value: string, name: string) => editor.ITextModel,
  change: (text: string) => void,
) {
  const buffers = new Map<number, Buffer>()
  const hasBOM = (model: editor.ITextModel) => model.getValueLength(undefined, true) > model.getValueLength()
  let current: Buffer | undefined
  const subscription = view.onDidChangeModelContent((event) => {
    if (event.isFlush || !current) return
    current.text = view.getValue({ lineEnding: '\n', preserveBOM: true })
    change(current.text)
  })
  return {
    focus: () => view.focus(),
    setReadOnly: (readOnly: boolean) => view.updateOptions({ readOnly }),
    reveal({ line, column, value }: { line: number; column: number; value: string }) {
      if (!current || line > current.model.getLineCount()) return false
      const startColumn = column - (line === 1 && hasBOM(current.model) ? 1 : 0)
      const range = {
        startLineNumber: line,
        startColumn,
        endLineNumber: line,
        endColumn: startColumn + value.length,
      }
      if (startColumn < 1 || current.model.getValueInRange(range) !== value) return false
      view.setSelection(range)
      view.revealRangeInCenter(range)
      return true
    },
    // Keep project-wide edits in the same undo stack as typing, even in a background tab.
    replace(id: number, text: string) {
      const buffer = buffers.get(id)
      if (!buffer || buffer.text === text) return
      const { model } = buffer
      const body = hasBOM(model) ? text.replace(/^\uFEFF/, '') : text
      model.pushStackElement()
      model.pushEditOperations(null, [{ range: model.getFullModelRange(), text: body }], () => null)
      model.pushStackElement()
      buffer.text = text
    },
    select(id: number | null, name: string, text: string, preserveView = false) {
      let next = id === null ? undefined : buffers.get(id)
      if (id !== null && !next) {
        next = { model: createModel(text, name), text, state: null }
        buffers.set(id, next)
      }
      if (next !== current) {
        if (current) current.state = view.saveViewState()
        current = undefined
        view.setModel(next?.model ?? null)
        current = next
        if (current?.state) view.restoreViewState(current.state)
      }
      // Echoes from v-model and successful saves must not clear the undo stack.
      if (!current || current.text === text) return
      const state = preserveView ? view.saveViewState() : null
      current.text = text
      view.setValue(text)
      if (preserveView) {
        if (state) view.restoreViewState(state)
      } else {
        view.setPosition({ lineNumber: 1, column: 1 })
        view.setScrollPosition({ scrollTop: 0, scrollLeft: 0 })
      }
    },
    keep(ids: readonly number[]) {
      const open = new Set(ids)
      for (const [id, buffer] of buffers) {
        if (open.has(id)) continue
        buffer.model.dispose()
        buffers.delete(id)
      }
    },
    dispose() {
      subscription.dispose()
      view.dispose()
      for (const buffer of buffers.values()) buffer.model.dispose()
      buffers.clear()
    },
  }
}
