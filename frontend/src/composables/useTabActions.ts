import { shallowRef } from 'vue'
import { ArrowRightToLine, FoldHorizontal, ListX, X } from 'lucide-vue-next'
import type { Tab } from './useTabs'

type Scope = 'others' | 'right' | 'all'
const titles = { others: '关闭其他', right: '关闭右边', all: '全部关闭' }

export function useTabActions(tabs: () => Tab[], close: (keys: number | number[]) => void) {
  const confirming = shallowRef(false)
  const request = shallowRef({ title: '', description: '', keys: [] as number[] })

  function actions(key: number, label: string, index: number) {
    const prepare = (scope: Scope) => {
      const current = tabs()
      const target = current.findIndex((tab) => tab.key === key)
      if (target < 0) return
      // Confirm exactly these sessions, even if a new tab opens while the dialog is visible.
      const keys = current
        .filter((tab, i) => scope === 'all' || (scope === 'right' ? i > target : tab.key !== key))
        .map((tab) => tab.key)
      if (!keys.length) return
      const descriptions = {
        others: `保留「${label}」，关闭其他 ${keys.length} 个会话？`,
        right: `关闭「${label}」右边的 ${keys.length} 个会话？`,
        all: `关闭全部 ${keys.length} 个会话？`,
      }
      request.value = { title: titles[scope], description: descriptions[scope], keys }
      confirming.value = true
    }

    return [
      { label: '关闭', icon: X, run: () => close(key) },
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
    if (!confirming.value) return
    confirming.value = false
    close(request.value.keys)
  }

  return { actions, confirming, request, confirmClose }
}
