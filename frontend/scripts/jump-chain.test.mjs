import assert from 'node:assert/strict'
import test from 'node:test'
import {
  hostJumpChain,
  maxJumpHops,
  mergeLogin,
  sameJumpChain,
  validateJumpSelection,
  wouldCreateJumpCycle,
} from '../src/hosts/jumpChain.ts'

test('hostJumpChain and sameJumpChain handle single and multi-hop configs', () => {
  assert.deepEqual(hostJumpChain(null), [])
  assert.deepEqual(hostJumpChain({ jumpId: 'a' }), ['a'])
  assert.deepEqual(hostJumpChain({ jumpId: 'a', jumpIds: ['a', 'b'] }), ['a', 'b'])
  assert.equal(sameJumpChain({ jumpId: 'a' }, { jumpIds: ['a'] }), true)
  assert.equal(sameJumpChain({ jumpIds: ['a', 'b'] }, { jumpIds: ['b', 'a'] }), false)
})

test('validateJumpSelection detects cycles, duplicates and max hop limit', () => {
  const hosts = [
    { id: 'h1' },
    { id: 'h2', jumpId: 'h1' },
    { id: 'h3', jumpId: 'h2' },
    { id: 'h4' },
  ]
  assert.equal(wouldCreateJumpCycle(hosts, 'h1', 'h1'), true)
  assert.equal(wouldCreateJumpCycle(hosts, 'h1', 'h2'), true)
  assert.equal(wouldCreateJumpCycle(hosts, 'h1', 'h3'), true)
  assert.equal(wouldCreateJumpCycle(hosts, 'h1', 'h4'), false)

  assert.deepEqual(validateJumpSelection(hosts, 'h4', ['h1', 'h2']), { ok: true, ids: ['h1', 'h2'] })
  assert.deepEqual(validateJumpSelection(hosts, 'h4', ['h3']), { ok: true, ids: ['h1', 'h2', 'h3'] })
  assert.deepEqual(validateJumpSelection(hosts, 'h4', ['h2', 'h1']), { ok: false, reason: 'duplicate' })
  assert.deepEqual(validateJumpSelection(hosts, 'h1', ['h4', 'h3']), { ok: false, reason: 'cycle' })

  const chain = Array.from({ length: maxJumpHops + 1 }, (_, i) => ({
    id: `n${i}`,
    jumpId: i > 0 ? `n${i - 1}` : '',
  }))
  assert.equal(validateJumpSelection(chain, 'target', [`n${maxJumpHops - 1}`]).ok, true)
  assert.deepEqual(validateJumpSelection(chain, 'target', [`n${maxJumpHops}`]), { ok: false, reason: 'limit' })
})

test('mergeLogin preserves per-hop jumpSecrets, jumpConfirms and jumps snapshot', () => {
  const hop1 = { id: 'j1', address: 'j1.test' }
  const hop2 = { id: 'j2', address: 'j2.test' }
  const step1 = mergeLogin(
    {},
    { step: 'trustJump', jump: hop1, jumps: [hop1, hop2], jumpIndex: 0, fingerprint: 'fp1' },
    { jumpConfirms: { j1: 'fp1' } },
  )
  const step2 = mergeLogin(
    step1,
    { step: 'jump', jump: hop1, jumps: [hop1, hop2], jumpIndex: 0 },
    { jumpSecrets: { j1: 's1' } },
  )
  const step3 = mergeLogin(
    step2,
    { step: 'jump', jump: hop2, jumps: [hop1, hop2], jumpIndex: 1 },
    { jumpSecrets: { j2: 's2' } },
  )
  assert.deepEqual(step3.jumps, [hop1, hop2])
  assert.deepEqual(step3.jump, hop1)
  assert.deepEqual(step3.jumpConfirms, { j1: 'fp1' })
  assert.deepEqual(step3.jumpSecrets, { j1: 's1', j2: 's2' })
})
