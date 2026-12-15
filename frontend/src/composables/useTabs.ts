import { computed, shallowRef } from 'vue'
import type { Host } from '../desktop'
import { createPaneLayout, type PaneLayout } from '../terminal/layout'

export type Tab = {
  key: number
  host: Host | null
  title: string
  layout: PaneLayout
  skipForwards: boolean
}

export function useTabs() {
  let next = 1
  const active = shallowRef(0)
  const tabs = shallowRef<Tab[]>([])
  // Moving a focused textarea in the DOM blurs it. Only reorder the header.
  const workspaces = computed(() => [...tabs.value].sort((a, b) => a.key - b.key))

  function insert(host: Host | null, index: number, skipForwards: boolean) {
    const key = next++
    const tab = {
      key,
      host,
      title: host?.name || 'PowerShell',
      layout: createPaneLayout(),
      skipForwards,
    }
    const updated = [...tabs.value]
    updated.splice(index, 0, tab)
    tabs.value = updated
    active.value = key
  }

  function open(host: Host | null) {
    insert(host, tabs.value.length, false)
  }

  function duplicate(key: number) {
    const index = tabs.value.findIndex((tab) => tab.key === key)
    const tab = tabs.value[index]
    if (tab) insert(tab.host, index + 1, true)
  }

  function move(key: number, index: number) {
    const updated = [...tabs.value]
    const from = updated.findIndex((tab) => tab.key === key)
    if (from < 0 || from === index || index < 0 || index >= updated.length) return
    const [tab] = updated.splice(from, 1)
    updated.splice(index, 0, tab!)
    tabs.value = updated
  }

  function close(keys: number | readonly number[]) {
    const closing = new Set(typeof keys === 'number' ? [keys] : keys)
    const current = tabs.value
    const remaining = current.filter((tab) => !closing.has(tab.key))
    if (remaining.length === current.length) return
    if (closing.has(active.value)) {
      const index = current.findIndex((tab) => tab.key === active.value)
      const next = current.find((tab, i) => i > index && !closing.has(tab.key))
      active.value = (next ?? remaining.at(-1))?.key ?? 0
    }
    tabs.value = remaining
  }

  return { active, tabs, workspaces, open, close, duplicate, move }
}
