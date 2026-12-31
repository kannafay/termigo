import { mkdirSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const require = createRequire(import.meta.url)
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const output = resolve(root, 'src/assets/file-icons.json')

const pack = require('@iconify-json/material-icon-theme/icons.json')

// Curated VS Code Material Icon Theme file & folder icon IDs extracted offline
// from @iconify-json/material-icon-theme (MIT). Light-mode variants (*-light)
// are bundled automatically when present so icons stay crisp on both themes.
const curatedMaterialIcons = [
  // Generic / documents / system
  'document',
  'settings',
  'tune',
  'console',
  'powershell',
  'command',
  'database',
  'image',
  'svg',
  'video',
  'audio',
  'zip',
  'pdf',
  'table',
  'word',
  'powerpoint',
  'font',
  'key',
  'certificate',
  'lock',
  'log',
  'markdown',
  'readme',
  'changelog',
  'license',
  'authors',
  'contributing',
  'todo',
  'diff',
  'exe',
  'dll',
  'lib',
  'hex',
  'webassembly',

  // Web & frontend
  'javascript',
  'javascript-map',
  'typescript',
  'typescript-def',
  'react',
  'react-ts',
  'vue',
  'vue-config',
  'svelte',
  'angular',
  'astro',
  'astro-config',
  'html',
  'css',
  'css-map',
  'sass',
  'less',
  'tailwindcss',
  'postcss',
  'favicon',
  'robots',

  // Data, config & API
  'json',
  'yaml',
  'toml',
  'xml',
  'editorconfig',
  'http',
  'graphql',
  'prisma',
  'proto',

  // Languages
  'go',
  'go-mod',
  'python',
  'python-misc',
  'rust',
  'java',
  'jar',
  'kotlin',
  'scala',
  'c',
  'cpp',
  'h',
  'hpp',
  'csharp',
  'php',
  'ruby',
  'lua',
  'perl',
  'r',
  'dart',
  'swift',
  'zig',
  'elixir',
  'erlang',
  'haskell',
  'nim',
  'ocaml',
  'julia',
  'solidity',

  // Ops, containers, infra & tooling
  'docker',
  'nginx',
  'caddy',
  'systemd',
  'kubernetes',
  'helm',
  'terraform',
  'hcl',
  'vagrant',
  'makefile',
  'cmake',
  'gradle',
  'maven',
  'bazel',
  'nix',
  'jenkins',
  'gitlab',
  'github-actions-workflow',
  'travis',
  'circleci',
  'dependabot',
  'renovate',
  'hosts',
  'vim',
  'vscode',
  'cursor',
  'claude',
  'copilot',

  // JS ecosystem & cloud configs
  'git',
  'nodejs',
  'npm',
  'yarn',
  'pnpm',
  'bun',
  'deno',
  'vite',
  'webpack',
  'rollup',
  'esbuild',
  'babel',
  'eslint',
  'prettier',
  'tsconfig',
  'jest',
  'vitest',
  'playwright',
  'cypress',
  'storybook',
  'next',
  'nuxt',
  'remix',
  'tauri',
  'vercel',
  'netlify',
  'firebase',
  'supabase',
  'azure',
  'gcp',

  // Folders
  'folder-base',
  'folder-src',
  'folder-dist',
  'folder-public',
  'folder-resource',
  'folder-images',
  'folder-font',
  'folder-css',
  'folder-components',
  'folder-views',
  'folder-layout',
  'folder-hook',
  'folder-utils',
  'folder-shared',
  'folder-lib',
  'folder-packages',
  'folder-core',
  'folder-api',
  'folder-server',
  'folder-client',
  'folder-app',
  'folder-config',
  'folder-docs',
  'folder-log',
  'folder-test',
  'folder-scripts',
  'folder-temp',
  'folder-backup',
  'folder-archive',
  'folder-download',
  'folder-upload',
  'folder-docker',
  'folder-kubernetes',
  'folder-nginx',
  'folder-git',
  'folder-github',
  'folder-gitlab',
  'folder-vscode',
  'folder-cursor',
  'folder-node',
  'folder-database',
  'folder-migrations',
  'folder-keys',
  'folder-certificate',
  'folder-secure',
  'folder-home',
  'folder-desktop',
  'folder-admin',
  'folder-private',
  'folder-store',
  'folder-routes',
  'folder-middleware',
  'folder-i18n',
  'folder-plugin',
  'folder-theme',
  'folder-template',
  'folder-ci',
  'folder-gh-workflows',
  'folder-typescript',
  'folder-video',
  'folder-audio',
  'folder-ansible',
  'folder-aws',
  'folder-cloudflare',
  'folder-environment',
]

function extract(name) {
  const icon = pack.icons[name]
  if (!icon) throw new Error(`Missing icon "${name}" in @iconify-json/material-icon-theme`)
  const left = icon.left ?? 0
  const top = icon.top ?? 0
  return {
    ...(left ? { left } : {}),
    ...(top ? { top } : {}),
    width: icon.width ?? pack.width ?? 16,
    height: icon.height ?? pack.height ?? 16,
    body: icon.body,
  }
}

const entries = {
  // Official Material Icon Theme neutral fallback file outline (absent from the Iconify extract).
  file: {
    width: 24,
    height: 24,
    body: '<path fill="#90a4ae" d="M13 9h5.5L13 3.5zM6 2h8l6 6v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V4c0-1.11.89-2 2-2m0 2v16h12v-9h-7V4z"/>',
  },
}

let lightCount = 0
for (const name of curatedMaterialIcons) {
  const base = extract(name)
  const lightName = `${name}-light`
  if (pack.icons[lightName]) {
    const light = extract(lightName)
    entries[name] = {
      ...base,
      lightBody: light.body,
      ...((light.left ?? 0) !== (base.left ?? 0) ? { lightLeft: light.left ?? 0 } : {}),
      ...((light.top ?? 0) !== (base.top ?? 0) ? { lightTop: light.top ?? 0 } : {}),
      ...(light.width !== base.width || light.height !== base.height
        ? { lightWidth: light.width, lightHeight: light.height }
        : {}),
    }
    lightCount++
  } else {
    entries[name] = base
  }
}

mkdirSync(dirname(output), { recursive: true })
writeFileSync(output, JSON.stringify(entries) + '\n', 'utf8')
console.log(
  `Wrote ${Object.keys(entries).length} VS Code Material file/folder icons (${lightCount} with light variants) to ${output}`,
)
