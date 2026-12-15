import { createApp, h } from 'vue'
import AppTooltipProvider from './components/ui/AppTooltipProvider.vue'
import './theme.css'

// Wails enables WebView2's native menu in debug builds. Let component handlers run first.
document.addEventListener('contextmenu', (event) => event.preventDefault())

const tray = new URLSearchParams(location.search).has('tray')
document.documentElement.classList.toggle('tray', tray)
const { default: Root } = await (tray ? import('./components/TrayMenu.vue') : import('./App.vue'))
createApp({ render: () => h(AppTooltipProvider, () => h(Root)) }).mount('#app')
