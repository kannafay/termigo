import { nextTick, onBeforeUnmount, shallowRef, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'
import { Events, System } from '@wailsio/runtime'
import { EditorWindows } from '../desktop'
import { computeDropSlot } from './tabDrop.ts'
import type { Tab } from './useTabs'

export { computeDropSlot }

type ElementRef = Readonly<Ref<HTMLElement | null>>

export type CrossWindowDragOptions = {
  windowId: MaybeRefOrGetter<string>
  /** In detached windows with 1 tab, dragging that tab moves the native window directly. */
  allowWindowDrag?: boolean
  onSelect?: (key: number) => void
  blockReason?: (key: number) => string | undefined
  onBlocked?: (reason: string) => void
  onLiveDetach: (key: number, tabGrabX: number, tabGrabY: number) => Promise<void> | void
}

export function resolveTrackDropSlot(track: HTMLElement | null, localX: number) {
  if (!track) return { index: 0, indicatorX: 0 }
  const trackRect = track.getBoundingClientRect()
  const items = Array.from(track.querySelectorAll<HTMLElement>('.session:not([inert])'), (el) => {
    const r = el.getBoundingClientRect()
    return { left: r.left, width: r.width }
  })
  return computeDropSlot(items, trackRect.left, localX)
}

type LocalDrag = {
  id: number
  key: number
  handle: HTMLElement
  items: HTMLElement[]
  from: number
  to: number
  startX: number
  startY: number
  tabGrabX: number
  tabGrabY: number
  x: number
  y: number
  scroll: number
  barTop: number
  barBottom: number
  started: boolean
  singleWindowMode: boolean
  blockedNotified: boolean
}

type DockedDrag = {
  key: number
  items: HTMLElement[]
  from: number
  to: number
  tabGrabX: number
  tabGrabY: number
  localX: number
}

type PendingDocked = {
  key: number
  localX: number
  tabGrabX: number
  tabGrabY: number
  ended: boolean
  commitEnd: boolean
  detached: boolean
  detachGrabX: number
  detachGrabY: number
}

export function useTabDrag(
  list: ElementRef,
  track: ElementRef,
  tabs: () => Tab[],
  move: (key: number, index: number) => void,
  cross?: CrossWindowDragOptions,
) {
  const dragging = shallowRef(false)
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  let local: LocalDrag | undefined
  let docked: DockedDrag | undefined
  let pendingDocked: PendingDocked | undefined
  let nativeWindowDragging = false
  let frame = 0
  let dockedFrame = 0
  let suppressClick = false

  function crossEnabled() {
    return !!cross && System.IsDesktop()
  }

  function currentWindowId() {
    return cross ? toValue(cross.windowId) : ''
  }

  function outsideTabStrip(d: LocalDrag, clientX: number, clientY: number) {
    return (
      clientY < d.barTop - 44 ||
      clientY > d.barBottom + 56 ||
      clientX < -48 ||
      clientX > window.innerWidth + 48
    )
  }

  function start(event: PointerEvent, key: number) {
    if (!event.isPrimary || event.button !== 0 || local || docked || pendingDocked || nativeWindowDragging) return
    if (!list.value || !track.value) return
    suppressClick = false
    const currentTabs = tabs()
    const canCross = crossEnabled()
    if ((currentTabs.length < 2 && !canCross) || (event.target as Element).closest('.icon-btn, .tab-rename')) return
    const items = Array.from(track.value.querySelectorAll<HTMLElement>('.session:not([inert])'))
    const tab = event.currentTarget as HTMLElement
    const from = items.indexOf(tab)
    if (from < 0) return
    event.preventDefault()
    // Match Chrome: pressing a tab activates it immediately so the dragged tab
    // always carries the seamless active curved surface.
    cross?.onSelect?.(key)
    const handle = (event.target as Element).closest('button') ?? tab
    handle.setPointerCapture(event.pointerId)
    const barRect = list.value.getBoundingClientRect()
    const tabRect = tab.getBoundingClientRect()
    local = {
      id: event.pointerId,
      key,
      handle,
      items,
      from,
      to: from,
      startX: event.clientX,
      startY: event.clientY,
      tabGrabX: Math.max(16, Math.min(tabRect.width - 16, event.clientX - tabRect.left)),
      tabGrabY: Math.max(8, Math.min(barRect.height - 4, event.clientY - barRect.top)),
      x: event.clientX,
      y: event.clientY,
      scroll: list.value.scrollLeft,
      barTop: barRect.top,
      barBottom: barRect.bottom,
      started: false,
      singleWindowMode: canCross && !!cross?.allowWindowDrag && currentTabs.length === 1,
      blockedNotified: false,
    }
    window.addEventListener('blur', cancel)
    window.addEventListener('keydown', escape, true)
  }

  function applySliding(
    items: HTMLElement[],
    from: number,
    desiredLeft: number,
    prevTo: number,
  ): number {
    if (items.length < 2) return from
    const tab = items[from]!
    const width = tab.offsetWidth
    const first = items[0]!.offsetLeft
    const last = items.at(-1)!
    const next = Math.max(first, Math.min(desiredLeft, last.offsetLeft + last.offsetWidth - width))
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
    if (to === prevTo) return prevTo
    items.forEach((item, i) => {
      if (i === from) return
      const shift = i >= to && i < from ? width : i <= to && i > from ? -width : 0
      item.style.translate = shift + 'px'
    })
    return to
  }

  function previewLocal() {
    const el = list.value
    if (!local || !el || !local.started) return
    const { items, from, x, startX, scroll } = local
    const tab = items[from]!
    const desiredLeft = tab.offsetLeft + x - startX + el.scrollLeft - scroll
    local.to = applySliding(items, from, desiredLeft, local.to)
  }

  function tickLocal() {
    frame = 0
    const el = list.value
    if (!local || !el || !local.started) return
    const { left, right } = el.getBoundingClientRect()
    const distance = Math.min(0, local.x - left - 28) + Math.max(0, local.x - right + 28)
    const previous = el.scrollLeft
    if (distance) el.scrollLeft += Math.max(-16, Math.min(distance / 2, 16))
    previewLocal()
    if (el.scrollLeft !== previous) frame = requestAnimationFrame(tickLocal)
  }

  function previewDocked() {
    const el = list.value
    const trackEl = track.value
    if (!docked || !el || !trackEl) return
    const trackRect = trackEl.getBoundingClientRect()
    const desiredLeft = docked.localX - trackRect.left - docked.tabGrabX
    docked.to = applySliding(docked.items, docked.from, desiredLeft, docked.to)
  }

  function tickDocked() {
    dockedFrame = 0
    const el = list.value
    if (!docked || !el) return
    const { left, right } = el.getBoundingClientRect()
    const distance = Math.min(0, docked.localX - left - 28) + Math.max(0, docked.localX - right + 28)
    const previous = el.scrollLeft
    if (distance) el.scrollLeft += Math.max(-16, Math.min(distance / 2, 16))
    previewDocked()
    if (el.scrollLeft !== previous) dockedFrame = requestAnimationFrame(tickDocked)
  }

  function cleanupLocalDom(current: LocalDrag) {
    cancelAnimationFrame(frame)
    frame = 0
    window.removeEventListener('blur', cancel)
    window.removeEventListener('keydown', escape, true)
    if (current.handle.hasPointerCapture(current.id)) current.handle.releasePointerCapture(current.id)
    delete current.items[current.from]?.dataset.dragging
    for (const item of current.items) item.style.removeProperty('translate')
  }

  function triggerLiveDetach(current: LocalDrag): boolean {
    if (!cross) return false
    const reason = cross.blockReason?.(current.key)
    if (reason) {
      if (!current.blockedNotified) {
        current.blockedNotified = true
        cross.onBlocked?.(reason)
      }
      return false
    }
    local = undefined
    cleanupLocalDom(current)
    dragging.value = false
    suppressClick = true
    void cross.onLiveDetach(current.key, current.tabGrabX, current.tabGrabY)
    return true
  }

  function update(event: PointerEvent) {
    if (!local || event.pointerId !== local.id) return
    local.x = event.clientX
    local.y = event.clientY

    if (!local.started) {
      const dist = Math.hypot(local.x - local.startX, local.y - local.startY)
      if (dist < 5) return
      suppressClick = true

      if (local.singleWindowMode && cross) {
        const current = local
        local = undefined
        cleanupLocalDom(current)
        const winId = currentWindowId()
        if (!winId) return
        const canMerge = !cross.blockReason?.(current.key)
        nativeWindowDragging = true
        dragging.value = true
        void EditorWindows.BeginWindowDrag({
          windowId: winId,
          tabGrabX: current.tabGrabX,
          tabGrabY: current.tabGrabY,
          clientWidth: window.innerWidth,
          canMerge,
        }).catch(() => {
          nativeWindowDragging = false
          dragging.value = false
        })
        return
      }

      if (crossEnabled() && outsideTabStrip(local, local.x, local.y)) {
        if (triggerLiveDetach(local)) return
      }

      local.started = true
      dragging.value = true
      local.items[local.from]!.dataset.dragging = ''
      if (local.items.length >= 2 && !frame) frame = requestAnimationFrame(tickLocal)
      return
    }

    if (crossEnabled() && outsideTabStrip(local, local.x, local.y)) {
      if (triggerLiveDetach(local)) return
    }
    if (!frame) frame = requestAnimationFrame(tickLocal)
  }

  function flipSettle(items: HTMLElement[], before: number[]) {
    if (reduced.matches) return
    void nextTick(() => {
      items.forEach((item, i) => {
        const delta = before[i]! - item.getBoundingClientRect().left
        if (item.isConnected && Math.abs(delta) >= 1)
          item.animate([{ translate: delta + 'px' }, { translate: '0px' }], {
            duration: 140,
            easing: 'cubic-bezier(0.2, 0.75, 0.3, 1)',
          })
      })
    })
  }

  function finishLocal(commit: boolean) {
    if (!local) return
    const current = local
    local = undefined
    const wasStarted = current.started
    const before = wasStarted ? current.items.map((item) => item.getBoundingClientRect().left) : []
    cleanupLocalDom(current)
    dragging.value = false
    if (!wasStarted) return

    const restoreScroll = !commit && list.value?.scrollLeft !== current.scroll
    if (commit) move(current.key, current.to)
    else if (list.value) list.value.scrollLeft = current.scroll
    if (!restoreScroll) flipSettle(current.items, before)
  }

  function cleanupDockedDom(current: DockedDrag) {
    cancelAnimationFrame(dockedFrame)
    dockedFrame = 0
    delete current.items[current.from]?.dataset.dragging
    for (const item of current.items) item.style.removeProperty('translate')
  }

  function finishDocked(commit: boolean) {
    if (pendingDocked) {
      pendingDocked.ended = true
      pendingDocked.commitEnd = commit
      return
    }
    if (!docked) return
    const current = docked
    docked = undefined
    const before = current.items.map((item) => item.getBoundingClientRect().left)
    cleanupDockedDom(current)
    dragging.value = false
    if (commit) {
      move(current.key, current.to)
      flipSettle(current.items, before)
    }
  }

  function runDockedDetach(key: number, tabGrabX: number, tabGrabY: number) {
    if (!cross) return
    const reason = cross.blockReason?.(key)
    if (reason) {
      cross.onBlocked?.(reason)
      const winId = currentWindowId()
      if (winId) void EditorWindows.CancelDrag(winId).catch(() => {})
      return
    }
    void cross.onLiveDetach(key, tabGrabX, tabGrabY)
  }

  function startDockedDrag(key: number, localX: number, tabGrabX: number, tabGrabY: number) {
    if (local) finishLocal(false)
    if (docked) finishDocked(true)
    nativeWindowDragging = false

    const pending: PendingDocked = {
      key,
      localX,
      tabGrabX,
      tabGrabY,
      ended: false,
      commitEnd: true,
      detached: false,
      detachGrabX: tabGrabX,
      detachGrabY: tabGrabY,
    }
    pendingDocked = pending
    dragging.value = true

    void nextTick(() => {
      if (pendingDocked !== pending) return
      pendingDocked = undefined

      if (pending.ended) {
        dragging.value = false
        return
      }
      if (pending.detached) {
        dragging.value = false
        runDockedDetach(pending.key, pending.detachGrabX, pending.detachGrabY)
        return
      }

      const trackEl = track.value
      if (!trackEl) {
        dragging.value = false
        return
      }
      const items = Array.from(trackEl.querySelectorAll<HTMLElement>('.session:not([inert])'))
      const from = items.findIndex((el) => Number(el.dataset.tabKey) === pending.key)
      if (from < 0) {
        dragging.value = false
        const winId = currentWindowId()
        if (winId && System.IsDesktop()) void EditorWindows.CancelDrag(winId).catch(() => {})
        return
      }
      for (const el of items) {
        if (!el.style.getPropertyValue('--session-width')) {
          const body = el.querySelector<HTMLElement>('.tab-body')
          if (body) el.style.setProperty('--session-width', `${body.getBoundingClientRect().width}px`)
        }
      }
      docked = {
        key: pending.key,
        items,
        from,
        to: from,
        tabGrabX: pending.tabGrabX,
        tabGrabY: pending.tabGrabY,
        localX: pending.localX,
      }
      items[from]!.dataset.dragging = ''
      if (pending.localX >= 0) {
        previewDocked()
      }
    })
  }

  function resolveInsertIndex(localX: number, fallbackLength: number): number {
    if (localX < 0 || !track.value) return fallbackLength
    return resolveTrackDropSlot(track.value, localX).index
  }

  function release(event: PointerEvent) {
    if (!local || event.pointerId !== local.id) return
    if (event.type === 'pointerup' && local.started) {
      local.x = event.clientX
      previewLocal()
    }
    finishLocal(event.type === 'pointerup')
  }

  function cancel() {
    if (local) finishLocal(false)
    if (docked || pendingDocked) {
      const winId = currentWindowId()
      finishDocked(true)
      if (winId && System.IsDesktop()) void EditorWindows.CancelDrag(winId).catch(() => {})
    }
    if (nativeWindowDragging) {
      nativeWindowDragging = false
      dragging.value = false
    }
  }

  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !dragging.value) return
    event.stopPropagation()
    cancel()
  }

  function afterDrag(event: MouseEvent) {
    if (suppressClick && event.detail) event.stopPropagation()
  }

  const stopDockedMove = Events.On('tab-drag:docked-move', ({ data }) => {
    const payload = data as { windowId?: string; localX?: number } | undefined
    if (!payload || payload.windowId !== currentWindowId() || typeof payload.localX !== 'number') return
    if (pendingDocked) {
      pendingDocked.localX = payload.localX
      return
    }
    if (!docked) return
    docked.localX = payload.localX
    if (!dockedFrame) dockedFrame = requestAnimationFrame(tickDocked)
  })

  const stopDockedDetach = Events.On('tab-drag:docked-detach', ({ data }) => {
    const payload = data as { windowId?: string; tabGrabX?: number; tabGrabY?: number } | undefined
    if (!payload || payload.windowId !== currentWindowId()) return
    if (pendingDocked) {
      pendingDocked.detached = true
      pendingDocked.detachGrabX = payload.tabGrabX ?? pendingDocked.tabGrabX
      pendingDocked.detachGrabY = payload.tabGrabY ?? pendingDocked.tabGrabY
      return
    }
    if (!docked) {
      const winId = currentWindowId()
      if (winId && System.IsDesktop()) void EditorWindows.CancelDrag(winId).catch(() => {})
      return
    }
    const current = docked
    docked = undefined
    cleanupDockedDom(current)
    dragging.value = false
    runDockedDetach(current.key, payload.tabGrabX ?? current.tabGrabX, payload.tabGrabY ?? current.tabGrabY)
  })

  const stopDockedEnd = Events.On('tab-drag:docked-end', ({ data }) => {
    const payload = data as { windowId?: string; commit?: boolean } | undefined
    if (!payload || payload.windowId !== currentWindowId()) return
    finishDocked(payload.commit !== false)
  })

  const stopDragEnded = Events.On('tab-drag:ended', ({ data }) => {
    const payload = data as { windowId?: string } | undefined
    if (!payload || payload.windowId !== currentWindowId()) return
    if (nativeWindowDragging) {
      nativeWindowDragging = false
      dragging.value = false
    }
  })

  watch(tabs, () => {
    if (local) finishLocal(false)
    if (docked && !tabs().some((tab) => tab.key === docked!.key)) {
      const winId = currentWindowId()
      finishDocked(false)
      if (winId && System.IsDesktop()) void EditorWindows.CancelDrag(winId).catch(() => {})
    }
  }, { flush: 'sync' })

  onBeforeUnmount(() => {
    stopDockedMove()
    stopDockedDetach()
    stopDockedEnd()
    stopDragEnded()
    cancel()
  })

  return { dragging, start, update, release, afterDrag, startDockedDrag, resolveInsertIndex }
}
