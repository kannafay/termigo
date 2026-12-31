import { t } from '../i18n.ts'
import type { Host } from '../desktop'

export type TabSummaryInput = {
  key: number
  kind: 'terminal' | 'sftp' | 'editor'
  host: Host | null
  hosts?: readonly Host[]
  title: string
  panes?: number
}

export type HostSessionItem = {
  key: number
  kind: 'terminal' | 'sftp' | 'editor'
  label: string
  active: boolean
  panes: number
}

function tabHostIds(tab: Pick<TabSummaryInput, 'host' | 'hosts'>): string[] {
  const ids = new Set<string>()
  if (tab.hosts !== undefined) {
    for (const item of tab.hosts) {
      const id = item.id?.trim()
      if (id) ids.add(id)
    }
    return [...ids]
  }
  const primary = tab.host?.id?.trim()
  if (primary) ids.add(primary)
  return [...ids]
}

// Group currently open tabs by saved host ID for sidebar inline session lists.
export function groupTabsByHost(
  tabs: readonly TabSummaryInput[],
  activeKey: number,
): Record<string, HostSessionItem[]> {
  const byHost = new Map<string, TabSummaryInput[]>()
  for (const tab of tabs) {
    for (const id of tabHostIds(tab)) {
      let list = byHost.get(id)
      if (!list) {
        list = []
        byHost.set(id, list)
      }
      list.push(tab)
    }
  }

  const result: Record<string, HostSessionItem[]> = {}
  for (const [hostId, list] of byHost) {
    const terminalCount = list.filter((item) => item.kind === 'terminal').length
    let terminalIndex = 0
    result[hostId] = list.map((item) => {
      let label: string
      if (item.kind === 'terminal') {
        terminalIndex++
        const base = terminalCount > 1 ? `${t('终端')} ${terminalIndex}` : t('终端')
        const panes = item.panes ?? 1
        label = panes > 1 ? `${base} · ${t('{0} 屏', panes)}` : base
      } else if (item.kind === 'sftp') {
        label = 'SFTP'
      } else {
        label = item.title
      }
      return {
        key: item.key,
        kind: item.kind,
        label,
        active: item.key === activeKey,
        panes: item.panes ?? 1,
      }
    })
  }
  return result
}

// Decide which existing tab to focus when clicking a host in the sidebar.
// Prefers terminal tabs first; if already focused on one of this host's tabs,
// cycles to the next open tab for that host.
export function pickHostTabToActivate(
  tabs: readonly Pick<TabSummaryInput, 'key' | 'kind' | 'host' | 'hosts'>[],
  hostId: string,
  activeKey: number,
): number | null {
  const id = hostId.trim()
  if (!id) return null
  const matches = tabs.filter((tab) => tabHostIds(tab).includes(id))
  if (!matches.length) return null
  const currentIdx = matches.findIndex((tab) => tab.key === activeKey)
  if (currentIdx >= 0) {
    if (matches.length === 1) return matches[0]!.key
    return matches[(currentIdx + 1) % matches.length]!.key
  }
  const preferred = matches.find((tab) => tab.kind === 'terminal') ?? matches[0]!
  return preferred.key
}
