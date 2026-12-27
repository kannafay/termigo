import { t } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import {
  AppWindow,
  ArrowRightToLine,
  Columns2,
  CopyPlus,
  FolderOpen,
  FoldHorizontal,
  ListX,
  Pencil,
  Rows2,
  X,
} from 'lucide-vue-next'
import type { Host } from '../desktop'
import { shortcutLabel } from '../shortcuts.ts'
import { closeImpact } from './useExitProtection.ts'
import type { Tab } from './useTabs'
import type { Axis, PaneLayout } from '../terminal/layout'

type Scope = 'others' | 'right' | 'all'
const titles = { get others() { return t('关闭其他') }, get right() { return t('关闭右边') }, get all() { return t('全部关闭') } }
const confirmCloseKey = 'confirmCloseTab'

function readConfirmCloseTab(): boolean {
  try {
    return typeof localStorage === 'undefined' ? true : localStorage.getItem(confirmCloseKey) !== 'false'
  } catch {
    return true
  }
}

export const confirmCloseTab = shallowRef(readConfirmCloseTab())

export function setConfirmCloseTab(enabled: boolean) {
  confirmCloseTab.value = enabled
  try {
    localStorage.setItem(confirmCloseKey, String(enabled))
  } catch {
    // Ignore storage quota errors.
  }
}

export function refreshConfirmCloseTab() {
  confirmCloseTab.value = readConfirmCloseTab()
}

export function splitActions(
  layout: PaneLayout,
  key = layout.current,
  select?: () => void,
  onClose?: (key: number) => void,
) {
  function split(axis: Axis) {
    select?.()
    layout.split(axis, key)
  }
  return [
    {
      label: t('向右分屏'),
      icon: Columns2,
      command: 'splitRight' as const,
      shortcut: shortcutLabel('splitRight'),
      disabled: !layout.canSplit('x', key),
      run: () => split('x'),
    },
    {
      label: t('向下分屏'),
      icon: Rows2,
      command: 'splitDown' as const,
      shortcut: shortcutLabel('splitDown'),
      disabled: !layout.canSplit('y', key),
      run: () => split('y'),
    },
    ...(layout.terminalCount > 1
      ? [{ label: t('关闭当前分屏'), icon: X, run: () => (onClose ? onClose(key) : layout.close(key)) }]
      : []),
  ]
}

export function useTabActions(
  tabs: () => Tab[],
  close: (keys: number | number[]) => void,
  select: (key: number) => void,
  duplicate: (key: number) => void,
  files: (host: Host) => void,
  rename?: (key: number) => void,
  shouldConfirmClose: () => boolean = () => confirmCloseTab.value,
  popout?: (key: number) => void,
) {
  const confirming = shallowRef(false)
  const request = shallowRef({
    title: '',
    description: '',
    confirmLabel: '',
    keys: [] as number[],
    canSuppress: false,
  })

  const affected = computed(() => tabs().filter((tab) => request.value.keys.includes(tab.key)))
  const impact = computed(() => closeImpact(affected.value))
  const description = computed(() => impact.value.describe(request.value.description))

  function closeOne(key: number, onClose: (key: number) => void = close) {
    const tab = tabs().find((tab) => tab.key === key)
    if (!tab) return
    const tabImpact = closeImpact([tab])
    const confirmSession = shouldConfirmClose() && tab.kind !== 'editor'
    if (!tabImpact.needsConfirmation && !confirmSession) return onClose(key)
    const title = tab.kind === 'editor' ? t('关闭文件') : t('关闭会话')
    let baseDescription = t('关闭「{0}」？', tab.title)
    if (tab.kind === 'terminal') {
      const paneCount = tab.layout.terminalCount
      baseDescription =
        paneCount > 1
          ? t('关闭「{0}」？将断开当前 {1} 个分屏会话。', tab.title, paneCount)
          : t('关闭「{0}」？将断开当前终端会话。', tab.title)
    } else if (tab.kind === 'sftp') {
      baseDescription = t('关闭「{0}」？将断开当前 SFTP 连接。', tab.title)
    }
    request.value = {
      title,
      description: baseDescription,
      confirmLabel: title,
      keys: [key],
      canSuppress: confirmSession && !tabImpact.needsConfirmation,
    }
    confirming.value = true
  }

  function actions(key: number, label: string, index: number) {
    const tab = tabs()[index]
    if (!tab) return []
    const { host } = tab
    const layout = tab.kind === 'terminal' ? tab.layout : undefined
    const prepare = (scope: Scope) => {
      const current = tabs()
      const target = current.findIndex((tab) => tab.key === key)
      if (target < 0) return
      // Confirm exactly these sessions, even if a new tab opens while the dialog is visible.
      const keys = current
        .filter((tab, i) => scope === 'all' || (scope === 'right' ? i > target : tab.key !== key))
        .map((tab) => tab.key)
      if (!keys.length) return
      const total = current.reduce(
        (n, tab) =>
          n + (keys.includes(tab.key) ? (tab.kind === 'terminal' ? tab.layout.terminalCount : 1) : 0),
        0,
      )
      const descriptions = {
        others: t('保留「{0}」，关闭其他 {1} 个会话？', label, total),
        right: t('关闭「{0}」右边的 {1} 个会话？', label, total),
        all: t('关闭全部 {0} 个会话？', total),
      }
      request.value = {
        title: titles[scope],
        description: descriptions[scope],
        confirmLabel: t('关闭会话'),
        keys,
        canSuppress: false,
      }
      confirming.value = true
    }

    return [
      ...(popout && tab.kind === 'editor'
        ? [
            {
              label: t('在新窗口中打开'),
              icon: AppWindow,
              disabled: !!tab.activity.edits?.saving,
              run: () => popout(key),
            },
          ]
        : []),
      { label: t('复制会话'), icon: CopyPlus, run: () => duplicate(key) },
      ...(rename && tab.kind === 'terminal' && !host
        ? [{ label: t('重命名'), icon: Pencil, run: () => rename(key) }]
        : []),
      ...(host && tab.kind !== 'sftp'
        ? [{ label: t('打开 SFTP'), icon: FolderOpen, run: () => files(host) }]
        : []),
      ...(layout ? splitActions(layout, layout.current, () => select(key)) : []),
      { label: t('关闭'), icon: X, separatorBefore: true, run: () => closeOne(key) },
      {
        label: titles.others,
        icon: FoldHorizontal,
        disabled: tabs().length === 1,
        run: () => prepare('others'),
      },
      {
        label: titles.right,
        icon: ArrowRightToLine,
        disabled: index === tabs().length - 1,
        run: () => prepare('right'),
      },
      { label: titles.all, icon: ListX, danger: true, separatorBefore: true, run: () => prepare('all') },
    ]
  }

  function confirmClose(dontAsk = false) {
    if (!confirming.value || impact.value.blocked) return
    if (dontAsk && request.value.canSuppress && !impact.value.needsConfirmation) {
      setConfirmCloseTab(false)
    }
    confirming.value = false
    close(request.value.keys)
  }

  return { actions, confirming, request, impact, description, closeOne, confirmClose }
}
