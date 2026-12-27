import { createApp, h } from 'vue'
import { Events, System, Window } from '@wailsio/runtime'
import AppTooltipProvider from './components/ui/AppTooltipProvider.vue'
import { startLanguage } from './i18n'
import { startDiagnostics } from './crash'
import { Crashes } from './desktop'
import { startAppearance } from './appearance'
import { startFileOpenModeSync } from './editor/preferences'
import { startWindowResizeGuard } from './windowResize'
import './theme.css'

// Wails enables WebView2's native menu in debug builds. Let component handlers run first.
document.addEventListener('contextmenu', (event) => event.preventDefault())

const params = new URLSearchParams(location.search)
const tray = document.documentElement.classList.contains('tray')
const editorId = tray ? null : params.get('editor')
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
if (import.meta.hot) import.meta.hot.dispose(stopLanguage)
if (import.meta.hot) import.meta.hot.dispose(stopAppearance)
if (import.meta.hot) import.meta.hot.dispose(stopFileOpenMode)
try {
  const { default: Root } = await (tray
    ? import('./components/TrayMenu.vue')
    : editorId
      ? import('./components/EditorWindow.vue')
      : import('./App.vue'))
  const rootProps = editorId ? { windowId: editorId } : undefined
  const app = createApp({ render: () => h(AppTooltipProvider, () => h(Root, rootProps)) })
  diagnostics.install(app)
  app.mount('#app')
} catch (reason) {
  diagnostics.startup(reason)
  throw reason
}
