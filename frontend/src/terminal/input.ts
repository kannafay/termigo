import { Clipboard } from '@wailsio/runtime'
import type { Terminal } from '@xterm/xterm'

type InputHandlers = {
  session: () => string
  send: (key: string, text: string) => void
  warn: (message: string) => void
}

export function bindTerminalInput(terminal: Terminal, { session, send, warn }: InputHandlers) {
  let clipboard = Promise.resolve()
  let pasting = false

  // xterm emits the formatted paste synchronously. Later keystrokes (especially
  // Enter) must wait for the clipboard read before joining the session write queue.
  terminal.onData((text) => {
    const key = session()
    if (!key) return
    if (pasting) send(key, text)
    else void clipboard.then(() => send(key, text))
  })

  function copy() {
    const selection = terminal.getSelection()
    if (!selection) return
    clipboard = clipboard.then(() => Clipboard.SetText(selection)).catch(() => warn('无法复制到剪贴板'))
  }

  function paste() {
    const key = session()
    if (!key) return
    clipboard = clipboard
      .then(async () => {
        const text = await Clipboard.Text()
        if (!text || session() !== key || document.activeElement !== terminal.textarea) return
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
    } else {
      return true
    }
    event.preventDefault()
    if (!event.repeat) action()
    return false
  })
}
