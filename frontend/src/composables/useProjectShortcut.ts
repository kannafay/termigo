import { watch } from 'vue'
import { useCoveredByDialog } from '../components/ui/dialogLayer'

export function useProjectShortcut(enabled: () => boolean, keys: string[], handler: (code: string) => void) {
  const covered = useCoveredByDialog()
  function shortcut(event: KeyboardEvent) {
    if (
      event.defaultPrevented ||
      covered.value ||
      (event.target instanceof Element && event.target.closest('[role="menu"], [role="dialog"]')) ||
      event.isComposing ||
      event.altKey ||
      event.metaKey ||
      !event.ctrlKey ||
      !event.shiftKey ||
      !keys.includes(event.code)
    )
      return
    event.preventDefault()
    event.stopPropagation()
    if (!event.repeat) handler(event.code)
  }
  // The directory and the editor may both be unfocused just after opening a project.
  watch(
    enabled,
    (enabled, _, onCleanup) => {
      if (!enabled) return
      window.addEventListener('keydown', shortcut, true)
      onCleanup(() => window.removeEventListener('keydown', shortcut, true))
    },
    { immediate: true },
  )
}
