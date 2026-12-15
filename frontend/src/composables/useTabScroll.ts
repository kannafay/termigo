import { onBeforeUnmount, onMounted, watch, type Ref } from 'vue'
import { scrollFadeSize as edge, updateScrollFade } from './scrollFade'

type ElementRef = Readonly<Ref<HTMLElement | null>>

export function useTabScroll(list: ElementRef, track: ElementRef, active: () => number) {
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  let frame = 0
  let position = 0
  let target = 0
  let lastTime = 0

  function updateEdges() {
    if (list.value) updateScrollFade(list.value, 'horizontal')
  }

  function stop() {
    cancelAnimationFrame(frame)
    frame = 0
  }

  function tick(now: number) {
    const el = list.value
    if (!el) return
    // Keep subpixel progress between frames and decay at the same rate on different displays.
    position += (target - position) * (1 - Math.exp(-Math.max(0, now - lastTime) / 38))
    lastTime = now
    if (reduced.matches || Math.abs(target - position) < 0.5) {
      el.scrollLeft = target
      frame = 0
      return
    }
    el.scrollLeft = position
    frame = requestAnimationFrame(tick)
  }

  function scrollTo(el: HTMLElement, left: number, immediate = false) {
    target = Math.max(0, Math.min(left, el.scrollWidth - el.clientWidth))
    if (immediate || reduced.matches) {
      stop()
      // Let the WebView clamp the real scroll extent, including fractional pixels.
      el.scrollLeft = left
    } else if (!frame && target !== el.scrollLeft) {
      position = el.scrollLeft
      lastTime = performance.now()
      frame = requestAnimationFrame(tick)
    }
  }

  function onWheel(event: WheelEvent) {
    const el = list.value
    if (!el || event.ctrlKey || el.scrollWidth <= el.clientWidth) return
    const { deltaMode, deltaX, deltaY } = event
    const delta = Math.abs(deltaX) > Math.abs(deltaY) ? deltaX : deltaY
    if (!delta) return
    event.preventDefault()
    const unit =
      deltaMode === WheelEvent.DOM_DELTA_LINE
        ? 16
        : deltaMode === WheelEvent.DOM_DELTA_PAGE
          ? el.clientWidth
          : 1
    // Accumulate successive ticks, but reverse immediately when the wheel changes direction.
    const base = frame && (target - el.scrollLeft) * delta > 0 ? target : el.scrollLeft
    scrollTo(el, base + delta * unit)
  }

  function revealActive(immediate = false) {
    const el = list.value
    if (!el || el.scrollWidth <= el.clientWidth) return
    const tab = track.value?.querySelector('.tab[aria-current]')
    if (!tab) return
    const view = el.getBoundingClientRect()
    const rect = tab.getBoundingClientRect()
    const padding = Math.min(edge, Math.max(0, (view.width - rect.width) / 2))
    const left = rect.left - view.left - padding
    const right = rect.right - view.right + padding
    if (left < 0 || right > 0) scrollTo(el, el.scrollLeft + (left < 0 ? left : right), immediate)
  }

  const observer = new ResizeObserver((entries) => {
    // A moving viewport already supplies the motion. Only ease changes to the tab strip itself.
    const resizing = entries.every((entry) => entry.target === list.value)
    if (resizing) stop()
    revealActive(resizing)
    updateEdges()
  })
  onMounted(() => {
    observer.observe(list.value!)
    observer.observe(track.value!)
  })
  watch(
    active,
    () => {
      stop()
      revealActive()
    },
    { flush: 'post' },
  )
  onBeforeUnmount(() => {
    stop()
    observer.disconnect()
  })
  return { onWheel, updateEdges, stop, edge }
}
