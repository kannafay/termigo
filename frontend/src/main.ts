import { createApp, h } from 'vue'
import { Events, System, Window } from '@wailsio/runtime'
import AppTooltipProvider from './components/ui/AppTooltipProvider.vue'
import { startLanguage } from './i18n'
import { startDiagnostics } from './crash'
import { Crashes } from './desktop'
import { startAppearance } from './appearance'
import { startFileOpenModeSync } from './editor/preferences'
import { startLocalShellSync } from './terminal/shells'
import { startCommandNotifySync } from './terminal/notify'
import { startBindingsSync } from './shortcuts'
import { startConfirmCloseSync } from './composables/useTabActions'
import { startDraftRecoverySync } from './composables/useDraftRecovery'
import { startSftpBookmarksSync } from './composables/sftpBookmarks'
import { startWindowResizeGuard } from './windowResize'
import './theme.css'

// Wails enables WebView2's native menu in debug builds. Let component handlers run first.
document.addEventListener('contextmenu', (event) => event.preventDefault())

const params = new URLSearchParams(location.search)
const tray = params.has('tray')
const standbyToken = tray ? null : params.get('standby')
const workspaceWindowId = tray || standbyToken ? null : (params.get('window') ?? params.get('editor'))
const diagnostics = startDiagnostics(Crashes.Report)
if (import.meta.hot) import.meta.hot.dispose(diagnostics.stop)
if (!tray) {
  const wailsWindow = window as { _wails?: { setResizable?: (value: boolean) => void } }
  const stopWindowResize = startWindowResizeGuard({
    isMaximised: () => (System.IsDesktop() ? Window.IsMaximised() : Promise.resolve(false)),
    onMaximise: (handler) => Events.On(Events.Types.Common.WindowMaximise, handler),
    onRestore: (handler) => Events.On(Events.Types.Common.WindowRestore, handler),
    setResizable: (value) => wailsWindow._wails?.setResizable?.(value),
  })
  if (import.meta.hot) import.meta.hot.dispose(stopWindowResize)
}
const stopAppearance = startAppearance()
const stopLanguage = startLanguage()
const stopFileOpenMode = startFileOpenModeSync()
const stopLocalShell = startLocalShellSync()
const stopCommandNotify = startCommandNotifySync()
const stopBindings = startBindingsSync()
const stopConfirmClose = startConfirmCloseSync()
const stopDraftRecovery = startDraftRecoverySync()
const stopSftpBookmarks = startSftpBookmarksSync()
if (import.meta.hot) import.meta.hot.dispose(stopLanguage)
if (import.meta.hot) import.meta.hot.dispose(stopAppearance)
if (import.meta.hot) import.meta.hot.dispose(stopFileOpenMode)
if (import.meta.hot) import.meta.hot.dispose(stopLocalShell)
if (import.meta.hot) import.meta.hot.dispose(stopCommandNotify)
if (import.meta.hot) import.meta.hot.dispose(stopBindings)
if (import.meta.hot) import.meta.hot.dispose(stopConfirmClose)
if (import.meta.hot) import.meta.hot.dispose(stopDraftRecovery)
if (import.meta.hot) import.meta.hot.dispose(stopSftpBookmarks)
try {
  const isWorkspaceWindow = !!workspaceWindowId || !!standbyToken
  const { default: Root } = await (tray
    ? import('./components/TrayMenu.vue')
    : isWorkspaceWindow
      ? import('./components/WorkspaceWindow.vue')
      : import('./App.vue'))
  const rootProps = isWorkspaceWindow
    ? { windowId: workspaceWindowId ?? '', standbyToken: standbyToken ?? undefined }
    : undefined
  const app = createApp({ render: () => h(AppTooltipProvider, () => h(Root, rootProps)) })
  diagnostics.install(app)
  app.mount('#app')
} catch (reason) {
  diagnostics.startup(reason)
  throw reason
}
