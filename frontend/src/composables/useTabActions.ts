import { computed, shallowRef } from 'vue'
import {
  ArrowRightToLine,
  Columns2,
  CopyPlus,
  FolderCode,
  FolderOpen,
  FoldHorizontal,
  ListX,
  Rows2,
  X,
} from 'lucide-vue-next'
import type { Host } from '../desktop'
import { shortcutLabel } from '../shortcuts'
import type { Tab } from './useTabs'
import type { Axis, PaneLayout } from '../terminal/layout'

type Scope = 'others' | 'right' | 'all'
const titles = { others: '关闭其他', right: '关闭右边', all: '全部关闭' }

export function splitActions(layout: PaneLayout, key = layout.current, select?: () => void) {
  function split(axis: Axis) {
    select?.()
    layout.split(axis, key)
  }
  return [
    {
      label: '向右分屏',
      icon: Columns2,
      command: 'splitRight' as const,
      shortcut: shortcutLabel('splitRight'),
      disabled: !layout.canSplit('x', key),
      run: () => split('x'),
    },
    {
      label: '向下分屏',
      icon: Rows2,
      command: 'splitDown' as const,
      shortcut: shortcutLabel('splitDown'),
      disabled: !layout.canSplit('y', key),
      run: () => split('y'),
    },
    ...(layout.geometry.panes.length > 1
      ? [{ label: '关闭当前分屏', icon: X, run: () => layout.close(key) }]
      : []),
  ]
}

export function useTabActions(
  tabs: () => Tab[],
  close: (keys: number | number[]) => void,
  select: (key: number) => void,
  duplicate: (key: number) => void,
  files: (host: Host) => void,
  project: (host: Host) => void,
) {
  const confirming = shallowRef(false)
  const request = shallowRef({ title: '', description: '', keys: [] as number[] })

  const affected = computed(() => tabs().filter((tab) => request.value.keys.includes(tab.key)))
  const unsaved = computed(() => affected.value.reduce((n, tab) => n + (tab.edits?.dirty ?? 0), 0))
  const saving = computed(() => affected.value.some((tab) => tab.edits?.saving))
  const description = computed(
    () =>
      request.value.description + (unsaved.value ? ' 将丢弃 ' + unsaved.value + ' 个文件的未保存修改。' : ''),
  )

  function closeOne(key: number, onClose: (key: number) => void = close) {
    const tab = tabs().find((tab) => tab.key === key)
    if (!tab?.edits?.dirty && !tab?.edits?.saving) return onClose(key)
    request.value = { title: '关闭项目', description: '关闭「' + tab.title + '」？', keys: [key] }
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
          n + (keys.includes(tab.key) ? (tab.kind === 'terminal' ? tab.layout.geometry.panes.length : 1) : 0),
        0,
      )
      const descriptions = {
        others: `保留「${label}」，关闭其他 ${total} 个会话？`,
        right: `关闭「${label}」右边的 ${total} 个会话？`,
        all: `关闭全部 ${total} 个会话？`,
      }
      request.value = { title: titles[scope], description: descriptions[scope], keys }
      confirming.value = true
    }

    return [
      { label: '复制会话', icon: CopyPlus, run: () => duplicate(key) },
      ...(host && tab.kind !== 'sftp'
        ? [{ label: '打开 SFTP', icon: FolderOpen, run: () => files(host) }]
        : []),
      ...(host && layout ? [{ label: '打开远程项目', icon: FolderCode, run: () => project(host) }] : []),
      ...(layout ? splitActions(layout, layout.current, () => select(key)) : []),
      { label: '关闭', icon: X, separatorBefore: true, run: () => closeOne(key) },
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

  function confirmClose() {
    if (!confirming.value || saving.value) return
    confirming.value = false
    close(request.value.keys)
  }

  return { actions, confirming, request, unsaved, saving, description, closeOne, confirmClose }
}
