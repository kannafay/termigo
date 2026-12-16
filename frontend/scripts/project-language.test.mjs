import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate as tick } from 'node:timers/promises'
import { effectScope, shallowRef } from 'vue'
import { useProjectFiles } from '../src/composables/useProjectFiles.ts'
import { useProjectLanguage } from '../src/composables/useProjectLanguage.ts'
import { fileURI, projectPath, textDelta, validSpan } from '../src/editor/lsp.ts'

const root = '/代码/one #1'
const path = root + '/test.ts'
const point = { line: 0, character: 3 }
const range = { start: point, end: { line: 0, character: 6 } }

function setup(t, options = {}) {
  const calls = [],
    starts = [],
    closed = []
  const session = shallowRef('ssh')
  let listener
  const queue = []
  function receive(message) {
    const json = JSON.stringify({ jsonrpc: '2.0', ...message })
    if (listener) {
      const wake = listener
      listener = undefined
      wake(json)
    } else queue.push(json)
  }
  const api = {
    async ReadRemoteText() {
      return { revision: 'r1', text: 'let one = 1' }
    },
    async SaveRemoteText() {
      if (options.failSave) throw Error('conflict')
      return 'r2'
    },
    async StartLanguage(id, root, server) {
      starts.push([id, root, server])
      return options.start ? options.start() : 'tool'
    },
    async CloseLanguage(id, token) {
      closed.push([id, token])
      listener?.('')
    },
    ReadLanguage() {
      return queue.length ? Promise.resolve(queue.shift()) : new Promise((r) => (listener = r))
    },
    async WriteLanguage(id, token, payload) {
      const msg = JSON.parse(payload)
      calls.push(msg)
      if (msg.method === 'initialize')
        receive({
          id: msg.id,
          result: { capabilities: { textDocumentSync: { change: options.full ? 1 : 2, save: true } } },
        })
      if (msg.method === 'shutdown') receive({ id: msg.id, result: null })
      if (msg.method === 'textDocument/definition' && options.definition)
        receive({ id: msg.id, result: options.definition })
      if (msg.method === 'textDocument/didChange' && options.delay) await options.delay
    },
  }
  const scope = effectScope()
  t.after(() => scope.stop())
  const { files, language } = scope.run(() => {
    const files = useProjectFiles(
      api,
      () => session.value,
      () => {},
    )
    const language = useProjectLanguage(root, () => session.value, files, api)
    return { files, language }
  })
  async function open(name = 'test.ts') {
    files.open({ session: session.value, path: root, name })
    await tick()
    return files.selected.value
  }
  async function enable() {
    language.toggle()
    await tick()
    assert.equal(language.enabled.value, true)
  }
  const query = (kind, signal = new AbortController().signal) =>
    language.language.value.query(kind, point, signal)
  const messages = (method) => calls.filter((m) => m.method === method)
  return { language, files, starts, closed, session, calls, messages, open, enable, receive, query, scope }
}

test('LSP uses POSIX file URIs and confines server targets to the current project', () => {
  assert.equal(fileURI('/a b/%#?'), 'file:///a%20b/%25%23%3F')
  assert.equal(projectPath(root, fileURI(path)), path)
  assert.equal(projectPath('/', 'file:///a.js'), '/a.js')
  for (const target of [
    'file:///app2/x',
    'file:///app/../x',
    'file:///app/%2E%2e/x',
    'file:///app/%00x',
    'file://other/app/x',
    'file:///app/%xz',
    'file:///app/a?x',
    'file:///app//b',
    'https://example.test/app/x',
    'command:run',
  ]) {
    assert.equal(projectPath('/app', target), undefined, target)
  }
  assert(!validSpan({ start: range.end, end: range.start }))
})

test('incremental sync counts UTF-16 and never splits astral characters', () => {
  assert.deepEqual(textDelta('猫\n😀ok', '猫\n😁ok'), {
    range: { start: { line: 1, character: 0 }, end: { line: 1, character: 2 } },
    text: '😁',
  })
  assert.deepEqual(textDelta('😀cat\nmore', '😀cab'), {
    range: { start: { line: 0, character: 4 }, end: { line: 1, character: 4 } },
    text: 'b',
  })
})

test('LSP is opt-in, shares TS/JS, sends only matching drafts and shuts down on last close', async (t) => {
  const { files, starts, language, open, enable, messages, calls, closed } = setup(t)
  await open('key.txt')
  assert.equal(language.name.value, undefined)
  const js = await open('lib.js')
  const ts = await open()
  ts.draft.value = 'draft'
  assert.equal(starts.length, 0)
  await enable()
  assert.deepEqual(starts, [['ssh', root, 'typescript-language-server']])
  assert.equal(calls[0].params.rootUri, fileURI(root))
  assert.equal(calls[1].method, 'initialized')
  assert.deepEqual(
    messages('textDocument/didOpen').map((m) => m.params.textDocument.languageId),
    ['javascript', 'typescript'],
  )
  assert.equal(calls.at(-1).params.textDocument.text, 'draft')
  files.close(ts, true)
  await tick()
  assert.equal(closed.length, 0)
  files.close(js)
  await tick()
  assert.equal(messages('textDocument/didClose').length, 2)
  assert.deepEqual(
    calls.slice(-2).map((m) => m.method),
    ['shutdown', 'exit'],
  )
  assert.deepEqual(closed, [['ssh', 'tool']])
})

test('completion follows queued changes, stale replies are ignored, successful saves notify once', async (t) => {
  const delayed = Promise.withResolvers()
  const { open, enable, query, messages, receive, calls } = setup(t, { delay: delayed.promise })
  const file = await open()
  await enable()
  file.draft.value = 'let one = 12'
  const result = query('completion')
  await tick()
  assert.equal(calls.at(-1).method, 'textDocument/didChange')
  assert.equal(calls.at(-1).params.contentChanges[0].text, '2')
  delayed.resolve()
  await tick()
  const req = calls.at(-1)
  assert.equal(req.method, 'textDocument/completion')
  file.draft.value += '3'
  receive({ id: req.id, result: ['old'] })
  assert.equal(await result, undefined)
  await file.save()
  await tick()
  assert.equal(messages('textDocument/didSave').length, 1)
  assert.equal(messages('textDocument/didChange').length, 2)
})

test('diagnostics track the right project and version, failed saves never emit didSave', async (t) => {
  const a = setup(t, { failSave: true, full: true }),
    b = setup(t)
  const file = await a.open()
  await b.open()
  await a.enable()
  await b.enable()
  const publish = (version) =>
    a.receive({
      method: 'textDocument/publishDiagnostics',
      params: {
        uri: fileURI(path),
        version,
        diagnostics: [{ range, message: 'unknown symbol' }, {}],
      },
    })
  publish(1)
  await tick()
  assert.equal(a.language.language.value.diagnostics.length, 1)
  assert.deepEqual(b.language.language.value.diagnostics, [])
  file.draft.value = 'changed'
  await file.save()
  publish(1)
  await tick()
  assert.deepEqual(a.language.language.value.diagnostics, [])
  assert.equal(a.messages('textDocument/didSave').length, 0)
  const request = a.query('hover')
  await tick()
  assert.deepEqual(a.messages('textDocument/didChange')[0].params.contentChanges, [{ text: 'changed' }])
  a.receive({ id: a.calls.at(-1).id, result: { contents: 'let one: number' } })
  assert.equal((await request).contents, 'let one: number')
  a.session.value = ''
  assert.equal(a.language.enabled.value, false)
  assert.equal(file.draft.value, 'changed')
  a.session.value = 'reconnected'
  await tick()
  assert.equal(a.starts.length, 1)
  assert.deepEqual(a.closed, [['ssh', 'tool']])
})

test('definition opens an in-project link, outside URIs cannot open files or run commands', async (t) => {
  const target = { targetUri: fileURI(root + '/lib/other.ts'), targetSelectionRange: range }
  const { files, open, enable, query, receive, calls, language } = setup(t, { definition: [target] })
  await open()
  await enable()
  await query('definition')
  assert.equal(files.selected.value.fullPath, root + '/lib/other.ts')
  assert.deepEqual(files.selected.value.location.value, { line: 1, column: 4, value: '' })
  target.targetUri = 'file:///outside.ts'
  await tick()
  await query('definition')
  assert.match(language.warning.value, /项目之外/)
  assert.equal(files.tabs.value.length, 2)
  receive({ id: 'edit', method: 'workspace/applyEdit', params: {} })
  await tick()
  assert.equal(calls.at(-1).error.code, -32601)
})

test('cancel queries, discard late startup and release a pending server on unmount', async (t) => {
  const late = Promise.withResolvers()
  const a = setup(t, { start: () => late.promise })
  await a.open('a.go')
  a.language.toggle()
  assert(a.language.busy.value)
  a.language.toggle()
  late.resolve('late')
  await tick()
  assert.deepEqual(a.closed, [['ssh', 'late']])
  assert.equal(a.calls.length, 0)
  const b = setup(t)
  await b.open('b.py')
  await b.enable()
  const request = new AbortController()
  const result = b.query('hover', request.signal)
  request.abort()
  assert.equal(await result, undefined)
  await tick()
  assert.equal(b.calls.at(-1).method, '$/cancelRequest')
  b.scope.stop()
  await tick()
  assert.equal(b.closed.length, 1)
})

test('failed startup can be retried without losing the draft', async (t) => {
  let attempt = 0
  const a = setup(t, {
    start: () => {
      if (!attempt++) throw Error('missing gopls')
      return 'tool'
    },
  })
  const file = await a.open('file.go')
  file.draft.value = 'package main'
  a.language.toggle()
  await tick()
  assert.match(a.language.warning.value, /missing gopls/)
  await a.enable()
  assert.equal(a.calls.at(-1).params.textDocument.text, 'package main')
})
