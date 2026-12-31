import { readonly, shallowRef } from 'vue'

// Shared signal for the 250ms host sidebar fold animation (--rail-motion).
// Heavy workspace observers (xterm fit/IPC, Monaco layout, OverlayScrollbars,
// resource monitor bar) pause during the slide and settle once on completion.
const folding = shallowRef(false)
let fallbackTimer: number | undefined

function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
}

export const sidebarFolding = readonly(folding)

export function beginSidebarFold() {
  if (typeof window === 'undefined' || prefersReducedMotion()) return
  window.clearTimeout(fallbackTimer)
  folding.value = true
  fallbackTimer = window.setTimeout(() => {
    fallbackTimer = undefined
    folding.value = false
  }, 340)
}

export function endSidebarFold() {
  if (typeof window !== 'undefined' && fallbackTimer !== undefined) {
    window.clearTimeout(fallbackTimer)
    fallbackTimer = undefined
  }
  folding.value = false
}
