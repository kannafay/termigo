import { watch } from 'vue'
import { matchShortcut, type ShortcutId } from '../shortcuts'
import { useCoveredByDialog } from '../components/ui/dialogLayer'

export function useProjectShortcut<T extends ShortcutId>(
  enabled: () => boolean,
  commands: T[],
  handler: (command: T) => void,
) {
  const covered = useCoveredByDialog()
  function shortcut(event: KeyboardEvent) {
    if (
      covered.value ||
      (event.target instanceof Element && event.target.closest('.project-terminal, [role="menu"], [role="dialog"]'))
    )
      return
    const command = matchShortcut(event, ...commands)
    if (!command) return
    event.preventDefault()
    event.stopPropagation()
    if (!event.repeat) handler(command)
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
