import { OverlayScrollbars } from 'overlayscrollbars'

export function createScrollbar(target: HTMLElement, viewport?: HTMLElement) {
  return OverlayScrollbars(
    { target, elements: { viewport } },
    {
      overflow: { x: 'hidden', y: 'scroll' },
      scrollbars: {
        theme: 'os-theme-termigo',
        clickScroll: 'instant',
      },
    },
  )
}
