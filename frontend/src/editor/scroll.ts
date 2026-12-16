import type { editor } from 'monaco-editor/editor'
import { createScrollbar } from '../scrollbar'

// Monaco renders a virtual viewport. Only move the spacer in OverlayScrollbars,
// never the editor DOM or the floating find widget.
export function bindScrollbars(view: editor.IStandaloneCodeEditor, host: HTMLElement) {
  const spacer = document.createElement('div')
  host.append(spacer)
  const bar = createScrollbar(host, undefined, true)
  const { viewport } = bar.elements()
  let top = 0
  let left = 0

  function sync() {
    const layout = view.getLayoutInfo()
    const width = viewport.clientWidth + view.getScrollWidth() - layout.contentWidth
    const height = viewport.clientHeight + view.getScrollHeight() - layout.height
    if (spacer.style.width !== width + 'px' || spacer.style.height !== height + 'px') {
      spacer.style.width = width + 'px'
      spacer.style.height = height + 'px'
      bar.update()
    }
    viewport.scrollTo(view.getScrollLeft(), view.getScrollTop())
    left = viewport.scrollLeft
    top = viewport.scrollTop
  }
  bar.on('scroll', () => {
    if (left === viewport.scrollLeft && top === viewport.scrollTop) return
    view.setScrollPosition({ scrollLeft: viewport.scrollLeft, scrollTop: viewport.scrollTop })
  })
  const scrolled = view.onDidScrollChange(sync)
  const resized = view.onDidLayoutChange(sync)
  sync()
  return () => {
    scrolled.dispose()
    resized.dispose()
    bar.destroy()
    spacer.remove()
  }
}
