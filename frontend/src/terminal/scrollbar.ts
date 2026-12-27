import { t } from '../i18n.ts'
import type { ITerminalAddon, Terminal } from '@xterm/xterm'
import { createScrollbar } from '../scrollbar'

// xterm 6 scrolls a virtual buffer. Give OverlayScrollbars only a spacer in the
// existing right margin, so it never translates the screen, selection or cursor.
export class ScrollbarAddon implements ITerminalAddon {
  private cleanup?: () => void

  activate(terminal: Terminal) {
    const root = terminal.element
    if (!root) throw new Error(t('请在终端打开后加载滚动条'))

    const host = document.createElement('div')
    const spacer = document.createElement('div')
    host.className = 'terminal-scroll'
    host.setAttribute('aria-hidden', 'true')
    host.append(spacer)
    root.classList.add('termigo-scrollbar')
    root.append(host)
    const bar = createScrollbar(host)
    const { viewport } = bar.elements()
    let rowHeight = 1
    let extent = 0
    let lastHeight = 0
    let lastTop = 0
    let frame = 0
    let syncing = false

    // A single write can emit thousands of scroll events before the next paint.
    function queueSync() {
      if (frame) return
      frame = requestAnimationFrame(() => {
        frame = 0
        sync()
      })
    }

    function sync() {
      const height = viewport.clientHeight
      if (!height) return
      const { baseY, viewportY } = terminal.buffer.active
      rowHeight = Math.max(1, Math.round(height / terminal.rows))
      const size = height + baseY * rowHeight
      lastHeight = height
      syncing = true
      try {
        if (size !== extent) {
          extent = size
          spacer.style.height = size + 'px'
          bar.update()
        }
        if (Math.round(viewport.scrollTop / rowHeight) !== viewportY) {
          viewport.scrollTop = viewportY * rowHeight
          lastTop = viewport.scrollTop
        }
      } finally {
        syncing = false
      }
    }

    bar.on('scroll', () => {
      // Ignore programmatic syncs and layout-clamped scrolls during container resizes.
      if (syncing || !viewport.clientHeight) return
      const { baseY, viewportY } = terminal.buffer.active
      if (viewport.clientHeight !== lastHeight || extent !== lastHeight + baseY * rowHeight) {
        queueSync()
        return
      }
      if (viewport.scrollTop === lastTop) return
      lastTop = viewport.scrollTop
      const line = Math.min(baseY, Math.round(lastTop / rowHeight))
      if (line !== viewportY) terminal.scrollToLine(line)
    })
    const observer = new ResizeObserver(sync)
    observer.observe(host)
    const render = terminal.onRender(queueSync)
    const scroll = terminal.onScroll(queueSync)
    sync()

    this.cleanup = () => {
      render.dispose()
      scroll.dispose()
      cancelAnimationFrame(frame)
      observer.disconnect()
      bar.destroy()
      host.remove()
      root.classList.remove('termigo-scrollbar')
    }
  }

  dispose() {
    this.cleanup?.()
    this.cleanup = undefined
  }
}
