const resizeCursors = new Set(['ew-resize', 'ns-resize', 'nwse-resize', 'nesw-resize'])

export function isWindowResizeCursor(cursor: string) {
  return resizeCursors.has(cursor.trim())
}

export interface WindowResizeHost {
  isMaximised?: () => Promise<boolean>
  onMaximise?: (handler: () => void) => () => void
  onRestore?: (handler: () => void) => () => void
  setResizable?: (value: boolean) => void
}

export function startWindowResizeGuard(host: WindowResizeHost = {}) {
  let active = true
  let maximised = false
  let settled = false

  function syncResizable(value: boolean) {
    settled = true
    maximised = value
    host.setResizable?.(!value)
  }

  function onResizeEdge() {
    return !maximised && isWindowResizeCursor(document.body?.style.cursor ?? '')
  }

  // Stop edge scrollbars, buttons and xterm from stealing pointer/mouse events on
  // the frameless resize strip. Do not call preventDefault on pointerdown because
  // it suppresses the compatibility mousedown that Wails drag.js relies on.
  function onPointerDown(event: PointerEvent) {
    if (event.button === 0 && onResizeEdge()) event.stopPropagation()
  }

  // Runs on document capture, after Wails drag.js arms resize on window capture.
  function onMouseDown(event: MouseEvent) {
    if (event.button === 0 && onResizeEdge()) {
      event.stopPropagation()
      event.preventDefault()
    }
  }

  function onClick(event: MouseEvent) {
    if (event.button === 0 && onResizeEdge()) {
      event.stopPropagation()
      event.preventDefault()
    }
  }

  document.addEventListener('pointerdown', onPointerDown, true)
  document.addEventListener('mousedown', onMouseDown, true)
  document.addEventListener('click', onClick, true)

  const stopMaximise = host.onMaximise?.(() => syncResizable(true))
  const stopRestore = host.onRestore?.(() => syncResizable(false))
  void host.isMaximised?.().then(
    (value) => {
      if (active && !settled && value) syncResizable(true)
    },
    () => {},
  )

  return () => {
    active = false
    stopMaximise?.()
    stopRestore?.()
    document.removeEventListener('pointerdown', onPointerDown, true)
    document.removeEventListener('mousedown', onMouseDown, true)
    document.removeEventListener('click', onClick, true)
  }
}
