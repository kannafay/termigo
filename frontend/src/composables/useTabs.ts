import { shallowRef } from 'vue'
import type { Host } from '../desktop'

export type Tab = {
  key: number
  host: Host | null
  title: string
}

export function useTabs() {
  let next = 1
  const active = shallowRef(0)
  const tabs = shallowRef<Tab[]>([])

  function open(host: Host | null) {
    const key = next++
    tabs.value = [...tabs.value, { key, host, title: host?.name || 'PowerShell' }]
    active.value = key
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

  return { active, tabs, open, close }
}
