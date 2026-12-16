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
  let current: Buffer | undefined
  const subscription = view.onDidChangeModelContent((event) => {
    if (event.isFlush || !current) return
    current.text = view.getValue({ lineEnding: '\n', preserveBOM: true })
    change(current.text)
  })
  return {
    focus: () => view.focus(),
    setReadOnly: (readOnly: boolean) => view.updateOptions({ readOnly }),
    select(id: number | null, name: string, text: string) {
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
      current.text = text
      view.setValue(text)
      view.setPosition({ lineNumber: 1, column: 1 })
      view.setScrollPosition({ scrollTop: 0, scrollLeft: 0 })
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
