import { t } from '../i18n.ts'
import { message } from '../errors.ts'
import { computed, onScopeDispose, shallowReactive } from 'vue'
import type { Directory } from '../desktop'

export type TreeItem = { name: string; path: string; kind: string }
export type TreeRow = TreeItem & { parent: string; depth: number; position: number; count: number }
type Read = (path: string) => Promise<Directory> & { cancel?: () => unknown }

// Branch reads are independent of the file list's history and pending navigation.
export function useProjectTree(root: string, read: Read, children: (dir: Directory) => TreeItem[]) {
  const branches = shallowReactive(new Map<string, TreeItem[]>())
  const expanded = shallowReactive(new Set([root]))
  const loading = shallowReactive(new Map<string, ReturnType<Read>>())
  const failures = shallowReactive(new Map<string, string>())
  let revealId = 0

  const rows = computed(() => {
    const result: TreeRow[] = []
    function append(items: TreeItem[], parent: string, depth: number) {
      items.forEach((item, index) => {
        result.push({ ...item, parent, depth, position: index + 1, count: items.length })
        if (item.kind === 'directory' && expanded.has(item.path)) {
          const branch = branches.get(item.path)
          if (branch) append(branch, item.path, depth + 1)
        }
      })
    }
    append([{ path: root, name: root.split('/').at(-1) || '/', kind: 'directory' }], '', 0)
    return result
  })

  function cancel(path: string) {
    const request = loading.get(path)
    loading.delete(path)
    void request?.cancel?.()
  }

  function forget(path: string) {
    cancel(path)
    expanded.delete(path)
    failures.delete(path)
    const old = branches.get(path)
    branches.delete(path)
    for (const item of old ?? []) if (item.kind === 'directory') forget(item.path)
  }

  function update(dir: Directory) {
    const path = dir.path
    cancel(path)
    failures.delete(path)
    const items = children(dir).filter(
      ({ name }) => name && name !== '.' && name !== '..' && !name.includes('/'),
    )
    const previous = branches.get(path)
    if (previous) {
      // A deleted, renamed or replaced folder must not retain cached descendants.
      const folders = new Set(items.filter((item) => item.kind === 'directory').map((item) => item.path))
      for (const item of previous) {
        if (item.kind === 'directory' && !folders.has(item.path)) forget(item.path)
      }
    }
    branches.set(path, items)
  }

  async function load(path: string) {
    const pending = loading.get(path)
    if (pending) {
      // A breadcrumb jump can coincide with expanding the same folder.
      await pending.catch(() => {})
      return
    }
    failures.delete(path)
    let request: ReturnType<Read> | undefined
    try {
      request = read(path)
      loading.set(path, request)
      const dir = await request
      if (loading.get(path) !== request) return
      // A directory can become a symlink between listing and expansion.
      if (dir.path !== path) throw new Error(t('目录已变化，请刷新上级目录'))
      loading.delete(path)
      update(dir)
    } catch (error) {
      if (loading.get(path) !== request) return
      loading.delete(path)
      failures.set(path, message(error))
    }
  }

  function expand(path: string) {
    expanded.add(path)
    if (!branches.has(path) || failures.has(path)) return load(path)
  }

  function collapse(path?: string) {
    revealId++
    if (path) expanded.delete(path)
    else expanded.clear()
    for (const key of loading.keys()) {
      if (!path || key === path || key.startsWith(path === '/' ? '/' : path + '/')) {
        expanded.delete(key)
        cancel(key)
      }
    }
  }

  // Pasting a deep path or reconnecting may skip several levels. Resolve only
  // the missing ancestors, never recursively scan the rest of the project.
  async function reveal(path: string) {
    if (path !== root && !path.startsWith(root === '/' ? '/' : root + '/')) return
    const id = ++revealId
    const parts = path.slice(root.length).split('/').filter(Boolean)
    let parent = root
    for (const part of parts) {
      expanded.add(parent)
      const child = (parent === '/' ? '' : parent) + '/' + part
      const hasChild = () =>
        branches.get(parent)?.some((item) => item.path === child && item.kind === 'directory')
      if (!hasChild()) {
        await load(parent)
        if (id !== revealId || !hasChild()) return
      }
      parent = child
    }
    expanded.add(path)
  }

  onScopeDispose(() => collapse())
  const empty = (path: string) => expanded.has(path) && branches.get(path)?.length === 0
  return { rows, expanded, loading, failures, empty, update, expand, collapse, reveal, load }
}
