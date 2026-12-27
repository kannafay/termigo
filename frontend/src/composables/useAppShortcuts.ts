import { onBeforeUnmount, onMounted } from 'vue'
import { matchShortcut } from '../shortcuts.ts'

type AppCommand = 'local' | 'newHost' | 'sidebar' | 'findHost' | 'quick' | 'settings'

export function useAppShortcuts(blocked: () => boolean, actions: Record<AppCommand, () => void>) {
  const commands = Object.keys(actions) as AppCommand[]
  function handle(event: KeyboardEvent) {
    if (blocked()) return
    if (
      event.target instanceof Element &&
      event.target.closest(
        '.pane, .project-terminal, .project-editor, .remote-file-workspace, .code-editor, .tab-rename, [role="menu"], [role="dialog"]',
      )
    ) {
      return
    }
    const command = matchShortcut(event, ...commands)
    if (!command) return
    event.preventDefault()
    event.stopPropagation()
    if (!event.repeat) actions[command]()
  }

  onMounted(() => window.addEventListener('keydown', handle, true))
  onBeforeUnmount(() => window.removeEventListener('keydown', handle, true))
}
