import { computed, reactive, ref, shallowRef } from 'vue'
import type { SftpDock } from './dock.ts'

export const FILES_PANE_KEY = -1

export type Axis = 'x' | 'y'
export type DockEdge = SftpDock
export type PaneDropPosition = 'swap' | DockEdge
type Section = number | Split
type Split = { key: number; axis: Axis; ratio: number; first: Section; second: Section }
export type SplitSnapshot = number | { axis: Axis; ratio: number; first: SplitSnapshot; second: SplitSnapshot }
export type Rect = { x: number; y: number; width: number; height: number }
export type PaneRect = Rect & { key: number }
export type PaneDropTarget = { targetKey: number | null; position: PaneDropPosition; preview: Rect }
type Divider = Rect & { split: Split; size: number; min: number; max: number; available: number }

const gap = 1
const handleHitSize = 8
const handleHitOffset = handleHitSize / 2
const terminalMin = { width: 160, height: 104 }
const filesMin = { width: 220, height: 140 }

function leafMinimum(key: number) {
  return key === FILES_PANE_KEY ? filesMin : terminalMin
}

function replace(node: Section, key: number, next: Section | null): Section | null {
  if (typeof node === 'number') return node === key ? next : node
  const first = replace(node.first, key, next)
  const second = replace(node.second, key, next)
  if (first === null || second === null) return first ?? second
  return { ...node, first, second }
}

function swapLeaves(node: Section, a: number, b: number): Section {
  if (typeof node === 'number') {
    if (node === a) return b
    if (node === b) return a
    return node
  }
  return { ...node, first: swapLeaves(node.first, a, b), second: swapLeaves(node.second, a, b) }
}

function measure(node: Section): { width: number; height: number } {
  if (typeof node === 'number') return leafMinimum(node)
  const a = measure(node.first)
  const b = measure(node.second)
  return node.axis === 'x'
    ? { width: a.width + gap + b.width, height: Math.max(a.height, b.height) }
    : { width: Math.max(a.width, b.width), height: a.height + gap + b.height }
}

function sameStructure(a: Section, b: Section): boolean {
  if (typeof a === 'number' || typeof b === 'number') return a === b
  return a.axis === b.axis && sameStructure(a.first, b.first) && sameStructure(a.second, b.second)
}

function insetPreview(rect: Rect): Rect {
  const pad = 4
  return {
    x: rect.x + pad,
    y: rect.y + pad,
    width: Math.max(24, rect.width - pad * 2),
    height: Math.max(24, rect.height - pad * 2),
  }
}

function computeGeometry(node: Section, bounds: Rect, drag?: { key: number; size: number }) {
  const panes: PaneRect[] = []
  const dividers: Divider[] = []
  function place(section: Section, rect: Rect) {
    if (typeof section === 'number') {
      panes.push({ key: section, ...rect })
      return
    }
    const axis = section.axis
    const extent = axis === 'x' ? 'width' : 'height'
    const available = Math.max(0, rect[extent] - gap)
    const a = measure(section.first)[extent]
    const b = measure(section.second)[extent]
    // A smaller window may no longer fit the original minima. Retain the saved ratio.
    const min = Math.min(a, Math.round((available * a) / (a + b)))
    const max = Math.max(min, available - b)
    const desired = drag?.key === section.key ? drag.size : Math.round(available * section.ratio)
    const size = Math.max(min, Math.min(max, desired))
    const edge = rect[axis] + size
    dividers.push({
      ...rect,
      [axis]: edge - handleHitOffset,
      [extent]: handleHitSize,
      split: section,
      min,
      max,
      size,
      available,
    })
    place(section.first, { ...rect, [extent]: size })
    place(section.second, { ...rect, [axis]: edge + gap, [extent]: available - size })
  }
  place(node, bounds)
  return { panes, dividers }
}

function defaultDockRatio(key: number, edge: DockEdge) {
  if (key !== FILES_PANE_KEY) return 0.5
  return edge === 'left' || edge === 'right' ? 0.34 : 0.38
}

function wrapAtEdge(base: Section, key: number, edge: DockEdge, nextId: () => number, ratio?: number): Split {
  const r = Math.min(0.85, Math.max(0.15, ratio ?? defaultDockRatio(key, edge)))
  const axis: Axis = edge === 'left' || edge === 'right' ? 'x' : 'y'
  const first = edge === 'left' || edge === 'top' ? key : base
  const second = edge === 'left' || edge === 'top' ? base : key
  const splitRatio = edge === 'left' || edge === 'top' ? r : 1 - r
  return { key: nextId(), axis, ratio: splitRatio, first, second }
}

function applyPaneMove(
  root: Section,
  sourceKey: number,
  targetKey: number | null,
  position: PaneDropPosition,
  terminalCount: number,
  nextId: () => number,
): Section | null {
  if (targetKey === sourceKey) return null
  if (targetKey === null) {
    if (position === 'swap') return null
    const without = replace(root, sourceKey, null)
    if (without === null) return null
    return wrapAtEdge(without, sourceKey, position, nextId)
  }
  if (position === 'swap') {
    return swapLeaves(root, sourceKey, targetKey)
  }
  const without = replace(root, sourceKey, null)
  if (without === null) return null
  const axis: Axis = position === 'left' || position === 'right' ? 'x' : 'y'
  const first = position === 'left' || position === 'top' ? sourceKey : targetKey
  const second = position === 'left' || position === 'top' ? targetKey : sourceKey
  const ratio =
    sourceKey === FILES_PANE_KEY && targetKey >= 0 && terminalCount === 1
      ? position === 'left' || position === 'top'
        ? defaultDockRatio(sourceKey, position)
        : 1 - defaultDockRatio(sourceKey, position)
      : 0.5
  return replace(without, targetKey, { key: nextId(), axis, ratio, first, second })
}

function outerEdgeHit(point: { x: number; y: number }, bounds?: Rect): DockEdge | null {
  if (!bounds || bounds.width <= 0 || bounds.height <= 0) return null
  const edgeBand = 24
  const inOuter =
    point.x >= bounds.x - 32 &&
    point.x <= bounds.x + bounds.width + 32 &&
    point.y >= bounds.y - 32 &&
    point.y <= bounds.y + bounds.height + 32
  if (!inOuter) return null
  const dists: Array<{ edge: DockEdge; d: number }> = [
    { edge: 'left', d: point.x - bounds.x },
    { edge: 'right', d: bounds.x + bounds.width - point.x },
    { edge: 'top', d: point.y - bounds.y },
    { edge: 'bottom', d: bounds.y + bounds.height - point.y },
  ]
  dists.sort((a, b) => a.d - b.d)
  return dists[0]!.d <= edgeBand ? dists[0]!.edge : null
}

function targetPaneHit(
  point: { x: number; y: number },
  panes: readonly PaneRect[],
  sourceKey: number,
): { target: PaneRect; position: PaneDropPosition } | null {
  const target = panes.find(
    (p) =>
      point.x >= p.x &&
      point.x <= p.x + p.width &&
      point.y >= p.y &&
      point.y <= p.y + p.height,
  )
  if (!target || target.key === sourceKey || target.width <= 0 || target.height <= 0) return null
  const nx = (point.x - target.x) / target.width
  const ny = (point.y - target.y) / target.height
  const edge = 0.28
  let position: PaneDropPosition = 'swap'
  if (nx < edge || nx > 1 - edge || ny < edge || ny > 1 - edge) {
    const candidates: Array<{ pos: PaneDropPosition; dist: number }> = [
      { pos: 'left', dist: nx },
      { pos: 'right', dist: 1 - nx },
      { pos: 'top', dist: ny },
      { pos: 'bottom', dist: 1 - ny },
    ]
    candidates.sort((a, b) => a.dist - b.dist)
    position = candidates[0]!.pos
  }
  return { target, position }
}

function outerPreview(edge: DockEdge, bounds: Rect, isFiles: boolean): Rect {
  const inner = insetPreview(bounds)
  const sideRatio = isFiles ? 0.34 : 0.42
  const vertRatio = isFiles ? 0.36 : 0.42
  if (edge === 'left') return { ...inner, width: Math.round(inner.width * sideRatio) }
  if (edge === 'right') {
    const w = Math.round(inner.width * sideRatio)
    return { ...inner, x: inner.x + inner.width - w, width: w }
  }
  if (edge === 'top') return { ...inner, height: Math.round(inner.height * vertRatio) }
  const h = Math.round(inner.height * vertRatio)
  return { ...inner, y: inner.y + inner.height - h, height: h }
}

// Resolve a VS Code-style drop target across all peer panes in the workspace.
// Supports 5 zones on any target pane (center=swap, left/right/top/bottom=split),
// plus outer full-span workspace edges (left/right/top/bottom) when 3+ panes exist.
export function resolvePaneDropTarget(
  point: { x: number; y: number },
  panes: readonly PaneRect[],
  sourceKey: number,
  bounds?: Rect,
): PaneDropTarget | null {
  if (bounds && panes.length >= 3) {
    const edge = outerEdgeHit(point, bounds)
    if (edge) {
      return {
        targetKey: null,
        position: edge,
        preview: outerPreview(edge, bounds, sourceKey === FILES_PANE_KEY),
      }
    }
  }

  const hit = targetPaneHit(point, panes, sourceKey)
  if (!hit) return null
  const { target, position } = hit
  const inner = insetPreview(target)
  let preview = inner
  if (position === 'left') preview = { ...inner, width: Math.round(inner.width / 2) }
  else if (position === 'right') {
    const w = Math.round(inner.width / 2)
    preview = { ...inner, x: inner.x + inner.width - w, width: w }
  } else if (position === 'top') preview = { ...inner, height: Math.round(inner.height / 2) }
  else if (position === 'bottom') {
    const h = Math.round(inner.height / 2)
    preview = { ...inner, y: inner.y + inner.height - h, height: h }
  }
  return { targetKey: target.key, position, preview }
}

export function sanitizeSplitSnapshot(input: unknown, maxPanes = 16): SplitSnapshot {
  let leaves = 0
  function walk(node: unknown, depth: number): SplitSnapshot | null {
    if (typeof node === 'number') {
      if (leaves >= maxPanes) return null
      return leaves++
    }
    if (!node || typeof node !== 'object' || depth >= 6) return null
    const candidate = node as Record<string, unknown>
    const axis = candidate.axis === 'x' || candidate.axis === 'y' ? candidate.axis : null
    const rawRatio = typeof candidate.ratio === 'number' && Number.isFinite(candidate.ratio) ? candidate.ratio : 0.5
    if (!axis) return null
    const first = walk(candidate.first, depth + 1)
    const second = walk(candidate.second, depth + 1)
    if (first === null || second === null) return first ?? second
    const ratio = Math.round(Math.min(0.85, Math.max(0.15, rawRatio)) * 1000) / 1000
    return { axis, ratio, first, second }
  }
  return walk(input, 0) ?? 0
}

export function sanitizeKeyedSplitSnapshot(input: unknown, maxPanes = 17): SplitSnapshot {
  const seen = new Set<number>()
  function walk(node: unknown, depth: number): SplitSnapshot | null {
    if (typeof node === 'number' && Number.isInteger(node) && node >= FILES_PANE_KEY) {
      if (seen.has(node) || seen.size >= maxPanes) return null
      seen.add(node)
      return node
    }
    if (!node || typeof node !== 'object' || depth >= 6) return null
    const candidate = node as Record<string, unknown>
    const axis = candidate.axis === 'x' || candidate.axis === 'y' ? candidate.axis : null
    const rawRatio = typeof candidate.ratio === 'number' && Number.isFinite(candidate.ratio) ? candidate.ratio : 0.5
    if (!axis) return null
    const first = walk(candidate.first, depth + 1)
    const second = walk(candidate.second, depth + 1)
    if (first === null || second === null) return first ?? second
    const ratio = Math.round(Math.min(0.85, Math.max(0.15, rawRatio)) * 1000) / 1000
    return { axis, ratio, first, second }
  }
  return walk(input, 0) ?? 0
}

export function countSplitPanes(node: SplitSnapshot | undefined): number {
  if (node === undefined || typeof node === 'number') return 1
  return countSplitPanes(node.first) + countSplitPanes(node.second)
}

export function createPaneLayout(
  initial?: SplitSnapshot,
  options?: { preserveKeys?: boolean; focusedKey?: number },
) {
  const preserveKeys = !!options?.preserveKeys
  const sanitized =
    initial !== undefined
      ? preserveKeys
        ? sanitizeKeyedSplitSnapshot(initial)
        : sanitizeSplitSnapshot(initial)
      : undefined
  // Keep 0..N-1 sequential leaf keys intact when !preserveKeys so preset paneTargets map 1:1.
  let next = preserveKeys ? 1 : sanitized !== undefined ? countSplitPanes(sanitized) : 1
  const initialLeafKeys: number[] = []
  function hydrate(node: SplitSnapshot): Section {
    if (typeof node === 'number') {
      if (preserveKeys && node >= 0 && node >= next) next = node + 1
      if (node >= 0) initialLeafKeys.push(node)
      return node
    }
    const first = hydrate(node.first)
    const second = hydrate(node.second)
    return { key: next++, axis: node.axis, ratio: node.ratio, first, second }
  }
  const initialRoot = sanitized !== undefined ? hydrate(sanitized) : 0
  const defaultCurrent =
    options?.focusedKey !== undefined && initialLeafKeys.includes(options.focusedKey)
      ? options.focusedKey
      : (initialLeafKeys[0] ?? 0)
  const root = ref<Section>(initialRoot)
  const current = shallowRef(defaultCurrent)
  const bounds = shallowRef({ x: 0, y: 0, width: 0, height: 0 })
  const preview = shallowRef<{ key: number; size: number }>()

  // Keep the Vue children flat. Reparenting a live terminal would close its PTY.
  const geometry = computed(() => computeGeometry(root.value, bounds.value, preview.value))

  const terminalCount = computed(() => geometry.value.panes.filter((p) => p.key >= 0).length)

  function hasPane(key: number) {
    return geometry.value.panes.some((p) => p.key === key)
  }

  function attachPane(key: number, edge: DockEdge = 'right', ratio?: number) {
    preview.value = undefined
    const base = hasPane(key) ? replace(root.value, key, null) : root.value
    if (base === null) return
    root.value = wrapAtEdge(base, key, edge, () => next++, ratio)
  }

  function detachPane(key: number) {
    if (!hasPane(key)) return
    if (key >= 0 && terminalCount.value <= 1) return
    const nextRoot = replace(root.value, key, null)
    if (nextRoot === null) return
    const terminals = geometry.value.panes.filter((p) => p.key >= 0)
    const idx = terminals.findIndex((p) => p.key === key)
    preview.value = undefined
    root.value = nextRoot
    if (current.value === key) {
      current.value = (terminals[idx + 1] ?? terminals[idx - 1])?.key ?? 0
    }
  }

  function canSplit(axis: Axis, key = current.value) {
    const pane = geometry.value.panes.find((p) => p.key === key)
    const extent = axis === 'x' ? 'width' : 'height'
    return !!pane && pane[extent] >= terminalMin[extent] * 2 + gap
  }

  function split(axis: Axis, key = current.value): number | undefined {
    if (key < 0 || !canSplit(axis, key)) return undefined
    const id = next++
    root.value = replace(root.value, key, { key: id, axis, ratio: 0.5, first: key, second: id })!
    current.value = id
    return id
  }

  function canSplitAt(targetKey: number | null, position: DockEdge): boolean {
    const axis: Axis = position === 'left' || position === 'right' ? 'x' : 'y'
    const extent = axis === 'x' ? 'width' : 'height'
    if (targetKey === null) {
      const currentMin = measure(root.value)[extent]
      return bounds.value[extent] >= currentMin + gap + terminalMin[extent]
    }
    return targetKey >= 0 && canSplit(axis, targetKey)
  }

  function splitAt(targetKey: number | null, position: DockEdge): number | undefined {
    if (!canSplitAt(targetKey, position)) return undefined
    const id = next++
    preview.value = undefined
    if (targetKey === null) {
      root.value = wrapAtEdge(root.value, id, position, () => next++, 0.42)
      current.value = id
      return id
    }
    const axis: Axis = position === 'left' || position === 'right' ? 'x' : 'y'
    const first = position === 'left' || position === 'top' ? id : targetKey
    const second = position === 'left' || position === 'top' ? targetKey : id
    root.value = replace(root.value, targetKey, { key: next++, axis, ratio: 0.5, first, second })!
    current.value = id
    return id
  }

  function resolveExternalDrop(point: { x: number; y: number }): PaneDropTarget | null {
    const panes = geometry.value.panes
    if (!panes.length) return null
    if (panes.length >= 2) {
      const edge = outerEdgeHit(point, bounds.value)
      if (edge && canSplitAt(null, edge)) {
        return {
          targetKey: null,
          position: edge,
          preview: outerPreview(edge, bounds.value, false),
        }
      }
    }
    const target = panes.find(
      (p) =>
        p.key >= 0 &&
        point.x >= p.x &&
        point.x <= p.x + p.width &&
        point.y >= p.y &&
        point.y <= p.y + p.height,
    )
    if (!target || target.width <= 0 || target.height <= 0) return null
    const nx = (point.x - target.x) / target.width
    const ny = (point.y - target.y) / target.height
    const candidates: Array<{ pos: DockEdge; dist: number }> = [
      { pos: 'left', dist: nx },
      { pos: 'right', dist: 1 - nx },
      { pos: 'top', dist: ny },
      { pos: 'bottom', dist: 1 - ny },
    ]
    candidates.sort((a, b) => a.dist - b.dist)
    const chosen = candidates.find((item) => canSplitAt(target.key, item.pos))
    if (!chosen) return null
    const inner = insetPreview(target)
    let previewRect = inner
    if (chosen.pos === 'left') previewRect = { ...inner, width: Math.round(inner.width / 2) }
    else if (chosen.pos === 'right') {
      const w = Math.round(inner.width / 2)
      previewRect = { ...inner, x: inner.x + inner.width - w, width: w }
    } else if (chosen.pos === 'top') previewRect = { ...inner, height: Math.round(inner.height / 2) }
    else {
      const h = Math.round(inner.height / 2)
      previewRect = { ...inner, y: inner.y + inner.height - h, height: h }
    }
    return { targetKey: target.key, position: chosen.pos, preview: previewRect }
  }

  function leafKeys(): number[] {
    const keys: number[] = []
    function walk(node: Section) {
      if (typeof node === 'number') {
        if (node >= 0) keys.push(node)
        return
      }
      walk(node.first)
      walk(node.second)
    }
    walk(root.value)
    return keys
  }

  function close(key: number) {
    detachPane(key)
  }

  function resize(divider: Divider, size?: number) {
    preview.value = undefined
    if (size === undefined) divider.split.ratio = 0.5
    else if (divider.available) divider.split.ratio = size / divider.available
  }

  function simulateDrop(
    sourceKey: number,
    targetKey: number | null,
    position: PaneDropPosition,
  ): PaneDropTarget | null {
    let tempId = -1000
    const nextRoot = applyPaneMove(root.value, sourceKey, targetKey, position, terminalCount.value, () => tempId--)
    if (nextRoot === null || sameStructure(root.value, nextRoot)) return null
    const landed = computeGeometry(nextRoot, bounds.value).panes.find((p) => p.key === sourceKey)
    if (!landed) return null
    return { targetKey, position, preview: insetPreview(landed) }
  }

  function resolveDrop(point: { x: number; y: number }, sourceKey: number): PaneDropTarget | null {
    const panes = geometry.value.panes
    if (panes.length < 2 || !hasPane(sourceKey)) return null
    const outerEdge = outerEdgeHit(point, bounds.value)
    if (outerEdge) {
      const docked = simulateDrop(sourceKey, null, outerEdge)
      if (docked) return docked
    }
    const hit = targetPaneHit(point, panes, sourceKey)
    if (!hit) return null
    return simulateDrop(sourceKey, hit.target.key, hit.position)
  }

  function movePane(sourceKey: number, targetKey: number | null, position: PaneDropPosition) {
    if (!hasPane(sourceKey)) return
    if (targetKey !== null && !hasPane(targetKey)) return
    preview.value = undefined
    const updated = applyPaneMove(root.value, sourceKey, targetKey, position, terminalCount.value, () => next++)
    if (updated === null) return
    root.value = updated
    if (sourceKey >= 0) current.value = sourceKey
  }

  function snapshot(): SplitSnapshot {
    let leaf = 0
    function encode(node: Section): SplitSnapshot {
      if (typeof node === 'number') return leaf++
      const ratio = Math.round(Math.min(0.85, Math.max(0.15, node.ratio)) * 1000) / 1000
      return { axis: node.axis, ratio, first: encode(node.first), second: encode(node.second) }
    }
    const terminalOnly = replace(root.value, FILES_PANE_KEY, null)
    return terminalOnly === null ? 0 : encode(terminalOnly)
  }

  function snapshotWithKeys(): SplitSnapshot {
    function encode(node: Section): SplitSnapshot {
      if (typeof node === 'number') return node
      const ratio = Math.round(Math.min(0.85, Math.max(0.15, node.ratio)) * 1000) / 1000
      return { axis: node.axis, ratio, first: encode(node.first), second: encode(node.second) }
    }
    return encode(root.value)
  }

  return reactive({
    current,
    bounds,
    geometry,
    terminalCount,
    preview,
    hasPane,
    attachPane,
    detachPane,
    canSplit,
    split,
    canSplitAt,
    splitAt,
    resolveExternalDrop,
    leafKeys,
    close,
    resize,
    resolveDrop,
    movePane,
    snapshot,
    snapshotWithKeys,
  })
}

export type PaneLayout = ReturnType<typeof createPaneLayout>
