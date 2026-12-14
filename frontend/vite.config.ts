import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwind from '@tailwindcss/vite'
import wails from '@wailsio/runtime/plugins/vite'

export default defineConfig({
  plugins: [vue(), tailwind(), wails('./bindings')],
  server: { host: '127.0.0.1', port: 9245, strictPort: true },
  build: { target: 'es2022' },
})
