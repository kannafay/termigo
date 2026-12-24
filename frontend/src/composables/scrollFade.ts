export const scrollFadeSize = 28

type FadeState = { overflow: boolean; start: string; end: string }
const states = new WeakMap<object, FadeState>()

// The extent is rounded, but offsets can be fractional at Windows display scales.
function fade(hidden: number) {
  return `${hidden > 1 ? Math.min(hidden, scrollFadeSize) : 0}px`
}

export function updateScrollFade(el: HTMLElement, axis: 'horizontal' | 'vertical') {
  const horizontal = axis === 'horizontal'
  const max = horizontal ? el.scrollWidth - el.clientWidth : el.scrollHeight - el.clientHeight
  const offset = horizontal ? el.scrollLeft : el.scrollTop
  const overflow = max > 1
  const start = fade(offset)
  const end = fade(max - offset)
  const prev = states.get(el)
  if (!prev || prev.overflow !== overflow) el.toggleAttribute('data-overflow', overflow)
  if (!prev || prev.start !== start) el.style.setProperty('--fade-start', start)
  if (!prev || prev.end !== end) el.style.setProperty('--fade-end', end)
  if (!prev) states.set(el, { overflow, start, end })
  else {
    prev.overflow = overflow
    prev.start = start
    prev.end = end
  }
}
