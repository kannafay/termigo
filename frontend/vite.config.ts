import { readFileSync } from 'node:fs'
import { defineConfig, type PreviewServer, type ViteDevServer } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwind from '@tailwindcss/vite'
import wails from '@wailsio/runtime/plugins/vite'

// Standalone browser previews have no Windows resource table. Serve the PNG
// slices from the same ICO without copying them to public/ or dist/.
function serveIcons(server: ViteDevServer | PreviewServer) {
  const ico = readFileSync(new URL('../build/windows/termigo.ico', import.meta.url))
  const count = ico.readUInt16LE(4)
  for (let i = 0; i < count; i++) {
    const entry = 6 + i * 16
    const size = ico[entry] || 256
    const offset = ico.readUInt32LE(entry + 12)
    const frame = ico.subarray(offset, offset + ico.readUInt32LE(entry + 8))
    server.middlewares.use(`/icons/${size}/termigo.png`, (_, res) => {
      res.setHeader('Content-Type', 'image/png')
      res.end(frame)
    })
  }
}

export default defineConfig({
  plugins: [
    vue(),
    tailwind(),
    wails('./bindings'),
    { name: 'termigo-icons', configureServer: serveIcons, configurePreviewServer: serveIcons },
  ],
  // Discover the lazy editor imports before the first remote file opens.
  // Optimizing them on demand would reload the desktop window in dev mode.
  optimizeDeps: { entries: ['index.html', 'src/editor/monaco.ts'] },
  server: { host: '127.0.0.1', port: 9245, strictPort: true },
  build: { target: 'es2022' },
})
