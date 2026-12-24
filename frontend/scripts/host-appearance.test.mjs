import assert from 'node:assert/strict'
import test from 'node:test'
import {
  hostBadgeStyle,
  hostBrandIconIds,
  hostColorIds,
  hostColorTokens,
  hostGeneralIconIds,
  hostIconColorStyle,
  hostIconIds,
  isBrandHostIcon,
  normalizeHostColor,
  normalizeHostIcon,
} from '../src/hosts/appearance.ts'

test('host icon and color normalizers accept presets, map aliases to default, and reject unknowns', () => {
  assert.equal(hostGeneralIconIds.length, 12)
  assert.equal(hostBrandIconIds.length, 18)
  assert.equal(hostIconIds.length, 30)
  assert.equal(hostColorIds.length, 8)
  assert.equal(normalizeHostIcon(''), '')
  assert.equal(normalizeHostIcon('server'), '')
  assert.equal(normalizeHostIcon('  DATABASE  '), 'database')
  assert.equal(normalizeHostIcon('hard-drive'), 'hard-drive')
  assert.equal(normalizeHostIcon(' Ubuntu '), 'ubuntu')
  assert.equal(normalizeHostIcon('rockylinux'), 'rockylinux')
  assert.equal(normalizeHostIcon('custom.png'), '')
  assert.equal(normalizeHostIcon(null), '')

  assert.equal(isBrandHostIcon(''), false)
  assert.equal(isBrandHostIcon('database'), false)
  assert.equal(isBrandHostIcon('ubuntu'), true)
  assert.equal(isBrandHostIcon('Debian'), true)
  assert.equal(isBrandHostIcon('docker'), true)

  assert.equal(normalizeHostColor(''), '')
  assert.equal(normalizeHostColor('default'), '')
  assert.equal(normalizeHostColor('purple'), '')
  assert.equal(normalizeHostColor(' RED '), 'red')
  assert.equal(normalizeHostColor('#ff0000'), '')
  assert.equal(normalizeHostColor(undefined), '')
})

test('host color tokens and style helpers balance monochrome and brand OS icons cleanly', () => {
  assert.deepEqual(hostColorTokens(''), { fg: 'var(--accent)', bg: 'var(--accent-soft)' })
  assert.deepEqual(hostBadgeStyle(''), { color: 'var(--accent)', backgroundColor: 'var(--accent-soft)' })
  assert.equal(hostIconColorStyle(''), undefined)

  // Brand icons use a neutral badge surface by default so colorful logos never clash with the accent color.
  assert.deepEqual(hostColorTokens('', 'ubuntu'), { fg: 'var(--ink)', bg: 'var(--host-brand-bg)' })
  assert.deepEqual(hostBadgeStyle('', 'ubuntu'), { color: 'var(--ink)', backgroundColor: 'var(--host-brand-bg)' })
  assert.equal(hostIconColorStyle('', 'ubuntu'), undefined)
  assert.deepEqual(hostIconColorStyle('', 'macos'), { color: 'var(--ink)' })

  // Explicit badge colors still tint both general and brand icon badges.
  assert.deepEqual(hostColorTokens('green', 'ubuntu'), {
    fg: 'var(--host-color-green)',
    bg: 'var(--host-color-green-soft)',
  })
  assert.deepEqual(hostBadgeStyle('red', 'debian'), {
    color: 'var(--host-color-red)',
    backgroundColor: 'var(--host-color-red-soft)',
  })
  assert.deepEqual(hostIconColorStyle('blue', 'macos'), { color: 'var(--host-color-blue)' })
})
