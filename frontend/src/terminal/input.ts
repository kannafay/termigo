import type { Message } from '../i18n.ts'
import type { Clipboard } from '@wailsio/runtime'
import type { IBufferRange, Terminal } from '@xterm/xterm'
import { matchShortcut } from '../shortcuts.ts'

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
  warn: (message: Message) => void
  search: () => void
  snippets: () => void
  broadcast?: () => void
  split: (direction: 'splitRight' | 'splitDown') => void
}

export function bindTerminalInput(
  terminal: Terminal,
  { session, send, warn, search, snippets, broadcast, split, clipboard }: InputHandlers,
) {
  let queue = Promise.resolve()
  let pasting = false
  const area = terminal.textarea
  let pasteGeneration = 0
  let cancelRead: (() => void) | undefined

  // A blur invalidates queued pastes even if the same pane regains focus.
  // Release subsequent input without waiting for the desktop clipboard.
  function cancelPaste() {
    pasteGeneration++
    cancelRead?.()
  }
  area?.addEventListener('blur', cancelPaste)

  async function readClipboard() {
    const cancelled = new Promise<void>((resolve) => {
      cancelRead = resolve
    })
    try {
      return await Promise.race([clipboard.Text(), cancelled])
    } finally {
      cancelRead = undefined
    }
  }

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

  function paste(value?: string, execute = false) {
    const key = session()
    if (!key || !area) return
    const generation = pasteGeneration
    const current = () =>
      generation === pasteGeneration && session() === key && area.ownerDocument.activeElement === area
    queue = queue
      .then(async () => {
        if (!current()) return
        const text = value ?? (await readClipboard())
        if (!text || !current()) return
        pasting = true
        try {
          terminal.paste(text)
          if (execute) send(key, '\r')
        } finally {
          pasting = false
        }
      })
      .catch(() => {
        if (current()) warn('无法读取剪贴板')
      })
  }

  terminal.attachCustomKeyEventHandler((event) => {
    if (event.type !== 'keydown' || event.isComposing || event.metaKey) return true
    const { ctrlKey: ctrl, shiftKey: shift, code } = event
    // Let the WebView dispatch a contextmenu event on the focused textarea.
    if (!ctrl && !event.altKey && shift && code === 'F10') return false
    const action = matchShortcut(
      event,
      'copy',
      'paste',
      'selectOutput',
      'findOutput',
      'snippets',
      'broadcast',
      'splitRight',
      'splitDown',
    )
    if (!action) return true
    // Without a selection, Ctrl+C belongs to the foreground process.
    if (action === 'copy' && ctrl && !shift && !event.altKey && code === 'KeyC' && !terminal.getSelection().trim())
      return true
    event.preventDefault()
    if (event.repeat) return false
    if (action === 'copy') copy()
    else if (action === 'paste') paste()
    else if (action === 'selectOutput') selectAll()
    else if (action === 'findOutput') search()
    else if (action === 'snippets') snippets()
    else if (action === 'broadcast') broadcast?.()
    else split(action)
    return false
  })

  function dispose() {
    cancelPaste()
    area?.removeEventListener('blur', cancelPaste)
  }
  return { copy, paste, selectAll, cancelPaste, dispose }
}
