import { shallowRef } from 'vue'
import type { Host } from '../desktop'
import { resolveTabPaneTarget, type Tab } from '../composables/useTabs.ts'
import { countSplitPanes, sanitizeSplitSnapshot, type SplitSnapshot } from '../terminal/layout.ts'
import { localShellName, parseLocalShell } from '../terminal/shells.ts'

export type PresetPaneTarget = { hostId?: string; shell?: string }

export type PresetTab =
  | {
      kind: 'terminal'
      hostId?: string
      shell?: string
      title?: string
      layout?: SplitSnapshot
      paneTargets?: Record<number, PresetPaneTarget>
    }
  | { kind: 'sftp'; hostId: string; initialPath?: string }

export type PresetTabEntry = {
  kind: 'local' | 'host' | 'sftp'
  label: string
  panes: number
  shell?: string
  hostIcon?: string
  hostColor?: string
}

export type SessionPreset = {
  id: string
  name: string
  tabs: PresetTab[]
  updatedAt: number
}

const storageKey = 'sessionPresets'
export const maxPresets = 50
export const maxPresetTabs = 24

function validId(value: unknown): value is string {
  return typeof value === 'string' && value.length > 0 && value.length <= 64 && !/\p{Cc}/u.test(value)
}

function validName(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    !!value.trim() &&
    [...value.trim()].length <= 60 &&
    !/\p{Cc}/u.test(value)
  )
}

function validRemoteDir(value: unknown): value is string {
  return typeof value === 'string' && value.startsWith('/') && value.length <= 1024 && !/[\x00-\x1f\x7f]/.test(value)
}

function sanitizePresetPaneTargets(raw: unknown): Record<number, PresetPaneTarget> | undefined {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return undefined
  const out: Record<number, PresetPaneTarget> = {}
  for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
    const idx = Number(k)
    if (!Number.isInteger(idx) || idx < 0 || idx >= 16 || !v || typeof v !== 'object') continue
    const spec = v as Record<string, unknown>
    if (typeof spec.hostId === 'string' && spec.hostId) {
      if (validId(spec.hostId)) out[idx] = { hostId: spec.hostId }
    } else {
      const shell = typeof spec.shell === 'string' && spec.shell ? parseLocalShell(spec.shell) : undefined
      out[idx] = shell ? { shell } : {}
    }
  }
  return Object.keys(out).length ? out : undefined
}

function sanitizePresetTab(raw: unknown): PresetTab | null {
  if (!raw || typeof raw !== 'object') return null
  const item = raw as Record<string, unknown>
  if (item.kind === 'terminal') {
    const layout = item.layout !== undefined ? sanitizeSplitSnapshot(item.layout) : undefined
    const paneTargets = sanitizePresetPaneTargets(item.paneTargets)
    if (typeof item.hostId === 'string' && item.hostId) {
      if (!validId(item.hostId)) return null
      return {
        kind: 'terminal',
        hostId: item.hostId,
        ...(layout ? { layout } : {}),
        ...(paneTargets ? { paneTargets } : {}),
      }
    }
    const shell = typeof item.shell === 'string' && item.shell ? parseLocalShell(item.shell) : undefined
    const title = validName(item.title) ? item.title.trim() : undefined
    return {
      kind: 'terminal',
      ...(shell ? { shell } : {}),
      ...(title ? { title } : {}),
      ...(layout ? { layout } : {}),
      ...(paneTargets ? { paneTargets } : {}),
    }
  }
  if (item.kind === 'sftp') {
    if (!validId(item.hostId)) return null
    const initialPath = validRemoteDir(item.initialPath) ? item.initialPath : undefined
    return { kind: 'sftp', hostId: item.hostId, ...(initialPath ? { initialPath } : {}) }
  }
  return null
}

export function parsePresets(raw: string | null): SessionPreset[] {
  if (!raw) return []
  try {
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const result: SessionPreset[] = []
    const seen = new Set<string>()
    for (const item of parsed) {
      if (result.length >= maxPresets || !item || typeof item !== 'object') continue
      const candidate = item as Record<string, unknown>
      if (!validId(candidate.id) || seen.has(candidate.id) || !validName(candidate.name)) continue
      if (!Array.isArray(candidate.tabs)) continue
      const tabs = candidate.tabs
        .slice(0, maxPresetTabs)
        .map(sanitizePresetTab)
        .filter((t): t is PresetTab => t !== null)
      if (!tabs.length) continue
      seen.add(candidate.id)
      const updatedAt =
        typeof candidate.updatedAt === 'number' && Number.isFinite(candidate.updatedAt) ? candidate.updatedAt : 0
      result.push({ id: candidate.id, name: candidate.name.trim(), tabs, updatedAt })
    }
    return result
  } catch {
    return []
  }
}

export function capturePresetTabs(tabs: readonly Tab[]): PresetTab[] {
  const captured: PresetTab[] = []
  for (const tab of tabs) {
    if (captured.length >= maxPresetTabs) break
    if (tab.kind === 'terminal') {
      const snap = tab.layout.snapshot()
      const layout = snap !== 0 ? snap : undefined
      const keys = tab.layout.leafKeys()
      const targets = keys.map((paneKey) => resolveTabPaneTarget(tab, paneKey))
      const firstTarget = targets[0] ?? { host: tab.host, shell: tab.shell }
      // Pick the first live leaf (or first saved host if pane 0 is an unsaved quick-connect).
      let primaryHost = firstTarget.host?.id ? firstTarget.host : null
      let primaryShell = firstTarget.host ? '' : firstTarget.shell || tab.shell || ''
      if (firstTarget.host && !firstTarget.host.id) {
        const saved = targets.find((item) => item.host?.id)
        if (saved?.host) {
          primaryHost = saved.host
        } else {
          const local = targets.find((item) => !item.host)
          if (!local) continue // All panes are unsaved quick-connect hosts.
          primaryShell = local.shell || ''
        }
      }

      const primaryHostId = primaryHost?.id || ''
      const paneTargets: Record<number, PresetPaneTarget> = {}
      targets.forEach((target, leafIndex) => {
        if (target.host) {
          if (!target.host.id) return
          if (target.host.id !== primaryHostId) paneTargets[leafIndex] = { hostId: target.host.id }
        } else if (primaryHostId || (target.shell || '') !== primaryShell) {
          paneTargets[leafIndex] = target.shell ? { shell: target.shell } : {}
        }
      })
      const hasMixedTargets = Object.keys(paneTargets).length > 0
      if (primaryHost) {
        captured.push({
          kind: 'terminal',
          hostId: primaryHost.id,
          ...(layout ? { layout } : {}),
          ...(hasMixedTargets ? { paneTargets } : {}),
        })
      } else {
        captured.push({
          kind: 'terminal',
          ...(primaryShell ? { shell: primaryShell } : {}),
          ...(!tab.host && tab.customTitle && tab.title ? { title: tab.title } : {}),
          ...(layout ? { layout } : {}),
          ...(hasMixedTargets ? { paneTargets } : {}),
        })
      }
    } else if (tab.kind === 'sftp') {
      if (!tab.host?.id) continue
      captured.push({
        kind: 'sftp',
        hostId: tab.host.id,
        ...(tab.initialPath ? { initialPath: tab.initialPath } : {}),
      })
    }
  }
  return captured
}

export function describePreset(preset: SessionPreset, hosts: readonly Host[]) {
  const byId = new Map(hosts.map((h) => [h.id, h]))
  let paneCount = 0
  let missingTabs = 0
  const missingHostIds = new Set<string>()
  const labels: string[] = []
  const entries: PresetTabEntry[] = []
  for (const tab of preset.tabs) {
    if (tab.kind === 'terminal') {
      const panes = countSplitPanes(tab.layout)
      paneCount += panes
      if (tab.hostId) {
        const h = byId.get(tab.hostId)
        if (!h) {
          missingTabs++
          missingHostIds.add(tab.hostId)
          for (const spec of Object.values(tab.paneTargets ?? {})) {
            if (spec.hostId && !byId.has(spec.hostId)) missingHostIds.add(spec.hostId)
          }
          continue
        }
        const extraNames: string[] = []
        for (const spec of Object.values(tab.paneTargets ?? {})) {
          if (spec.hostId && spec.hostId !== h.id) {
            const extra = byId.get(spec.hostId)
            if (!extra) {
              missingHostIds.add(spec.hostId)
            } else if (!extraNames.includes(extra.name)) {
              extraNames.push(extra.name)
            }
          } else if (!spec.hostId) {
            const localName = localShellName(spec.shell)
            if (!extraNames.includes(localName)) extraNames.push(localName)
          }
        }
        const label = extraNames.length
          ? extraNames.length === 1
            ? `${h.name} + ${extraNames[0]}`
            : `${h.name} + ${extraNames.length}`
          : panes > 1
            ? `${h.name} ×${panes}`
            : h.name
        labels.push(label)
        entries.push({
          kind: 'host',
          label,
          panes,
          hostIcon: h.icon,
          hostColor: h.color,
        })
      } else {
        const name = tab.title || localShellName(tab.shell)
        const extraNames: string[] = []
        for (const spec of Object.values(tab.paneTargets ?? {})) {
          if (spec.hostId) {
            const extra = byId.get(spec.hostId)
            if (!extra) {
              missingHostIds.add(spec.hostId)
            } else if (!extraNames.includes(extra.name)) {
              extraNames.push(extra.name)
            }
          } else if (spec.shell && spec.shell !== tab.shell) {
            const localName = localShellName(spec.shell)
            if (localName !== name && !extraNames.includes(localName)) extraNames.push(localName)
          }
        }
        const label = extraNames.length
          ? extraNames.length === 1
            ? `${name} + ${extraNames[0]}`
            : `${name} + ${extraNames.length}`
          : panes > 1
            ? `${name} ×${panes}`
            : name
        labels.push(label)
        entries.push({
          kind: 'local',
          label,
          panes,
          shell: tab.shell,
        })
      }
    } else {
      paneCount += 1
      const h = byId.get(tab.hostId)
      if (!h) {
        missingTabs++
        missingHostIds.add(tab.hostId)
        continue
      }
      const label = `SFTP · ${h.name}`
      labels.push(label)
      entries.push({
        kind: 'sftp',
        label,
        panes: 1,
        hostIcon: h.icon,
        hostColor: h.color,
      })
    }
  }
  return {
    tabCount: preset.tabs.length,
    paneCount,
    missingHosts: missingHostIds.size,
    availableTabs: preset.tabs.length - missingTabs,
    labels,
    entries,
  }
}

function readStored(): SessionPreset[] {
  try {
    return typeof localStorage !== 'undefined' ? parsePresets(localStorage.getItem(storageKey)) : []
  } catch {
    return []
  }
}

export const sessionPresets = shallowRef<SessionPreset[]>(readStored())

export function refreshSessionPresets() {
  sessionPresets.value = readStored()
}

function persist(next: SessionPreset[]): boolean {
  try {
    localStorage.setItem(storageKey, JSON.stringify(next))
    sessionPresets.value = next
    return true
  } catch {
    return false
  }
}

export function savePreset(name: string, tabs: PresetTab[]): SessionPreset | null {
  const trimmed = name.trim()
  if (!validName(trimmed) || !tabs.length || sessionPresets.value.length >= maxPresets) return null
  const preset: SessionPreset = {
    id: crypto.randomUUID(),
    name: trimmed,
    tabs: tabs.slice(0, maxPresetTabs),
    updatedAt: Date.now(),
  }
  if (!persist([preset, ...sessionPresets.value])) return null
  return preset
}

export function overwritePreset(id: string, tabs: PresetTab[]): boolean {
  if (!tabs.length) return false
  const next = sessionPresets.value.map((item) =>
    item.id === id ? { ...item, tabs: tabs.slice(0, maxPresetTabs), updatedAt: Date.now() } : item,
  )
  return persist(next)
}

export function deletePreset(id: string): boolean {
  return persist(sessionPresets.value.filter((item) => item.id !== id))
}
