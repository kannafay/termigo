export interface MarqueeRect {
  left: number
  top: number
  right: number
  bottom: number
}

export function rectsIntersect(a: MarqueeRect, b: MarqueeRect): boolean {
  return a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top
}

export function applyMarqueeSelection(
  base: ReadonlySet<string>,
  hitIds: ReadonlySet<string>,
  mode: 'replace' | 'add' | 'toggle',
): Set<string> {
  if (mode === 'replace') return new Set(hitIds)
  const next = new Set(base)
  if (mode === 'add') {
    for (const id of hitIds) next.add(id)
    return next
  }
  for (const id of hitIds) {
    if (next.has(id)) next.delete(id)
    else next.add(id)
  }
  return next
}

export function toggleHostSelection(selected: ReadonlySet<string>, id: string): Set<string> {
  const next = new Set(selected)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  return next
}

export function selectHostRange(
  visibleIds: readonly string[],
  selected: ReadonlySet<string>,
  anchorId: string,
  targetId: string,
  additive = true,
): Set<string> {
  const targetIdx = visibleIds.indexOf(targetId)
  if (targetIdx < 0) return new Set(selected)
  const anchorIdx = anchorId ? visibleIds.indexOf(anchorId) : -1
  if (anchorIdx < 0) {
    const next = additive ? new Set(selected) : new Set<string>()
    next.add(targetId)
    return next
  }
  const start = Math.min(anchorIdx, targetIdx)
  const end = Math.max(anchorIdx, targetIdx)
  const next = additive ? new Set(selected) : new Set<string>()
  for (let i = start; i <= end; i++) {
    next.add(visibleIds[i]!)
  }
  return next
}

export function pruneHostSelection(selected: ReadonlySet<string>, validIds: ReadonlySet<string>): Set<string> {
  let changed = false
  for (const id of selected) {
    if (!validIds.has(id)) {
      changed = true
      break
    }
  }
  if (!changed) return new Set(selected)
  const next = new Set<string>()
  for (const id of selected) {
    if (validIds.has(id)) next.add(id)
  }
  return next
}

// Order deletions so hosts referencing other selected hosts as jump hops are
// deleted before the jump hosts they depend on.
export function orderHostsForDeletion<T extends { id: string; jumpId?: string; jumpIds?: string[] | null }>(
  targets: readonly T[],
): T[] {
  const byId = new Map(targets.map((h) => [h.id, h]))
  const visited = new Set<string>()
  const result: T[] = []

  function jumpsOf(h: T): string[] {
    if (h.jumpIds?.length) return h.jumpIds
    return h.jumpId ? [h.jumpId] : []
  }

  // Dependents must come BEFORE their jump targets.
  const dependents = new Map<string, string[]>()
  for (const h of targets) {
    for (const jid of jumpsOf(h)) {
      if (!byId.has(jid)) continue
      const list = dependents.get(jid) ?? []
      list.push(h.id)
      dependents.set(jid, list)
    }
  }

  const active = new Set<string>()
  function visit(id: string) {
    if (visited.has(id) || active.has(id)) return
    active.add(id)
    for (const dep of dependents.get(id) ?? []) {
      visit(dep)
    }
    active.delete(id)
    visited.add(id)
    const item = byId.get(id)
    if (item) result.push(item)
  }

  for (const h of targets) visit(h.id)
  return result
}
