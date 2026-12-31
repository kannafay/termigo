import { reactive, shallowRef } from 'vue'
import { Sessions, type Host } from '../desktop'

export type HostLatencyState = {
  latencyMs: number // >0 ok, -1 error/timeout, 0 idle
  banner?: string
  error?: string
  testing: boolean
  updatedAt: number
}

export const hostLatencies = reactive<Record<string, HostLatencyState>>({})
export const probingBatch = shallowRef(false)

let nextProbeToken = 0
const probeTokens = new Map<string, number>()

export function hasAnyHostLatency(): boolean {
  return Object.values(hostLatencies).some((item) => item.testing || item.latencyMs !== 0)
}

export function clearHostLatency(hostId: string) {
  probeTokens.delete(hostId)
  delete hostLatencies[hostId]
}

export function clearAllHostLatencies() {
  probeTokens.clear()
  for (const key of Object.keys(hostLatencies)) {
    delete hostLatencies[key]
  }
}

export function hostLatencyTone(latencyMs?: number): 'good' | 'warn' | 'bad' | 'idle' {
  if (!latencyMs) return 'idle'
  if (latencyMs < 0) return 'bad'
  if (latencyMs < 120) return 'good'
  if (latencyMs < 300) return 'warn'
  return 'bad'
}

export async function probeHostLatency(host: Host) {
  if (!host.id) return null
  const existing = hostLatencies[host.id]
  if (existing?.testing) return null
  const token = ++nextProbeToken
  probeTokens.set(host.id, token)
  hostLatencies[host.id] = {
    latencyMs: existing?.latencyMs ?? 0,
    banner: existing?.banner,
    error: undefined,
    testing: true,
    updatedAt: existing?.updatedAt ?? 0,
  }
  try {
    const res = await Sessions.ProbeHost(host)
    if (probeTokens.get(host.id) !== token) return null
    hostLatencies[host.id] = {
      latencyMs: res.latencyMs,
      banner: res.banner,
      error: res.error,
      testing: false,
      updatedAt: Date.now(),
    }
    return res
  } catch {
    if (probeTokens.get(host.id) !== token) return null
    hostLatencies[host.id] = {
      latencyMs: -1,
      error: '测速失败',
      testing: false,
      updatedAt: Date.now(),
    }
    return null
  }
}

export async function probeHostsLatency(hosts: readonly Host[]) {
  const valid = hosts.filter((h) => !!h.id && !hostLatencies[h.id]?.testing)
  if (!valid.length) return
  probingBatch.value = true
  const tokens = new Map<string, number>()
  for (const h of valid) {
    const token = ++nextProbeToken
    probeTokens.set(h.id, token)
    tokens.set(h.id, token)
    const prev = hostLatencies[h.id]
    hostLatencies[h.id] = {
      latencyMs: prev?.latencyMs ?? 0,
      banner: prev?.banner,
      error: undefined,
      testing: true,
      updatedAt: prev?.updatedAt ?? 0,
    }
  }
  try {
    const results = (await Sessions.ProbeHosts([...valid])) ?? []
    const now = Date.now()
    for (const res of results) {
      if (!res.hostId || probeTokens.get(res.hostId) !== tokens.get(res.hostId)) continue
      hostLatencies[res.hostId] = {
        latencyMs: res.latencyMs,
        banner: res.banner,
        error: res.error,
        testing: false,
        updatedAt: now,
      }
    }
  } catch {
    const now = Date.now()
    for (const h of valid) {
      if (probeTokens.get(h.id) !== tokens.get(h.id)) continue
      hostLatencies[h.id] = {
        latencyMs: -1,
        error: '测速失败',
        testing: false,
        updatedAt: now,
      }
    }
  } finally {
    probingBatch.value = false
  }
}
