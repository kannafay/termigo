import { nextTick, onScopeDispose, shallowRef, toValue, watch, watchEffect, type MaybeRefOrGetter } from 'vue'
import type { Entry } from '../desktop'
import { openTarget, type FileAction, type FileEdit, type OpenItem, type OpenTarget } from './fileActions.ts'
import type { useDirectory } from './useDirectory'
import type { useTransfers } from './useTransfers'

type Transfers = Pick<ReturnType<typeof useTransfers>, 'busy' | 'dismiss' | 'local' | 'remote'>

export function useDirectoryActions(
  directory: ReturnType<typeof useDirectory>,
  transfers: Transfers,
  session: MaybeRefOrGetter<string | undefined>,
  saving: MaybeRefOrGetter<boolean>,
  reveal: (name: string, index: number) => void,
) {
  const { current, loading, error, refresh } = directory
  const edit = shallowRef<FileEdit>()
  const external = shallowRef<OpenTarget>()

  function openWith(path: string | undefined, item: OpenItem) {
    if (!path || loading.value || edit.value || external.value || transfers.busy.value || toValue(saving)) return
    external.value = openTarget(path, item, toValue(session))
  }

  function beginEdit(action: FileAction, items: Entry[], index: number) {
    const id = toValue(session)
    if (!current.value || loading.value || error.value || transfers.busy.value || id === '') return
    if (edit.value || external.value || toValue(saving)) return
    transfers.dismiss()
    edit.value = { action, path: current.value.path, session: id, items, index }
  }

  function isCurrent(original: FileEdit) {
    return original.session === toValue(session) && original.path === current.value?.path
  }

  async function changed(name: string) {
    const original = edit.value
    edit.value = undefined
    if (!original || !isCurrent(original)) return
    const before = current.value
    await refresh()
    await nextTick()
    if (current.value !== before && isCurrent(original)) {
      reveal(name, original.index)
    }
  }

  watch(
    () => toValue(session),
    () => {
      edit.value = undefined
      external.value = undefined
    },
  )

  // A transient detach on each refresh would cancel the transfer queue.
  // Only remove the registration owned by this pane when its scope ends.
  watchEffect(() => {
    if (!current.value) return
    const id = toValue(session)
    const pane = { path: current.value.path, blocked: loading.value || !!error.value, refresh }
    // Only a local pane has no session prop. An empty ID is a disconnected remote pane.
    if (id === undefined) transfers.local.value = pane
    else transfers.remote.value = id ? { ...pane, id } : undefined
  })
  onScopeDispose(() => {
    if (transfers.local.value?.refresh === refresh) transfers.local.value = undefined
    if (transfers.remote.value?.refresh === refresh) transfers.remote.value = undefined
  })

  return { edit, external, beginEdit, openWith, changed }
}
