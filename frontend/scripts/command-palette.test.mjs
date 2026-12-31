import test from 'node:test'
import assert from 'node:assert/strict'
import {
  filterPaletteItems,
  fuzzyScore,
  parsePaletteQuery,
} from '../src/composables/commandPalette.ts'

test('parsePaletteQuery extracts prefix category filters cleanly', () => {
  assert.deepEqual(parsePaletteQuery(''), { category: null, term: '' })
  assert.deepEqual(parsePaletteQuery('prod'), { category: null, term: 'prod' })
  assert.deepEqual(parsePaletteQuery('@web'), { category: 'host', term: 'web' })
  assert.deepEqual(parsePaletteQuery('# 终端'), { category: 'tab', term: '终端' })
  assert.deepEqual(parsePaletteQuery('>设置'), { category: 'action', term: '设置' })
  assert.deepEqual(parsePaletteQuery('!docker'), { category: 'snippet', term: 'docker' })
  assert.deepEqual(parsePaletteQuery('$dev'), { category: 'preset', term: 'dev' })
})

test('fuzzyScore ranks exact > prefix > substring > subsequence and rejects misses', () => {
  const exact = fuzzyScore('prod-web', 'prod-web')
  const prefix = fuzzyScore('prod-web-01', 'prod')
  const sub = fuzzyScore('my-prod-box', 'prod')
  const seq = fuzzyScore('p_r_o_d', 'prod')
  const miss = fuzzyScore('database', 'prod')
  assert.ok(exact > prefix)
  assert.ok(prefix > sub)
  assert.ok(sub > seq)
  assert.ok(seq > 0)
  assert.equal(miss, -1)
})

test('filterPaletteItems scopes by prefix and supports multi-token matching', () => {
  const items = [
    { id: '1', category: 'host', title: 'Production Web 01', subtitle: 'deploy@10.0.0.10', keywords: 'prod' },
    { id: '2', category: 'host', title: 'Staging DB', subtitle: 'dba@10.0.0.20', keywords: 'stage' },
    { id: '3', category: 'action', title: '打开设置', subtitle: '', keywords: 'settings' },
    { id: '4', category: 'snippet', title: 'Docker Logs', subtitle: 'docker compose logs -f', keywords: 'ops' },
  ]
  assert.deepEqual(
    filterPaletteItems(items, '@prod 10.0.0.10').map((i) => i.id),
    ['1'],
  )
  assert.deepEqual(
    filterPaletteItems(items, '>settings').map((i) => i.id),
    ['3'],
  )
  assert.deepEqual(
    filterPaletteItems(items, '!compose').map((i) => i.id),
    ['4'],
  )
})
