import { onBeforeUnmount, readonly, shallowRef } from 'vue'
import { applyMarqueeSelection, rectsIntersect, type MarqueeRect } from '../hosts/multiSelect'

export interface MarqueeBox {
  left: number
  top: number
  width: number
  height: number
}

interface HostMarqueeOptions {
  enabled: () => boolean
  selecting: () => boolean
  selectedIds: () => ReadonlySet<string>
  onApply: (next: Set<string>, anchorId: string) => void
  onBlankClick: () => void
  onFinish: (selectedCount: number, hadSelection: boolean, mode: 'replace' | 'add' | 'toggle') => void
  onCancel: (base: Set<string>, wasSelecting: boolean) => void
}

interface ActiveMarquee {
  pointerId: number
  library: HTMLElement
  viewport: HTMLElement | null
  anchorX: number
  anchorY: number
  startClientX: number
  startClientY: number
  curClientX: number
  curClientY: number
  mode: 'replace' | 'add' | 'toggle'
  base: Set<string>
  wasSelecting: boolean
  moved: boolean
}

const threshold = 4
const scrollEdge = 32
const maxScrollStep = 14
const interactiveSelector = '.host-item, .group-header, .empty-group-row, .empty, button, a, input, [role="menuitem"]'

function clamp(value: number, min: number, max: number) {
  return Math.max(min, Math.min(max, value))
}

function findViewport(library: HTMLElement): HTMLElement | null {
  return library.closest<HTMLElement>('[data-overlayscrollbars-viewport]') ?? library.parentElement
}

function sameSet(a: ReadonlySet<string>, b: ReadonlySet<string>): boolean {
  if (a.size !== b.size) return false
  for (const id of a) {
    if (!b.has(id)) return false
  }
  return true
}

export function useHostMarquee(options: HostMarqueeOptions) {
  const rect = shallowRef<MarqueeBox | null>(null)
  const active = shallowRef(false)

  let state: ActiveMarquee | null = null
  let scrollFrame = 0
  let suppressClick = false
  let suppressTimer = 0
  let lastApplied: Set<string> | null = null

  function clearSuppress() {
    if (suppressTimer) {
      window.clearTimeout(suppressTimer)
      suppressTimer = 0
    }
    suppressClick = false
  }

  function stopAutoScroll() {
    if (scrollFrame) {
      cancelAnimationFrame(scrollFrame)
      scrollFrame = 0
    }
  }

  function detachWindow() {
    window.removeEventListener('pointermove', onPointerMove)
    window.removeEventListener('pointerup', onPointerUp)
    window.removeEventListener('pointercancel', onPointerCancel)
    window.removeEventListener('keydown', onKeyDown, true)
    window.removeEventListener('blur', onBlur)
  }

  function reset() {
    stopAutoScroll()
    detachWindow()
    state = null
    lastApplied = null
    active.value = false
    rect.value = null
  }

  function updateSelection() {
    if (!state) return
    const libRect = state.library.getBoundingClientRect()
    const maxW = Math.max(0, libRect.width)
    const maxH = Math.max(0, libRect.height)
    const curX = clamp(state.curClientX - libRect.left, 0, maxW)
    const curY = clamp(state.curClientY - libRect.top, 0, maxH)
    const left = Math.min(state.anchorX, curX)
    const top = Math.min(state.anchorY, curY)
    const right = Math.max(state.anchorX, curX)
    const bottom = Math.max(state.anchorY, curY)

    rect.value = {
      left,
      top,
      width: Math.max(0, right - left),
      height: Math.max(0, bottom - top),
    }

    const box: MarqueeRect = { left, top, right, bottom }
    const hitIds = new Set<string>()
    let lastHitId = ''
    const rows = state.library.querySelectorAll<HTMLElement>('.host-item[data-host-id]')
    for (const row of rows) {
      const id = row.dataset.hostId
      if (!id || row.closest('.group-body[inert]')) continue
      const r = row.getBoundingClientRect()
      if (r.width <= 0 || r.height <= 0) continue
      const rowRect: MarqueeRect = {
        left: r.left - libRect.left,
        top: r.top - libRect.top,
        right: r.right - libRect.left,
        bottom: r.bottom - libRect.top,
      }
      if (rectsIntersect(box, rowRect)) {
        hitIds.add(id)
        lastHitId = id
      }
    }

    const next = applyMarqueeSelection(state.base, hitIds, state.mode)
    if (lastApplied && sameSet(lastApplied, next)) return
    lastApplied = next
    if (next.size > 0 || state.wasSelecting || options.selecting()) {
      options.onApply(next, lastHitId)
    }
  }

  function stepAutoScroll() {
    scrollFrame = 0
    if (!state || !state.moved || !state.viewport) return
    const vp = state.viewport
    const vpRect = vp.getBoundingClientRect()
    let delta = 0
    if (state.curClientY < vpRect.top + scrollEdge) {
      const ratio = clamp((vpRect.top + scrollEdge - state.curClientY) / scrollEdge, 0, 1)
      delta = -Math.ceil(ratio * maxScrollStep)
    } else if (state.curClientY > vpRect.bottom - scrollEdge) {
      const ratio = clamp((state.curClientY - (vpRect.bottom - scrollEdge)) / scrollEdge, 0, 1)
      delta = Math.ceil(ratio * maxScrollStep)
    }
    if (delta !== 0) {
      const prev = vp.scrollTop
      vp.scrollTop += delta
      if (vp.scrollTop !== prev) {
        updateSelection()
        scrollFrame = requestAnimationFrame(stepAutoScroll)
      }
    }
  }

  function scheduleAutoScroll() {
    if (!scrollFrame && state?.moved && state.viewport) {
      scrollFrame = requestAnimationFrame(stepAutoScroll)
    }
  }

  function onPointerMove(event: PointerEvent) {
    if (!state || event.pointerId !== state.pointerId) return
    state.curClientX = event.clientX
    state.curClientY = event.clientY
    if (!state.moved) {
      if (Math.hypot(event.clientX - state.startClientX, event.clientY - state.startClientY) < threshold) return
      state.moved = true
      active.value = true
      window.getSelection()?.removeAllRanges()
    }
    event.preventDefault()
    updateSelection()
    scheduleAutoScroll()
  }

  function finish(cancelled: boolean) {
    if (!state) return
    const { moved, base, wasSelecting, mode } = state
    const finalCount = lastApplied ? lastApplied.size : base.size
    reset()
    if (cancelled) {
      if (moved) options.onCancel(new Set(base), wasSelecting)
      return
    }
    if (moved) {
      suppressClick = true
      suppressTimer = window.setTimeout(clearSuppress, 60)
      options.onFinish(finalCount, wasSelecting, mode)
    } else if (wasSelecting && mode === 'replace') {
      options.onBlankClick()
    }
  }

  function onPointerUp(event: PointerEvent) {
    if (!state || event.pointerId !== state.pointerId) return
    finish(false)
  }

  function onPointerCancel(event: PointerEvent) {
    if (!state || event.pointerId !== state.pointerId) return
    finish(true)
  }

  function onBlur() {
    finish(false)
  }

  function onKeyDown(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !state) return
    event.preventDefault()
    event.stopPropagation()
    finish(true)
  }

  function start(event: PointerEvent) {
    if (!options.enabled()) return
    if (event.button !== 0 || !event.isPrimary || event.pointerType === 'touch') return
    const target = event.target as HTMLElement | null
    if (!target || target.closest(interactiveSelector)) return
    const library = event.currentTarget as HTMLElement | null
    if (!library) return

    clearSuppress()
    reset()
    const libRect = library.getBoundingClientRect()
    const mode: 'replace' | 'add' | 'toggle' =
      event.ctrlKey || event.metaKey ? 'toggle' : event.shiftKey ? 'add' : 'replace'
    const base = new Set(options.selectedIds())

    state = {
      pointerId: event.pointerId,
      library,
      viewport: findViewport(library),
      anchorX: clamp(event.clientX - libRect.left, 0, Math.max(0, libRect.width)),
      anchorY: clamp(event.clientY - libRect.top, 0, Math.max(0, libRect.height)),
      startClientX: event.clientX,
      startClientY: event.clientY,
      curClientX: event.clientX,
      curClientY: event.clientY,
      mode,
      base,
      wasSelecting: options.selecting(),
      moved: false,
    }
    window.addEventListener('pointermove', onPointerMove)
    window.addEventListener('pointerup', onPointerUp)
    window.addEventListener('pointercancel', onPointerCancel)
    window.addEventListener('keydown', onKeyDown, true)
    window.addEventListener('blur', onBlur)
  }

  function afterMarquee(event: MouseEvent) {
    if (!suppressClick) return
    clearSuppress()
    event.preventDefault()
    event.stopPropagation()
  }

  function cancel() {
    if (!state) return
    finish(true)
  }

  onBeforeUnmount(() => {
    clearSuppress()
    reset()
  })

  return {
    rect: readonly(rect),
    active: readonly(active),
    start,
    afterMarquee,
    cancel,
  }
}
