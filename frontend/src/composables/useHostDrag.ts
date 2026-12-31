import { computed, nextTick, onBeforeUnmount, readonly, shallowRef } from 'vue'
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

export interface ExternalHostDrag {
  canDrop: () => boolean
  move: (host: Host, point: { x: number; y: number }) => boolean
  drop: (host: Host, point: { x: number; y: number }) => boolean
  end: () => void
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
  externalDrag?: () => ExternalHostDrag | undefined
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
      allowReorder: boolean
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
const hoverExpandDelay = 380

function clamp(value: number, min: number, max: number) {
  return Math.max(min, Math.min(max, value))
}

function findViewport(library: HTMLElement): HTMLElement | null {
  return library.closest<HTMLElement>('[data-overlayscrollbars-viewport]') ?? library.parentElement
}

function transformOffset(el: HTMLElement) {
  const transform = getComputedStyle(el).transform
  if (!transform || transform === 'none') return { x: 0, y: 0 }
  const m = new DOMMatrixReadOnly(transform)
  return { x: m.m41, y: m.m42 }
}

function layoutRect(el: HTMLElement) {
  const rect = el.getBoundingClientRect()
  const self = transformOffset(el)
  const parentSection = el.matches('section[data-group-section]')
    ? null
    : el.closest<HTMLElement>('section[data-group-section]')
  const parent = parentSection ? transformOffset(parentSection) : { x: 0, y: 0 }
  const ox = self.x + parent.x
  const oy = self.y + parent.y
  return {
    top: rect.top - oy,
    bottom: rect.bottom - oy,
    height: rect.height,
    left: rect.left - ox,
    width: rect.width,
  }
}

function applyHostOrder(source: readonly Host[], order: HostOrderEntry[]): Host[] {
  const byId = new Map(source.map((item) => [item.id, item]))
  const next: Host[] = []
  const seen = new Set<string>()
  for (const entry of order) {
    const existing = byId.get(entry.id)
    if (!existing || seen.has(entry.id)) continue
    seen.add(entry.id)
    next.push(existing.group === entry.group ? existing : { ...existing, group: entry.group })
  }
  for (const existing of source) {
    if (!seen.has(existing.id)) next.push(existing)
  }
  return next
}

function sameStringList(a: readonly string[], b: readonly string[]) {
  return a.length === b.length && a.every((v, i) => v === b[i])
}

function sameHostOrder(a: readonly Host[], b: readonly Host[]) {
  return a.length === b.length && a.every((h, i) => h.id === b[i]!.id && h.group === b[i]!.group)
}

export function useHostDrag(options: HostDragOptions) {
  const dragging = shallowRef(false)
  const draggedGroup = shallowRef<string | null>(null)
  const draggedHostId = shallowRef<string | null>(null)
  const dropIntoGroup = shallowRef<string | null>(null)
  const liveGroups = shallowRef<string[] | null>(null)
  const liveHosts = shallowRef<Host[] | null>(null)
  const ghost = shallowRef<DragGhost | null>(null)

  const flipAnimations = new WeakMap<HTMLElement, Animation>()
  let pending: PendingDrag | undefined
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
      void nextTick(() => updateTarget())
    }, hoverExpandDelay)
  }

  function runFlip(
    library: HTMLElement,
    targets: { selector: string; attr: 'groupSection' | 'hostId' }[],
    mutate: () => void,
  ) {
    const reduced =
      typeof window !== 'undefined' &&
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches
    if (reduced) {
      mutate()
      return
    }
    // Always measure sections before nested host items so parent transforms are accounted for once.
    const orderedTargets = [...targets].sort((a, b) =>
      a.attr === b.attr ? 0 : a.attr === 'groupSection' ? -1 : 1,
    )
    const snapshots = orderedTargets.map(({ selector, attr }) => {
      const before = new Map<string, { top: number; left: number }>()
      for (const el of library.querySelectorAll<HTMLElement>(selector)) {
        const key = el.dataset[attr]
        if (key === undefined) continue
        const rect = el.getBoundingClientRect()
        before.set(key, { top: rect.top, left: rect.left })
      }
      return { selector, attr, before }
    })
    mutate()
    void nextTick(() => {
      const matched = snapshots.map((snap) => ({
        ...snap,
        elements: Array.from(library.querySelectorAll<HTMLElement>(snap.selector)),
      }))
      // Cancel existing FLIP transforms before measuring so after-rects reflect pure target layout.
      for (const { elements } of matched) {
        for (const el of elements) {
          const running = flipAnimations.get(el)
          if (running) {
            running.cancel()
            flipAnimations.delete(el)
          }
        }
      }
      const sectionDeltas = new Map<HTMLElement, { dx: number; dy: number }>()
      const pendingAnims: { el: HTMLElement; dx: number; dy: number }[] = []
      for (const { attr, before, elements } of matched) {
        for (const el of elements) {
          const key = el.dataset[attr]
          if (key === undefined) continue
          const prev = before.get(key)
          if (!prev) continue
          const after = el.getBoundingClientRect()
          let dx = prev.left - after.left
          let dy = prev.top - after.top
          if (attr === 'hostId') {
            const parent = el.closest<HTMLElement>('section[data-group-section]')
            const parentDelta = parent ? sectionDeltas.get(parent) : undefined
            if (parentDelta) {
              dx -= parentDelta.dx
              dy -= parentDelta.dy
            }
          }
          if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) continue
          if (attr === 'groupSection') sectionDeltas.set(el, { dx, dy })
          pendingAnims.push({ el, dx, dy })
        }
      }
      for (const { el, dx, dy } of pendingAnims) {
        const anim = el.animate(
          [{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'translate(0, 0)' }],
          { duration: 180, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' },
        )
        flipAnimations.set(el, anim)
        const cleanup = () => {
          if (flipAnimations.get(el) === anim) flipAnimations.delete(el)
        }
        anim.addEventListener('finish', cleanup, { once: true })
        anim.addEventListener('cancel', cleanup, { once: true })
      }
    })
  }

  function insideLibraryX(library: HTMLElement, x: number) {
    const rect = library.getBoundingClientRect()
    return x >= rect.left - 24 && x <= rect.right + 24
  }

  function updateGroupTarget(state: Extract<PendingDrag, { kind: 'group' }>) {
    dropIntoGroup.value = null
    if (!insideLibraryX(state.library, state.x)) {
      if (liveGroups.value) {
        runFlip(
          state.library,
          [{ selector: 'section[data-group-section]', attr: 'groupSection' }],
          () => {
            liveGroups.value = null
          },
        )
      }
      return
    }
    const currentGroups = liveGroups.value ?? [...options.groups()]
    const sections = Array.from(
      state.library.querySelectorAll<HTMLElement>('section[data-group-section]'),
    ).filter((section) => !!section.dataset.groupSection)
    if (sections.length < 2) return

    const from = sections.findIndex((s) => s.dataset.groupSection === state.group)
    if (from < 0) return

    let targetIndex = -1
    for (let i = 0; i < from; i++) {
      const rect = layoutRect(sections[i]!)
      if (state.y < rect.top + rect.height / 2) {
        targetIndex = i
        break
      }
    }
    if (targetIndex < 0) {
      for (let i = sections.length - 1; i > from; i--) {
        const rect = layoutRect(sections[i]!)
        if (state.y > rect.top + rect.height / 2) {
          targetIndex = i + 1
          break
        }
      }
    }
    if (targetIndex < 0) return

    const candidate = computeGroupReorder(currentGroups, state.group, targetIndex)
    if (!candidate) return
    runFlip(
      state.library,
      [{ selector: 'section[data-group-section]', attr: 'groupSection' }],
      () => {
        liveGroups.value = candidate
      },
    )
  }

  function commitLiveHostOrder(
    library: HTMLElement,
    currentHosts: readonly Host[],
    order: HostOrderEntry[],
  ) {
    const next = applyHostOrder(currentHosts, order)
    if (sameHostOrder(currentHosts, next)) return
    runFlip(
      library,
      [
        { selector: 'section[data-group-section]', attr: 'groupSection' },
        { selector: '.host-item[data-host-id]', attr: 'hostId' },
      ],
      () => {
        liveHosts.value = next
      },
    )
  }

  function updateHostTarget(state: Extract<PendingDrag, { kind: 'host' }>) {
    const external = options.externalDrag?.()
    if (external?.canDrop() && external.move(state.host, { x: state.x, y: state.y })) {
      clearExpandTimer()
      dropIntoGroup.value = null
      if (liveHosts.value) {
        runFlip(
          state.library,
          [
            { selector: 'section[data-group-section]', attr: 'groupSection' },
            { selector: '.host-item[data-host-id]', attr: 'hostId' },
          ],
          () => {
            liveHosts.value = null
          },
        )
      }
      return
    }
    if (!state.allowReorder || !insideLibraryX(state.library, state.x)) {
      clearExpandTimer()
      dropIntoGroup.value = null
      if (liveHosts.value) {
        runFlip(
          state.library,
          [
            { selector: 'section[data-group-section]', attr: 'groupSection' },
            { selector: '.host-item[data-host-id]', attr: 'hostId' },
          ],
          () => {
            liveHosts.value = null
          },
        )
      }
      return
    }

    const currentHosts = liveHosts.value ?? [...options.hosts()]
    const currentHost = currentHosts.find((h) => h.id === state.host.id) ?? state.host
    const inFavorites = options.view() === 'favorites'

    if (inFavorites) {
      clearExpandTimer()
      dropIntoGroup.value = null
      const rows = Array.from(state.library.querySelectorAll<HTMLElement>('.host-item[data-host-id]'))
      if (rows.length < 2) return
      const from = rows.findIndex((r) => r.dataset.hostId === state.host.id)
      if (from < 0) return

      let target: HostDropTarget | undefined
      for (let i = 0; i < from; i++) {
        const rect = layoutRect(rows[i]!)
        if (state.y < rect.top + rect.height / 2) {
          target = { kind: 'before', hostId: rows[i]!.dataset.hostId!, group: '' }
          break
        }
      }
      if (!target) {
        for (let i = rows.length - 1; i > from; i--) {
          const rect = layoutRect(rows[i]!)
          if (state.y > rect.top + rect.height / 2) {
            target = { kind: 'after', hostId: rows[i]!.dataset.hostId!, group: '' }
            break
          }
        }
      }
      if (!target) return
      const candidate = computeHostReorder(currentHosts, state.host.id, target, true)
      if (candidate) commitLiveHostOrder(state.library, currentHosts, candidate)
      return
    }

    const sections = Array.from(state.library.querySelectorAll<HTMLElement>('section[data-group-section]'))
    const sectionBoxes = sections.map((section) => ({
      section,
      group: section.dataset.groupSection ?? '',
      rect: layoutRect(section),
    }))
    let hoveredSection: HTMLElement | undefined
    for (const box of sectionBoxes) {
      if (state.y >= box.rect.top && state.y <= box.rect.bottom) {
        hoveredSection = box.section
        break
      }
    }
    // In inter-section gaps (e.g. the 4px margin above ungrouped hosts), keep the
    // dragged host's current section to avoid boundary ping-pong.
    if (!hoveredSection && sectionBoxes.length > 1) {
      for (let i = 0; i < sectionBoxes.length - 1; i++) {
        const above = sectionBoxes[i]!
        const below = sectionBoxes[i + 1]!
        if (state.y > above.rect.bottom && state.y < below.rect.top) {
          if (currentHost.group === above.group) hoveredSection = above.section
          else if (currentHost.group === below.group) hoveredSection = below.section
          else hoveredSection = state.y - above.rect.bottom <= below.rect.top - state.y ? above.section : below.section
          break
        }
      }
    }

    // Dragging a grouped host into the open space below all folders moves it live to root (ungrouped).
    const hasUngrouped = sectionBoxes.some((box) => box.group === '')
    if (!hoveredSection && sectionBoxes.length) {
      const lastRect = sectionBoxes[sectionBoxes.length - 1]!.rect
      if (!hasUngrouped && currentHost.group !== '' && state.y > lastRect.bottom + 6) {
        clearExpandTimer()
        dropIntoGroup.value = null
        const candidate = computeHostReorder(
          currentHosts,
          state.host.id,
          { kind: 'into-group', group: '', position: 'end' },
          false,
        )
        if (candidate) commitLiveHostOrder(state.library, currentHosts, candidate)
        return
      }
      hoveredSection =
        state.y < sectionBoxes[0]!.rect.top ? sectionBoxes[0]!.section : sectionBoxes[sectionBoxes.length - 1]!.section
    }

    if (!hoveredSection) {
      clearExpandTimer()
      dropIntoGroup.value = null
      return
    }

    const group = hoveredSection.dataset.groupSection ?? ''
    const header = hoveredSection.querySelector<HTMLElement>('.group-header')
    const headerRect = header ? layoutRect(header) : undefined
    const folded = !!group && options.isGroupFolded(group)
    const visibleRows = folded
      ? []
      : Array.from(hoveredSection.querySelectorAll<HTMLElement>('.host-item[data-host-id]'))

    // Passing over a folded group highlights it and auto-expands on pause;
    // releasing directly on it drops the host inside.
    if (folded && headerRect && state.y >= headerRect.top && state.y <= headerRect.bottom) {
      dropIntoGroup.value = currentHost.group !== group ? group : null
      scheduleExpand(group)
      return
    }

    clearExpandTimer()
    dropIntoGroup.value = null

    // Expanded empty group: move host live right into it.
    if (!visibleRows.length) {
      if (currentHost.group !== group) {
        const candidate = computeHostReorder(
          currentHosts,
          state.host.id,
          { kind: 'into-group', group, position: 'end' },
          false,
        )
        if (candidate) commitLiveHostOrder(state.library, currentHosts, candidate)
      }
      return
    }

    // Hovering an expanded group header: move host live to top of that group.
    if (headerRect && state.y >= headerRect.top && state.y <= headerRect.bottom) {
      const candidate = computeHostReorder(
        currentHosts,
        state.host.id,
        { kind: 'into-group', group, position: 'start' },
        false,
      )
      if (candidate) commitLiveHostOrder(state.library, currentHosts, candidate)
      return
    }

    const from = visibleRows.findIndex((r) => r.dataset.hostId === state.host.id)
    let target: HostDropTarget | undefined
    if (from >= 0) {
      for (let i = 0; i < from; i++) {
        const rect = layoutRect(visibleRows[i]!)
        if (state.y < rect.top + rect.height / 2) {
          target = { kind: 'before', hostId: visibleRows[i]!.dataset.hostId!, group }
          break
        }
      }
      if (!target) {
        for (let i = visibleRows.length - 1; i > from; i--) {
          const rect = layoutRect(visibleRows[i]!)
          if (state.y > rect.top + rect.height / 2) {
            target = { kind: 'after', hostId: visibleRows[i]!.dataset.hostId!, group }
            break
          }
        }
      }
    } else {
      let best: { id: string; rect: ReturnType<typeof layoutRect>; distance: number } | undefined
      for (const row of visibleRows) {
        const id = row.dataset.hostId
        if (!id) continue
        const rect = layoutRect(row)
        const mid = rect.top + rect.height / 2
        const distance = state.y >= rect.top && state.y <= rect.bottom ? 0 : Math.abs(state.y - mid)
        if (!best || distance < best.distance) best = { id, rect, distance }
      }
      if (best) {
        target = {
          kind: state.y < best.rect.top + best.rect.height / 2 ? 'before' : 'after',
          hostId: best.id,
          group,
        }
      }
    }

    if (!target) return
    const candidate = computeHostReorder(currentHosts, state.host.id, target, false)
    if (candidate) commitLiveHostOrder(state.library, currentHosts, candidate)
  }

  function updateGhost(state: PendingDrag) {
    const x = clamp(state.x - state.offsetX, 4, Math.max(4, window.innerWidth - state.width - 4))
    const y = clamp(state.y - state.offsetY, 4, Math.max(4, window.innerHeight - 44))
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
    const current = pending
    const wasDragging = dragging.value
    const finalGroups = liveGroups.value
    const finalHosts = liveHosts.value
    const foldedDrop = dropIntoGroup.value
    pending = undefined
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
    ghost.value = null

    const external = options.externalDrag?.()
    if (!wasDragging) {
      liveGroups.value = null
      liveHosts.value = null
      external?.end()
      return
    }

    let handledExternally = false
    if (commit && current.kind === 'host' && external?.canDrop()) {
      handledExternally = external.drop(current.host, { x: current.x, y: current.y })
    }
    external?.end()

    if (commit && !handledExternally) {
      if (current.kind === 'group') {
        if (finalGroups && !sameStringList(finalGroups, options.groups())) {
          options.onReorderGroups(finalGroups)
        }
      } else {
        let hostOrder: HostOrderEntry[] | null = null
        if (foldedDrop) {
          const base = finalHosts ?? options.hosts()
          hostOrder = computeHostReorder(
            base,
            current.host.id,
            { kind: 'into-group', group: foldedDrop, position: 'end' },
            false,
          )
        } else if (finalHosts && !sameHostOrder(finalHosts, options.hosts())) {
          hostOrder = finalHosts.map((h) => ({ id: h.id, group: h.group }))
        }
        if (hostOrder) options.onReorderHosts(hostOrder)
      }
      liveGroups.value = null
      liveHosts.value = null
    } else if (finalGroups || finalHosts) {
      runFlip(
        current.library,
        current.kind === 'group'
          ? [{ selector: 'section[data-group-section]', attr: 'groupSection' }]
          : [
              { selector: '.host-item[data-host-id]', attr: 'hostId' },
              { selector: 'section[data-group-section]', attr: 'groupSection' },
            ],
        () => {
          liveGroups.value = null
          liveHosts.value = null
        },
      )
    } else {
      liveGroups.value = null
      liveHosts.value = null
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
    if (!event.isPrimary || event.button !== 0 || pending) return
    const canReorder =
      options.enabled() &&
      (options.view() === 'favorites'
        ? options.hosts().filter((h) => h.favorite).length >= 2
        : options.hosts().length >= 2 || options.groups().length >= 1)
    const canExternal = !!options.externalDrag?.()?.canDrop()
    if (!canReorder && !canExternal) return
    const target = event.target as Element | null
    if (!target || target.closest('.icon-btn, .more, [role="menu"]')) return
    const row = event.currentTarget as HTMLElement
    const library = row.closest<HTMLElement>('.library')
    if (!library) return
    suppressClick = false
    const rect = row.getBoundingClientRect()
    pending = {
      kind: 'host',
      pointerId: event.pointerId,
      host,
      allowReorder: canReorder,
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
    liveGroups: computed(() => liveGroups.value),
    liveHosts: computed(() => liveHosts.value),
    ghost: computed(() => ghost.value),
    startGroupDrag,
    startHostDrag,
    afterDrag,
    cancel: onCancel,
  }
}
