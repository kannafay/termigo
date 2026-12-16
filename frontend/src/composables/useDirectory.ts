import { computed, onScopeDispose, shallowRef } from 'vue'
import type { Directory, Entry } from '../desktop'

type Read = (path: string) => Promise<Directory> & { cancel?: () => unknown }

export function useDirectory(read: Read) {
  const current = shallowRef<Directory>()
  const loading = shallowRef(false)
  const error = shallowRef('')
  const history = shallowRef<string[]>([])
  const index = shallowRef(-1)
  const canBack = computed(() => index.value > 0)
  const canForward = computed(() => index.value + 1 < history.value.length)
  let pending: ReturnType<Read> | undefined
  let failed: { path: string; position?: number } | undefined

  function cancel() {
    const request = pending
    pending = undefined
    void request?.cancel?.()
  }
  onScopeDispose(cancel)

  // Move the history cursor only after a successful read. A late reply from
  // a superseded navigation must not replace a newer directory or its error.
  async function navigate(path: string, position?: number) {
    cancel()
    loading.value = true
    error.value = ''
    failed = undefined
    const request = read(path)
    pending = request
    try {
      const next = await request
      if (pending !== request) return
      if (position !== undefined) {
        index.value = position
        history.value[position] = next.path
      } else if (next.path !== current.value?.path) {
        history.value = [...history.value.slice(0, index.value + 1), next.path].slice(-100)
        index.value = history.value.length - 1
      }
      current.value = next
    } catch (e) {
      if (pending !== request) return
      failed = { path, position }
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      if (pending === request) {
        pending = undefined
        loading.value = false
      }
    }
  }

  function move(delta: number) {
    const position = index.value + delta
    const path = history.value[position]
    if (path) return navigate(path, position)
  }

  return {
    current,
    loading,
    error,
    canBack,
    canForward,
    navigate,
    back: () => move(-1),
    forward: () => move(1),
    up: () => current.value?.parent && navigate(current.value.parent),
    refresh: () => navigate(current.value?.path ?? ''),
    retry: () => failed && navigate(failed.path, failed.position),
  }
}

export function childPath(parent: string, entry: Entry, remote: boolean) {
  if (entry.kind === 'drive') return entry.name
  const separator = remote ? '/' : '\\'
  return parent + (parent.endsWith(separator) ? '' : separator) + entry.name
}

const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' })
export type Column = 'name' | 'size' | 'permissions' | 'modified'

export function sortedEntries(entries: Entry[], column: Column, reverse: boolean) {
  return [...entries].sort((a, b) => {
    const group = Number(b.kind === 'directory') - Number(a.kind === 'directory')
    if (group) return group
    let delta = 0
    if (column === 'permissions') {
      delta = Number.parseInt(a.permissions ?? '-1', 8) - Number.parseInt(b.permissions ?? '-1', 8)
    } else if (column !== 'name') delta = a[column] - b[column]
    return (delta || collator.compare(a.name, b.name)) * (reverse ? -1 : 1)
  })
}
