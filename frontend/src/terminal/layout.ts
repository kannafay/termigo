import { computed, reactive, ref, shallowRef } from 'vue'

export type Axis = 'x' | 'y'
type Section = number | Split
type Split = { key: number; axis: Axis; ratio: number; first: Section; second: Section }
type Rect = { x: number; y: number; width: number; height: number }
type Pane = Rect & { key: number }
type Divider = Rect & { split: Split; size: number; min: number; max: number; available: number }
const gap = 8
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

export function createPaneLayout() {
  let next = 1
  const root = ref<Section>(0)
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
      dividers.push({ ...rect, [axis]: edge, [extent]: gap, split: node, min, max, size, available })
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

  return reactive({ current, bounds, geometry, preview, canSplit, split, close, resize })
}

export type PaneLayout = ReturnType<typeof createPaneLayout>
