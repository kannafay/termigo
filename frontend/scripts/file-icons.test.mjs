import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { resolveFileIconId, resolveFolderIconId } from '../src/components/fileIcons.ts'

const bundle = JSON.parse(
  readFileSync(new URL('../src/assets/file-icons.json', import.meta.url), 'utf8'),
)

test('all resolved VS Code Material file and folder icons exist in the offline bundle', () => {
  const fileCases = [
    ['Dockerfile', 'docker'],
    ['Dockerfile.prod', 'docker'],
    ['docker-compose.yml', 'docker'],
    ['compose.prod.yaml', 'docker'],
    ['nginx.conf', 'nginx'],
    ['nginx.site.conf', 'nginx'],
    ['Caddyfile', 'caddy'],
    ['Makefile', 'makefile'],
    ['package.json', 'nodejs'],
    ['package-lock.json', 'npm'],
    ['pnpm-lock.yaml', 'pnpm'],
    ['go.mod', 'go-mod'],
    ['main.go', 'go'],
    ['app.vue', 'vue'],
    ['index.tsx', 'react-ts'],
    ['types.d.ts', 'typescript-def'],
    ['bundle.js.map', 'javascript-map'],
    ['style.css.map', 'css-map'],
    ['backup.tar.gz', 'zip'],
    ['termigo.service', 'systemd'],
    ['.env.production', 'tune'],
    ['.bashrc', 'console'],
    ['deploy.sh', 'console'],
    ['build.ps1', 'powershell'],
    ['id_ed25519', 'key'],
    ['id_rsa.pub', 'key'],
    ['fullchain.pem', 'certificate'],
    ['hosts', 'hosts'],
    ['README.md', 'readme'],
    ['LICENSE', 'license'],
    ['CLAUDE.md', 'claude'],
    ['schema.sql', 'database'],
    ['config.yaml', 'yaml'],
    ['config.toml', 'toml'],
    ['notes.txt', 'document'],
    ['server.log', 'log'],
    ['photo.png', 'image'],
    ['unknown-binary', 'file'],
    ['', 'file'],
  ]

  for (const [name, expected] of fileCases) {
    const id = resolveFileIconId(name)
    assert.equal(id, expected, `file "${name}"`)
    assert.ok(bundle[id], `missing bundled file icon "${id}" for "${name}"`)
  }

  const folderCases = [
    ['src', 'folder-src'],
    ['dist', 'folder-dist'],
    ['.git', 'folder-git'],
    ['.github', 'folder-github'],
    ['node_modules', 'folder-node'],
    ['.ssh', 'folder-keys'],
    ['etc', 'folder-config'],
    ['nginx', 'folder-nginx'],
    ['logs', 'folder-log'],
    ['certs', 'folder-certificate'],
    ['backup', 'folder-backup'],
    ['components', 'folder-components'],
    ['random-folder', 'folder-base'],
    ['', 'folder-base'],
  ]

  for (const [name, expected] of folderCases) {
    const id = resolveFolderIconId(name)
    assert.equal(id, expected, `folder "${name}"`)
    assert.ok(bundle[id], `missing bundled folder icon "${id}" for "${name}"`)
  }
})

test('bundled icons include light-theme variants and preserve non-zero viewBox origins', () => {
  for (const id of ['hosts', 'toml', 'systemd', 'pnpm', 'vercel', 'next']) {
    assert.ok(bundle[id]?.lightBody, `expected lightBody variant for "${id}"`)
  }
  assert.equal(bundle.json?.top, -960)
  assert.equal(bundle.rollup?.left, 100)
  assert.equal(bundle.rollup?.top, 100)
})
