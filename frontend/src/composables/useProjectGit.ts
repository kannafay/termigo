import { remotePath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { message as reason } from '../errors.ts'
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import type { GitBranch, GitCommit, GitFile, GitRequest, GitStatus } from '../desktop'
import type { ProjectFiles } from './useProjectFiles'

type Read<T> = Promise<T> & { cancel?: () => unknown }
type GitAPI = {
  GitStatus: (session: string, root: string) => Read<GitStatus>
  GitAction: (session: string, req: GitRequest) => Read<string>
  GitBranches?: (session: string, root: string) => Read<GitBranch[] | null>
  GitLog?: (session: string, root: string, limit: number) => Read<GitCommit[] | null>
}
export type GitRow = { path: string; code: string; staged: boolean; conflict: boolean }
type Operation = 'commit' | 'stage' | 'unstage' | 'diff' | 'discard' | 'fetch' | 'pull' | 'push' | 'checkout' | 'show'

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
  const tab = shallowRef<'changes' | 'history'>('changes')
  const status = shallowRef<GitStatus>()
  const branches = shallowRef<GitBranch[]>([])
  const commits = shallowRef<GitCommit[]>([])
  const selected = shallowRef<GitRow>()
  const selectedCommit = shallowRef<GitCommit>()
  const patch = shallowRef('')
  const patchError = shallowRef('')
  const commitPatch = shallowRef('')
  const commitPatchError = shallowRef('')
  const message = shallowRef('')
  const confirmation = shallowRef(false)
  const discardTarget = shallowRef<GitRow>()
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
    tab.value = 'changes'
    confirmation.value = false
    discardTarget.value = undefined
    selected.value = undefined
    selectedCommit.value = undefined
    patch.value = ''
    patchError.value = ''
    commitPatch.value = ''
    commitPatchError.value = ''
    status.value = undefined
    branches.value = []
    commits.value = []
    notice.value = ''
    error.value = ''
  }
  watch(session, reset, { flush: 'sync' })
  onScopeDispose(reset)

  function close() {
    if (!writing.value) reset()
  }
  function request(action: Operation, row?: GitRow, extra?: Partial<GitRequest>): GitRequest {
    const req: GitRequest = {
      root,
      action,
      version: status.value?.version ?? '',
      path: row?.path ?? '',
      staged: !!row?.staged,
      message: action === 'commit' ? message.value : '',
    }
    if (extra) Object.assign(req, extra)
    return req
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

  async function loadBranches() {
    if (!api.GitBranches || !session() || !visible.value) return
    const run = generation
    try {
      const list = await (read = api.GitBranches(session(), root))
      if (run === generation) branches.value = list ?? []
    } catch {
      // Keep current status usable even if branch enumeration fails.
    } finally {
      if (run === generation) read = undefined
    }
  }

  async function inspectCommit(commit: GitCommit) {
    if (!session() || busy.value) return
    const run = generation
    selectedCommit.value = commit
    commitPatch.value = ''
    commitPatchError.value = ''
    loading.value = true
    try {
      const data = await (read = api.GitAction(session(), request('show', undefined, { ref: commit.hash })))
      if (run === generation) commitPatch.value = data
    } catch (e) {
      if (run === generation) commitPatchError.value = reason(e)
    } finally {
      if (run === generation) {
        read = undefined
        loading.value = false
      }
    }
  }

  async function loadHistory(limit = 50) {
    if (!api.GitLog || !session() || busy.value || !visible.value) return
    const run = generation
    error.value = ''
    loading.value = true
    let list: GitCommit[] = []
    try {
      list = (await (read = api.GitLog(session(), root, limit))) ?? []
      if (run !== generation) return
      commits.value = list
    } catch (e) {
      if (run === generation) error.value = reason(e)
      return
    } finally {
      if (run === generation) {
        read = undefined
        loading.value = false
      }
    }
    if (run !== generation) return
    const next = list.find((c) => c.hash === selectedCommit.value?.hash) ?? list[0]
    selectedCommit.value = undefined
    commitPatch.value = ''
    commitPatchError.value = ''
    if (next) await inspectCommit(next)
  }

  async function refresh(prefer = selected.value, writeError = '') {
    if (!session() || busy.value || !visible.value) return
    const run = generation
    error.value = writeError
    confirmation.value = false
    discardTarget.value = undefined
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
    if (tab.value === 'history' && status.value) {
      await loadHistory()
      if (run === generation && api.GitBranches) await loadBranches()
      return
    }
    const items = groups.value.flatMap((group) => group.rows)
    const next = items.find((row) => row.path === prefer?.path && row.staged === prefer.staged) ?? items[0]
    selected.value = undefined
    patch.value = ''
    patchError.value = ''
    if (next) await preview(next)
    if (run === generation && status.value && api.GitBranches) await loadBranches()
  }

  async function show() {
    if (visible.value || !session() || files.saving.value) return
    visible.value = true
    await refresh()
  }

  async function openTab(nextTab: 'changes' | 'history') {
    if (tab.value === nextTab) return
    tab.value = nextTab
    if (nextTab === 'history' && !commits.value.length && status.value && !busy.value) {
      await loadHistory()
    } else if (nextTab === 'changes' && !selected.value && status.value && !busy.value) {
      const first = groups.value.flatMap((group) => group.rows)[0]
      if (first) await preview(first)
    }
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
        commits.value = []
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

  async function discard(row = discardTarget.value) {
    if (!status.value || busy.value || !session() || !row) return
    if (row.staged || row.conflict || row.path.endsWith('/') || dirty(row)) return
    const run = generation
    let failure = ''
    writing.value = true
    error.value = ''
    notice.value = ''
    discardTarget.value = undefined
    try {
      await api.GitAction(session(), request('discard', row))
      if (run !== generation) return
      notice.value = t('已丢弃更改')
    } catch (e) {
      if (run !== generation) return
      failure = reason(e)
    } finally {
      writing.value = false
    }
    await refresh(undefined, failure)
  }

  async function runRepoAction(
    action: 'fetch' | 'pull' | 'push' | 'checkout',
    successNotice: string,
    extra?: Partial<GitRequest>,
  ) {
    if (!status.value || busy.value || !session()) return false
    const run = generation
    let failure = ''
    writing.value = true
    error.value = ''
    notice.value = ''
    try {
      await api.GitAction(session(), request(action, undefined, extra))
      if (run !== generation) return false
      commits.value = []
      notice.value = successNotice
    } catch (e) {
      if (run !== generation) return false
      failure = reason(e)
    } finally {
      writing.value = false
    }
    await refresh(selected.value, failure)
    return !failure
  }

  const syncRemote = (action: 'fetch' | 'pull' | 'push') =>
    runRepoAction(
      action,
      action === 'fetch' ? t('已获取远端更新') : action === 'pull' ? t('已拉取更新') : t('已推送到远端'),
    )

  const checkout = (branch: string, opts?: { createBranch?: boolean; remote?: boolean }) =>
    runRepoAction(
      'checkout',
      opts?.createBranch ? t('已创建并切换到 {0}', branch) : t('已切换到 {0}', branch),
      { branch, createBranch: opts?.createBranch, remote: opts?.remote },
    )

  return {
    visible,
    tab,
    status,
    branches,
    commits,
    selected,
    selectedCommit,
    patch,
    patchError,
    commitPatch,
    commitPatchError,
    message,
    confirmation,
    discardTarget,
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
    openTab,
    refresh,
    loadHistory,
    inspectCommit,
    preview,
    write,
    discard,
    syncRemote,
    checkout,
  }
}
