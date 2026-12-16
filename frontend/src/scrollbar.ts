import { OverlayScrollbars } from 'overlayscrollbars'

export function createScrollbar(target: HTMLElement, viewport?: HTMLElement, horizontal = false) {
  return OverlayScrollbars(
    { target, elements: { viewport } },
    {
      overflow: { x: horizontal ? 'scroll' : 'hidden', y: 'scroll' },
      scrollbars: {
        theme: 'os-theme-termigo',
        clickScroll: 'instant',
      },
    },
  )
}
