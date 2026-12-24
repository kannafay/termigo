import { shallowRef } from 'vue'
import type { Host } from '../desktop'
import type { Tab } from '../composables/useTabs'
import { countSplitPanes, sanitizeSplitSnapshot, type SplitSnapshot } from '../terminal/layout.ts'
import { parseLocalShell } from '../terminal/shells.ts'

export type PresetTab =
  | { kind: 'terminal'; hostId?: string; shell?: string; title?: string; layout?: SplitSnapshot }
  | { kind: 'sftp'; hostId: string; initialPath?: string }
  | { kind: 'project'; hostId: string; root: string }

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

function sanitizePresetTab(raw: unknown): PresetTab | null {
  if (!raw || typeof raw !== 'object') return null
  const item = raw as Record<string, unknown>
  if (item.kind === 'terminal') {
    const layout = item.layout !== undefined ? sanitizeSplitSnapshot(item.layout) : undefined
    if (typeof item.hostId === 'string' && item.hostId) {
      if (!validId(item.hostId)) return null
      return { kind: 'terminal', hostId: item.hostId, ...(layout ? { layout } : {}) }
    }
    const shell = typeof item.shell === 'string' && item.shell ? parseLocalShell(item.shell) : undefined
    const title = validName(item.title) ? item.title.trim() : undefined
    return {
      kind: 'terminal',
      ...(shell ? { shell } : {}),
      ...(title ? { title } : {}),
      ...(layout ? { layout } : {}),
    }
  }
  if (item.kind === 'sftp') {
    if (!validId(item.hostId)) return null
    const initialPath = validRemoteDir(item.initialPath) ? item.initialPath : undefined
    return { kind: 'sftp', hostId: item.hostId, ...(initialPath ? { initialPath } : {}) }
  }
  if (item.kind === 'project') {
    if (!validId(item.hostId) || !validRemoteDir(item.root)) return null
    return { kind: 'project', hostId: item.hostId, root: item.root }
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
      if (tab.host) {
        if (!tab.host.id) continue // Skip unsaved quick-connect hosts.
        captured.push({ kind: 'terminal', hostId: tab.host.id, ...(layout ? { layout } : {}) })
      } else {
        captured.push({
          kind: 'terminal',
          ...(tab.shell ? { shell: tab.shell } : {}),
          ...(tab.customTitle && tab.title ? { title: tab.title } : {}),
          ...(layout ? { layout } : {}),
        })
      }
    } else if (tab.kind === 'sftp') {
      if (!tab.host?.id) continue
      captured.push({
        kind: 'sftp',
        hostId: tab.host.id,
        ...(tab.initialPath ? { initialPath: tab.initialPath } : {}),
      })
    } else if (tab.kind === 'project') {
      if (!tab.host.id || !tab.project.root) continue
      captured.push({ kind: 'project', hostId: tab.host.id, root: tab.project.root })
    }
  }
  return captured
}

export function describePreset(preset: SessionPreset, hosts: readonly Host[]) {
  const byId = new Map(hosts.map((h) => [h.id, h]))
  let paneCount = 0
  let missingHosts = 0
  const labels: string[] = []
  for (const tab of preset.tabs) {
    if (tab.kind === 'terminal') {
      const panes = countSplitPanes(tab.layout)
      paneCount += panes
      if (tab.hostId) {
        const h = byId.get(tab.hostId)
        if (!h) {
          missingHosts++
          continue
        }
        labels.push(panes > 1 ? `${h.name} ×${panes}` : h.name)
      } else {
        const name = tab.title || tab.shell || 'Shell'
        labels.push(panes > 1 ? `${name} ×${panes}` : name)
      }
    } else {
      paneCount += 1
      const h = byId.get(tab.hostId)
      if (!h) {
        missingHosts++
        continue
      }
      labels.push(tab.kind === 'sftp' ? `SFTP · ${h.name}` : `${h.name}:${tab.root}`)
    }
  }
  return {
    tabCount: preset.tabs.length,
    paneCount,
    missingHosts,
    availableTabs: preset.tabs.length - missingHosts,
    labels,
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
