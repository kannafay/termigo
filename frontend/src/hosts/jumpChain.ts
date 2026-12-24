import type { Host, Login, OpenResult } from '../desktop'

export const maxJumpHops = 8

export function hostJumpChain(host: Pick<Host, 'jumpId' | 'jumpIds'> | null | undefined): string[] {
  if (!host) return []
  if (host.jumpIds?.length) return [...host.jumpIds]
  if (host.jumpId) return [host.jumpId]
  return []
}

export function sameJumpChain(
  a: Pick<Host, 'jumpId' | 'jumpIds'> | null | undefined,
  b: Pick<Host, 'jumpId' | 'jumpIds'> | null | undefined,
): boolean {
  const left = hostJumpChain(a)
  const right = hostJumpChain(b)
  return left.length === right.length && left.every((id, index) => id === right[index])
}

export function wouldCreateJumpCycle(hosts: readonly Host[], currentId: string, candidateId: string): boolean {
  if (!candidateId) return true
  if (currentId && candidateId === currentId) return true
  if (!currentId) return false
  const byId = new Map(hosts.map((h) => [h.id, h]))
  const visited = new Set<string>()
  const stack = [candidateId]
  while (stack.length) {
    const id = stack.pop()!
    if (id === currentId) return true
    if (visited.has(id)) continue
    visited.add(id)
    const item = byId.get(id)
    if (!item) continue
    for (const next of hostJumpChain(item)) stack.push(next)
  }
  return false
}

export type JumpValidation =
  | { ok: true; ids: string[] }
  | { ok: false; reason: 'missing' | 'cycle' | 'duplicate' | 'limit' }

// Mirrors backend expandJumpChain: recursively expands the first hop's own chain,
// then appends subsequent explicit hops directly.
export function validateJumpSelection(
  hosts: readonly Host[],
  currentId: string,
  selected: readonly string[],
): JumpValidation {
  if (!selected.length) return { ok: true, ids: [] }
  if (selected.length > maxJumpHops) return { ok: false, reason: 'limit' }
  const byId = new Map(hosts.map((h) => [h.id, h]))
  const visiting = new Set<string>(currentId ? [currentId] : [])

  function collect(ids: readonly string[]): JumpValidation {
    const first = byId.get(ids[0]!)
    if (!first) return { ok: false, reason: 'missing' }
    if (visiting.has(first.id)) return { ok: false, reason: 'cycle' }
    const hops: string[] = []
    const sub = hostJumpChain(first)
    if (sub.length) {
      visiting.add(first.id)
      const prefix = collect(sub)
      visiting.delete(first.id)
      if (!prefix.ok) return prefix
      hops.push(...prefix.ids)
    }
    hops.push(first.id)
    if (hops.length > maxJumpHops) return { ok: false, reason: 'limit' }
    for (const id of ids.slice(1)) {
      if (!byId.has(id)) return { ok: false, reason: 'missing' }
      if (wouldCreateJumpCycle(hosts, currentId, id)) return { ok: false, reason: 'cycle' }
      hops.push(id)
      if (hops.length > maxJumpHops) return { ok: false, reason: 'limit' }
    }
    return { ok: true, ids: hops }
  }

  for (const id of selected) {
    if (wouldCreateJumpCycle(hosts, currentId, id)) return { ok: false, reason: 'cycle' }
  }
  const expanded = collect(selected)
  if (!expanded.ok) return expanded
  const seen = new Set<string>(currentId ? [currentId] : [])
  for (const id of expanded.ids) {
    if (currentId && id === currentId) return { ok: false, reason: 'cycle' }
    if (seen.has(id)) return { ok: false, reason: 'duplicate' }
    seen.add(id)
  }
  return expanded
}

export function mergeLogin(
  current: Login,
  prompt: OpenResult | undefined,
  reply: Login,
  lastJumps?: Host[] | null,
  lastJump?: Host | null,
): Login {
  const jumps = lastJumps?.length ? lastJumps : prompt?.jumps?.length ? prompt.jumps : current.jumps
  const jump = lastJump ?? jumps?.[0] ?? prompt?.jump ?? current.jump
  const jumpSecrets =
    current.jumpSecrets || reply.jumpSecrets ? { ...current.jumpSecrets, ...reply.jumpSecrets } : undefined
  const jumpConfirms =
    current.jumpConfirms || reply.jumpConfirms ? { ...current.jumpConfirms, ...reply.jumpConfirms } : undefined
  return {
    ...current,
    ...reply,
    jump,
    jumps,
    jumpSecrets,
    jumpConfirms,
  }
}
