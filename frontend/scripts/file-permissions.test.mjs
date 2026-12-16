import assert from 'node:assert/strict'
import { test } from 'node:test'
import { canEdit } from '../src/composables/fileActions.ts'
import {
  parsePermissions,
  symbolicPermissions,
  togglePermission,
} from '../src/composables/filePermissions.ts'
import { sortedEntries } from '../src/composables/useDirectory.ts'

test('permissions apply only to one remote file or directory with a reported mode', () => {
  const file = { kind: 'file', permissions: '000' }
  const directory = { kind: 'directory', permissions: '755' }
  assert.ok(canEdit('permissions', [file]))
  assert.ok(canEdit('permissions', [directory]))
  for (const items of [[], [file, directory], [{ kind: 'file' }], [{ kind: 'link', permissions: '777' }]]) {
    assert.equal(canEdit('permissions', items), false)
  }
})

test('octal input and checkboxes keep special bits until explicitly cleared', () => {
  for (const invalid of ['', '64', '008', '0099', '1.2', '0x40', '-07', ' 700', '00000']) {
    assert.equal(parsePermissions(invalid), undefined)
  }
  assert.equal(parsePermissions('000'), 0)
  assert.equal(parsePermissions('750', '2755'), 0o2750)
  assert.equal(parsePermissions('0750', '2755'), 0o750)
  assert.equal(togglePermission(0o2755, 0o2000, '2755'), '0755')
  assert.equal(togglePermission(0o755, 0o4000, '755'), '4755')
  assert.equal(togglePermission(1, 1, '001'), '000')
  for (let mode = 0; mode <= 0o7777; mode++) {
    const raw = mode.toString(8).padStart(3, '0')
    assert.equal(parsePermissions(raw), mode)
    for (let bit = 1; bit <= 0o4000; bit <<= 1) {
      assert.equal(parsePermissions(togglePermission(mode, bit, raw), raw), mode ^ bit)
    }
  }
})

test('permission preview shows execute, special flags, and non-executable variants', () => {
  assert.equal(symbolicPermissions(0), '---------')
  assert.equal(symbolicPermissions(0o640), 'rw-r-----')
  assert.equal(symbolicPermissions(0o755), 'rwxr-xr-x')
  assert.equal(symbolicPermissions(0o7777), 'rwsrwsrwt')
  assert.equal(symbolicPermissions(0o7644), 'rwSr-Sr-T')
})

test('permission sorting handles unavailable modes and keeps directories first', () => {
  const entries = [
    { kind: 'file', name: 'a', permissions: '777' },
    { kind: 'file', name: 'b', permissions: '1000' },
    { kind: 'directory', name: 'd', permissions: '755' },
    { kind: 'file', name: 'c' },
    { kind: 'file', name: 'e', permissions: '000' },
  ]
  const names = (reverse) => sortedEntries(entries, 'permissions', reverse).map((item) => item.name)
  assert.deepEqual(names(false), ['d', 'c', 'e', 'a', 'b'])
  assert.deepEqual(names(true), ['d', 'b', 'a', 'e', 'c'])
})
