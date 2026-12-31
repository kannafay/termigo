import { nextTick, shallowRef, toValue, type MaybeRefOrGetter, type Ref } from 'vue'
import type { CredentialEdit, Host } from '../desktop'
import { emptyHost, type useHosts } from './useHosts.ts'

type Modal = 'editor' | 'group' | 'moveMany' | 'renameGroup' | 'delete' | 'deleteMany' | 'deleteGroup' | 'settings' | 'recent'
type Library = { focus(): void; reveal(group: string, favorite?: boolean): void; clearSelection?(): void }

// The active modal owns the draft and the error shown during a host change.
export function useAppDialogs(
  store: ReturnType<typeof useHosts>,
  library: MaybeRefOrGetter<Library | null>,
  sidebar: Ref<boolean>,
) {
  const {
    hosts,
    busy,
    error,
    save,
    remove,
    moveHosts,
    setFavorites,
    removeHosts,
    createGroup,
    renameGroup,
    deleteGroup,
    removeEmptyGroup,
  } = store
  const modal = shallowRef<Modal>()
  const draft = shallowRef<Host>(emptyHost())
  const multiTargets = shallowRef<Host[]>([])
  const groupTarget = shallowRef('')

  function show(dialog: Modal, item: Host = emptyHost()) {
    if (busy.value || modal.value) return
    error.value = ''
    draft.value = { ...item }
    multiTargets.value = []
    groupTarget.value = ''
    modal.value = dialog
  }

  function openMoveMany(items: Host[]) {
    if (busy.value || modal.value || !items.length) return
    error.value = ''
    draft.value = emptyHost()
    multiTargets.value = [...items]
    groupTarget.value = ''
    modal.value = 'moveMany'
  }

  function openDeleteMany(items: Host[]) {
    if (busy.value || modal.value || !items.length) return
    error.value = ''
    draft.value = emptyHost()
    multiTargets.value = [...items]
    groupTarget.value = ''
    modal.value = 'deleteMany'
  }

  function openRenameGroup(name: string) {
    if (busy.value || modal.value || !name) return
    error.value = ''
    draft.value = emptyHost()
    groupTarget.value = name
    modal.value = 'renameGroup'
  }

  function openDeleteGroup(name: string) {
    if (busy.value || modal.value || !name) return
    const hasHosts = hosts.value?.some((host) => host.group === name)
    if (!hasHosts) {
      forgetGroup(name)
      return
    }
    error.value = ''
    draft.value = emptyHost()
    groupTarget.value = name
    modal.value = 'deleteGroup'
  }

  function dismiss() {
    if (busy.value) return
    error.value = ''
    modal.value = undefined
  }

  // A deleted host or a removed favorite can take the menu trigger with it.
  async function restoreFocus() {
    await nextTick()
    if (document.activeElement === document.body) toValue(library)?.focus()
  }

  async function saveHost(item: Host, edit?: CredentialEdit) {
    if (!(await save(item, edit))) return
    sidebar.value = true
    toValue(library)?.reveal(item.group.trim(), item.favorite)
    dismiss()
    await restoreFocus()
  }

  async function saveGroup(name: string) {
    if (modal.value === 'renameGroup') {
      if (!(await renameGroup(groupTarget.value, name))) return
      sidebar.value = true
      toValue(library)?.reveal(name)
      dismiss()
      await restoreFocus()
      return
    }
    if (modal.value === 'moveMany') {
      const ids = multiTargets.value.map((h) => h.id)
      if (!(await moveHosts(ids, name))) return
      sidebar.value = true
      toValue(library)?.clearSelection?.()
      toValue(library)?.reveal(name)
      dismiss()
      await restoreFocus()
      return
    }
    if (draft.value.id) return saveHost({ ...draft.value, group: name })
    if (!createGroup(name)) return
    toValue(library)?.reveal(name)
    dismiss()
  }

  async function toggleFavoritesMany(items: Host[], favorite: boolean) {
    const ids = items.map((h) => h.id)
    if (await setFavorites(ids, favorite)) await restoreFocus()
  }

  async function confirmDeleteMany() {
    const ids = multiTargets.value.map((h) => h.id)
    if (!(await removeHosts(ids))) return
    toValue(library)?.clearSelection?.()
    dismiss()
    await nextTick()
    toValue(library)?.focus()
  }

  function forgetGroup(name: string) {
    if (removeEmptyGroup(name)) toValue(library)?.focus()
  }

  async function confirmDeleteGroup() {
    if (!(await deleteGroup(groupTarget.value))) return
    dismiss()
    toValue(library)?.reveal('')
    await nextTick()
    toValue(library)?.focus()
  }

  async function toggleFavorite(item: Host) {
    if (await save({ ...item, favorite: !item.favorite })) await restoreFocus()
  }

  async function deleteHost() {
    if (!(await remove(draft.value.id))) return
    dismiss()
    await nextTick()
    toValue(library)?.focus()
  }

  return {
    modal,
    draft,
    multiTargets,
    groupTarget,
    show,
    openMoveMany,
    openDeleteMany,
    openRenameGroup,
    openDeleteGroup,
    dismiss,
    saveHost,
    saveGroup,
    forgetGroup,
    confirmDeleteGroup,
    confirmDeleteMany,
    toggleFavorite,
    toggleFavoritesMany,
    deleteHost,
  }
}
