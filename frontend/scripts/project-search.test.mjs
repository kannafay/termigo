import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope, shallowRef } from 'vue'
import { searchProject, substitute, resultLimit } from '../src/editor/projectSearch.ts'
import { useProjectFiles } from '../src/composables/useProjectFiles.ts'
import { useProjectSearch } from '../src/composables/useProjectSearch.ts'

const query = { term: 'cat', matchCase: false, wholeWord: false }
function project(t, overrides = {}) {
  const root = '/work'
  const session = shallowRef('S')
  const writes = []
  const visited = []
  const refreshed = []
  const docs = new Map([
    ['/work/main.go', { text: 'a cat\nCat.', revision: '1' }],
    ['/work/doc/main.go', { text: '🐈 cat catalog', revision: '2' }],
    ['/work/.git/config', { text: 'cat', revision: '3' }],
    ['/elsewhere/escape', { text: 'cat', revision: '4' }],
  ])
  const entry = (name, kind = 'file', size = 1) => ({ name, kind, size })
  const api = {
    async RemoteDirectory(id, path) {
      visited.push([id, path])
      if (path === '/work')
        return {
          path,
          entries: [
            entry('doc', 'directory'),
            entry('main.go'),
            entry('main.go'),
            entry('..', 'directory'),
            entry('/elsewhere', 'directory'),
            entry('link', 'link'),
            entry('.git', 'directory'),
            entry('big', 'file', 3 << 20),
            entry('bad/x'),
            entry('..\\escape'),
            entry('redirect', 'directory'),
          ],
        }
      if (path === '/work/doc') return { path, entries: [entry('main.go'), entry('binary')] }
      if (path === '/work/redirect') return { path: '/elsewhere', entries: [entry('escape')] }
      throw Error('bad path')
    },
    async ReadRemoteText(_id, path, name) {
      const doc = docs.get(path + '/' + name)
      if (!doc) throw Error('binary')
      return { ...doc }
    },
    async SaveRemoteText(id, edit) {
      const path = edit.path + '/' + edit.name
      writes.push({ id, ...edit })
      if (docs.get(path).revision !== edit.revision) throw Error('版本冲突')
      const revision = edit.revision + 'a'
      docs.set(path, { text: edit.text, revision })
      return revision
    },
    ...overrides,
  }
  const scope = effectScope()
  t.after(() => scope.stop())
  const { files, state } = scope.run(() => {
    const files = useProjectFiles(
      api,
      () => session.value,
      (file) => refreshed.push(file),
    )
    const state = useProjectSearch(root, () => session.value, files, api)
    return { files, state }
  })
  state.term.value = query.term
  const edit = async (path = root) => {
    files.open({ name: 'main.go', path, session: session.value })
    await setImmediate()
    return files.selected.value
  }
  const apply = async (text, edited = () => {}) => {
    state.replacement.value = text
    state.confirmation.value = state.plan.value
    await state.apply(edited)
  }
  return { state, files, apply, edit, writes, visited, docs, session, refreshed, scope }
}

test('search visits the project once, filters unsafe entries, and reports exact UTF-16 ranges', async (t) => {
  const { state, visited } = project(t)
  await state.search()
  assert.deepEqual(visited, [
    ['S', '/work'],
    ['S', '/work/doc'],
    ['S', '/work/redirect'],
  ])
  const { results, count, skipped } = state.results.value
  assert.equal(count, 4)
  assert.equal(skipped, 3)
  assert.deepEqual(
    results.map((item) => item.relative),
    ['main.go', 'doc/main.go'],
  )
  assert.deepEqual(
    results.flatMap((file) => file.matches.map((hit) => [hit.line, hit.column, hit.value])),
    [
      [1, 3, 'cat'],
      [2, 1, 'Cat'],
      [1, 4, 'cat'],
      [1, 8, 'cat'],
    ],
  )
  state.matchCase.value = true
  assert.equal(state.results.value, undefined)
  state.wholeWord.value = true
  await state.search()
  assert.equal(state.total.value, 2)
})

test('literal query, replacement metacharacters and deletion keep other text intact', async () => {
  const text = '中 a.[*] a.[*]\nA.[*]'
  const data = await searchProject(
    '/',
    { ...query, term: 'a.[*]' },
    {
      list: async () => ({ path: '/', entries: [{ name: 'a', kind: 'file' }] }),
      read: async () => ({ text, revision: 'v' }),
      lookup: () => undefined,
      stopped: () => false,
    },
    () => {},
  )
  const [file] = data.results
  assert.equal(file.relative, 'a')
  assert.equal(file.matches.length, 3)
  assert.equal(substitute(text, file.matches, '$&'), '中 $& $&\n$&')
  assert.equal(substitute(text, file.matches.slice(1), ''), '中 a.[*] \n')
  assert.throws(() => substitute('changed', file.matches, 'x'), /匹配内容/)
  assert.throws(() => substitute(text, file.matches, '字'.repeat(300000)), /2 MiB/)
})

test('matches in drafts and clean editors can be selected together without publishing other edits', async (t) => {
  const { state, apply, files, writes, docs, edit, refreshed } = project(t)
  const first = await edit()
  first.draft.value = 'my cat and cat'
  const second = await edit('/work/doc')
  await state.search()
  const result = state.results.value.results[0]
  state.open(result, result.matches[1])
  assert.equal(files.selected.value, first)
  assert.equal(first.location.value.column, 12)
  assert.equal(files.tabs.value.length, 2)
  state.selectAll(false)
  assert.equal(state.total.value, 0)
  state.selectAll(true)
  assert(state.allSelected.value)
  state.excluded.add(result.matches[0])
  assert.equal(state.total.value, 3)
  assert(!state.allSelected.value)
  const edits = []
  await apply('dog', (id, text) => edits.push([id, text]))
  assert.deepEqual(edits, [
    [first.id, 'my cat and dog'],
    [second.id, '🐈 dog dogalog'],
  ])
  assert.equal(first.draft.value, 'my cat and dog')
  assert(first.dirty.value)
  assert(!second.dirty.value)
  assert.equal(second.source.value.revision, '2a')
  assert.equal(docs.get('/work/main.go').revision, '1')
  assert.equal(writes.length, 1)
  assert.equal(refreshed.length, 1)
  assert.deepEqual(state.report.value, { count: 3, drafts: 1, errors: [], remaining: 0, interrupted: false })
  assert.equal(state.results.value, undefined)
  second.draft.value = 'undo'
  await second.save()
  assert.equal(writes[1].revision, '2a')
})

test('read-only files and unchanged hits do not enter the plan, and writes require confirmation', async (t) => {
  const { state, docs, writes, apply } = project(t)
  docs.get('/work/doc/main.go').readOnly = '仅可查看'
  await state.search()
  state.replacement.value = 'cat'
  assert.equal(state.total.value, 1)
  assert.equal(state.plan.value[0].hits[0].value, 'Cat')
  assert(state.allSelected.value)
  await state.apply(() => {})
  assert.equal(writes.length, 0)
  await apply('cat')
  assert.equal(writes.length, 1)
  assert.equal(writes[0].text, 'a cat\ncat.')
})

test('a remote change after preview cannot overwrite a newer file or prevent other writes', async (t) => {
  const { state, apply, docs, writes } = project(t)
  await state.search()
  docs.set('/work/main.go', { text: 'new cat', revision: 'new' })
  await apply('abc')
  assert.equal(writes.length, 1)
  assert.equal(docs.get('/work/main.go').text, 'new cat')
  assert.equal(docs.get('/work/doc/main.go').text, '🐈 abc abcalog')
  assert.equal(state.report.value.count, 2)
  assert.equal(state.report.value.errors[0].path, 'main.go')
})

test('a failed version check for an open clean file leaves its model and source alone', async (t) => {
  const { state, apply, docs, edit } = project(t)
  const file = await edit()
  await state.search()
  docs.get('/work/main.go').revision = 'new'
  const edits = []
  await apply('dog', (id) => edits.push(id))
  assert.equal(state.report.value.errors[0].reason, '版本冲突')
  assert.equal(edits.length, 0)
  assert.equal(file.draft.value, 'a cat\nCat.')
  assert.equal(file.source.value.revision, '1')
  assert(!file.dirty.value)
})

test('expired draft snapshots and edits made after preview are never replaced', async (t) => {
  const { state, files, edit, apply, writes } = project(t)
  const file = await edit()
  file.draft.value = 'first cat'
  await state.search()
  files.close(file, true)
  const reopened = await edit()
  reopened.draft.value = 'first cat'
  const newTab = await edit('/work/doc')
  newTab.draft.value = 'next cat'
  await apply('dog')
  assert.equal(state.report.value.errors.length, 2)
  assert.equal(writes.length, 0)
  assert.equal(reopened.draft.value, 'first cat')
  assert.equal(newTab.draft.value, 'next cat')
})

test('the limit counts matches, with truncation reported only when more exist', async (t) => {
  const { state, docs } = project(t)
  docs.get('/work/main.go').text = 'cat'.repeat(resultLimit - 2)
  await state.search()
  assert.equal(state.total.value, resultLimit)
  assert(!state.results.value.limited)
  docs.get('/work/main.go').text += 'cat'
  await state.search()
  assert(state.results.value.limited)
  assert.equal(state.total.value, resultLimit)
  assert.equal(state.results.value.results[1].matches.length, 1)
})

test('stopping a scan cancels the request and does not leak late progress into the next scan', async (t) => {
  const late = Promise.withResolvers()
  let stopped = false
  let reads = 0
  const { state } = project(t, {
    ReadRemoteText() {
      if (++reads === 1)
        return Object.assign(late.promise, {
          cancel() {
            stopped = true
          },
        })
      return Promise.resolve({ text: 'dog', revision: '1' })
    },
  })
  const first = state.search()
  await setImmediate()
  state.stop()
  assert(stopped)
  assert(!state.running.value)
  state.term.value = 'dog'
  await state.search()
  late.resolve({ text: 'cat', revision: '1' })
  await first
  assert.equal(state.status.value, '')
  assert.equal(state.total.value, 3)
  assert.equal(state.results.value.results[0].matches[0].value, 'dog')
})

test('a disconnected workspace stops queued replacements and invalidates the preview', async (t) => {
  const pending = Promise.withResolvers()
  const writes = []
  const { state, session, files, apply, refreshed } = project(t, {
    SaveRemoteText(id) {
      writes.push(id)
      return pending.promise
    },
  })
  await state.search()
  const task = apply('dog')
  await setImmediate()
  assert(files.saving.value)
  assert(files.replacing.value)
  session.value = ''
  pending.resolve('2')
  await task
  assert.deepEqual(writes, ['S'])
  assert.equal(refreshed.length, 0)
  assert(!files.saving.value)
  assert.equal(state.results.value, undefined)
  assert(state.report.value.interrupted)
  session.value = 'S2'
  assert.equal(state.report.value, undefined)
})

test('a root error stays visible and an old confirmation cannot run in a new session', async (t) => {
  const { state, session, writes } = project(t)
  await state.search()
  state.confirmation.value = state.plan.value
  session.value = 'B'
  await state.apply(() => {})
  assert.equal(writes.length, 0)
  assert.equal(state.results.value, undefined)
  const { state: failed } = project(t, {
    async RemoteDirectory() {
      throw Error('无法读取目录')
    },
  })
  await failed.search()
  assert.equal(failed.error.value, '无法读取目录')
  assert(!failed.running.value)
})

test('stopping finishes the in-flight file and reports how many files were left untouched', async (t) => {
  const pending = Promise.withResolvers()
  const writes = []
  const { state, files, apply, refreshed } = project(t, {
    SaveRemoteText(_id, edit) {
      writes.push(edit.name)
      return pending.promise
    },
  })
  await state.search()
  const task = apply('dog')
  await setImmediate()
  files.stopRequested.value = true
  assert(files.saving.value)
  pending.resolve('new')
  await task
  assert.deepEqual(writes, ['main.go'])
  assert.equal(refreshed.length, 1)
  assert.equal(state.report.value.remaining, 1)
  assert.equal(state.report.value.count, 2)
  assert(!files.stopRequested.value)
  assert(!files.saving.value)
})

test('a replacement that restores the saved text does not leave a pending draft', async (t) => {
  const { state, edit, apply, writes } = project(t)
  const tab = await edit()
  tab.draft.value = 'a lion\nCat.'
  state.term.value = 'lion'
  await state.search()
  await apply('cat')
  assert.equal(writes.length, 0)
  assert.equal(state.report.value.count, 1)
  assert.equal(state.report.value.drafts, 0)
  assert(!tab.dirty.value)
})
