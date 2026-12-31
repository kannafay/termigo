import type { Message } from '../i18n.ts'
import type { Clipboard } from '@wailsio/runtime'
import type { IBufferRange, Terminal } from '@xterm/xterm'
import { binding, matchShortcut } from '../shortcuts.ts'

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
  now?: () => number
  schedule?: (fn: () => void, ms: number) => unknown
  cancelSchedule?: (handle: unknown) => void
}

const INTERRUPT_VERIFY_MS = 55
const MIN_HUMAN_KEY_HOLD_MS = 30
const MIN_HUMAN_CTRL_HOLD_MS = 100
const POST_MOUSE_VERIFY_WINDOW_MS = 1500
const POST_SELECTION_CLEAR_WINDOW_MS = 2000
const FAST_CHORD_VERIFY_MS = 30

type PendingInterrupt = {
  sessionId: string
  pressedAt: number
  controlDownAt: number
  keyUpAt: number | null
  controlUpAt: number | null
  recentMouse: boolean
  missingCode: boolean
  copyOnPlainCtrlC: boolean
  handle: unknown
}

export function bindTerminalInput(
  terminal: Terminal,
  {
    session,
    send,
    warn,
    search,
    snippets,
    broadcast,
    split,
    clipboard,
    now = () => performance.now(),
    schedule = (fn, ms) => setTimeout(fn, ms),
    cancelSchedule = (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
  }: InputHandlers,
) {
  let queue = Promise.resolve()
  let pasting = false
  const area = terminal.textarea
  let pasteGeneration = 0
  let cancelRead: (() => void) | undefined
  // Track keys that began with a non-repeat keydown while this textarea owned
  // focus so orphan keypress events, leaked held repeats, pre-held Ctrl+C from
  // overlays/screenshot tools, and synthetic SendInput(Ctrl+C) bursts injected
  // by Windows selection utilities (including wScan=0 events and delayed bursts
  // arriving after a click clears the selection) never send spurious ^C.
  const pressedKeys = new Set<string>()
  const controlKeys = new Set<string>()
  let controlDownAt = -Infinity
  let lastFocusAt = -Infinity
  let lastMouseAt = -Infinity
  let lastSelectionClearedAt = -Infinity
  let hadSelection = terminal.hasSelection()
  let allowKeyPress = false
  let interruptVerifiedForControl = false
  let pendingInterrupt: PendingInterrupt | undefined

  function isControlKey(event: KeyboardEvent) {
    return (
      event.key === 'Control' ||
      event.code === 'ControlLeft' ||
      event.code === 'ControlRight' ||
      event.keyCode === 17
    )
  }

  function isCKey(event: KeyboardEvent) {
    if (event.keyCode === 67) return true
    if (event.key === 'c' || event.key === 'C' || event.key === '\x03') return true
    return event.code === 'KeyC' && !event.keyCode
  }

  function isModifierKey(event: KeyboardEvent) {
    return (
      isControlKey(event) ||
      event.key === 'Shift' ||
      event.key === 'Alt' ||
      event.key === 'Meta' ||
      event.code === 'ShiftLeft' ||
      event.code === 'ShiftRight' ||
      event.code === 'AltLeft' ||
      event.code === 'AltRight' ||
      event.code === 'MetaLeft' ||
      event.code === 'MetaRight'
    )
  }

  function keyToken(event: KeyboardEvent) {
    if (event.code) return event.code
    if (isControlKey(event)) return 'Control'
    if (isCKey(event)) return 'KeyC'
    return (event.key ? event.key.toLowerCase() : '') || String(event.keyCode || '')
  }

  function windowFocused() {
    const doc = area?.ownerDocument
    return !doc || typeof doc.hasFocus !== 'function' || doc.hasFocus()
  }

  function cancelPendingInterrupt() {
    if (!pendingInterrupt) return
    cancelSchedule(pendingInterrupt.handle)
    pendingInterrupt = undefined
  }

  function clearKeyState() {
    cancelPendingInterrupt()
    pressedKeys.clear()
    controlKeys.clear()
    controlDownAt = -Infinity
    interruptVerifiedForControl = false
    allowKeyPress = false
  }

  // A blur invalidates queued pastes even if the same pane regains focus.
  // Release subsequent input without waiting for the desktop clipboard.
  function cancelPaste() {
    cancelPendingInterrupt()
    pasteGeneration++
    cancelRead?.()
  }
  function onBlur() {
    clearKeyState()
    cancelPaste()
  }
  function onFocus() {
    clearKeyState()
    lastFocusAt = now()
  }
  function onMouseActivity() {
    lastMouseAt = now()
  }
  const hostWindow = area?.ownerDocument?.defaultView
  area?.addEventListener('blur', onBlur)
  area?.addEventListener('focus', onFocus)
  hostWindow?.addEventListener?.('blur', clearKeyState)
  hostWindow?.addEventListener?.('focus', onFocus)
  hostWindow?.addEventListener?.('mousedown', onMouseActivity, true)
  hostWindow?.addEventListener?.('mouseup', onMouseActivity, true)
  hostWindow?.addEventListener?.('pointerdown', onMouseActivity, true)
  hostWindow?.addEventListener?.('pointerup', onMouseActivity, true)
  const selectionDisposable = terminal.onSelectionChange?.(() => {
    const next = terminal.hasSelection()
    if (hadSelection && !next) lastSelectionClearedAt = now()
    hadSelection = next
  })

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
  const dataDisposable = terminal.onData((text) => {
    const key = session()
    if (!key) return
    if (pasting) send(key, text)
    else void queue.then(() => { if (session() === key) send(key, text) })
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

  function isSyntheticInterrupt(pending: PendingInterrupt) {
    const keyHold = pending.keyUpAt === null ? Infinity : pending.keyUpAt - pending.pressedAt
    if (keyHold < MIN_HUMAN_KEY_HOLD_MS) return true
    if (
      pending.controlUpAt !== null &&
      pending.controlUpAt - pending.controlDownAt < MIN_HUMAN_CTRL_HOLD_MS
    ) {
      return true
    }
    if (
      pending.missingCode &&
      (pending.keyUpAt !== null || pending.pressedAt - pending.controlDownAt < FAST_CHORD_VERIFY_MS)
    ) {
      return true
    }
    if (pending.recentMouse && pending.keyUpAt !== null && pending.controlUpAt !== null) {
      return true
    }
    return false
  }

  function commitPendingInterrupt(pending: PendingInterrupt) {
    if (pendingInterrupt !== pending) return
    cancelSchedule(pending.handle)
    pendingInterrupt = undefined
    if (isSyntheticInterrupt(pending)) return
    if (!windowFocused()) return
    if (area && area.ownerDocument.activeElement !== area) return
    if (session() !== pending.sessionId) return
    if (pending.copyOnPlainCtrlC && terminal.getSelection().trim()) return
    if (controlKeys.size > 0) interruptVerifiedForControl = true
    if (area) area.value = ''
    const key = pending.sessionId
    void queue.then(() => {
      if (session() === key) send(key, '\x03')
    })
  }

  function evaluateInterrupt(event: KeyboardEvent): 'block' | 'defer' | 'allow' {
    // Control itself must have been pressed while this terminal owned focus.
    if (controlKeys.size === 0) return 'block'
    const ts = now()
    // Block leaked Ctrl+C arriving right as OS/textarea focus returns (e.g.
    // screenshot tool or dialog dismissing on Ctrl+C).
    if (ts - lastFocusAt < 100) return 'block'
    if (event.repeat) {
      return interruptVerifiedForControl && !pendingInterrupt ? 'allow' : 'block'
    }
    const missingCode = !event.code
    const recentMouse =
      ts - lastMouseAt < POST_MOUSE_VERIFY_WINDOW_MS ||
      ts - lastSelectionClearedAt < POST_SELECTION_CLEAR_WINDOW_MS
    const fastChord = ts - controlDownAt < FAST_CHORD_VERIFY_MS
    if (!interruptVerifiedForControl && (missingCode || recentMouse || fastChord)) {
      return 'defer'
    }
    interruptVerifiedForControl = true
    return 'allow'
  }

  function deferInterrupt(event: KeyboardEvent, copyOnPlainCtrlC: boolean) {
    cancelPendingInterrupt()
    const key = session()
    if (!key) return
    const ts = now()
    const pending: PendingInterrupt = {
      sessionId: key,
      pressedAt: ts,
      controlDownAt,
      keyUpAt: null,
      controlUpAt: null,
      recentMouse:
        ts - lastMouseAt < POST_MOUSE_VERIFY_WINDOW_MS ||
        ts - lastSelectionClearedAt < POST_SELECTION_CLEAR_WINDOW_MS,
      missingCode: !event.code,
      copyOnPlainCtrlC,
      handle: null,
    }
    pending.handle = schedule(() => commitPendingInterrupt(pending), INTERRUPT_VERIFY_MS)
    pendingInterrupt = pending
  }

  terminal.attachCustomKeyEventHandler((event) => {
    const token = keyToken(event)
    if (event.type === 'keyup') {
      if (token) pressedKeys.delete(token)
      if (isCKey(event) && pendingInterrupt && pendingInterrupt.keyUpAt === null) {
        pendingInterrupt.keyUpAt = now()
        if (isSyntheticInterrupt(pendingInterrupt)) cancelPendingInterrupt()
      }
      if (isControlKey(event)) {
        if (token) controlKeys.delete(token)
        if (controlKeys.size === 0) {
          if (pendingInterrupt && pendingInterrupt.controlUpAt === null) {
            pendingInterrupt.controlUpAt = now()
            if (isSyntheticInterrupt(pendingInterrupt)) cancelPendingInterrupt()
          }
          controlDownAt = -Infinity
          interruptVerifiedForControl = false
        }
      }
      allowKeyPress = false
      return true
    }
    if (event.type === 'keypress') {
      if (!allowKeyPress || !windowFocused()) {
        event.preventDefault()
        return false
      }
      return true
    }
    if (event.type !== 'keydown') return true
    if (!windowFocused()) {
      allowKeyPress = false
      event.preventDefault()
      return false
    }
    // Reject auto-repeated keys that were already held down before this
    // terminal gained focus (e.g. Enter or Ctrl+C from a dialog or overlay).
    if (event.repeat && token && !pressedKeys.has(token)) {
      allowKeyPress = false
      event.preventDefault()
      return false
    }
    if (pendingInterrupt && !event.repeat && !isModifierKey(event)) {
      commitPendingInterrupt(pendingInterrupt)
    }
    if (!event.repeat && token) {
      pressedKeys.add(token)
      if (isControlKey(event)) {
        if (controlKeys.size === 0) {
          controlDownAt = now()
          interruptVerifiedForControl = false
        }
        controlKeys.add(token)
      }
    }
    const { ctrlKey: ctrl, shiftKey: shift, altKey: alt, metaKey: meta, code } = event
    const cKey = isCKey(event)
    if (meta) {
      allowKeyPress = false
      if (ctrl && cKey) {
        event.preventDefault()
        return false
      }
      return true
    }
    // Prevent Windows global Ctrl+Alt+C hotkeys from leaking ESC+ETX into ConPTY.
    if (ctrl && alt && !shift && cKey && !event.getModifierState?.('AltGraph')) {
      allowKeyPress = false
      event.preventDefault()
      return false
    }
    const isPlainCtrlC = ctrl && !shift && !alt && cKey
    if (event.isComposing) {
      // Even while composing, Ctrl+C with selected text copies; without a
      // selection, never leak SIGINT while IME composition is active.
      if (isPlainCtrlC) {
        allowKeyPress = false
        event.preventDefault()
        if (terminal.getSelection().trim() && !event.repeat) copy()
        return false
      }
      allowKeyPress = true
      return true
    }
    // Let the WebView dispatch a contextmenu event on the focused textarea.
    if (!ctrl && !alt && shift && code === 'F10') {
      allowKeyPress = false
      return false
    }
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
    const hasSelectedText = !!terminal.getSelection().trim()
    const copyOnPlainCtrlC = action === 'copy' || (!code && binding('copy') === 'Ctrl+C')
    if (isPlainCtrlC && hasSelectedText && copyOnPlainCtrlC) {
      allowKeyPress = false
      event.preventDefault()
      if (!event.repeat) copy()
      return false
    }
    if (isPlainCtrlC && (!hasSelectedText || !action)) {
      const decision = evaluateInterrupt(event)
      if (decision === 'allow') {
        allowKeyPress = true
        return true
      }
      allowKeyPress = false
      event.preventDefault()
      if (decision === 'defer') deferInterrupt(event, copyOnPlainCtrlC)
      return false
    }
    if (!action) {
      allowKeyPress = true
      return true
    }
    allowKeyPress = false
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
    clearKeyState()
    cancelPaste()
    dataDisposable?.dispose?.()
    selectionDisposable?.dispose?.()
    area?.removeEventListener('blur', onBlur)
    area?.removeEventListener('focus', onFocus)
    hostWindow?.removeEventListener?.('blur', clearKeyState)
    hostWindow?.removeEventListener?.('focus', onFocus)
    hostWindow?.removeEventListener?.('mousedown', onMouseActivity, true)
    hostWindow?.removeEventListener?.('mouseup', onMouseActivity, true)
    hostWindow?.removeEventListener?.('pointerdown', onMouseActivity, true)
    hostWindow?.removeEventListener?.('pointerup', onMouseActivity, true)
  }
  return { copy, paste, selectAll, cancelPaste, dispose }
}
