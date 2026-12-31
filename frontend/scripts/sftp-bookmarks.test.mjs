import test from 'node:test'
import assert from 'node:assert/strict'
import {
  bookmarkScopeKey,
  normalizeBookmarkPath,
  parseBookmarks,
  shortBookmarkName,
} from '../src/composables/sftpBookmarks.ts'

test('bookmarkScopeKey isolates host, ad-hoc remote, WSL, and local scopes', () => {
  assert.equal(bookmarkScopeKey({ id: 'h1', user: 'root', address: '1.2.3.4', port: 22 }), 'host:h1')
  assert.equal(bookmarkScopeKey({ id: '', user: 'root', address: '1.2.3.4', port: 22 }), 'remote:root@1.2.3.4:22')
  assert.equal(bookmarkScopeKey(null, 'Ubuntu'), 'wsl:Ubuntu')
  assert.equal(bookmarkScopeKey(null), 'local')
})

test('normalizeBookmarkPath and shortBookmarkName handle POSIX and Windows roots', () => {
  assert.equal(normalizeBookmarkPath('/var/log/nginx/'), '/var/log/nginx')
  assert.equal(normalizeBookmarkPath('/'), '/')
  assert.equal(normalizeBookmarkPath('C:\\'), 'C:\\')
  assert.equal(normalizeBookmarkPath('C:\\Users\\admin\\'), 'C:\\Users\\admin')
  assert.equal(normalizeBookmarkPath('此电脑'), '')
  assert.equal(shortBookmarkName('/var/log/nginx'), 'nginx')
  assert.equal(shortBookmarkName('/'), '/')
  assert.equal(shortBookmarkName('C:\\Users\\admin'), 'admin')
})

test('parseBookmarks deduplicates and filters invalid entries cleanly', () => {
  const raw = JSON.stringify({
    'host:1': [
      { path: '/etc/nginx/', createdAt: 10 },
      { path: '/etc/nginx', createdAt: 20 },
      { path: '   ', createdAt: 30 },
    ],
    local: [{ path: '此电脑', createdAt: 1 }],
  })
  const parsed = parseBookmarks(raw)
  assert.deepEqual(parsed, {
    'host:1': [{ path: '/etc/nginx', createdAt: 10 }],
  })
})
