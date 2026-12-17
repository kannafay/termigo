import { computed, onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { Application, Events, Window } from '@wailsio/runtime'
import { activeTheme, themeColor } from '../appearance'
import { Config, Updates, message, type Profile } from '../desktop'
import { t } from '../i18n.ts'
import { useExitProtection, type ExitAction } from './useExitProtection'
import type { Tab } from './useTabs'
import { useUpdates } from './useUpdates'
import { discardOpenDrafts } from './useDraftRecovery'

// The main window owns the update and exit listeners across settings dialogs.
export function useAppLifecycle(tabs: Ref<Tab[]>, busy: Ref<boolean>, hasDialog: () => boolean) {
  const profile = shallowRef<Profile>()
  const initError = shallowRef('')
  const mode = computed(() => {
    if (!profile.value) return ''
    if (profile.value.version === 'dev') return t('开发版')
    return profile.value.portable ? t('便携版') : t('标准版')
  })
  const exit = useExitProtection(() => tabs.value, () => busy.value, hasDialog, finish)
  const updates = useUpdates(Updates, localStorage, () => exit.impact.value.blocked)

  async function loadProfile() {
    try {
      profile.value = await Config.Current()
      updates.start(profile.value.version)
    } catch (e) {
      initError.value = message(e)
    }
  }

  function finish(action: ExitAction) {
    discardOpenDrafts()
    if (action === 'update') void updates.install()
    else if (action === 'restart') void Events.Emit('app:restart')
    else void Application.Quit()
  }

  function requestExit(action: 'quit' | 'restart', sender?: string) {
    if (sender !== 'tray' || updates.phase.value === 'installing') return
    exit.request(action)
    if (exit.pending.value) void Events.Emit('tray:show')
  }

  onBeforeUnmount(Events.On('wails:updater:download-progress', ({ data }) => updates.progress(data)))
  onBeforeUnmount(Events.On('tray:restart', ({ sender }) => requestExit('restart', sender)))
  onBeforeUnmount(Events.On('tray:quit', ({ sender }) => requestExit('quit', sender)))

  // Keep the native area exposed during a WebView resize in sync with the canvas.
  watch(
    activeTheme,
    () => {
      const rgb = parseInt(themeColor(getComputedStyle(document.documentElement), 'canvas').slice(1), 16)
      void Window.SetBackgroundColour(rgb >> 16, (rgb >> 8) & 255, rgb & 255, 255).catch(() => {})
    },
    { immediate: true },
  )

  return { profile, mode, initError, loadProfile, updates, exit }
}
