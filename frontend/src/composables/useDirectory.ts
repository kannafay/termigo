import { language, t } from '../i18n.ts'
import { message } from '../errors.ts'
import { computed, onScopeDispose, shallowRef } from 'vue'
import type { Directory, Entry } from '../desktop'

type Read = (path: string) => Promise<Directory> & { cancel?: () => unknown }

// RemoteDirectory returns a cleaned POSIX realpath. Check that result too:
// following a symlink can take a seemingly valid child outside the project.
function inProject(root: string, path: string) {
  return (
    (path === root || path.startsWith(root === '/' ? '/' : root + '/')) && !path.split('/').includes('..')
  )
}

export function useDirectory(read: Read, root = '', initial?: Directory) {
  const current = shallowRef<Directory>()
  const loading = shallowRef(false)
  const error = shallowRef('')
  const history = shallowRef<string[]>([])
  const index = shallowRef(-1)
  const canBack = computed(() => index.value > 0)
  const canForward = computed(() => index.value + 1 < history.value.length)
  let pending: ReturnType<Read> | undefined
  let retry: (() => Promise<void>) | undefined

  function cancel() {
    const request = pending
    pending = undefined
    void request?.cancel?.()
  }
  onScopeDispose(cancel)

  // Inspecting a project candidate should not change the SFTP pane's history.
  // Only the most recent successful request may navigate or open a project.
  async function inspect(path: string, accept: (dir: Directory) => void) {
    cancel()
    loading.value = true
    error.value = ''
    retry = undefined
    let request: ReturnType<Read> | undefined
    try {
      if (root && !inProject(root, path)) throw new Error(t('路径不在当前项目内'))
      request = pending = read(path)
      const next = await request
      if (pending !== request) return
      if (root && !inProject(root, next.path)) throw new Error(t('目标目录不在当前项目内'))
      accept(next)
    } catch (e) {
      if (pending !== request) return
      retry = () => inspect(path, accept)
      error.value = message(e)
    } finally {
      if (pending === request) {
        pending = undefined
        loading.value = false
      }
    }
  }

  function visit(next: Directory, position?: number) {
    if (position !== undefined) {
      index.value = position
      history.value[position] = next.path
    } else if (next.path !== current.value?.path) {
      history.value = [...history.value.slice(0, index.value + 1), next.path].slice(-100)
      index.value = history.value.length - 1
    }
    current.value = root && next.path === root ? { ...next, parent: '' } : next
  }

  function navigate(path: string, position?: number) {
    return inspect(path, (next) => visit(next, position))
  }

  if (initial && initial.path === root) visit(initial)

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
    inspect,
    suspend() {
      cancel()
      loading.value = false
      retry = undefined
    },
    navigate,
    back: () => move(-1),
    forward: () => move(1),
    up: () => current.value?.parent && navigate(current.value.parent),
    refresh: () => navigate(current.value?.path ?? root),
    retry: () => retry?.(),
  }
}

export function childPath(parent: string, entry: Entry, remote: boolean) {
  if (entry.kind === 'drive') return entry.name
  const separator = remote ? '/' : '\\'
  return parent + (parent.endsWith(separator) ? '' : separator) + entry.name
}

const collator = computed(() => new Intl.Collator(language.value, { numeric: true, sensitivity: 'base' }))
export type Column = 'name' | 'size' | 'permissions' | 'modified'

export function sortedEntries(entries: Entry[], column: Column, reverse: boolean) {
  return [...entries].sort((a, b) => {
    const group = Number(b.kind === 'directory') - Number(a.kind === 'directory')
    if (group) return group
    let delta = 0
    if (column === 'permissions') {
      delta = Number.parseInt(a.permissions ?? '-1', 8) - Number.parseInt(b.permissions ?? '-1', 8)
    } else if (column !== 'name') delta = a[column] - b[column]
    return (delta || collator.value.compare(a.name, b.name)) * (reverse ? -1 : 1)
  })
}
