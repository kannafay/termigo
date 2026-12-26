import { computed, reactive, ref, shallowRef } from 'vue'

export type Axis = 'x' | 'y'
type Section = number | Split
type Split = { key: number; axis: Axis; ratio: number; first: Section; second: Section }
export type SplitSnapshot = number | { axis: Axis; ratio: number; first: SplitSnapshot; second: SplitSnapshot }
type Rect = { x: number; y: number; width: number; height: number }
type Pane = Rect & { key: number }
type Divider = Rect & { split: Split; size: number; min: number; max: number; available: number }
const gap = 1
const handleHitSize = 8
const handleHitOffset = handleHitSize / 2
const minimum = { width: 160, height: 104 }

function replace(node: Section, key: number, next: Section | null): Section | null {
  if (typeof node === 'number') return node === key ? next : node
  const first = replace(node.first, key, next)
  const second = replace(node.second, key, next)
  if (first === null || second === null) return first ?? second
  return { ...node, first, second }
}

function measure(node: Section): { width: number; height: number } {
  if (typeof node === 'number') return minimum
  const a = measure(node.first)
  const b = measure(node.second)
  return node.axis === 'x'
    ? { width: a.width + gap + b.width, height: Math.max(a.height, b.height) }
    : { width: Math.max(a.width, b.width), height: a.height + gap + b.height }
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

export function countSplitPanes(node: SplitSnapshot | undefined): number {
  if (node === undefined || typeof node === 'number') return 1
  return countSplitPanes(node.first) + countSplitPanes(node.second)
}

export function createPaneLayout(initial?: SplitSnapshot) {
  let next = 1
  function hydrate(node: SplitSnapshot): Section {
    if (typeof node === 'number') return node === 0 ? 0 : next++
    const first = hydrate(node.first)
    const second = hydrate(node.second)
    return { key: next++, axis: node.axis, ratio: node.ratio, first, second }
  }
  const initialRoot = initial !== undefined ? hydrate(sanitizeSplitSnapshot(initial)) : 0
  const root = ref<Section>(initialRoot)
  const current = shallowRef(0)
  const bounds = shallowRef({ x: 0, y: 0, width: 0, height: 0 })
  const preview = shallowRef<{ key: number; size: number }>()

  // Keep the Vue children flat. Reparenting a live terminal would close its PTY.
  const geometry = computed(() => {
    const panes: Pane[] = []
    const dividers: Divider[] = []
    function place(node: Section, rect: Rect) {
      if (typeof node === 'number') {
        panes.push({ key: node, ...rect })
        return
      }
      const axis = node.axis
      const extent = axis === 'x' ? 'width' : 'height'
      const available = Math.max(0, rect[extent] - gap)
      const a = measure(node.first)[extent]
      const b = measure(node.second)[extent]
      // A smaller window may no longer fit the original minima. Retain the saved ratio.
      const min = Math.min(a, Math.round((available * a) / (a + b)))
      const max = Math.max(min, available - b)
      const drag = preview.value
      const desired = drag?.key === node.key ? drag.size : Math.round(available * node.ratio)
      const size = Math.max(min, Math.min(max, desired))
      const edge = rect[axis] + size
      dividers.push({
        ...rect,
        [axis]: edge - handleHitOffset,
        [extent]: handleHitSize,
        split: node,
        min,
        max,
        size,
        available,
      })
      place(node.first, { ...rect, [extent]: size })
      place(node.second, { ...rect, [axis]: edge + gap, [extent]: available - size })
    }
    place(root.value, bounds.value)
    return { panes, dividers }
  })

  function canSplit(axis: Axis, key = current.value) {
    const pane = geometry.value.panes.find((p) => p.key === key)
    const extent = axis === 'x' ? 'width' : 'height'
    return !!pane && pane[extent] >= minimum[extent] * 2 + gap
  }

  function split(axis: Axis, key = current.value) {
    if (!canSplit(axis, key)) return
    const id = next++
    root.value = replace(root.value, key, { key: id, axis, ratio: 0.5, first: key, second: id })!
    current.value = id
  }

  function close(key: number) {
    const panes = geometry.value.panes
    const index = panes.findIndex((p) => p.key === key)
    if (index < 0 || panes.length === 1) return
    root.value = replace(root.value, key, null)!
    if (current.value === key) current.value = (panes[index + 1] ?? panes[index - 1]!).key
  }

  function resize(divider: Divider, size?: number) {
    preview.value = undefined
    if (size === undefined) divider.split.ratio = 0.5
    else if (divider.available) divider.split.ratio = size / divider.available
  }

  function snapshot(): SplitSnapshot {
    let leaf = 0
    function encode(node: Section): SplitSnapshot {
      if (typeof node === 'number') return leaf++
      const ratio = Math.round(Math.min(0.85, Math.max(0.15, node.ratio)) * 1000) / 1000
      return { axis: node.axis, ratio, first: encode(node.first), second: encode(node.second) }
    }
    return encode(root.value)
  }

  return reactive({ current, bounds, geometry, preview, canSplit, split, close, resize, snapshot })
}

export type PaneLayout = ReturnType<typeof createPaneLayout>
