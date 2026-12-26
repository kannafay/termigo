import { mkdirSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const require = createRequire(import.meta.url)
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const output = resolve(root, 'src/assets/brand-icons.json')

// Curated official OS, distro, and shell SVGs extracted from Iconify JSON packs.
const curatedBrandIcons = {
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

const packs = new Map()
const entries = {}

for (const [key, spec] of Object.entries(curatedBrandIcons)) {
  let pack = packs.get(spec.pack)
  if (!pack) {
    pack = require(spec.pack)
    packs.set(spec.pack, pack)
  }
  const icon = pack.icons[spec.name]
  if (!icon) throw new Error(`Missing icon "${spec.name}" in ${spec.pack}`)
  entries[key] = {
    width: icon.width ?? pack.width ?? 128,
    height: icon.height ?? pack.height ?? 128,
    body: icon.body,
    ...(spec.monochrome ? { monochrome: true } : {}),
  }
}

mkdirSync(dirname(output), { recursive: true })
writeFileSync(output, JSON.stringify(entries, null, 2) + '\n', 'utf8')
console.log(`Wrote ${Object.keys(entries).length} official brand icons to ${output}`)
