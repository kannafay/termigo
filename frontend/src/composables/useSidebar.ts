import { computed, shallowRef, watch } from 'vue'

export const minWidth = 222
export const defaultWidth = 280
export const maxWidth = 440
const widthKey = 'sidebarWidth'

export function useSidebar() {
  const sidebar = shallowRef(localStorage.getItem('sidebar') !== 'hidden')
  const saved = Number(localStorage.getItem(widthKey))
  const preferred = shallowRef<number | undefined>(
    Number.isFinite(saved) && saved >= minWidth ? saved : undefined,
  )
  const preview = shallowRef<number>()
  const width = computed(() =>
    Math.max(minWidth, Math.min(maxWidth, preview.value ?? preferred.value ?? defaultWidth)),
  )

  function setWidth(value?: number) {
    preview.value = undefined
    preferred.value = value
    if (value === undefined) localStorage.removeItem(widthKey)
    else localStorage.setItem(widthKey, String(value))
  }

  watch(sidebar, (visible) => localStorage.setItem('sidebar', visible ? 'visible' : 'hidden'))

  return { sidebar, width, minWidth, maxWidth, preview, setWidth }
}
