import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { effectScope } from 'vue'
import { createProject, createSftpConnection } from '../src/composables/sftpConnection.ts'
import { useDirectory } from '../src/composables/useDirectory.ts'

function listing(path) {
  return { path, parent: path.slice(0, path.lastIndexOf('/')) || '/', entries: [] }
}

test('project navigation ends at its root, including after history changes and refresh', async (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  for (const root of ['/srv/项目 02', '/']) {
    const dir = scope.run(() => useDirectory(async (path) => listing(path), root))
    await dir.refresh()
    assert.equal(dir.current.value.path, root)
    assert.equal(dir.current.value.parent, '')
    const child = root.replace(/\/$/, '') + '/src'
    await dir.navigate(child)
    await dir.up()
    assert.equal(dir.current.value.path, root)
    await dir.back()
    assert.equal(dir.current.value.path, child)
    await dir.forward()
    assert.equal(dir.up(), '')
    assert.equal(dir.current.value.path, root)
  }
})

test('invalid paths and links outside the project preserve the listing and forward history', async (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  const paths = []
  const read = async (path) => {
    paths.push(path)
    return listing(path === '/app/link' ? '/app-old' : path)
  }
  const dir = scope.run(() => useDirectory(read, '/app'))
  await dir.navigate('/app')
  await dir.navigate('/app/src')
  await dir.back()
  for (const invalid of ['/app-old', '/app/../secrets', '', 'relative']) {
    await dir.navigate(invalid)
    assert.ok(dir.error.value)
  }
  assert.deepEqual(paths, ['/app', '/app/src', '/app'])
  await dir.navigate('/app/link')
  assert.ok(dir.error.value)
  assert.equal(dir.current.value.path, '/app')
  await dir.forward()
  assert.equal(dir.current.value.path, '/app/src')
  assert.equal(dir.error.value, '')
})

test('failed project reads retry the chosen directory, never the SSH home', async (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  let fail = true
  const dir = scope.run(() =>
    useDirectory(async (path) => {
      assert.equal(path, '/not-yet')
      if (fail) throw Error('denied')
      return listing(path)
    }, '/not-yet'),
  )
  await dir.refresh()
  assert.equal(dir.error.value, 'denied')
  assert.equal(dir.current.value, undefined)
  fail = false
  await dir.retry()
  assert.equal(dir.current.value.path, '/not-yet')
})

test('a project inspects its real directory before opening and takes the first listing only once', async (t) => {
  const scope = effectScope()
  t.after(() => scope.stop())
  const read = async (path) => {
    if (path === '/missing') throw Error('missing')
    return listing(path === '/alias' ? '/real' : path)
  }
  const pane = scope.run(() => useDirectory(read))
  await pane.navigate('/parent')
  const opened = []
  const connection = { id: { value: 'first' } }
  const open = (dir) => opened.push(createProject(connection, dir))
  await pane.inspect('/missing', open)
  assert.equal(pane.error.value, 'missing')
  assert.equal(opened.length, 0)
  await pane.inspect('/alias', open)
  const project = opened[0]
  assert.equal(project.root, '/real')
  assert.equal(pane.current.value.path, '/parent')
  assert.equal(pane.canBack.value, false)
  const workspace = scope.run(() => useDirectory(read, project.root, project.takeInitial()))
  assert.equal(workspace.current.value.path, '/real')
  assert.equal(workspace.current.value.parent, '')
  assert.equal(project.takeInitial(), undefined)
  await pane.inspect('/alias', open)
  connection.id.value = 'reconnected'
  assert.equal(opened[1].takeInitial(), undefined)
})

test('SFTP and projects share one login, reconnect together and close exactly once', async () => {
  const closed = []
  const logins = []
  const waits = []
  const connection = createSftpConnection(
    {
      OpenSFTP: async (_, login) => {
        logins.push(login)
        const jump = { id: 'jump', address: 'original.test' }
        return login.secret ? { id: 's' + waits.length, jump } : { step: 'sftp', jump }
      },
      WaitSFTP() {
        const wait = Promise.withResolvers()
        waits.push(wait)
        return wait.promise
      },
      Close(id) {
        closed.push(id)
      },
    },
    {},
  )
  connection.attach()
  await setImmediate()
  assert.equal(connection.prompt.value.step, 'sftp')
  void connection.connect({ secret: 'fixture' })
  await setImmediate()
  connection.attach()
  connection.attach()
  connection.detach()
  assert.equal(connection.id.value, 's0')
  assert.equal(logins.length, 2)
  assert.deepEqual(closed, [])
  waits[0].resolve()
  await setImmediate()
  assert.equal(connection.id.value, '')
  assert.ok(connection.failure.value)
  await connection.connect()
  assert.equal(logins.at(-1).secret, undefined)
  assert.deepEqual(logins.at(-1).jump, { id: 'jump', address: 'original.test' })
  void connection.connect({ secret: 'fixture' })
  await setImmediate()
  connection.detach()
  assert.equal(connection.id.value, 's1')
  assert.deepEqual(closed, ['s0'])
  connection.detach()
  waits[1].resolve()
  await setImmediate()
  assert.deepEqual(closed, ['s0', 's1'])
})

test('closing a pending project cancels the login and disposes a late session', async () => {
  const pending = Promise.withResolvers()
  // Wails discards a successful result once the binding promise is cancelled.
  pending.promise.cancel = () => pending.reject(Error('result discarded'))
  const cancelled = []
  let attempt
  const closed = []
  const connection = createSftpConnection(
    {
      OpenSFTP(_, login) {
        attempt = login.attempt
        return pending.promise
      },
      async CancelOpen(key) {
        cancelled.push(key)
      },
      Close(id) {
        closed.push(id)
      },
    },
    {},
  )
  connection.attach()
  connection.attach()
  connection.detach()
  assert.deepEqual(cancelled, [])
  connection.detach()
  pending.resolve({ id: 'late' })
  await setImmediate()
  assert.deepEqual(closed, ['late'])
  assert.ok(attempt)
  assert.deepEqual(cancelled, [attempt])
  assert.equal(connection.id.value, '')
})

test('reattaching ignores old SFTP open and disconnect callbacks', async () => {
  const opens = []
  const waits = []
  const closed = []
  const connection = createSftpConnection({
    OpenSFTP(_, login) {
      const next = Promise.withResolvers()
      opens.push({ ...next, login })
      return next.promise
    },
    async CancelOpen() {},
    WaitSFTP() {
      const wait = Promise.withResolvers()
      waits.push(wait)
      return wait.promise
    },
    async Close(id) { closed.push(id) },
  }, {})
  connection.attach()
  connection.detach()
  connection.attach()
  assert.notEqual(opens[0].login.attempt, opens[1].login.attempt)
  opens[1].resolve({ id: 'second' })
  opens[0].resolve({ id: 'late' })
  await setImmediate()
  assert.equal(connection.id.value, 'second')
  connection.detach()
  assert.equal(connection.id.value, '')
  connection.attach()
  opens[2].resolve({ id: 'third' })
  waits[0].reject(Error('old disconnect'))
  await setImmediate()
  assert.equal(connection.id.value, 'third')
  assert.equal(connection.failure.value, '')
  connection.detach()
  waits[1].resolve()
  await setImmediate()
  assert.deepEqual(closed, ['late', 'second', 'third'])
})
