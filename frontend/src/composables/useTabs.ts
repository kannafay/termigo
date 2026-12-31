import { computed, reactive, shallowReactive, shallowRef } from 'vue'
import type {
  EditorDraft,
  Host,
  TabTransfer,
  TerminalDrawerTransfer,
  TerminalPaneTransfer,
} from '../desktop'
import type { EditStatus } from './useExitProtection'
import type { SftpConnection } from './sftpConnection'
import { createPaneLayout, type PaneLayout, type SplitSnapshot } from '../terminal/layout.ts'
import { defaultLocalShell, localShellName } from '../terminal/shells.ts'
import { sameJumpChain } from '../hosts/jumpChain.ts'
import { pickHostTabToActivate } from '../hosts/sessions.ts'
import type { SessionPreset } from '../workspace/presets.ts'

type Activity = { edits?: EditStatus; transfers: number }

// Queue and editor changes must not rebuild the tab strip or trigger layout measurements.
function createActivity() {
  return shallowReactive<Activity>({ transfers: 0 })
}

export type PaneTarget = {
  host: Host | null
  shell?: string
  skipForwards?: boolean
}

export function paneTargetIdentity(host: Host | null, shell?: string): string {
  if (host) {
    return host.id ? `host:${host.id}` : `addr:${host.user}@${host.address}:${host.port}`
  }
  return `local:${shell || defaultLocalShell.value.id}`
}

export type Tab = {
  key: number
  host: Host | null
  title: string
} & (
  | {
      kind: 'terminal'
      layout: PaneLayout
      paneTargets: Record<number, PaneTarget>
      activity: Activity
      skipForwards: boolean
      shell?: string
      customTitle?: boolean
      initialPath?: string
      adoptedPanes?: Record<number, TerminalPaneTransfer>
      adoptedDrawer?: TerminalDrawerTransfer
    }
  | {
      kind: 'sftp'
      activity: Activity
      initialPath?: string
      initialLocalPath?: string
      leasedSessionId?: string
      syncPath?: { path: string; seq: number }
    }
  | {
      kind: 'editor'
      host: Host | null
      file: { path: string; name: string }
      connection?: SftpConnection
      leasedSessionId?: string
      initialDraft?: EditorDraft
      initialLanguage?: string
      activity: Activity
    }
)

export function resolveTabPaneTarget(
  tab: Extract<Tab, { kind: 'terminal' }>,
  paneKey: number,
  hostById?: ReadonlyMap<string, Host>,
): PaneTarget {
  const override = tab.paneTargets?.[paneKey]
  const rawHost = override !== undefined ? override.host : tab.host
  const liveHost = rawHost?.id && hostById?.get(rawHost.id) ? hostById.get(rawHost.id)! : rawHost
  const shell = override !== undefined ? override.shell : tab.shell
  const skipForwards = override?.skipForwards ?? (tab.skipForwards || paneKey !== 0)
  return { host: liveHost, shell, skipForwards }
}

export function listTabDistinctTargets(
  tab: Extract<Tab, { kind: 'terminal' }>,
  hostById?: ReadonlyMap<string, Host>,
): PaneTarget[] {
  const keys = tab.layout.leafKeys()
  const seen = new Set<string>()
  const result: PaneTarget[] = []
  for (const key of keys) {
    const target = resolveTabPaneTarget(tab, key, hostById)
    const id = paneTargetIdentity(target.host, target.shell)
    if (seen.has(id)) continue
    seen.add(id)
    result.push(target)
  }
  return result
}

export function listTabSavedHosts(
  tab: Tab,
  hostById?: ReadonlyMap<string, Host>,
): Host[] {
  if (tab.kind !== 'terminal') return tab.host?.id ? [tab.host] : []
  const seen = new Set<string>()
  const result: Host[] = []
  for (const target of listTabDistinctTargets(tab, hostById)) {
    if (target.host?.id && !seen.has(target.host.id)) {
      seen.add(target.host.id)
      result.push(target.host)
    }
  }
  return result
}

export function normalizeTabTitle(name: string) {
  const cleaned = name.replace(/\p{Cc}/gu, '').trim()
  return [...cleaned].slice(0, 60).join('').trim()
}

function fileTitle(host: Host | null) {
  return host ? 'SFTP · ' + host.name : 'SFTP'
}

function sameTargetHost(a: Host, b: Host) {
  return (
    a.id === b.id &&
    a.address === b.address &&
    a.port === b.port &&
    a.user === b.user &&
    sameJumpChain(a, b) &&
    a.proxy?.type === b.proxy?.type &&
    a.proxy?.address === b.proxy?.address &&
    a.proxy?.port === b.proxy?.port &&
    a.proxy?.user === b.proxy?.user &&
    (a.proxy?.nodeId ?? '') === (b.proxy?.nodeId ?? '')
  )
}

export function useTabs() {
  let next = 1
  const active = shallowRef(0)
  const tabs = shallowRef<Tab[]>([])
  // Moving a focused textarea in the DOM blurs it. Only reorder the header.
  const workspaces = computed(() => [...tabs.value].sort((a, b) => a.key - b.key))

  function insert(tab: Tab, index: number, select = true) {
    const updated = [...tabs.value]
    updated.splice(index, 0, tab)
    tabs.value = updated
    if (select) active.value = tab.key
  }

  let syncSeq = 0

  function open(
    host: Host | null,
    index = tabs.value.length,
    skipForwards = false,
    shell?: string,
    initialPath?: string,
    layoutSnapshot?: SplitSnapshot,
    customTitle?: string,
    initialPaneTargets?: Record<number, PaneTarget>,
  ) {
    const localShell = host ? undefined : shell || defaultLocalShell.value.id
    const fallbackTitle = host?.name || localShellName(localShell)
    const custom = !host && customTitle ? normalizeTabTitle(customTitle) : ''
    const paneTargets = reactive<Record<number, PaneTarget>>({ ...(initialPaneTargets ?? {}) })
    insert(
      {
        key: next++,
        kind: 'terminal',
        host,
        title: custom || fallbackTitle,
        layout: createPaneLayout(layoutSnapshot),
        paneTargets,
        activity: createActivity(),
        skipForwards,
        shell: localShell,
        customTitle: !!custom && custom !== fallbackTitle,
        initialPath: initialPath || undefined,
      },
      index,
    )
  }

  function files(host: Host | null, index = tabs.value.length, initialPath?: string) {
    insert(
      {
        key: next++,
        kind: 'sftp',
        host,
        title: fileTitle(host),
        activity: createActivity(),
        initialPath: host && initialPath ? initialPath : undefined,
      },
      index,
    )
  }

  function openSftpAt(host: Host, path = '', afterTabKey?: number) {
    const existing = tabs.value.find((tab) => tab.kind === 'sftp' && tab.host && sameTargetHost(tab.host, host))
    if (existing && existing.kind === 'sftp') {
      if (path) {
        const nextSync = { path, seq: ++syncSeq }
        tabs.value = tabs.value.map((tab) => (tab.key === existing.key ? { ...existing, syncPath: nextSync } : tab))
      }
      active.value = existing.key
      return
    }
    const index = afterTabKey === undefined ? tabs.value.length : tabs.value.findIndex((t) => t.key === afterTabKey) + 1
    files(host, index > 0 ? index : tabs.value.length, path)
  }

  function openTerminalAt(host: Host | null, path = '', afterTabKey?: number) {
    const index = afterTabKey === undefined ? tabs.value.length : tabs.value.findIndex((t) => t.key === afterTabKey) + 1
    open(host, index > 0 ? index : tabs.value.length, false, undefined, path)
  }

  function restorePreset(preset: SessionPreset, hosts: readonly Host[]) {
    const byId = new Map(hosts.map((h) => [h.id, h]))
    const openedHostIds = new Set(
      tabs.value
        .filter((tab) => tab.kind === 'terminal')
        .flatMap((tab) => listTabSavedHosts(tab))
        .map((host) => host.id),
    )
    let firstKey = 0
    for (const item of preset.tabs) {
      if (item.kind === 'terminal') {
        const buildPaneTargets = (
          primaryHost: Host | null,
          primaryShell?: string,
        ): Record<number, PaneTarget> | undefined => {
          if (!item.paneTargets) return undefined
          const mapped: Record<number, PaneTarget> = {}
          for (const [rawKey, spec] of Object.entries(item.paneTargets)) {
            const paneKey = Number(rawKey)
            if (!Number.isInteger(paneKey) || paneKey < 0) continue
            if (spec.hostId) {
              const targetHost = byId.get(spec.hostId)
              if (!targetHost) continue
              const skip = openedHostIds.has(targetHost.id)
              openedHostIds.add(targetHost.id)
              mapped[paneKey] = { host: targetHost, skipForwards: skip }
            } else {
              mapped[paneKey] = { host: null, shell: spec.shell || defaultLocalShell.value.id }
            }
          }
          if (primaryHost?.id && mapped[0]?.host?.id === primaryHost.id) delete mapped[0]
          if (!primaryHost && mapped[0] && !mapped[0].host && mapped[0].shell === primaryShell) delete mapped[0]
          return Object.keys(mapped).length ? mapped : undefined
        }
        if (item.hostId) {
          const host = byId.get(item.hostId)
          if (!host) continue
          const key = next
          const primaryUsed = !item.paneTargets?.[0] || item.paneTargets[0].hostId === host.id
          const skipForwards = primaryUsed ? openedHostIds.has(host.id) : true
          if (primaryUsed) openedHostIds.add(host.id)
          const paneTargets = buildPaneTargets(host)
          open(host, tabs.value.length, skipForwards, undefined, undefined, item.layout, undefined, paneTargets)
          if (!firstKey) firstKey = key
        } else {
          const key = next
          const paneTargets = buildPaneTargets(null, item.shell)
          open(null, tabs.value.length, false, item.shell, undefined, item.layout, item.title, paneTargets)
          if (!firstKey) firstKey = key
        }
      } else if (item.kind === 'sftp') {
        const host = byId.get(item.hostId)
        if (!host) continue
        const key = next
        files(host, tabs.value.length, item.initialPath)
        if (!firstKey) firstKey = key
      }
    }
    if (firstKey) active.value = firstKey
    return firstKey !== 0
  }

  function sameEditorTab(tab: Tab, host: Host | null, path: string, name: string): boolean {
    if (tab.kind !== 'editor') return false
    if (tab.host === null && host === null) {
      return tab.file.path.toLowerCase() === path.toLowerCase() && tab.file.name.toLowerCase() === name.toLowerCase()
    }
    return (
      tab.file.path === path &&
      tab.file.name === name &&
      !!tab.host &&
      !!host &&
      sameTargetHost(tab.host, host)
    )
  }

  function focusEditorFile(host: Host | null, path: string, name: string): boolean {
    const existing = tabs.value.find((tab) => sameEditorTab(tab, host, path, name))
    if (!existing) return false
    active.value = existing.key
    return true
  }

  function openRemoteFile(
    host: Host | null,
    file: { path: string; name: string },
    connection?: SftpConnection,
    afterTabKey?: number,
    options?: { leasedSessionId?: string; initialDraft?: EditorDraft; initialLanguage?: string },
  ): boolean {
    const existing = tabs.value.find((tab) => sameEditorTab(tab, host, file.path, file.name))
    if (existing) {
      active.value = existing.key
      return false
    }
    const index =
      afterTabKey === undefined ? tabs.value.length : tabs.value.findIndex((t) => t.key === afterTabKey) + 1
    insert(
      {
        key: next++,
        kind: 'editor',
        host,
        title: file.name,
        file: { path: file.path, name: file.name },
        connection,
        leasedSessionId: options?.leasedSessionId || undefined,
        initialDraft: options?.initialDraft,
        initialLanguage: options?.initialLanguage || undefined,
        activity: createActivity(),
      },
      index > 0 ? index : tabs.value.length,
    )
    return true
  }

  function insertTransferredTab(transfer: TabTransfer, index = tabs.value.length, select = true): { key: number; created: boolean } {
    const clampedIndex = Math.max(0, Math.min(index, tabs.value.length))
    if (transfer.kind === 'editor') {
      const host = transfer.host ?? null
      const path = transfer.path ?? ''
      const name = transfer.name ?? ''
      const existing = tabs.value.find((tab) => sameEditorTab(tab, host, path, name))
      if (existing) {
        if (select) active.value = existing.key
        return { key: existing.key, created: false }
      }
      const key = next++
      insert(
        {
          key,
          kind: 'editor',
          host,
          title: name || transfer.title || 'File',
          file: { path, name },
          leasedSessionId: transfer.sessionId || undefined,
          initialDraft: transfer.draft ?? undefined,
          initialLanguage: transfer.languageOverride || undefined,
          activity: createActivity(),
        },
        clampedIndex,
        select,
      )
      return { key, created: true }
    }
    if (transfer.kind === 'sftp') {
      const host = transfer.host ?? null
      const key = next++
      insert(
        {
          key,
          kind: 'sftp',
          host,
          title: fileTitle(host),
          initialPath: transfer.remotePath || undefined,
          initialLocalPath: transfer.localPath || undefined,
          leasedSessionId: transfer.sessionId || undefined,
          activity: createActivity(),
        },
        clampedIndex,
        select,
      )
      return { key, created: true }
    }
    const host = transfer.host ?? null
    const localShell = host ? undefined : transfer.shell || defaultLocalShell.value.id
    const fallbackTitle = host?.name || localShellName(localShell)
    const custom = !host && transfer.customTitle && transfer.title ? normalizeTabTitle(transfer.title) : ''
    const adoptedPanes: Record<number, TerminalPaneTransfer> = {}
    const paneTargets = reactive<Record<number, PaneTarget>>({})
    for (const pane of transfer.panes ?? []) {
      adoptedPanes[pane.paneKey] = pane
      const paneHost = pane.host ?? null
      const paneShell = paneHost ? undefined : pane.shell || localShell
      const sameHost = paneHost?.id
        ? paneHost.id === host?.id
        : !paneHost && !host
      const sameShell = paneHost ? true : paneShell === localShell
      if (!sameHost || !sameShell) {
        paneTargets[pane.paneKey] = {
          host: paneHost,
          shell: paneShell,
          skipForwards: pane.skipForwards,
        }
      }
    }
    const layout = createPaneLayout(transfer.layout as SplitSnapshot | undefined, {
      preserveKeys: transfer.layout !== undefined && transfer.layout !== null,
      focusedKey: transfer.focusedPaneKey,
    })
    const key = next++
    insert(
      {
        key,
        kind: 'terminal',
        host,
        title: custom || fallbackTitle,
        layout,
        paneTargets,
        activity: createActivity(),
        skipForwards: !!transfer.skipForwards,
        shell: localShell,
        customTitle: !!custom && custom !== fallbackTitle,
        initialPath: transfer.initialPath || undefined,
        adoptedPanes: Object.keys(adoptedPanes).length ? adoptedPanes : undefined,
        adoptedDrawer: transfer.drawer ?? undefined,
      },
      clampedIndex,
      select,
    )
    return { key, created: true }
  }

  function setTarget(key: number, host: Host | null) {
    tabs.value = tabs.value.map((tab) =>
      tab.key === key && tab.kind === 'sftp'
        ? {
            ...tab,
            host,
            title: fileTitle(host),
            leasedSessionId: undefined,
            initialPath: undefined,
            syncPath: undefined,
          }
        : tab,
    )
  }

  function setSftpPath(key: number, path: string) {
    const tab = tabs.value.find((item) => item.key === key)
    if (!tab || tab.kind !== 'sftp') return
    tab.initialPath = path || undefined
  }

  function rename(key: number, name: string) {
    const current = tabs.value.find((tab) => tab.key === key)
    if (!current || current.kind !== 'terminal' || current.host) return
    const activeTarget = resolveTabPaneTarget(current, current.layout.current)
    const fallback = localShellName(activeTarget.host ? current.shell : activeTarget.shell)
    const custom = normalizeTabTitle(name)
    const nextTitle = custom || fallback
    const nextCustom = !!custom && custom !== fallback
    if (current.title === nextTitle && !!current.customTitle === nextCustom) return
    tabs.value = tabs.value.map((tab) =>
      tab.key === key && tab.kind === 'terminal' && !tab.host
        ? { ...tab, title: nextTitle, customTitle: nextCustom }
        : tab,
    )
  }

  function duplicate(key: number) {
    const index = tabs.value.findIndex((tab) => tab.key === key)
    const tab = tabs.value[index]
    if (tab?.kind === 'sftp') files(tab.host, index + 1)
    else if (tab?.kind === 'terminal') {
      const target = resolveTabPaneTarget(tab, tab.layout.current)
      open(target.host, index + 1, true, target.shell)
    }
  }

  function move(key: number, index: number) {
    const updated = [...tabs.value]
    const from = updated.findIndex((tab) => tab.key === key)
    if (from < 0 || from === index || index < 0 || index >= updated.length) return
    const [tab] = updated.splice(from, 1)
    updated.splice(index, 0, tab!)
    tabs.value = updated
  }

  function openOrFocusHost(host: Host, forceNew = false) {
    if (!forceNew && host.id) {
      const targetKey = pickHostTabToActivate(
        tabs.value.map((tab) => ({
          key: tab.key,
          kind: tab.kind,
          host: tab.host,
          hosts: listTabSavedHosts(tab),
        })),
        host.id,
        active.value,
      )
      if (targetKey !== null) {
        active.value = targetKey
        return true
      }
    }
    const alreadyOpen =
      !!host.id &&
      tabs.value.some(
        (tab) => tab.kind === 'terminal' && listTabSavedHosts(tab).some((item) => item.id === host.id),
      )
    open(host, tabs.value.length, alreadyOpen)
    return false
  }

  function syncHosts(hosts: readonly Host[]) {
    if (!tabs.value.length) return
    const byId = new Map(hosts.map((item) => [item.id, item]))
    let changed = false
    const nextTabs = tabs.value.map((tab) => {
      if (tab.kind === 'terminal') {
        for (const [k, target] of Object.entries(tab.paneTargets)) {
          if (!target.host?.id) continue
          const liveTarget = byId.get(target.host.id)
          if (liveTarget && JSON.stringify(target.host) !== JSON.stringify(liveTarget)) {
            tab.paneTargets[Number(k)] = { ...target, host: liveTarget }
          }
        }
      }
      if (!tab.host?.id) return tab
      const live = byId.get(tab.host.id)
      if (!live) return tab
      const nextTitle =
        tab.kind === 'terminal' ? live.name : tab.kind === 'sftp' ? fileTitle(live) : tab.title
      if (tab.title === nextTitle && JSON.stringify(tab.host) === JSON.stringify(live)) return tab
      changed = true
      return {
        ...tab,
        title: nextTitle,
        host: live,
      }
    })
    if (changed) tabs.value = nextTabs
  }

  function close(keys: number | readonly number[]) {
    const closing = new Set(typeof keys === 'number' ? [keys] : keys)
    const current = tabs.value
    const remaining = current.filter((tab) => !closing.has(tab.key))
    if (remaining.length === current.length) return
    if (closing.has(active.value)) {
      const index = current.findIndex((tab) => tab.key === active.value)
      const next = current.find((tab, i) => i > index && !closing.has(tab.key))
      active.value = (next ?? remaining.at(-1))?.key ?? 0
    }
    tabs.value = remaining
  }

  return {
    active,
    tabs,
    workspaces,
    open,
    openOrFocusHost,
    syncHosts,
    files,
    openSftpAt,
    openTerminalAt,
    restorePreset,
    openRemoteFile,
    focusEditorFile,
    insertTransferredTab,
    setTarget,
    setSftpPath,
    rename,
    close,
    duplicate,
    move,
  }
}
