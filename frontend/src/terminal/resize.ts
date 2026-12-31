export type TerminalSize = { cols: number; rows: number }

export type TerminalResizerOptions = {
  conpty: () => boolean
  canFit: () => boolean
  session: () => string
  size: () => TerminalSize
  fit: () => void
  sendResize: (session: string, cols: number, rows: number) => Promise<void>
  onError: (session: string, error: unknown) => void
  conptyRepaintTimeoutMs?: number
  remoteThrottleMs?: number
  raf?: (cb: () => void) => number
  cancelRaf?: (id: number) => void
  setTimer?: (cb: () => void, ms: number) => number
  clearTimer?: (id: number) => void
  now?: () => number
}

// Fits xterm live on every animation frame while dragging, and coalesces PTY
// resize RPCs so SSH sessions never lag or clip text. ConPTY sessions still
// wait for their pending full-screen repaint (bounded by a short fallback) so
// shrinking xterm cannot push the prompt into scrollback.
export function createTerminalResizer(options: TerminalResizerOptions) {
  const conptyRepaintTimeoutMs = options.conptyRepaintTimeoutMs ?? 140
  const remoteThrottleMs = options.remoteThrottleMs ?? 32
  const raf = options.raf ?? ((cb) => window.requestAnimationFrame(cb))
  const cancelRaf = options.cancelRaf ?? ((id) => window.cancelAnimationFrame(id))
  const setTimer = options.setTimer ?? ((cb, ms) => window.setTimeout(cb, ms))
  const clearTimer = options.clearTimer ?? ((id) => window.clearTimeout(id))
  const now = options.now ?? (() => performance.now())

  let rafId: number | undefined
  let retryTimer: number | undefined
  let remoteTimer: number | undefined
  let sending = false
  let repaintUntil = 0
  let pendingFit = false
  let lastSession = ''
  let lastCols = 0
  let lastRows = 0
  let lastSentAt = -Infinity
  let disposed = false

  function clearTimers() {
    if (rafId !== undefined) {
      cancelRaf(rafId)
      rafId = undefined
    }
    if (retryTimer !== undefined) {
      clearTimer(retryTimer)
      retryTimer = undefined
    }
    if (remoteTimer !== undefined) {
      clearTimer(remoteTimer)
      remoteTimer = undefined
    }
  }

  function expectRepaint() {
    if (options.conpty()) repaintUntil = now() + conptyRepaintTimeoutMs
  }

  function scheduleConptyRetry() {
    if (disposed || !pendingFit || retryTimer !== undefined) return
    const delay = sending ? 32 : Math.max(16, Math.ceil(repaintUntil - now()))
    retryTimer = setTimer(() => {
      retryTimer = undefined
      if (pendingFit) schedule()
    }, delay)
  }

  function queueRemoteSync() {
    const key = options.session()
    if (disposed || !key) return
    const { cols, rows } = options.size()
    if (key === lastSession && cols === lastCols && rows === lastRows) return
    if (sending) return
    if (!options.conpty()) {
      const elapsed = now() - lastSentAt
      if (elapsed < remoteThrottleMs) {
        if (remoteTimer === undefined) {
          remoteTimer = setTimer(() => {
            remoteTimer = undefined
            void flushRemote()
          }, remoteThrottleMs - elapsed)
        }
        return
      }
    }
    if (remoteTimer !== undefined) {
      clearTimer(remoteTimer)
      remoteTimer = undefined
    }
    void flushRemote()
  }

  async function flushRemote() {
    const key = options.session()
    if (disposed || !key || sending) return
    const { cols, rows } = options.size()
    if (key === lastSession && cols === lastCols && rows === lastRows) return
    sending = true
    lastSession = key
    lastCols = cols
    lastRows = rows
    lastSentAt = now()
    if (options.conpty()) expectRepaint()
    try {
      await options.sendResize(key, cols, rows)
    } catch (e) {
      options.onError(key, e)
    } finally {
      sending = false
    }
    if (disposed) return
    if (options.conpty() && pendingFit) {
      if (now() >= repaintUntil) schedule()
      else scheduleConptyRetry()
      return
    }
    const active = options.session()
    if (active) {
      const current = options.size()
      if (active !== lastSession || current.cols !== lastCols || current.rows !== lastRows) {
        queueRemoteSync()
      }
    }
  }

  function runFit() {
    if (disposed || !options.canFit()) {
      pendingFit = false
      return
    }
    if (options.conpty() && (sending || now() < repaintUntil)) {
      pendingFit = true
      scheduleConptyRetry()
      return
    }
    if (retryTimer !== undefined) {
      clearTimer(retryTimer)
      retryTimer = undefined
    }
    pendingFit = false
    options.fit()
    queueRemoteSync()
  }

  function schedule() {
    if (disposed || !options.canFit()) return
    pendingFit = true
    if (rafId !== undefined) return
    rafId = raf(() => {
      rafId = undefined
      runFit()
    })
  }

  function immediate() {
    if (disposed || !options.canFit()) return
    if (rafId !== undefined) {
      cancelRaf(rafId)
      rafId = undefined
    }
    if (retryTimer !== undefined) {
      clearTimer(retryTimer)
      retryTimer = undefined
    }
    pendingFit = true
    runFit()
  }

  function onOutput() {
    if (!repaintUntil) return
    repaintUntil = 0
    if (pendingFit && !disposed) {
      if (retryTimer !== undefined) {
        clearTimer(retryTimer)
        retryTimer = undefined
      }
      schedule()
    }
  }

  function resetSession(session = '', cols = 0, rows = 0) {
    repaintUntil = 0
    pendingFit = false
    if (retryTimer !== undefined) {
      clearTimer(retryTimer)
      retryTimer = undefined
    }
    if (remoteTimer !== undefined) {
      clearTimer(remoteTimer)
      remoteTimer = undefined
    }
    lastSession = session
    lastCols = cols
    lastRows = rows
  }

  function cancel() {
    pendingFit = false
    clearTimers()
  }

  function dispose() {
    disposed = true
    cancel()
  }

  return { schedule, immediate, onOutput, expectRepaint, resetSession, cancel, dispose }
}
