import { createApp } from 'vue'
import './theme.css'

const tray = new URLSearchParams(location.search).has('tray')
document.documentElement.classList.toggle('tray', tray)
const { default: Root } = await (tray ? import('./components/TrayMenu.vue') : import('./App.vue'))
createApp(Root).mount('#app')
