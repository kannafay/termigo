import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { defineConfig, type Plugin, type PreviewServer, type ViteDevServer } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwind from '@tailwindcss/vite'
import wails from '@wailsio/runtime/plugins/vite'

const require = createRequire(import.meta.url)

// Bundle only the curated official OS/distro SVGs from Iconify JSON packs instead of the full sets.
const curatedBrandIcons: Record<string, { pack: string; name: string; monochrome?: boolean }> = {
  linux: { pack: '@iconify-json/logos/icons.json', name: 'linux-tux' },
  ubuntu: { pack: '@iconify-json/logos/icons.json', name: 'ubuntu' },
  debian: { pack: '@iconify-json/logos/icons.json', name: 'debian' },
  centos: { pack: '@iconify-json/devicon/icons.json', name: 'centos' },
  rockylinux: { pack: '@iconify-json/logos/icons.json', name: 'rocky-linux-icon' },
  almalinux: { pack: '@iconify-json/devicon/icons.json', name: 'almalinux' },
  redhat: { pack: '@iconify-json/logos/icons.json', name: 'redhat-icon' },
  fedora: { pack: '@iconify-json/logos/icons.json', name: 'fedora' },
  archlinux: { pack: '@iconify-json/logos/icons.json', name: 'archlinux' },
  opensuse: { pack: '@iconify-json/devicon/icons.json', name: 'opensuse' },
  nixos: { pack: '@iconify-json/devicon/icons.json', name: 'nixos' },
  freebsd: { pack: '@iconify-json/logos/icons.json', name: 'freebsd' },
  windows: { pack: '@iconify-json/logos/icons.json', name: 'microsoft-windows-icon' },
  macos: { pack: '@iconify-json/logos/icons.json', name: 'apple', monochrome: true },
  kali: { pack: '@iconify-json/devicon/icons.json', name: 'kalilinux' },
  raspberrypi: { pack: '@iconify-json/logos/icons.json', name: 'raspberry-pi' },
  docker: { pack: '@iconify-json/logos/icons.json', name: 'docker-icon' },
  kubernetes: { pack: '@iconify-json/logos/icons.json', name: 'kubernetes' },
  powershell: { pack: '@iconify-json/devicon/icons.json', name: 'powershell' },
  git: { pack: '@iconify-json/logos/icons.json', name: 'git-icon' },
  cmd: { pack: '@iconify-json/logos/icons.json', name: 'terminal' },
}

function brandIconsPlugin(): Plugin {
  const virtualId = 'virtual:brand-icons'
  const resolvedId = '\0' + virtualId
  return {
    name: 'termigo-brand-icons',
    resolveId(id) {
      if (id === virtualId) return resolvedId
    },
    load(id) {
      if (id !== resolvedId) return
      const packs = new Map<string, { width?: number; height?: number; icons: Record<string, { width?: number; height?: number; body: string }> }>()
      const entries: Record<string, { width: number; height: number; body: string; monochrome?: boolean }> = {}
      for (const [key, spec] of Object.entries(curatedBrandIcons)) {
        let pack = packs.get(spec.pack)
        if (!pack) {
          pack = require(spec.pack)
          packs.set(spec.pack, pack!)
        }
        const icon = pack!.icons[spec.name]
        if (!icon) throw new Error(`Missing icon "${spec.name}" in ${spec.pack}`)
        entries[key] = {
          width: icon.width ?? pack!.width ?? 128,
          height: icon.height ?? pack!.height ?? 128,
          body: icon.body,
          ...(spec.monochrome ? { monochrome: true } : {}),
        }
      }
      return `export const brandIcons = ${JSON.stringify(entries)};`
    },
  }
}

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
    brandIconsPlugin(),
    { name: 'termigo-icons', configureServer: serveIcons, configurePreviewServer: serveIcons },
  ],
  // Discover the lazy editor imports before the first remote file opens.
  // Optimizing them on demand would reload the desktop window in dev mode.
  optimizeDeps: { entries: ['index.html', 'src/editor/monaco.ts'] },
  server: { host: '127.0.0.1', port: 9245, strictPort: true },
  build: { target: 'es2022' },
})
