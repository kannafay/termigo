import assert from 'node:assert/strict'
import { test } from 'node:test'
import { effectScope } from 'vue'
import { useProjectTree } from '../src/composables/useProjectTree.ts'

function dir(path, ...folders) {
  return {
    path,
    entries: folders.map((name) => ({
      name,
      kind: 'directory',
      path: (path === '/' ? '' : path) + '/' + name,
    })),
  }
}

function setup(t, read, initial = dir('/app', 'docs', 'src')) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const tree = scope.run(() => useProjectTree(initial.path, read, (dir) => dir.entries))
  tree.update(initial)
  return { ...tree, paths: () => tree.rows.value.map((row) => row.path), stop: () => scope.stop() }
}

test('expansion is lazy, cached and independent per branch', async (t) => {
  const calls = []
  const tree = setup(t, async (path) => {
    calls.push(path)
    return path === '/app/src' ? dir(path, 'lib') : dir(path)
  })
  assert.deepEqual(calls, [])
  await tree.expand('/app/src')
  await tree.expand('/app/docs')
  assert.ok(tree.empty('/app/docs'))
  tree.collapse('/app/src')
  assert.deepEqual(tree.paths(), ['/app', '/app/docs', '/app/src'])
  await tree.expand('/app/src')
  assert.deepEqual(tree.paths(), ['/app', '/app/docs', '/app/src', '/app/src/lib'])
  assert.deepEqual(calls, ['/app/src', '/app/docs'])
})

test('a deep reveal reads only missing ancestors and uses the latest navigation listing', async (t) => {
  const calls = []
  const tree = setup(
    t,
    async (path) => {
      calls.push(path)
      return path === '/src' ? dir(path, 'a', 'b') : dir(path, 'c')
    },
    dir('/', 'src', 'docs'),
  )
  tree.update(dir('/src/a/c', 'file'))
  await tree.reveal('/src/a/c')
  assert.deepEqual(calls, ['/src', '/src/a'])
  assert.ok(tree.paths().includes('/src/a/c/file'))
  tree.collapse()
  await tree.reveal('/src/a/c')
  assert.deepEqual(calls, ['/src', '/src/a'])
  assert.ok(tree.paths().includes('/src/a/c/file'))
})

test('collapsed or disposed branches ignore late responses and cancel active requests', async (t) => {
  const requests = []
  const tree = setup(t, () => {
    const r = Promise.withResolvers()
    r.promise.cancel = () => {
      r.cancelled = true
    }
    requests.push(r)
    return r.promise
  })
  const first = tree.expand('/app/src')
  tree.collapse('/app/src')
  assert.ok(requests[0].cancelled)
  const second = tree.expand('/app/src')
  requests[1].resolve(dir('/app/src', 'new'))
  await second
  requests[0].resolve(dir('/app/src', 'old'))
  await first
  assert.ok(tree.paths().includes('/app/src/new'))
  assert.ok(!tree.paths().includes('/app/src/old'))
  const last = tree.expand('/app/docs')
  tree.stop()
  assert.ok(requests[2].cancelled)
  requests[2].reject(Error('cancelled'))
  await last
  assert.equal(tree.failures.size, 0)
})

test('a parent refresh drops renamed branches and invalidates pending child reads', async (t) => {
  const pending = Promise.withResolvers()
  const tree = setup(t, (path) => (path === '/app/src' ? Promise.resolve(dir(path, 'lib')) : pending.promise))
  await tree.expand('/app/src')
  const child = tree.expand('/app/src/lib')
  tree.update(dir('/app', 'docs', 'renamed'))
  pending.resolve(dir('/app/src/lib', 'old'))
  await child
  tree.update(dir('/app', 'docs', 'src'))
  assert.ok(!tree.expanded.has('/app/src'))
  assert.ok(!tree.expanded.has('/app/src/lib'))
  assert.ok(!tree.paths().includes('/app/src/lib/old'))
})

test('a changed realpath, inaccessible branch or malformed name never contributes descendants', async (t) => {
  let attempt = 0
  const tree = setup(t, async (path) => {
    if (++attempt === 1) return dir('/outside', 'secret')
    if (attempt === 2) throw Error('denied')
    return dir(path, 'ok', '..', '../another', '.')
  })
  await tree.expand('/app/docs')
  assert.ok(tree.failures.has('/app/docs'))
  assert.ok(!tree.paths().includes('/outside/secret'))
  await tree.expand('/app/docs')
  assert.equal(tree.failures.get('/app/docs'), 'denied')
  await tree.expand('/app/docs')
  assert.equal(tree.failures.size, 0)
  assert.deepEqual(tree.paths(), ['/app', '/app/docs', '/app/docs/ok', '/app/src'])
})

test('concurrent expansion and reveal share one request, a cancelled reveal stays collapsed', async (t) => {
  const pending = Promise.withResolvers()
  let calls = 0
  const tree = setup(t, () => {
    calls++
    return pending.promise
  })
  const expand = tree.expand('/app/src')
  const reveal = tree.reveal('/app/src/nested')
  tree.collapse('/app/src')
  pending.resolve(dir('/app/src', 'nested'))
  await Promise.all([expand, reveal])
  assert.equal(calls, 1)
  assert.ok(!tree.expanded.has('/app/src/nested'))
  assert.ok(!tree.expanded.has('/app/src'))
})
