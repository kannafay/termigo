import assert from 'node:assert/strict'
import test from 'node:test'
import {
  hostBadgeStyle,
  hostColorIds,
  hostColorTokens,
  hostIconColorStyle,
  hostIconIds,
  normalizeHostColor,
  normalizeHostIcon,
} from '../src/hosts/appearance.ts'

test('host icon and color normalizers accept presets, map aliases to default, and reject unknowns', () => {
  assert.equal(hostIconIds.length, 12)
  assert.equal(hostColorIds.length, 8)
  assert.equal(normalizeHostIcon(''), '')
  assert.equal(normalizeHostIcon('server'), '')
  assert.equal(normalizeHostIcon('  DATABASE  '), 'database')
  assert.equal(normalizeHostIcon('hard-drive'), 'hard-drive')
  assert.equal(normalizeHostIcon('custom.png'), '')
  assert.equal(normalizeHostIcon(null), '')

  assert.equal(normalizeHostColor(''), '')
  assert.equal(normalizeHostColor('default'), '')
  assert.equal(normalizeHostColor('purple'), '')
  assert.equal(normalizeHostColor(' RED '), 'red')
  assert.equal(normalizeHostColor('#ff0000'), '')
  assert.equal(normalizeHostColor(undefined), '')
})

test('host color tokens and style helpers map defaults to accent and presets to theme variables', () => {
  assert.deepEqual(hostColorTokens(''), { fg: 'var(--accent)', bg: 'var(--accent-soft)' })
  assert.deepEqual(hostBadgeStyle(''), { color: 'var(--accent)', backgroundColor: 'var(--accent-soft)' })
  assert.equal(hostIconColorStyle(''), undefined)

  assert.deepEqual(hostColorTokens('green'), {
    fg: 'var(--host-color-green)',
    bg: 'var(--host-color-green-soft)',
  })
  assert.deepEqual(hostBadgeStyle('red'), {
    color: 'var(--host-color-red)',
    backgroundColor: 'var(--host-color-red-soft)',
  })
  assert.deepEqual(hostIconColorStyle('blue'), { color: 'var(--host-color-blue)' })
})
