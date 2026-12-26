import { onBeforeUnmount, readonly, shallowRef } from 'vue'
import type { Host } from '../desktop'
import {
  computeGroupReorder,
  computeHostReorder,
  type HostDropTarget,
  type HostOrderEntry,
} from '../hosts/order.ts'

export type DragGhost =
  | { kind: 'group'; group: string; count: number; x: number; y: number; width: number }
  | { kind: 'host'; host: Host; x: number; y: number; width: number }

export interface DropLine {
  top: number
  left: number
  width: number
}

interface HostDragOptions {
  enabled: () => boolean
  view: () => 'hosts' | 'favorites'
  hosts: () => readonly Host[]
  groups: () => readonly string[]
  isGroupFolded: (group: string) => boolean
  expandGroup: (group: string) => void
  onReorderGroups: (groups: string[]) => void
  onReorderHosts: (order: HostOrderEntry[]) => void
}

type PendingDrag =
  | {
      kind: 'group'
      pointerId: number
      group: string
      count: number
      startX: number
      startY: number
      x: number
      y: number
      offsetX: number
      offsetY: number
      width: number
      library: HTMLElement
      viewport: HTMLElement | null
    }
  | {
      kind: 'host'
      pointerId: number
      host: Host
      startX: number
      startY: number
      x: number
      y: number
      offsetX: number
      offsetY: number
      width: number
      library: HTMLElement
      viewport: HTMLElement | null
    }

const dragThreshold = 5
const scrollEdge = 36
const hoverExpandDelay = 450

function clamp(value: number, min: number, max: number) {
  return Math.max(min, Math.min(max, value))
}

function findViewport(library: HTMLElement): HTMLElement | null {
  return library.closest<HTMLElement>('[data-overlayscrollbars-viewport]') ?? library.parentElement
}

export function useHostDrag(options: HostDragOptions) {
  const dragging = shallowRef(false)
  const draggedGroup = shallowRef<string | null>(null)
  const draggedHostId = shallowRef<string | null>(null)
  const dropIntoGroup = shallowRef<string | null>(null)
  const dropLine = shallowRef<DropLine | null>(null)
  const ghost = shallowRef<DragGhost | null>(null)

  let pending: PendingDrag | undefined
  let nextGroups: string[] | null = null
  let nextHosts: HostOrderEntry[] | null = null
  let frame = 0
  let suppressClick = false
  let expandTimer: number | undefined
  let expandTarget: string | null = null

  function clearExpandTimer() {
    if (expandTimer !== undefined) {
      window.clearTimeout(expandTimer)
      expandTimer = undefined
    }
    expandTarget = null
  }

  function scheduleExpand(group: string) {
    if (expandTarget === group) return
    clearExpandTimer()
    expandTarget = group
    expandTimer = window.setTimeout(() => {
      expandTimer = undefined
      if (!pending || pending.kind !== 'host' || !dragging.value) return
      options.expandGroup(group)
      requestAnimationFrame(() => updateTarget())
    }, hoverExpandDelay)
  }

  function updateGroupTarget(state: Extract<PendingDrag, { kind: 'group' }>) {
    nextHosts = null
    dropIntoGroup.value = null
    const libRect = state.library.getBoundingClientRect()
    const sections = Array.from(state.library.querySelectorAll<HTMLElement>('section[data-group-section]')).filter(
      (section) => !!section.dataset.groupSection,
    )
    if (sections.length < 2) {
      nextGroups = null
      dropLine.value = null
      return
    }
    let targetIndex = sections.length
    for (let i = 0; i < sections.length; i++) {
      const rect = sections[i]!.getBoundingClientRect()
      if (state.y < rect.top + rect.height / 2) {
        targetIndex = i
        break
      }
    }
    const candidate = computeGroupReorder(options.groups(), state.group, targetIndex)
    nextGroups = candidate
    if (!candidate) {
      dropLine.value = null
      return
    }
    let lineTop: number
    if (targetIndex === 0) {
      lineTop = sections[0]!.getBoundingClientRect().top - libRect.top - 1
    } else if (targetIndex >= sections.length) {
      lineTop = sections[sections.length - 1]!.getBoundingClientRect().bottom - libRect.top + 1
    } else {
      const prev = sections[targetIndex - 1]!.getBoundingClientRect()
      const curr = sections[targetIndex]!.getBoundingClientRect()
      lineTop = (prev.bottom + curr.top) / 2 - libRect.top
    }
    dropLine.value = { top: lineTop, left: 4, width: Math.max(24, libRect.width - 8) }
  }

  function updateHostTarget(state: Extract<PendingDrag, { kind: 'host' }>) {
    nextGroups = null
    const libRect = state.library.getBoundingClientRect()
    const inFavorites = options.view() === 'favorites'

    if (inFavorites) {
      clearExpandTimer()
      dropIntoGroup.value = null
      const rows = Array.from(state.library.querySelectorAll<HTMLElement>('.host-item[data-host-id]'))
      if (rows.length < 2) {
        nextHosts = null
        dropLine.value = null
        return
      }
      const hit = closestRow(rows, state.y)
      if (!hit) {
        nextHosts = null
        dropLine.value = null
        return
      }
      const target: HostDropTarget = {
        kind: hit.before ? 'before' : 'after',
        hostId: hit.id,
        group: '',
      }
      const candidate = computeHostReorder(options.hosts(), state.host.id, target, true)
      nextHosts = candidate
      dropLine.value = candidate
        ? {
            top: (hit.before ? hit.rect.top - 1 : hit.rect.bottom + 1) - libRect.top,
            left: 6,
            width: Math.max(24, libRect.width - 12),
          }
        : null
      return
    }

    const sections = Array.from(state.library.querySelectorAll<HTMLElement>('section[data-group-section]'))
    let hoveredSection: HTMLElement | undefined
    for (const section of sections) {
      const rect = section.getBoundingClientRect()
      if (state.y >= rect.top - 2 && state.y <= rect.bottom + 2) {
        hoveredSection = section
        break
      }
    }

    // Dragging a grouped host into the open space below all folders moves it out to root (ungrouped).
    const hasUngrouped = sections.some((section) => section.dataset.groupSection === '')
    if (!hoveredSection && sections.length) {
      const lastRect = sections[sections.length - 1]!.getBoundingClientRect()
      if (!hasUngrouped && state.host.group !== '' && state.y > lastRect.bottom + 6) {
        clearExpandTimer()
        const target: HostDropTarget = { kind: 'into-group', group: '', position: 'end' }
        const candidate = computeHostReorder(options.hosts(), state.host.id, target, false)
        nextHosts = candidate
        dropIntoGroup.value = null
        dropLine.value = candidate
          ? {
              top: lastRect.bottom - libRect.top + 4,
              left: 6,
              width: Math.max(24, libRect.width - 12),
            }
          : null
        return
      }
      hoveredSection =
        state.y < sections[0]!.getBoundingClientRect().top ? sections[0] : sections[sections.length - 1]
    }

    if (hoveredSection) {
      const group = hoveredSection.dataset.groupSection ?? ''
      const header = hoveredSection.querySelector<HTMLElement>('.group-header')
      const headerRect = header?.getBoundingClientRect()
      const folded = !!group && options.isGroupFolded(group)
      const visibleRows = folded
        ? []
        : Array.from(hoveredSection.querySelectorAll<HTMLElement>('.host-item[data-host-id]'))

      if (folded && headerRect && state.y >= headerRect.top - 2 && state.y <= headerRect.bottom + 4) {
        const target: HostDropTarget = { kind: 'into-group', group, position: 'end' }
        const candidate = computeHostReorder(options.hosts(), state.host.id, target, false)
        nextHosts = candidate
        dropLine.value = null
        dropIntoGroup.value = candidate ? group : null
        scheduleExpand(group)
        return
      }

      clearExpandTimer()

      if (!visibleRows.length) {
        const target: HostDropTarget = { kind: 'into-group', group, position: 'end' }
        const candidate = computeHostReorder(options.hosts(), state.host.id, target, false)
        nextHosts = candidate
        dropLine.value = null
        dropIntoGroup.value = candidate ? group : null
        return
      }

      if (headerRect && state.y >= headerRect.top && state.y <= headerRect.bottom) {
        const target: HostDropTarget = { kind: 'into-group', group, position: 'start' }
        const candidate = computeHostReorder(options.hosts(), state.host.id, target, false)
        nextHosts = candidate
        dropIntoGroup.value = null
        dropLine.value = candidate
          ? {
              top: headerRect.bottom - libRect.top,
              left: 16,
              width: Math.max(24, libRect.width - 22),
            }
          : null
        return
      }

      const hit = closestRow(visibleRows, state.y)
      if (hit) {
        const target: HostDropTarget = {
          kind: hit.before ? 'before' : 'after',
          hostId: hit.id,
          group,
        }
        const candidate = computeHostReorder(options.hosts(), state.host.id, target, false)
        nextHosts = candidate
        dropIntoGroup.value = null
        dropLine.value = candidate
          ? {
              top: (hit.before ? hit.rect.top - 1 : hit.rect.bottom + 1) - libRect.top,
              left: Math.max(6, hit.rect.left - libRect.left + 4),
              width: Math.max(24, hit.rect.width - 8),
            }
          : null
        return
      }
    }

    clearExpandTimer()
    nextHosts = null
    dropIntoGroup.value = null
    dropLine.value = null
  }

  function closestRow(rows: HTMLElement[], clientY: number) {
    let best: { id: string; rect: DOMRect; distance: number; before: boolean } | undefined
    for (const row of rows) {
      const id = row.dataset.hostId
      if (!id) continue
      const rect = row.getBoundingClientRect()
      const mid = rect.top + rect.height / 2
      const distance = clientY >= rect.top && clientY <= rect.bottom ? 0 : Math.abs(clientY - mid)
      if (!best || distance < best.distance) {
        best = { id, rect, distance, before: clientY < mid }
      }
    }
    return best
  }

  function updateGhost(state: PendingDrag) {
    const x = state.x - state.offsetX
    const y = state.y - state.offsetY
    if (state.kind === 'group') {
      ghost.value = { kind: 'group', group: state.group, count: state.count, x, y, width: state.width }
    } else {
      ghost.value = { kind: 'host', host: state.host, x, y, width: state.width }
    }
  }

  function updateTarget() {
    if (!pending || !dragging.value) return
    updateGhost(pending)
    if (pending.kind === 'group') updateGroupTarget(pending)
    else updateHostTarget(pending)
  }

  function tick() {
    frame = 0
    if (!pending || !dragging.value) return
    const vp = pending.viewport
    let scrolled = false
    if (vp && vp.scrollHeight > vp.clientHeight) {
      const rect = vp.getBoundingClientRect()
      let delta = 0
      if (pending.y < rect.top + scrollEdge) {
        delta = -clamp((rect.top + scrollEdge - pending.y) / 3, 2, 14)
      } else if (pending.y > rect.bottom - scrollEdge) {
        delta = clamp((pending.y - (rect.bottom - scrollEdge)) / 3, 2, 14)
      }
      if (delta) {
        const before = vp.scrollTop
        vp.scrollTop += delta
        scrolled = vp.scrollTop !== before
      }
    }
    updateTarget()
    if (scrolled) frame = requestAnimationFrame(tick)
  }

  function onPointerMove(event: PointerEvent) {
    if (!pending || event.pointerId !== pending.pointerId) return
    pending.x = event.clientX
    pending.y = event.clientY
    if (!dragging.value) {
      if (Math.hypot(pending.x - pending.startX, pending.y - pending.startY) < dragThreshold) return
      dragging.value = true
      suppressClick = true
      document.getSelection()?.removeAllRanges()
      if (pending.kind === 'group') draggedGroup.value = pending.group
      else draggedHostId.value = pending.host.id
    }
    event.preventDefault()
    if (!frame) frame = requestAnimationFrame(tick)
  }

  function finish(commit: boolean) {
    if (!pending) return
    const wasDragging = dragging.value
    const groupOrder = nextGroups
    const hostOrder = nextHosts
    pending = undefined
    nextGroups = null
    nextHosts = null
    clearExpandTimer()
    cancelAnimationFrame(frame)
    frame = 0
    window.removeEventListener('pointermove', onPointerMove)
    window.removeEventListener('pointerup', onPointerUp)
    window.removeEventListener('pointercancel', onCancel)
    window.removeEventListener('blur', onCancel)
    window.removeEventListener('keydown', onEscape, true)
    dragging.value = false
    draggedGroup.value = null
    draggedHostId.value = null
    dropIntoGroup.value = null
    dropLine.value = null
    ghost.value = null
    if (!wasDragging) return
    if (commit) {
      if (groupOrder) options.onReorderGroups(groupOrder)
      else if (hostOrder) options.onReorderHosts(hostOrder)
    }
    // Reset click suppression on next macrotask if the browser did not emit a click.
    window.setTimeout(() => {
      suppressClick = false
    }, 0)
  }

  function onPointerUp(event: PointerEvent) {
    if (!pending || event.pointerId !== pending.pointerId) return
    if (dragging.value) {
      pending.x = event.clientX
      pending.y = event.clientY
      updateTarget()
    }
    finish(true)
  }

  function onCancel() {
    finish(false)
  }

  function onEscape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !dragging.value) return
    event.stopPropagation()
    event.preventDefault()
    finish(false)
  }

  function attachWindowListeners() {
    window.addEventListener('pointermove', onPointerMove)
    window.addEventListener('pointerup', onPointerUp)
    window.addEventListener('pointercancel', onCancel)
    window.addEventListener('blur', onCancel)
    window.addEventListener('keydown', onEscape, true)
  }

  function startGroupDrag(event: PointerEvent, group: string, count: number) {
    if (!event.isPrimary || event.button !== 0 || pending || !options.enabled()) return
    if (!group || options.view() !== 'hosts' || options.groups().length < 2) return
    const target = event.target as Element | null
    if (!target || target.closest('.icon-btn, .group-end, [role="menu"]')) return
    const header = event.currentTarget as HTMLElement
    const library = header.closest<HTMLElement>('.library')
    if (!library) return
    suppressClick = false
    const rect = header.getBoundingClientRect()
    pending = {
      kind: 'group',
      pointerId: event.pointerId,
      group,
      count,
      startX: event.clientX,
      startY: event.clientY,
      x: event.clientX,
      y: event.clientY,
      offsetX: event.clientX - rect.left,
      offsetY: event.clientY - rect.top,
      width: rect.width,
      library,
      viewport: findViewport(library),
    }
    attachWindowListeners()
  }

  function startHostDrag(event: PointerEvent, host: Host) {
    if (!event.isPrimary || event.button !== 0 || pending || !options.enabled()) return
    const target = event.target as Element | null
    if (!target || target.closest('.icon-btn, .more, .host-sessions, [role="menu"]')) return
    const row = event.currentTarget as HTMLElement
    const library = row.closest<HTMLElement>('.library')
    if (!library) return
    if (options.view() === 'favorites' && options.hosts().filter((h) => h.favorite).length < 2) return
    if (options.view() === 'hosts' && options.hosts().length < 2 && options.groups().length < 1) return
    suppressClick = false
    const rect = row.getBoundingClientRect()
    pending = {
      kind: 'host',
      pointerId: event.pointerId,
      host,
      startX: event.clientX,
      startY: event.clientY,
      x: event.clientX,
      y: event.clientY,
      offsetX: event.clientX - rect.left,
      offsetY: event.clientY - rect.top,
      width: rect.width,
      library,
      viewport: findViewport(library),
    }
    attachWindowListeners()
  }

  function afterDrag(event: MouseEvent) {
    if (!suppressClick) return
    suppressClick = false
    event.stopPropagation()
    event.preventDefault()
  }

  onBeforeUnmount(() => finish(false))

  return {
    dragging: readonly(dragging),
    draggedGroup: readonly(draggedGroup),
    draggedHostId: readonly(draggedHostId),
    dropIntoGroup: readonly(dropIntoGroup),
    dropLine: readonly(dropLine),
    ghost: readonly(ghost),
    startGroupDrag,
    startHostDrag,
    afterDrag,
    cancel: onCancel,
  }
}
