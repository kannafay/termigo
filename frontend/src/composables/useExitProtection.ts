import { computed, shallowRef, watch, type Ref } from 'vue'
import { t } from '../i18n.ts'
import type { Tab } from './useTabs'

export type ExitAction = 'quit' | 'restart' | 'update'
export type EditStatus = { dirty: number; saving: boolean }
export type ExternalImpact = { open?: number; tabs?: number; dirty?: number; saving?: number; transfers?: number }

// Report unsaved edits and saving state to tab close protection.
export function watchEdits(
  editor: { dirty: Ref<number | boolean>; saving: Ref<boolean> },
  report: (edits: EditStatus) => void,
) {
  watch(
    [editor.dirty, editor.saving],
    ([dirty, saving]) => report({ dirty: Number(dirty), saving }),
    { flush: 'sync' },
  )
}

// Count work owned by the affected tabs, even when several tabs share one connection.
export function closeImpact(tabs: readonly Tab[], busy = false, external?: ExternalImpact) {
  let dirty = external?.dirty ?? 0
  let transfers = external?.transfers ?? 0
  let blocked = busy || (external?.saving ?? 0) > 0
  for (const tab of tabs) {
    const activity = tab.activity
    if (!activity) continue
    dirty += activity.edits?.dirty ?? 0
    transfers += activity.transfers
    if (activity.edits?.saving) blocked = true
  }
  function describe(message: string) {
    const lines = [message]
    if (dirty === 1) lines.push(t('将丢弃 1 个文件的未保存修改。'))
    if (dirty > 1) lines.push(t('将丢弃 {0} 个文件的未保存修改。', dirty))
    if (transfers === 1) lines.push(t('将取消 1 项未完成的传输。'))
    if (transfers > 1) lines.push(t('将取消 {0} 项未完成的传输。', transfers))
    if (blocked) lines.push(t('请等待当前操作完成。'))
    return lines.join(' ')
  }
  return { dirty, transfers, blocked, needsConfirmation: blocked || dirty > 0 || transfers > 0, describe }
}

export function useExitProtection(
  tabs: () => readonly Tab[],
  busy: () => boolean,
  hasDialog: () => boolean,
  finish: (action: ExitAction) => void,
  externalImpact?: () => ExternalImpact,
) {
  const pending = shallowRef<ExitAction>()
  const impact = computed(() => closeImpact(tabs(), busy(), externalImpact?.()))
  const description = computed(() => impact.value.describe(t('所有会话将关闭。')))

  function request(action: ExitAction) {
    if (pending.value) return
    const extraOpen = externalImpact?.().open ?? 0
    const restarting = action === 'restart' && (tabs().length > 0 || extraOpen > 0 || hasDialog())
    if (action === 'update' || restarting || impact.value.needsConfirmation) {
      pending.value = action
    } else {
      finish(action)
    }
  }

  function confirm() {
    const action = pending.value
    if (!action || impact.value.blocked) return
    pending.value = undefined
    finish(action)
  }

  return { pending, impact, description, request, confirm }
}
