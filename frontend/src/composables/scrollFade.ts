export const scrollFadeSize = 28

// The extent is rounded, but offsets can be fractional at Windows display scales.
function fade(hidden: number) {
  return `${hidden > 1 ? Math.min(hidden, scrollFadeSize) : 0}px`
}

export function updateScrollFade(el: HTMLElement, axis: 'horizontal' | 'vertical') {
  const horizontal = axis === 'horizontal'
  const max = horizontal ? el.scrollWidth - el.clientWidth : el.scrollHeight - el.clientHeight
  const offset = horizontal ? el.scrollLeft : el.scrollTop
  el.toggleAttribute('data-overflow', max > 1)
  el.style.setProperty(horizontal ? '--fade-left' : '--fade-top', fade(offset))
  el.style.setProperty(horizontal ? '--fade-right' : '--fade-bottom', fade(max - offset))
}
