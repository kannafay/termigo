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
      action = () => terminal.selectAll()
    } else if (ctrl && shift && code === 'KeyF') {
      action = search
    } else {
      return true
    }
    event.preventDefault()
    if (!event.repeat) action()
    return false
  })
  return { copy, paste }
}
