import { onBeforeUnmount, onMounted } from 'vue'
import { matchShortcut } from '../shortcuts.ts'

type AppCommand = 'palette' | 'local' | 'newHost' | 'sidebar' | 'findHost' | 'quick' | 'settings'

export function useAppShortcuts(blocked: () => boolean, actions: Partial<Record<AppCommand, () => void>>) {
  const commands = Object.keys(actions) as AppCommand[]
  function handle(event: KeyboardEvent) {
    if (blocked()) return
    const target = event.target instanceof Element ? event.target : null
    if (target?.closest('.tab-rename, [role="menu"], [role="dialog"]')) {
      return
    }
    if (actions.palette && matchShortcut(event, 'palette')) {
      event.preventDefault()
      event.stopPropagation()
      if (!event.repeat) actions.palette()
      return
    }
    if (target?.closest('.pane, .remote-file-workspace, .code-editor')) {
      return
    }
    const command = matchShortcut(event, ...commands)
    if (!command) return
    event.preventDefault()
    event.stopPropagation()
    if (!event.repeat) actions[command]?.()
  }

  onMounted(() => window.addEventListener('keydown', handle, true))
  onBeforeUnmount(() => window.removeEventListener('keydown', handle, true))
}
