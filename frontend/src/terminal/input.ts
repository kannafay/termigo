import type { Clipboard } from '@wailsio/runtime'
import type { Terminal } from '@xterm/xterm'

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
    if (!selection) return
    queue = queue.then(() => clipboard.SetText(selection)).catch(() => warn('无法复制到剪贴板'))
  }

  function selectAll() {
    const buffer = terminal.buffer.active
    const cols = terminal.cols
    let first = 0
    while (first < buffer.length && !buffer.getLine(first)?.translateToString(true, 0, cols).trim()) first++
    // xterm.selectAll includes the unused screen. Count terminal cells so a
    // trailing wide glyph or combining sequence is selected in full.
    for (let row = buffer.length - 1; row >= first; row--) {
      const line = buffer.getLine(row)
      if (!line?.translateToString(true, 0, cols).trim()) continue
      for (let col = Math.min(line.length, cols) - 1; col >= 0; col--) {
        const cell = line.getCell(col)
        if (cell?.getChars().trim()) {
          terminal.select(0, first, (row - first) * cols + Math.min(cols, col + cell.getWidth()))
          return
        }
      }
    }
    terminal.clearSelection()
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
      if (!shift && !terminal.hasSelection()) return true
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
