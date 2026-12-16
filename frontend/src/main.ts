import { createApp, h } from 'vue'
import AppTooltipProvider from './components/ui/AppTooltipProvider.vue'
import { startAppearance } from './appearance'
import './theme.css'

// Wails enables WebView2's native menu in debug builds. Let component handlers run first.
document.addEventListener('contextmenu', (event) => event.preventDefault())

const tray = document.documentElement.classList.contains('tray')
const stopAppearance = startAppearance()
if (import.meta.hot) import.meta.hot.dispose(stopAppearance)
const { default: Root } = await (tray ? import('./components/TrayMenu.vue') : import('./App.vue'))
createApp({ render: () => h(AppTooltipProvider, () => h(Root)) }).mount('#app')
