import { computed, shallowRef, watch, type ComputedRef } from 'vue'
import type { Entry } from '../desktop'

export function transferable(entry: Entry) {
  return entry.kind === 'directory' || entry.kind === 'file'
}

export function useFileSelection(entries: ComputedRef<Entry[]>) {
  const cursor = shallowRef(-1)
  const selection = shallowRef(new Set<string>())
  const names = computed(() => [...selection.value])
  const selectedEntry = computed(() => {
    const entry = entries.value[cursor.value]
    return entry && selection.value.has(entry.name) ? entry : undefined
  })
  let anchor = -1

  function clear() {
    cursor.value = anchor = -1
    selection.value = new Set()
  }

  function choose(index: number, extend = false, toggle = false) {
    const item = entries.value[index]
    if (!item) return
    cursor.value = index
    if (extend && anchor >= 0) {
      const range = entries.value.slice(Math.min(index, anchor), Math.max(index, anchor) + 1)
      selection.value = new Set(range.filter(transferable).map((entry) => entry.name))
      return
    }
    anchor = index
    const next = toggle ? new Set(selection.value) : new Set<string>()
    if (toggle && next.has(item.name)) next.delete(item.name)
    else next.add(item.name)
    selection.value = next
  }

  function all() {
    selection.value = new Set(entries.value.filter(transferable).map((item) => item.name))
    if (cursor.value < 0) cursor.value = anchor = entries.value.findIndex(transferable)
  }

  watch(entries, (items, previous) => {
    const current = previous[cursor.value]
    cursor.value = anchor = current ? items.findIndex((entry) => entry.name === current.name) : -1
    selection.value = new Set(
      items.filter((entry) => selection.value.has(entry.name)).map((entry) => entry.name),
    )
  })
  const canSend = computed(
    () =>
      selection.value.size > 0 &&
      !entries.value.some((item) => selection.value.has(item.name) && !transferable(item)),
  )
  return { cursor, selection, selectedEntry, names, clear, choose, all, canSend }
}
