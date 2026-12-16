import type { Clipboard } from '@wailsio/runtime'
import type { IBufferRange, Terminal } from '@xterm/xterm'

// xterm's buffer includes the unused cells below the prompt. Retain indentation
// and internal blank lines, but never select a range made of padding alone.
export function selectText(terminal: Terminal, range?: IBufferRange) {
  const buffer = terminal.buffer.active
  const cols = terminal.cols
  const start = range?.start ?? { x: 0, y: 0 }
  const end = range?.end ?? { x: cols, y: buffer.length - 1 }
  let first = start.y
  let last = end.y
  const left = (row: number) => (row === start.y ? start.x : 0)
  const right = (row: number) => (row === end.y ? end.x : cols)
  const blank = (row: number) => !buffer.getLine(row)?.translateToString(true, left(row), right(row)).trim()
  while (first <= last && blank(first)) first++
  while (last > first && blank(last)) last--
  const line = first <= last && buffer.getLine(last)
  if (line) {
    // Count cells rather than JS characters for wide and combining glyphs.
    for (let col = Math.min(line.length, right(last)) - 1; col >= left(last); col--) {
      const cell = line.getCell(col)
      if (!cell?.getChars().trim()) continue
      const stop = Math.min(cols, col + cell.getWidth())
      if (!range || first !== start.y || last !== end.y || stop !== end.x) {
        terminal.select(left(first), first, (last - first) * cols + stop - left(first))
      }
      return
    }
  }
  terminal.clearSelection()
}

type InputHandlers = {
  clipboard: Pick<typeof Clipboard, 'Text' | 'SetText'>
  session: () => string
  send: (key: string, text: string) => void
  warn: (message: string) => void
  search: () => void
}

export function bindTerminalInput(
  terminal: Terminal,
  { session, send, warn, search, clipboard }: InputHandlers,
) {
  let queue = Promise.resolve()
  let pasting = false

  // xterm emits the formatted paste synchronously. Later keystrokes (especially
  // Enter) must wait for the clipboard read before joining the session write queue.
  terminal.onData((text) => {
    const key = session()
    if (!key) return
    if (pasting) send(key, text)
    else void queue.then(() => send(key, text))
  })

  function copy() {
    const selection = terminal.getSelection()
    if (!selection.trim()) return
    queue = queue.then(() => clipboard.SetText(selection)).catch(() => warn('无法复制到剪贴板'))
  }

  function selectAll() {
    selectText(terminal)
  }

  function paste(value?: string) {
    const key = session()
    if (!key) return
    queue = queue
      .then(async () => {
        const text = value ?? (await clipboard.Text())
        const area = terminal.textarea
        if (!text || session() !== key || !area || area.ownerDocument.activeElement !== area) return
        pasting = true
        try {
          terminal.paste(text)
        } finally {
          pasting = false
        }
      })
      .catch(() => warn('无法读取剪贴板'))
  }

  terminal.attachCustomKeyEventHandler((event) => {
    if (event.type !== 'keydown' || event.isComposing || event.altKey || event.metaKey) return true
    const { ctrlKey: ctrl, shiftKey: shift, code } = event
    // Let the WebView dispatch a contextmenu event on the focused textarea.
    if (!ctrl && shift && code === 'F10') return false
    let action: () => void
    if (ctrl && code === 'KeyC') {
      // Without a selection, Ctrl+C belongs to the foreground process.
      if (!shift && !terminal.getSelection().trim()) return true
      action = copy
    } else if (ctrl && !shift && code === 'Insert') {
      action = copy
    } else if ((ctrl && code === 'KeyV') || (!ctrl && shift && code === 'Insert')) {
      action = paste
    } else if (ctrl && shift && code === 'KeyA') {
      action = selectAll
    } else if (ctrl && shift && code === 'KeyF') {
      action = search
    } else {
      return true
    }
    event.preventDefault()
    if (!event.repeat) action()
    return false
  })
  return { copy, paste, selectAll }
}
