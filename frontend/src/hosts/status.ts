export type HostConnectionState = 'connecting' | 'connected'

export type HostStatusEntry = {
  hostId: string
  state: HostConnectionState
}

export type HostStatusSummary = {
  state: HostConnectionState
  count: number
}

// Aggregate live terminal/SFTP/project sessions per host ID.
// Any active connected session takes precedence over a connecting session.
export function aggregateHostStatuses(
  entries: Iterable<HostStatusEntry>,
): Record<string, HostStatusSummary> {
  const counts = new Map<string, { connected: number; connecting: number }>()
  for (const entry of entries) {
    const id = entry.hostId.trim()
    if (!id) continue
    let bucket = counts.get(id)
    if (!bucket) {
      bucket = { connected: 0, connecting: 0 }
      counts.set(id, bucket)
    }
    if (entry.state === 'connected') bucket.connected++
    else bucket.connecting++
  }
  const summary: Record<string, HostStatusSummary> = {}
  for (const [id, bucket] of counts) {
    if (bucket.connected > 0) summary[id] = { state: 'connected', count: bucket.connected }
    else if (bucket.connecting > 0) summary[id] = { state: 'connecting', count: bucket.connecting }
  }
  return summary
}
