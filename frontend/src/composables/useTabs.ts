import { remoteName } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { computed, shallowReactive, shallowRef } from 'vue'
import type { Host } from '../desktop'
import type { EditStatus } from './useExitProtection'
import type { Project, SftpConnection } from './sftpConnection'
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

export type Tab = {
  key: number
  host: Host | null
  title: string
} & (
  | {
      kind: 'terminal'
      layout: PaneLayout
      activity: Activity
      skipForwards: boolean
      shell?: string
      customTitle?: boolean
      initialPath?: string
    }
  | { kind: 'sftp'; activity: Activity; initialPath?: string; syncPath?: { path: string; seq: number } }
  | { kind: 'project'; host: Host; project: Project; activity: Activity }
  | {
      kind: 'editor'
      host: Host | null
      file: { path: string; name: string }
      connection?: SftpConnection
      activity: Activity
    }
)

export function normalizeTabTitle(name: string) {
  const cleaned = name.replace(/\p{Cc}/gu, '').trim()
  return [...cleaned].slice(0, 60).join('').trim()
}

function fileTitle(host: Host | null) {
  return host ? 'SFTP · ' + host.name : 'SFTP'
}

function sameProjectHost(a: Host, b: Host) {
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
  ) {
    const localShell = host ? undefined : shell || defaultLocalShell.value.id
    const fallbackTitle = host?.name || localShellName(localShell)
    const custom = !host && customTitle ? normalizeTabTitle(customTitle) : ''
    insert(
      {
        key: next++,
        kind: 'terminal',
        host,
        title: custom || fallbackTitle,
        layout: createPaneLayout(layoutSnapshot),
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
    const existing = tabs.value.find((tab) => tab.kind === 'sftp' && tab.host && sameProjectHost(tab.host, host))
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
        .filter((tab) => tab.kind === 'terminal' && tab.host?.id)
        .map((tab) => tab.host!.id),
    )
    let firstKey = 0
    for (const item of preset.tabs) {
      if (item.kind === 'terminal') {
        if (item.hostId) {
          const host = byId.get(item.hostId)
          if (!host) continue
          const key = next
          const skipForwards = openedHostIds.has(host.id)
          open(host, tabs.value.length, skipForwards, undefined, undefined, item.layout)
          openedHostIds.add(host.id)
          if (!firstKey) firstKey = key
        } else {
          const key = next
          open(null, tabs.value.length, false, item.shell, undefined, item.layout, item.title)
          if (!firstKey) firstKey = key
        }
      } else if (item.kind === 'sftp') {
        const host = byId.get(item.hostId)
        if (!host) continue
        const key = next
        files(host, tabs.value.length, item.initialPath)
        if (!firstKey) firstKey = key
      } else if (item.kind === 'project') {
        const host = byId.get(item.hostId)
        if (!host) continue
        const key = next++
        insert(
          {
            key,
            kind: 'project',
            host,
            title: remoteName(item.root),
            project: { root: item.root },
            activity: createActivity(),
          },
          tabs.value.length,
          false,
        )
        if (!firstKey) firstKey = key
      }
    }
    if (firstKey) active.value = firstKey
    return firstKey !== 0
  }

  function chooseProject(host: Host) {
    insert(
      {
        key: next++,
        kind: 'project',
        host,
        get title() { return t('打开远程项目') },
        project: { root: '' },
        activity: createActivity(),
      },
      tabs.value.length,
    )
  }

  function openProject(key: number, project: Project) {
    const index = tabs.value.findIndex((tab) => tab.key === key)
    const source = tabs.value[index]
    if (!source?.host || source.kind === 'terminal' || source.kind === 'editor' || !project.root) return
    if (source.kind === 'project' && source.project.root) return
    // A slow remote read must not steal focus back from another tab.
    const select = active.value === key
    const host = source.host
    const existing = tabs.value.find(
      (tab) => tab.kind === 'project' && tab.project.root === project.root && sameProjectHost(tab.host, host),
    )
    if (existing) {
      if (source.kind === 'project') close(key)
      if (select) active.value = existing.key
      return
    }

    const title = remoteName(project.root)
    if (source.kind === 'project') {
      tabs.value = tabs.value.map((tab) => (tab.key === key ? { ...source, title, project } : tab))
    } else {
      insert({ key: next++, kind: 'project', host, title, project, activity: createActivity() }, index + 1, select)
    }
  }

  function openProjectForHost(host: Host, project: Project, afterTabKey?: number) {
    if (!project.root) return
    const existing = tabs.value.find(
      (tab) => tab.kind === 'project' && tab.project.root === project.root && sameProjectHost(tab.host, host),
    )
    if (existing) {
      active.value = existing.key
      return
    }
    const index =
      afterTabKey === undefined ? tabs.value.length : tabs.value.findIndex((t) => t.key === afterTabKey) + 1
    insert(
      {
        key: next++,
        kind: 'project',
        host,
        title: remoteName(project.root),
        project,
        activity: createActivity(),
      },
      index > 0 ? index : tabs.value.length,
    )
  }

  function openRemoteFile(
    host: Host | null,
    file: { path: string; name: string },
    connection?: SftpConnection,
    afterTabKey?: number,
  ) {
    const existing = tabs.value.find(
      (tab) =>
        tab.kind === 'editor' &&
        tab.file.path === file.path &&
        tab.file.name === file.name &&
        ((tab.host === null && host === null) || (!!tab.host && !!host && sameProjectHost(tab.host, host))),
    )
    if (existing) {
      active.value = existing.key
      return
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
        activity: createActivity(),
      },
      index > 0 ? index : tabs.value.length,
    )
  }

  function setTarget(key: number, host: Host | null) {
    tabs.value = tabs.value.map((tab) =>
      tab.key === key && tab.kind === 'sftp' ? { ...tab, host, title: fileTitle(host) } : tab,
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
    const fallback = localShellName(current.shell)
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
    else if (tab?.kind === 'project') insert({ ...tab, key: next++, activity: createActivity() }, index + 1)
    else if (tab?.kind === 'editor') insert({ ...tab, key: next++, activity: createActivity() }, index + 1)
    else if (tab) open(tab.host, index + 1, true, tab.shell)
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
      const targetKey = pickHostTabToActivate(tabs.value, host.id, active.value)
      if (targetKey !== null) {
        active.value = targetKey
        return true
      }
    }
    const alreadyOpen = !!host.id && tabs.value.some((tab) => tab.kind === 'terminal' && tab.host?.id === host.id)
    open(host, tabs.value.length, alreadyOpen)
    return false
  }

  function syncHosts(hosts: readonly Host[]) {
    if (!tabs.value.length) return
    const byId = new Map(hosts.map((item) => [item.id, item]))
    let changed = false
    const nextTabs = tabs.value.map((tab) => {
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
    chooseProject,
    openProject,
    openProjectForHost,
    openRemoteFile,
    setTarget,
    setSftpPath,
    rename,
    close,
    duplicate,
    move,
  }
}
