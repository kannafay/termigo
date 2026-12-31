import type { Component } from 'vue'
import { FolderOpen, SquareTerminal } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { t } from '../i18n.ts'
import { remotePath, windowsPath } from '../filePaths'
import { hostIconColorStyle } from '../hosts/appearance'
import { localShellName } from '../terminal/shells'
import { formatTarget } from '../composables/useHosts'
import { disambiguateTabLabels } from '../composables/tabLabels'
import { listTabDistinctTargets, resolveTabPaneTarget, type Tab } from '../composables/useTabs'
import { hostIconComponent } from './hostAppearance'
import { projectFileIcon } from './projectFileIcon'
import { shellIcon } from './shellIcon'

export interface TabLabelItem {
  key: number
  kind: Tab['kind']
  host: Host | null
  icon: Component
  iconStyle: Record<string, string> | undefined
  label: string
  badge: string
  visibleTitle: string
  dirty: boolean
  defaultTitle: string
  canRename: boolean
  duplicate: boolean
  broadcasting: boolean
  detail: string
  tooltip: string
}

interface DraftTabLabel {
  key: number
  kind: Tab['kind']
  host: Host | null
  icon: Component
  iconStyle: Record<string, string> | undefined
  baseLabel: string
  discriminators: readonly string[]
  additive?: boolean
  dirty: boolean
  defaultTitle: string
  canRename: boolean
  broadcasting: boolean
  formatDetail: (visibleTitle: string) => string
  formatTooltip: (visibleTitle: string) => string
}

function hostDiscriminators(host: Host): string[] {
  if (host.name === host.address) {
    return [host.address, host.user || '', host.port ? String(host.port) : '', formatTarget(host, false)]
  }
  return [host.address, formatTarget(host, false)]
}

function parentSegment(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, '')
  if (!trimmed) return ''
  return trimmed.split(/[\\/]/).pop() ?? ''
}

export function buildTabLabels(
  tabs: readonly Tab[],
  hosts: readonly Host[],
  isBroadcasting: (key: number) => boolean,
): TabLabelItem[] {
  const hostById = new Map(hosts.map((item) => [item.id, item]))
  const drafts: DraftTabLabel[] = tabs.map((tab) => {
    const { key, host, title, kind } = tab
    const broadcasting = isBroadcasting(key)

    if (tab.kind === 'terminal') {
      const targets = listTabDistinctTargets(tab, hostById)
      if (targets.length > 1) {
        const focused = resolveTabPaneTarget(tab, tab.layout.current, hostById)
        const targetNames = targets.map((item) =>
          item.host ? item.host.name : localShellName(item.shell),
        )
        const baseLabel =
          targetNames.length === 2
            ? `${targetNames[0]} + ${targetNames[1]}`
            : `${targetNames[0]} + ${targetNames.length - 1}`
        const tooltip = targets
          .map((item) =>
            item.host ? `${item.host.name} · ${formatTarget(item.host)}` : localShellName(item.shell),
          )
          .join('\n')
        const iconHost = focused.host
        const icon = iconHost
          ? iconHost.icon
            ? hostIconComponent(iconHost.icon)
            : SquareTerminal
          : shellIcon(focused.shell, localShellName(focused.shell))
        const iconStyle = iconHost ? hostIconColorStyle(iconHost.color, iconHost.icon) : undefined
        return {
          key,
          kind,
          host: iconHost,
          icon,
          iconStyle,
          baseLabel,
          discriminators: [],
          dirty: false,
          defaultTitle: baseLabel,
          canRename: false,
          broadcasting,
          formatDetail: (visibleTitle) => visibleTitle,
          formatTooltip: () => tooltip,
        }
      }

      const single = targets[0]
      if (single) {
        const effectiveHost = single.host
        const effectiveShell = single.shell
        const defaultTitle = effectiveHost ? effectiveHost.name : localShellName(effectiveShell)
        const liveTitle = effectiveHost
          ? effectiveHost.name
          : !host && tab.customTitle
            ? title
            : defaultTitle
        const icon = effectiveHost
          ? effectiveHost.icon
            ? hostIconComponent(effectiveHost.icon)
            : SquareTerminal
          : shellIcon(effectiveShell, defaultTitle)
        const iconStyle = effectiveHost
          ? hostIconColorStyle(effectiveHost.color, effectiveHost.icon)
          : undefined

        if (!effectiveHost) {
          const canRename = !host
          const custom = canRename && !!tab.customTitle && title !== defaultTitle
          return {
            key,
            kind,
            host: null,
            icon,
            iconStyle: undefined,
            baseLabel: liveTitle,
            discriminators: [t('本地')],
            dirty: false,
            defaultTitle,
            canRename,
            broadcasting,
            formatDetail: (visibleTitle) => visibleTitle,
            formatTooltip: (visibleTitle) => (custom ? `${visibleTitle}\n${defaultTitle}` : visibleTitle),
          }
        }

        const target = formatTarget(effectiveHost)
        return {
          key,
          kind,
          host: effectiveHost,
          icon,
          iconStyle,
          baseLabel: liveTitle,
          discriminators: hostDiscriminators(effectiveHost),
          dirty: false,
          defaultTitle: liveTitle,
          canRename: false,
          broadcasting,
          formatDetail: (visibleTitle) => `${visibleTitle} · ${target}`,
          formatTooltip: (visibleTitle) => `${visibleTitle}\n${target}`,
        }
      }
    }

    const liveHost = host ? (host.id && hostById.get(host.id)) || host : null
    const liveTitle =
      liveHost && kind === 'terminal'
        ? liveHost.name
        : liveHost && kind === 'sftp'
          ? `SFTP · ${liveHost.name}`
          : title
    const defaultTitle = !host && kind === 'terminal' ? localShellName(tab.shell) : liveTitle
    const icon =
      kind === 'sftp'
        ? FolderOpen
        : liveHost
          ? liveHost.icon
            ? hostIconComponent(liveHost.icon)
            : SquareTerminal
          : shellIcon(kind === 'terminal' ? tab.shell : undefined, defaultTitle)
    const iconStyle = liveHost ? hostIconColorStyle(liveHost.color, liveHost.icon) : undefined

    if (tab.kind === 'editor') {
      const fullPath = liveHost
        ? remotePath(tab.file.path, tab.file.name)
        : windowsPath(tab.file.path, tab.file.name)
      const dirty = !!tab.activity.edits?.dirty
      const scope = liveHost ? liveHost.name : t('本地')
      const detailTarget = liveHost ? formatTarget(liveHost) : t('本地')
      return {
        key,
        kind,
        host: liveHost,
        icon: projectFileIcon(tab.file.name),
        iconStyle: undefined,
        baseLabel: tab.file.name,
        discriminators: [scope, parentSegment(tab.file.path), tab.file.path],
        additive: true,
        dirty,
        defaultTitle: tab.file.name,
        canRename: false,
        broadcasting,
        formatDetail: () => `${fullPath} · ${detailTarget}`,
        formatTooltip: () => `${fullPath}\n${detailTarget}`,
      }
    }

    if (!liveHost) {
      const canRename = kind === 'terminal'
      const custom = canRename && !!tab.customTitle && title !== defaultTitle
      return {
        key,
        kind,
        host: null,
        icon,
        iconStyle: undefined,
        baseLabel: title,
        discriminators: kind === 'terminal' ? [t('本地')] : [],
        dirty: false,
        defaultTitle,
        canRename,
        broadcasting,
        formatDetail: (visibleTitle) => visibleTitle,
        formatTooltip: (visibleTitle) => (custom ? `${visibleTitle}\n${defaultTitle}` : visibleTitle),
      }
    }

    const target = formatTarget(liveHost)
    return {
      key,
      kind,
      host: liveHost,
      icon,
      iconStyle,
      baseLabel: liveTitle,
      discriminators: hostDiscriminators(liveHost),
      dirty: false,
      defaultTitle: liveTitle,
      canRename: false,
      broadcasting,
      formatDetail: (visibleTitle) => `${visibleTitle} · ${target}`,
      formatTooltip: (visibleTitle) => `${visibleTitle}\n${target}`,
    }
  })

  const resolved = disambiguateTabLabels(drafts)
  return drafts.map((draft, index) => {
    const { label, badge, duplicate } = resolved[index]!
    const visibleTitle = badge ? `${label} ${badge}` : label
    return {
      key: draft.key,
      kind: draft.kind,
      host: draft.host,
      icon: draft.icon,
      iconStyle: draft.iconStyle,
      label,
      badge,
      visibleTitle,
      dirty: draft.dirty,
      defaultTitle: draft.defaultTitle,
      canRename: draft.canRename,
      duplicate,
      broadcasting: draft.broadcasting,
      detail: draft.formatDetail(visibleTitle),
      tooltip: draft.formatTooltip(visibleTitle),
    }
  })
}
