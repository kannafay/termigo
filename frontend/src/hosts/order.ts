export interface HostOrderEntry {
  id: string
  group: string
}

export type HostDropTarget =
  | { kind: 'before' | 'after'; hostId: string; group: string }
  | { kind: 'into-group'; group: string; position?: 'start' | 'end' }

export function validGroupName(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.length > 0 &&
    value === value.trim() &&
    [...value].length <= 40 &&
    !/\p{Cc}/u.test(value)
  )
}

export function parseGroupOrder(raw: string | null): string[] {
  if (!raw) return []
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const seen = new Set<string>()
    const result: string[] = []
    for (const item of parsed) {
      if (!validGroupName(item) || seen.has(item)) continue
      seen.add(item)
      result.push(item)
    }
    return result
  } catch {
    return []
  }
}

export function parseCollapsedGroups(raw: string | null): string[] {
  if (!raw) return []
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const seen = new Set<string>()
    const result: string[] = []
    for (const item of parsed) {
      if (item !== '' && !validGroupName(item)) continue
      if (seen.has(item)) continue
      seen.add(item)
      result.push(item)
    }
    return result
  } catch {
    return []
  }
}

export function sortGroups(names: Iterable<string>, savedOrder: readonly string[], locale: string): string[] {
  const available = new Set<string>()
  for (const name of names) {
    if (name) available.add(name)
  }
  const ordered: string[] = []
  for (const name of savedOrder) {
    if (available.delete(name)) ordered.push(name)
  }
  const rest = [...available].sort((a, b) => a.localeCompare(b, locale, { numeric: true }))
  return [...ordered, ...rest]
}

export function computeGroupReorder(
  currentGroups: readonly string[],
  draggedGroup: string,
  targetIndex: number,
): string[] | null {
  const from = currentGroups.indexOf(draggedGroup)
  if (from < 0 || currentGroups.length < 2) return null
  const clamped = Math.max(0, Math.min(targetIndex, currentGroups.length))
  const without = currentGroups.filter((name) => name !== draggedGroup)
  const insertAt = clamped > from ? clamped - 1 : clamped
  without.splice(Math.max(0, Math.min(insertAt, without.length)), 0, draggedGroup)
  if (without.every((name, i) => name === currentGroups[i])) return null
  return without
}

export function computeHostReorder(
  hosts: readonly HostOrderEntry[],
  draggedId: string,
  target: HostDropTarget,
  preserveGroup = false,
): HostOrderEntry[] | null {
  const from = hosts.findIndex((item) => item.id === draggedId)
  if (from < 0) return null
  const dragged = hosts[from]!
  const nextGroup = preserveGroup ? dragged.group : target.group
  const without: HostOrderEntry[] = []
  for (const item of hosts) {
    if (item.id !== draggedId) without.push({ id: item.id, group: item.group })
  }

  let insertAt: number
  if (target.kind === 'into-group') {
    if (target.position === 'start') {
      const first = without.findIndex((item) => item.group === target.group)
      insertAt = first >= 0 ? first : without.length
    } else {
      let last = -1
      for (let i = without.length - 1; i >= 0; i--) {
        if (without[i]!.group === target.group) {
          last = i
          break
        }
      }
      insertAt = last >= 0 ? last + 1 : without.length
    }
  } else if (target.hostId === draggedId) {
    insertAt = from
  } else {
    const idx = without.findIndex((item) => item.id === target.hostId)
    if (idx < 0) return null
    insertAt = target.kind === 'before' ? idx : idx + 1
  }

  without.splice(insertAt, 0, { id: dragged.id, group: nextGroup })
  const unchanged =
    without.length === hosts.length &&
    without.every((item, i) => item.id === hosts[i]!.id && item.group === hosts[i]!.group)
  return unchanged ? null : without
}
