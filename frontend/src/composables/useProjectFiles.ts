import { computed, effectScope, onScopeDispose, shallowRef } from 'vue'
import { useRemoteText, type TextAPI, type TextTarget } from './useRemoteText.ts'

export type EditStatus = { dirty: number; saving: boolean }
export type ProjectFile = ReturnType<typeof createFile>
export type ProjectFiles = ReturnType<typeof useProjectFiles>

function createFile(
  id: number,
  path: string,
  name: string,
  api: TextAPI,
  session: () => string,
  refreshed: (target: TextTarget) => void,
) {
  // Tabs are created by input events outside setup. Stop each file's requests
  // and watchers as soon as the tab closes.
  const scope = effectScope(true)
  const state = scope.run(() => {
    const target = computed(() => ({ path, name, session: session() }))
    return useRemoteText(api, () => target.value, session, refreshed, true)
  })!
  return {
    id,
    path,
    name,
    fullPath: path.replace(/\/$/, '') + '/' + name,
    ...state,
    dispose: () => scope.stop(),
  }
}

export function useProjectFiles(
  api: TextAPI,
  session: () => string,
  refreshed: (target: TextTarget) => void,
) {
  let next = 1
  const tabs = shallowRef<ProjectFile[]>([])
  const selected = shallowRef<ProjectFile>()
  const dirty = computed(() => tabs.value.filter((file) => file.dirty.value).length)
  const progress = shallowRef<{ current: number; total: number }>()
  const saving = computed(() => !!progress.value || tabs.value.some((file) => file.saving.value))
  const canSaveAll = computed(() => !saving.value && tabs.value.some((file) => file.canSave.value))
  const failures = computed(() => tabs.value.filter((file) => file.dirty.value && file.saveError.value))
  let disposed = false

  async function saveFiles(files: ProjectFile[]) {
    if (disposed || !canSaveAll.value) return
    const changed = new Map<string, TextTarget>()
    const queue = files.flatMap((file) => {
      const write = file.prepareSave((target) => changed.set(target.path, target))
      return write ? [write] : []
    })
    if (!queue.length) return
    try {
      for (const [index, write] of queue.entries()) {
        progress.value = { current: index + 1, total: queue.length }
        await write()
      }
    } finally {
      progress.value = undefined
    }
    // A single directory may contain many edits. Refresh once, after all
    // replacements, without disturbing navigation or a replacement session.
    for (const target of changed.values()) {
      if (!disposed && target.session === session()) refreshed(target)
    }
  }

  const saveAll = () => saveFiles(tabs.value)
  const retryFailed = () => saveFiles(failures.value)

  function open({ path, name, session: id }: TextTarget) {
    if (!id || id !== session()) return
    let file = tabs.value.find((tab) => tab.path === path && tab.name === name)
    if (!file) {
      file = createFile(next++, path, name, api, session, refreshed)
      tabs.value = [...tabs.value, file]
    }
    selected.value = file
  }
  function select(file?: ProjectFile) {
    if (file && !tabs.value.includes(file)) return
    if (!file && !session()) return
    selected.value = file
  }
  function cycle(step: 1 | -1) {
    const list = tabs.value
    if (!list.length) return
    const index = selected.value ? list.indexOf(selected.value) : step === 1 ? -1 : 0
    select(list[(index + step + list.length) % list.length])
  }
  function close(file: ProjectFile, discard = false) {
    const index = tabs.value.indexOf(file)
    if (index < 0 || file.saving.value || (file.dirty.value && !discard)) return
    const remaining = tabs.value.filter((tab) => tab !== file)
    if (file === selected.value) selected.value = remaining[index] ?? remaining.at(-1)
    tabs.value = remaining
    file.dispose()
  }
  onScopeDispose(() => {
    disposed = true
    for (const file of tabs.value) file.dispose()
  })
  return {
    tabs,
    selected,
    dirty,
    saving,
    canSaveAll,
    progress,
    failures,
    saveAll,
    retryFailed,
    open,
    select,
    cycle,
    close,
  }
}
