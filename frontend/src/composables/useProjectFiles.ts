import { t } from '../i18n.ts'
import { message } from '../errors.ts'
import { computed, effectScope, onScopeDispose, shallowRef } from 'vue'
import { replaceFile, type Replacement, type Match } from '../editor/projectSearch.ts'
import { useRemoteText, type TextAPI, type TextTarget } from './useRemoteText.ts'

type Location = Pick<Match, 'line' | 'column' | 'value'>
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
    location: shallowRef<Location>(),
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
  const replacing = shallowRef(false)
  const gitWriting = shallowRef(false)
  const stopRequested = shallowRef(false)
  const saving = computed(
    () =>
      gitWriting.value || replacing.value || !!progress.value || tabs.value.some((file) => file.saving.value),
  )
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

  function lookup(path: string, name: string) {
    return tabs.value.find((tab) => tab.path === path && tab.name === name)
  }

  async function replace(
    plan: Replacement[],
    replacement: string,
    edited: (id: number, text: string) => void,
    advance: (current: number) => void,
  ) {
    const id = session()
    if (!id || disposed || saving.value) throw Error(t('项目正忙或已断开'))
    const connected = () => !disposed && session() === id
    const changed = new Map<string, TextTarget>()
    const errors: { path: string; reason: string }[] = []
    let count = 0
    let drafts = 0
    let remaining = plan.length
    replacing.value = true
    try {
      for (const [index, item] of plan.entries()) {
        // Let any in-flight atomic save finish before stopping the batch.
        if (!connected() || stopRequested.value) break
        advance(index + 1)
        remaining--
        const { path, name, relative } = item.result
        try {
          const outcome = await replaceFile(item, replacement, {
            api,
            session: id,
            lookup,
            connected,
            edited,
          })
          if (outcome === 'draft') drafts++
          if (outcome === 'saved') changed.set(path, { session: id, path, name })
          count += item.hits.length
        } catch (e) {
          errors.push({ path: relative, reason: message(e) })
        }
      }
      if (connected()) for (const target of changed.values()) refreshed(target)
      return { count, drafts, errors, remaining, interrupted: !connected() }
    } finally {
      stopRequested.value = false
      replacing.value = false
    }
  }

  function open({ path, name, session: id }: TextTarget, location?: Location) {
    if (!id || id !== session()) return
    let file = lookup(path, name)
    if (!file) {
      file = createFile(next++, path, name, api, session, refreshed)
      tabs.value = [...tabs.value, file]
    }
    file.location.value = location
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
    replacing,
    gitWriting,
    stopRequested,
    replace,
    lookup,
    open,
    select,
    cycle,
    close,
  }
}
