import { nextTick, onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import type { Tab } from './useTabs'

type ElementRef = Readonly<Ref<HTMLElement | null>>
type Drag = {
  id: number
  key: number
  handle: HTMLElement
  items: HTMLElement[]
  from: number
  to: number
  start: number
  x: number
  scroll: number
}

export function useTabDrag(
  list: ElementRef,
  track: ElementRef,
  tabs: () => Tab[],
  move: (key: number, index: number) => void,
) {
  const dragging = shallowRef(false)
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  let drag: Drag | undefined
  let frame = 0
  let suppressClick = false

  function start(event: PointerEvent, key: number) {
    if (!event.isPrimary || event.button !== 0 || drag || !list.value || !track.value) return
    suppressClick = false
    if (tabs().length < 2 || (event.target as Element).closest('.icon-btn, .tab-rename')) return
    const items = Array.from(track.value.querySelectorAll<HTMLElement>('.session:not([inert])'))
    const tab = event.currentTarget as HTMLElement
    const from = items.indexOf(tab)
    if (from < 0) return
    event.preventDefault()
    const handle = (event.target as Element).closest('button') ?? tab
    handle.setPointerCapture(event.pointerId)
    drag = {
      id: event.pointerId,
      key,
      handle,
      items,
      from,
      to: from,
      start: event.clientX,
      x: event.clientX,
      scroll: list.value.scrollLeft,
    }
    window.addEventListener('blur', cancel)
    window.addEventListener('keydown', escape, true)
  }

  // Preview with translations only. The order used by Close Right changes on drop.
  function preview() {
    const el = list.value
    if (!drag || !el) return
    const { items, from, x, start, scroll } = drag
    const tab = items[from]!
    const width = tab.offsetWidth
    const first = items[0]!.offsetLeft
    const last = items.at(-1)!
    const left = tab.offsetLeft + x - start + el.scrollLeft - scroll
    const next = Math.max(first, Math.min(left, last.offsetLeft + last.offsetWidth - width))
    let to = from
    for (const [i, item] of items.entries()) {
      const middle = item.offsetLeft + item.offsetWidth / 2
      if (i < from && next < middle) {
        to = i
        break
      }
      if (i > from && next + width > middle) to = i
    }
    tab.style.translate = next - tab.offsetLeft + 'px'
    if (to === drag.to) return
    drag.to = to
    items.forEach((item, i) => {
      if (i === from) return
      const shift = i >= to && i < from ? width : i <= to && i > from ? -width : 0
      item.style.translate = shift + 'px'
    })
  }

  function tick() {
    frame = 0
    const el = list.value
    if (!drag || !el) return
    const { left, right } = el.getBoundingClientRect()
    const distance = Math.min(0, drag.x - left - 28) + Math.max(0, drag.x - right + 28)
    const previous = el.scrollLeft
    if (distance) el.scrollLeft += Math.max(-16, Math.min(distance / 2, 16))
    preview()
    if (el.scrollLeft !== previous) frame = requestAnimationFrame(tick)
  }

  function update(event: PointerEvent) {
    if (!drag || event.pointerId !== drag.id) return
    drag.x = event.clientX
    if (!dragging.value && Math.abs(drag.x - drag.start) < 5) return
    if (!dragging.value) {
      dragging.value = true
      suppressClick = true
      drag.items[drag.from]!.dataset.dragging = ''
    }
    if (!frame) frame = requestAnimationFrame(tick)
  }

  function finish(commit: boolean) {
    if (!drag) return
    const { handle, id, items, key, from, to, scroll } = drag
    drag = undefined
    cancelAnimationFrame(frame)
    frame = 0
    window.removeEventListener('blur', cancel)
    window.removeEventListener('keydown', escape, true)
    if (handle.hasPointerCapture(id)) handle.releasePointerCapture(id)
    if (!dragging.value) return
    dragging.value = false
    const restoreScroll = !commit && list.value?.scrollLeft !== scroll
    const before = items.map((item) => item.getBoundingClientRect().left)
    delete items[from]!.dataset.dragging
    for (const item of items) item.style.removeProperty('translate')
    if (commit) move(key, to)
    else if (list.value) list.value.scrollLeft = scroll
    if (reduced.matches || restoreScroll) return
    void nextTick(() => {
      items.forEach((item, i) => {
        const delta = before[i]! - item.getBoundingClientRect().left
        if (item.isConnected && Math.abs(delta) >= 1)
          item.animate([{ translate: delta + 'px' }, { translate: '0px' }], {
            duration: 135,
            easing: 'cubic-bezier(0.2, 0.75, 0.3, 1)',
          })
      })
    })
  }

  function release(event: PointerEvent) {
    if (!drag || event.pointerId !== drag.id) return
    if (event.type === 'pointerup' && dragging.value) {
      drag.x = event.clientX
      preview()
    }
    finish(event.type === 'pointerup')
  }
  function cancel() {
    finish(false)
  }
  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !dragging.value) return
    event.stopPropagation()
    cancel()
  }
  function afterDrag(event: MouseEvent) {
    if (suppressClick && event.detail) event.stopPropagation()
  }

  watch(tabs, cancel, { flush: 'sync' })
  onBeforeUnmount(cancel)
  return { dragging, start, update, release, afterDrag }
}
