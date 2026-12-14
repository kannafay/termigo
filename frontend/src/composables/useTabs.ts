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

  function close(key: number) {
    const index = tabs.value.findIndex((tab) => tab.key === key)
    if (index < 0) return
    tabs.value = tabs.value.filter((tab) => tab.key !== key)
    if (active.value === key) {
      active.value = (tabs.value[index] ?? tabs.value[index - 1])?.key ?? 0
    }
  }

  return { active, tabs, open, close }
}
