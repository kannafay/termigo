import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, shallowRef } from 'vue'
import { useProjectFiles } from '../src/composables/useProjectFiles.ts'
import { useProjectGit } from '../src/composables/useProjectGit.ts'

const file = (path, index = '', worktree = '', conflict = false) => ({ path, index, worktree, conflict })
const snapshot = (...files) => ({ branch: 'main', head: '1234', version: 'v1', files })
function setup(t, overrides = {}) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const calls = []
  const session = shallowRef('a')
  let current = snapshot(file('src/App.vue', 'M', 'M'), file('note.md', '', '?'))
  const api = {
    GitStatus(id, root) {
      calls.push({ id, root })
      return overrides.status?.() ?? Promise.resolve(current)
    },
    GitAction(id, req) {
      calls.push({ id, ...req })
      if (req.action === 'diff')
        return overrides.diff?.(req) ?? Promise.resolve(req.staged ? 'index' : 'worktree')
      return overrides.write?.(req) ?? Promise.resolve('')
    },
    async ReadRemoteText() {
      return { text: 'original', revision: '123' }
    },
  }
  const state = scope.run(() => {
    const files = useProjectFiles(
      api,
      () => session.value,
      () => {},
    )
    const git = useProjectGit('/repo', () => session.value, files, api)
    return { git, files }
  })
  return { ...state, session, calls, change: (data) => (current = data), scope }
}

test('Git is opt-in, groups partial staging twice, and never sends a message with a diff', async (t) => {
  const { git, calls } = setup(t)
  assert.equal(calls.length, 0)
  git.message.value = 'draft title'
  await git.show()
  assert.deepEqual(
    git.groups.value.map((g) => g.rows.length),
    [0, 1, 2],
  )
  assert.equal(git.patch.value, 'index')
  await git.preview(git.groups.value[2].rows[0])
  assert.equal(git.patch.value, 'worktree')
  assert.deepEqual(calls.at(-1), {
    id: 'a',
    root: '/repo',
    path: 'src/App.vue',
    staged: false,
    action: 'diff',
    version: 'v1',
    message: '',
  })
  git.close()
  assert.equal(git.patch.value, '')
  assert.equal(git.message.value, 'draft title')
})

test('stage and unstage keep the correct file selected and do not edit the remote file', async (t) => {
  const { git, calls, change } = setup(t)
  await git.show()
  change(snapshot(file('src/App.vue', 'M', 'M'), file('note.md', 'A')))
  await git.write(git.groups.value[2].rows[1])
  assert.equal(git.selected.value.path, 'note.md')
  assert(git.selected.value.staged)
  change(snapshot(file('src/App.vue', 'M', 'M'), file('note.md', '', '?')))
  await git.write(git.selected.value)
  assert.equal(git.selected.value.path, 'note.md')
  assert(!git.selected.value.staged)
  assert.deepEqual(
    calls.filter((call) => call.action && call.action !== 'diff').map((call) => call.action),
    ['stage', 'unstage'],
  )
})

test('a local draft cannot be staged and survives a commit of the index', async (t) => {
  const { git, files, calls, change } = setup(t)
  files.open({ session: 'a', path: '/repo/src', name: 'App.vue' })
  await git.show()
  const tab = files.selected.value
  tab.draft.value = 'unpublished'
  const row = git.groups.value[2].rows[0]
  assert(git.dirty(row))
  await git.write(row)
  assert.equal(calls.filter((call) => call.action === 'stage').length, 0)
  git.message.value = 'commit staged content'
  await git.write()
  assert(!calls.some((call) => call.action === 'commit'))
  git.confirmation.value = true
  change(snapshot())
  await git.write()
  assert.equal(calls.filter((call) => call.action === 'commit').length, 1)
  assert.equal(git.message.value, '')
  assert(!git.canCommit.value)
  assert.equal(git.notice.value, '已提交')
  assert.equal(tab.draft.value, 'unpublished')
  assert(tab.dirty.value)
})

test('conflicts, an empty message, and an empty index prevent commit', async (t) => {
  const { git, change, calls } = setup(t)
  await git.show()
  git.message.value = '  '
  assert(!git.canCommit.value)
  git.message.value = 'title'
  change(snapshot(file('new', 'A'), file('conflict', 'U', 'U', true)))
  await git.refresh()
  assert.equal(git.conflicts.value, 1)
  assert(!git.canCommit.value)
  await git.write(git.selected.value)
  git.confirmation.value = true
  await git.write()
  change(snapshot(file('new', '', '?')))
  await git.refresh()
  assert(!git.canCommit.value)
  assert(!calls.some((call) => call.action && call.action !== 'diff'))
})

test('a commit blocks duplicate writes, project closure and save-all until the server replies', async (t) => {
  const wait = Promise.withResolvers()
  const { git, files, calls } = setup(t, { write: () => wait.promise })
  await git.show()
  git.message.value = 'title'
  git.confirmation.value = true
  const first = git.write()
  await git.write()
  git.close()
  assert(git.visible.value)
  assert(files.saving.value)
  assert(!files.canSaveAll.value)
  assert.equal(calls.filter((call) => call.action === 'commit').length, 1)
  wait.reject(Error('仓库状态已变化'))
  await first
  assert(!files.saving.value)
  assert.equal(git.error.value, '仓库状态已变化')
  assert.equal(git.message.value, 'title')
  assert.equal(git.notice.value, '')
})

test('a failed commit reads the new index and requires confirmation before retrying', async (t) => {
  const { git, change, calls } = setup(t, {
    write: (req) => req.version === 'v1' ? Promise.reject(Error('仓库状态已变化')) : Promise.resolve(''),
  })
  await git.show()
  git.message.value = 'keep me'
  git.confirmation.value = true
  change({ ...snapshot(file('other.txt', 'A')), version: 'v2' })
  await git.write()
  assert.equal(git.error.value, '仓库状态已变化')
  assert.equal(git.selected.value.path, 'other.txt')
  assert.equal(git.message.value, 'keep me')
  await git.write()
  assert.equal(calls.filter((call) => call.action === 'commit').length, 1)
  git.confirmation.value = true
  change(snapshot())
  await git.write()
  assert.deepEqual(calls.filter((call) => call.action === 'commit').map((call) => call.version), ['v1', 'v2'])
  assert.equal(git.message.value, '')
  assert.equal(git.patch.value, '')
  assert.equal(git.error.value, '')
})

test('a failed write followed by a failed refresh never reuses the old index', async (t) => {
  let offline = false
  const { git } = setup(t, {
    status: () => offline ? Promise.reject(Error('offline')) : undefined,
    write: () => Promise.reject(Error('failed')),
  })
  await git.show()
  git.message.value = 'keep me'
  offline = true
  await git.write(git.selected.value)
  assert.match(git.error.value, /failed/)
  assert.match(git.error.value, /offline/)
  assert.equal(git.patch.value, '')
  assert(!git.canCommit.value)
  offline = false
  await git.refresh()
  assert(git.canCommit.value)
  assert.equal(git.message.value, 'keep me')
})

test('closing a preview cancels it and late results cannot leak to the next session', async (t) => {
  const late = Promise.withResolvers()
  let cancelled = false,
    reads = 0
  const { git, session } = setup(t, {
    diff: () =>
      ++reads === 1
        ? Object.assign(late.promise, {
            cancel: () => {
              cancelled = true
            },
          })
        : Promise.resolve('other'),
  })
  const first = git.show()
  await Promise.resolve()
  git.close()
  assert(cancelled)
  session.value = 'b'
  await git.show()
  late.resolve('stale')
  await first
  assert.equal(git.patch.value, 'other')
  session.value = ''
  assert(!git.visible.value)
  assert.equal(git.status.value, undefined)
})

test('missing Git or denied SSH commands show a recoverable error', async (t) => {
  let refused = true
  const { git } = setup(t, {
    status: () => (refused ? Promise.reject(Error('SSH 命令不可用')) : Promise.resolve(snapshot())),
  })
  await git.show()
  assert.equal(git.error.value, 'SSH 命令不可用')
  assert(!git.busy.value)
  refused = false
  await git.refresh()
  assert.equal(git.error.value, '')
  assert.deepEqual(git.status.value.files, [])
})

test('discard, branch checkout, remote sync and commit history work cleanly', async (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  const calls = []
  let current = snapshot(file('src/App.vue', '', 'M'))
  const branches = [
    { name: 'main', current: true, upstream: 'origin/main' },
    { name: 'feat/demo' },
  ]
  const commits = [
    { hash: '0123456789abcdef', short: '0123456', author: 'Dev', date: '2026-12-24', subject: 'Init' },
  ]
  const api = {
    GitStatus: async () => current,
    GitBranches: async () => branches,
    GitLog: async () => commits,
    GitAction: async (_, req) => {
      calls.push(req)
      if (req.action === 'show') return 'commit diff'
      if (req.action === 'discard') current = snapshot()
      if (req.action === 'checkout') current = { ...current, branch: req.branch }
      return ''
    },
    async ReadRemoteText() {
      return { text: '', revision: '1' }
    },
  }
  const git = scope.run(() => {
    const files = useProjectFiles(api, () => 's1', () => {})
    return useProjectGit('/repo', () => 's1', files, api)
  })
  await git.show()
  assert.equal(git.branches.value.length, 2)
  await git.discard(git.groups.value[2].rows[0])
  assert.equal(calls.some((c) => c.action === 'discard' && c.path === 'src/App.vue'), true)
  assert.equal(git.notice.value, '已丢弃更改')

  await git.checkout('feat/demo')
  assert.equal(git.status.value.branch, 'feat/demo')
  await git.syncRemote('fetch')
  await git.syncRemote('pull')
  await git.syncRemote('push')
  assert.deepEqual(
    calls.filter((c) => ['fetch', 'pull', 'push'].includes(c.action)).map((c) => c.action),
    ['fetch', 'pull', 'push'],
  )

  await git.openTab('history')
  assert.equal(git.commits.value.length, 1)
  assert.equal(git.commitPatch.value, 'commit diff')
})
