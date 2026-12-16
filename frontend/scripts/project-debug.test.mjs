import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate as tick } from 'node:timers/promises'
import { effectScope, shallowRef } from 'vue'
import { useProjectFiles } from '../src/composables/useProjectFiles.ts'
import { useProjectDebug } from '../src/composables/useProjectDebug.ts'
import { debugTarget } from '../src/editor/debug.ts'

const root = '/项目/one #1'
const file = root + '/run.py'

async function setup(t, name = 'run.py', start) {
  const session = shallowRef('ssh')
  const calls = [],
    starts = [],
    closed = [],
    queue = []
  let read
  function receive(message) {
    const data = JSON.stringify(message)
    if (read) {
      read(data)
      read = undefined
    } else queue.push(data)
  }
  const event = (event, body = {}) => receive({ type: 'event', event, body })
  const last = (command) => calls.findLast((m) => m.command === command)
  function reply(command, body = {}, success = true) {
    receive({ type: 'response', request_seq: last(command).seq, command, success, body })
  }
  const api = {
    async ReadRemoteText() {
      return { revision: 'r1', text: 'print(123)' }
    },
    async StartTool(...args) {
      starts.push(args)
      return start ? start() : 'adapter'
    },
    async CloseTool(...args) {
      closed.push(args)
      read?.('')
    },
    ReadTool() {
      return queue.length ? Promise.resolve(queue.shift()) : new Promise((resolve) => (read = resolve))
    },
    async WriteTool(id, token, payload) {
      const msg = JSON.parse(payload)
      calls.push(msg)
      if (msg.type !== 'request') return
      if (msg.command === 'initialize' || msg.command === 'disconnect') reply(msg.command)
      // debugpy holds launch until it has received the complete configuration.
      if (msg.command === 'launch') event('initialized')
      if (msg.command === 'configurationDone') {
        reply(msg.command)
        reply('launch')
      }
    },
  }
  const scope = effectScope()
  t.after(() => scope.stop())
  const { files, debug } = scope.run(() => {
    const files = useProjectFiles(
      api,
      () => session.value,
      () => {},
    )
    return { files, debug: useProjectDebug(root, () => session.value, files, api) }
  })
  async function open(name) {
    files.open({ path: root, name, session: session.value })
    await tick()
  }
  await open(name)
  const launch = () => debug.launch(debug.candidate.value)
  return { files, debug, session, open, launch, last, calls, starts, closed, reply, receive, event, scope }
}

test('launch targets are restricted to Go packages and Python files in the project', () => {
  assert.deepEqual(debugTarget(root, file), { adapter: 'debugpy', file, program: file })
  const go = root + '/src/main.go'
  assert.deepEqual(debugTarget(root, go), { adapter: 'dlv', mode: 'debug', file: go, program: root + '/src' })
  assert.equal(debugTarget('/', '/example_test.go').mode, 'test')
  for (const path of [
    root + '2/run.py',
    root + '/../run.py',
    root + '//run.py',
    root + '/a\nb.py',
    root + '/test.ts',
    'file:///tmp/f.py',
  ])
    assert.equal(debugTarget(root, path), undefined)
})

test('configure before launch resolves, isolate breakpoints by language and clear the last one', async (t) => {
  const { debug, launch, starts, calls, open, reply, last } = await setup(t, 'main.go')
  debug.setLines([4])
  await open('run.py')
  debug.setLines([5, 0, 3, 3, -2])
  assert.deepEqual(starts, [])
  const started = launch()
  await tick()
  assert.deepEqual(starts, [['ssh', root, 'debugpy']])
  assert.deepEqual(
    calls.map((m) => m.command),
    ['initialize', 'launch', 'setBreakpoints'],
  )
  assert.equal(last('launch').arguments.program, file)
  assert.equal(last('launch').arguments.console, 'internalConsole')
  assert.deepEqual(last('setBreakpoints').arguments, {
    source: { path: file },
    sourceModified: false,
    breakpoints: [{ line: 3 }, { line: 5 }],
  })
  reply('setBreakpoints', { breakpoints: [{ verified: true }, { verified: false }] })
  await started
  assert.equal(debug.phase.value, 'running')
  assert.deepEqual(debug.marker.value.rejected, [5])
  debug.setLines([])
  await tick()
  assert.deepEqual(last('setBreakpoints').arguments.breakpoints, [])
  reply('setBreakpoints', { breakpoints: [] })
  await open('main.go')
  assert.deepEqual(debug.marker.value.lines, [4])
  assert.equal(calls.filter((m) => m.command === 'setBreakpoints').length, 2)
  await debug.stop()
})

test('pause, inspect a different source and ignore stale frame and variable responses', async (t) => {
  const { debug, launch, files, event, reply, last } = await setup(t)
  await launch()
  event('stopped', { reason: 'breakpoint' })
  await tick()
  reply('threads', { threads: [{ id: 7 }] })
  await tick()
  assert.equal(last('stackTrace').arguments.threadId, 7)
  const frames = [
    { id: 0, name: 'main', line: 5, column: 2, source: { path: root + '/src/helper.py' } },
    { id: 1, name: 'system', line: 1, source: { path: root + '/../outside.py' } },
  ]
  reply('stackTrace', { stackFrames: frames })
  await tick()
  assert.equal(debug.marker.value.current, 5)
  assert.equal(files.selected.value.fullPath, root + '/src/helper.py')
  assert.equal(last('scopes').arguments.frameId, 0)
  reply('scopes', { scopes: [{ name: 'Locals', variablesReference: 10 }] })
  await tick()
  const locals = debug.variables(debug.scopes.value[0].variablesReference)
  await tick()
  const group = { name: 'special variables', value: '', variablesReference: 11 }
  const local = { name: 'number', value: '41', variablesReference: 0 }
  reply('variables', { variables: [group, local] })
  assert.deepEqual(await locals, [local, group])
  const load = debug.variables(group.variablesReference)
  await tick()
  const other = debug.selectFrame(debug.frames.value[1])
  await tick()
  assert.equal(files.tabs.value.length, 2)
  assert.equal(debug.marker.value.current, undefined)
  reply('variables', { variables: [{ name: 'stale', value: '7', variablesReference: 0 }] })
  assert.deepEqual(await load, [])
  const stepping = debug.control('next')
  await tick()
  assert.equal(last('next').arguments.threadId, 7)
  event('continued')
  event('stopped', { threadId: 8 })
  reply('next')
  reply('scopes', { scopes: [{ name: 'old', variablesReference: 10 }] })
  await Promise.all([stepping, other])
  await tick()
  assert.equal(debug.phase.value, 'paused')
  assert.equal(last('stackTrace').arguments.threadId, 8)
  assert.deepEqual(debug.scopes.value, [])
  reply('stackTrace', { stackFrames: [] })
  await debug.stop()
})

test('Go test mode, pause and explicit stop disconnect the launched process once', async (t) => {
  const { debug, launch, last, reply, closed, starts, scope } = await setup(t, 'example_test.go')
  await launch()
  assert.deepEqual(starts, [['ssh', root, 'dlv']])
  assert.equal(last('launch').arguments.mode, 'test')
  assert.equal(last('launch').arguments.outputMode, 'remote')
  const pause = debug.control('pause')
  await tick()
  reply('threads', { threads: [{ id: 13 }] })
  await tick()
  assert.equal(last('pause').arguments.threadId, 13)
  reply('pause')
  await pause
  await Promise.all([debug.stop(), debug.stop()])
  assert.equal(last('disconnect').arguments.terminateDebuggee, true)
  assert.equal(debug.phase.value, 'ended')
  scope.stop()
  assert.deepEqual(closed, [['ssh', 'adapter']])
})

test('no launch with unsaved drafts, no leaked late token after a session switch', async (t) => {
  const pending = Promise.withResolvers()
  const { debug, files, session, starts, calls, closed, launch } = await setup(
    t,
    'run.py',
    () => pending.promise,
  )
  const draft = files.selected.value.draft
  draft.value = 'changed'
  await launch()
  assert.equal(starts.length, 0)
  draft.value = 'print(123)'
  const waiting = launch()
  assert.equal(debug.phase.value, 'starting')
  session.value = 'other'
  pending.resolve('late')
  await waiting
  assert.deepEqual(calls, [])
  assert.deepEqual(closed, [['ssh', 'late']])
  assert.equal(debug.phase.value, 'idle')
})

test('decline reverse requests, bound output, and preserve the exit code', async (t) => {
  const { launch, debug, receive, event, last, closed } = await setup(t)
  await launch()
  receive({ type: 'request', command: 'runInTerminal', seq: 75 })
  event('output', { category: 'stdout', output: 'a'.repeat(70000) })
  event('output', { category: 'telemetry', output: 'hidden' })
  event('exited', { exitCode: 3 })
  event('terminated')
  await tick()
  assert.equal(last('runInTerminal').success, false)
  assert.equal(last('runInTerminal').request_seq, 75)
  assert.equal(debug.phase.value, 'ended')
  assert.equal(debug.output.value.length, 65536)
  assert.doesNotMatch(debug.output.value, /hidden/)
  assert.match(debug.output.value, /退出码 3/)
  assert.deepEqual(closed, [['ssh', 'adapter']])
})

test('adapter startup errors are visible and allow retry', async (t) => {
  const { launch, debug } = await setup(t, 'run.py', () => {
    throw Error('debugpy missing')
  })
  await launch()
  assert.equal(debug.phase.value, 'ended')
  assert.equal(debug.error.value, 'debugpy missing')
  assert.equal(debug.canStart.value, true)
})
