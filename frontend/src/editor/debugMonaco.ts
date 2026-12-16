import { editor, Range } from 'monaco-editor/editor'

export type DebugMarks = { lines: number[]; rejected: number[]; current?: number }

export function bindDebug(view: editor.IStandaloneCodeEditor, change: (lines: number[]) => void) {
  let state: DebugMarks | undefined
  const points = view.createDecorationsCollection()
  const execution = view.createDecorationsCollection()

  function toggle(line = view.getPosition()?.lineNumber) {
    if (!state || !line) return
    change(state.lines.includes(line) ? state.lines.filter((n) => n !== line) : [...state.lines, line])
  }

  view.onMouseDown(({ target, event }) => {
    if (
      !state ||
      !event.leftButton ||
      target.type !== editor.MouseTargetType.GUTTER_GLYPH_MARGIN ||
      !target.position
    )
      return
    event.preventDefault()
    toggle(target.position.lineNumber)
  })
  view.onDidChangeModel(() => {
    state = undefined
  })
  // Tracked decorations move with the source when lines are inserted or
  // deleted. Send the resulting line numbers back to the project once.
  view.onDidChangeModelContent((e) => {
    if (!state) return
    // Replacing the document on reload also clears Monaco's decorations.
    if (e.isFlush) return update(state)
    if (!state.lines.length) return
    const next = points.getRanges().map((r) => r.startLineNumber)
    if (next.length !== state.lines.length || next.some((line, i) => line !== state?.lines[i])) {
      state = { ...state, lines: next }
      change(next)
    }
  })
  function update(marks?: DebugMarks) {
    state = marks
    const model = view.getModel()
    view.updateOptions({ glyphMargin: !!marks })
    if (!model || !marks) {
      points.clear()
      execution.clear()
      return
    }
    points.set(
      marks.lines
        .filter((line) => line <= model.getLineCount())
        .map((line) => ({
          range: new Range(line, 1, line, model.getLineMaxColumn(line)),
          options: {
            glyphMarginClassName: marks.rejected.includes(line) ? 'point-rejected' : 'point-bound',
            stickiness: editor.TrackedRangeStickiness.NeverGrowsWhenTypingAtEdges,
          },
        })),
    )
    const line = marks.current
    execution.set(
      line && line <= model.getLineCount()
        ? [
            {
              range: new Range(line, 1, line, 1),
              options: {
                isWholeLine: true,
                className: 'debug-line',
                linesDecorationsClassName: 'debug-arrow',
              },
            },
          ]
        : [],
    )
  }
  return { update, toggle }
}
