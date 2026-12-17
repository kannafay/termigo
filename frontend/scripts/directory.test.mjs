import assert from 'node:assert/strict'
import { test } from 'node:test'
import { effectScope } from 'vue'
import { childPath, sortedEntries, useDirectory } from '../src/composables/useDirectory.ts'
import { language } from '../src/i18n.ts'

function listing(path) {
  return { path, parent: '/', entries: [] }
}

test('local drive paths and remote POSIX paths stay separate', () => {
  const entry = { kind: 'directory', name: '项目 02' }
  assert.equal(childPath('此电脑', { kind: 'drive', name: 'C:\\' }, false), 'C:\\')
  assert.equal(childPath('C:\\', entry, false), 'C:\\项目 02')
  assert.equal(childPath('D:\\work', entry, false), 'D:\\work\\项目 02')
  assert.equal(childPath('/', entry, true), '/项目 02')
  assert.equal(childPath('/srv', entry, true), '/srv/项目 02')
})

test('sorting keeps directories first and preserves the original data', () => {
  const entries = [
    { kind: 'file', name: 'log10', modified: 2, size: 5 },
    { kind: 'directory', name: 'src', modified: 1, size: 0 },
    { kind: 'file', name: 'log2', modified: 3, size: 2 },
  ]
  const names = (key, desc) => sortedEntries(entries, key, desc).map((item) => item.name)
  assert.deepEqual(names('name', false), ['src', 'log2', 'log10'])
  assert.deepEqual(names('size', true), ['src', 'log10', 'log2'])
  assert.deepEqual(names('modified', true), ['src', 'log2', 'log10'])
  assert.equal(entries[0].name, 'log10')
})

test('failures preserve the cursor and the other pane, a new branch discards forward history', async () => {
  const scope = effectScope()
  let fail = false
  async function read(path) {
    if (fail) throw Error('denied')
    return listing(path)
  }
  const [left, right] = scope.run(() => [useDirectory(read), useDirectory(read)])
  await left.navigate('/local')
  await right.navigate('/a')
  await right.navigate('/b')
  fail = true
  await right.back()
  assert.equal(right.current.value.path, '/b')
  assert.equal(right.error.value, 'denied')
  assert.equal(right.canForward.value, false)
  fail = false
  await right.retry()
  assert.equal(right.current.value.path, '/a')
  assert.equal(right.canForward.value, true)
  await right.refresh()
  await right.forward()
  assert.equal(right.current.value.path, '/b')
  await right.back()
  await right.navigate('/c')
  assert.equal(right.canForward.value, false)
  await right.up()
  assert.equal(right.current.value.path, '/')
  assert.equal(left.current.value.path, '/local')
  assert.equal(left.canBack.value, false)
  scope.stop()
})

test('changing language translates a pending directory error without repeating the request', async (t) => {
  const scope = effectScope()
  t.after(() => {
    scope.stop()
    language.value = 'zh-CN'
  })
  let calls = 0
  const pane = scope.run(() => useDirectory(async () => {
    calls++
    throw Error('没有权限访问该目录')
  }, '/repo'))
  await pane.navigate('/repo/private')
  language.value = 'en'
  assert.equal(pane.error.value, 'You do not have permission to access this folder.')
  await pane.navigate('/outside')
  assert.equal(pane.error.value, 'Path is outside this project')
  language.value = 'zh-CN'
  assert.equal(pane.error.value, '路径不在当前项目内')
  assert.equal(calls, 1)
})

test('late reads cannot overwrite a newer view, and unmount cancels pending work', async () => {
  const scope = effectScope()
  const requests = []
  const pane = scope.run(() =>
    useDirectory((path) => {
      const req = Promise.withResolvers()
      req.promise.cancel = () => {
        req.cancelled = true
      }
      requests.push(req)
      return req.promise
    }),
  )
  const old = pane.navigate('/old')
  const latest = pane.navigate('/new')
  assert.equal(requests[0].cancelled, true)
  requests[1].resolve(listing('/new'))
  await latest
  requests[0].reject(Error('stale'))
  await old
  assert.equal(pane.current.value.path, '/new')
  assert.equal(pane.error.value, '')
  assert.equal(pane.loading.value, false)
  const last = pane.navigate('/late')
  scope.stop()
  assert.equal(requests[2].cancelled, true)
  requests[2].resolve(listing('/late'))
  await last
  assert.equal(pane.current.value.path, '/new')
})
