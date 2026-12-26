import assert from 'node:assert/strict'
import test from 'node:test'
import { languageFor, languageLabel } from '../src/editor/language.ts'

const defs = [
  { id: 'json', extensions: ['.json'] },
  { id: 'yaml', extensions: ['.yaml', '.yml'] },
  { id: 'go', extensions: ['.go'] },
  { id: 'shell', extensions: ['.sh'] },
]

test('languageFor detects common Linux dotfiles, server configs, and shebangs', () => {
  assert.equal(languageFor('.bash_history', 'apt update\n', defs), 'shell')
  assert.equal(languageFor('.bash_aliases', 'alias ll="ls -la"\n', defs), 'shell')
  assert.equal(languageFor('.zshrc', 'export PATH=$PATH:/usr/local/bin\n', defs), 'shell')
  assert.equal(languageFor('sshd_config', 'Port 22\n', defs), 'shell')
  assert.equal(languageFor('hosts', '127.0.0.1 localhost\n', defs), 'shell')
  assert.equal(languageFor('Makefile', 'all:\n\techo ok\n', defs), 'shell')

  assert.equal(languageFor('nginx.conf', 'server {}\n', defs), 'ini')
  assert.equal(languageFor('x-ui.service', '[Unit]\nDescription=x-ui\n', defs), 'ini')
  assert.equal(languageFor('.env.production', 'NODE_ENV=production\n', defs), 'ini')
  assert.equal(languageFor('.gitconfig', '[user]\nname = dev\n', defs), 'ini')
  assert.equal(languageFor('config.toml', '[server]\nport = 8080\n', defs), 'ini')

  assert.equal(languageFor('.eslintrc', '{"root":true}\n', defs), 'json')
  assert.equal(languageFor('docker-compose.prod.yml', 'services:\n', defs), 'yaml')
  assert.equal(languageFor('Dockerfile.release', 'FROM alpine\n', defs), 'dockerfile')
  assert.equal(languageFor('App.vue', '<template></template>', defs), 'html')

  assert.equal(languageFor('deploy', '#!/usr/bin/env python3\nprint(1)\n', defs), 'python')
  assert.equal(languageFor('run', '#!/bin/bash\necho hi\n', defs), 'shell')
  assert.equal(languageFor('README', 'plain notes\n', defs), 'plaintext')

  assert.equal(languageLabel('shell'), 'Shell')
  assert.equal(languageLabel('ini'), 'INI / Conf')
  assert.equal(languageLabel('custom'), 'custom')
})
