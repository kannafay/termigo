import { remotePath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { message as reason } from '../errors.ts'
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import type { GitFile, GitRequest, GitStatus } from '../desktop'
import type { ProjectFiles } from './useProjectFiles'

type Read<T> = Promise<T> & { cancel?: () => unknown }
type GitAPI = {
  GitStatus: (session: string, root: string) => Read<GitStatus>
  GitAction: (session: string, req: GitRequest) => Read<string>
}
export type GitRow = { path: string; code: string; staged: boolean; conflict: boolean }
type Operation = 'commit' | 'stage' | 'unstage' | 'diff'

function groupFiles(files: GitFile[]) {
  const conflicts: GitRow[] = [],
    staged: GitRow[] = [],
    working: GitRow[] = []
  for (const { path, index, worktree, conflict } of files) {
    if (conflict) {
      conflicts.push({ path, code: index + worktree, staged: false, conflict: true })
      continue
    }
    if (index) staged.push({ path, code: index, staged: true, conflict: false })
    if (worktree) working.push({ path, code: worktree, staged: false, conflict: false })
  }
  return [
    { title: t('合并冲突'), rows: conflicts },
    { title: t('已暂存'), rows: staged },
    { title: t('更改'), rows: working },
  ] as const
}

export function useProjectGit(root: string, session: () => string, files: ProjectFiles, api: GitAPI) {
  const visible = shallowRef(false)
  const status = shallowRef<GitStatus>()
  const selected = shallowRef<GitRow>()
  const patch = shallowRef('')
  const patchError = shallowRef('')
  const message = shallowRef('')
  const confirmation = shallowRef(false)
  const error = shallowRef('')
  const notice = shallowRef('')
  const writing = files.gitWriting
  const loading = shallowRef(false)
  const groups = computed(() => groupFiles(status.value?.files ?? []))
  const staged = computed(() => groups.value[1].rows.length)
  const conflicts = computed(() => groups.value[0].rows.length)
  const busy = computed(() => files.saving.value || loading.value)
  const canCommit = computed(
    () => !!session() && !!staged.value && !conflicts.value && !!message.value.trim() && !busy.value,
  )
  let generation = 0
  let read: Read<unknown> | undefined

  function dirty(row: GitRow) {
    const full = remotePath(root, row.path)
    return files.tabs.value.some((tab) => tab.fullPath === full && tab.dirty.value)
  }

  function reset() {
    generation++
    void read?.cancel?.()
    read = undefined
    loading.value = false
    visible.value = false
    confirmation.value = false
    selected.value = undefined
    patch.value = ''
    status.value = undefined
    notice.value = ''
    error.value = ''
  }
  watch(session, reset, { flush: 'sync' })
  onScopeDispose(reset)

  function close() {
    if (!writing.value) reset()
  }
  function request(action: Operation, row?: GitRow): GitRequest {
    return {
      root,
      action,
      version: status.value!.version,
      path: row?.path ?? '',
      staged: !!row?.staged,
      message: action === 'commit' ? message.value : '',
    }
  }

  async function preview(row: GitRow) {
    if (!status.value || busy.value || !session()) return
    const run = generation
    selected.value = row
    patch.value = ''
    patchError.value = ''
    if (row.path.endsWith('/')) {
      patchError.value = t('嵌套仓库请单独以项目打开')
      return
    }
    loading.value = true
    try {
      const data = await (read = api.GitAction(session(), request('diff', row)))
      if (run === generation) patch.value = data
    } catch (e) {
      if (run === generation) patchError.value = reason(e)
    } finally {
      if (run === generation) {
        read = undefined
        loading.value = false
      }
    }
  }
  async function refresh(prefer = selected.value, writeError = '') {
    if (!session() || busy.value || !visible.value) return
    const run = generation
    error.value = writeError
    confirmation.value = false
    loading.value = true
    try {
      const data = await (read = api.GitStatus(session(), root))
      if (run !== generation) return
      status.value = data
    } catch (e) {
      if (run === generation) {
        error.value = [...new Set([writeError, reason(e)].filter(Boolean))].join('\n')
        status.value = undefined
      }
    } finally {
      if (run === generation) {
        read = undefined
        loading.value = false
      }
    }
    if (run !== generation) return
    const items = groups.value.flatMap((group) => group.rows)
    const next = items.find((row) => row.path === prefer?.path && row.staged === prefer.staged) ?? items[0]
    selected.value = undefined
    patch.value = ''
    patchError.value = ''
    if (next) await preview(next)
  }

  async function show() {
    if (visible.value || !session() || files.saving.value) return
    visible.value = true
    await refresh()
  }

  async function write(row?: GitRow) {
    if (!status.value || busy.value || !session()) return
    if (row) {
      if (row.conflict || row.path.endsWith('/') || (!row.staged && dirty(row))) return
    } else if (!confirmation.value || !canCommit.value) return
    const run = generation
    const action = row ? (row.staged ? 'unstage' : 'stage') : 'commit'
    let failure = ''
    writing.value = true
    error.value = ''
    notice.value = ''
    confirmation.value = false
    try {
      await api.GitAction(session(), request(action, row))
      if (run !== generation) return
      if (!row) {
        message.value = ''
        notice.value = t('已提交')
      }
    } catch (e) {
      if (run !== generation) return
      failure = reason(e)
    } finally {
      writing.value = false
    }
    // A failed command may have changed the index. Only re-read, never retry a write.
    await refresh(row && !failure ? { ...row, staged: !row.staged } : row, failure)
  }

  return {
    visible,
    status,
    selected,
    patch,
    patchError,
    message,
    confirmation,
    error,
    notice,
    writing,
    loading,
    busy,
    groups,
    staged,
    conflicts,
    canCommit,
    dirty,
    show,
    close,
    refresh,
    preview,
    write,
  }
}
