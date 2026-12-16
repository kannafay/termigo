import assert from 'node:assert/strict'
import test from 'node:test'
import { languageFor } from '../src/editor/language.ts'
import { completionTarget, createCompletions } from '../src/editor/completion.ts'

test('file names take precedence over interpreter hints and unknown files stay plain text', () => {
  const definitions = [
    { id: 'typescript', extensions: ['.tsx', '.ts'] },
    { id: 'ini', filenames: ['config'] },
  ]
  for (const [name, text, language] of [
    ['app.TSX', '#!/bin/bash', 'typescript'],
    ['CONFIG', '', 'ini'],
    ['.env.production', '', 'ini'],
    ['.zshrc', '', 'shell'],
    ['Containerfile.dev', '', 'dockerfile'],
    ['Dockerfile', '', 'dockerfile'],
    ['Page.vue', '', 'html'],
    ['run', '#!/usr/bin/env -S python3.11 -u\nprint(1)', 'python'],
    ['run', '#!/bin/bash -e', 'shell'],
    ['run', '#!/usr/bin/env node\n', 'javascript'],
    ['run', '#!/usr/bin/echo node', 'plaintext'],
    ['run', '\n#!/usr/bin/python3', 'plaintext'],
    ['data.unknown', '', 'plaintext'],
  ])
    assert.equal(languageFor(name, text, definitions), language, name)
})

test('lazy grammar keywords, snippets and nearby identifiers are unique and isolated per request', async () => {
  let loads = 0
  const complete = createCompletions([
    {
      id: 'go',
      loader: () => {
        loads++
        return import('monaco-editor/languages/definitions/go/go')
      },
    },
  ])
  const a = await complete('go', { text: 'var siteName string\nvar 站点名称 string\nsit', word: 'sit' })
  const b = await complete('go', { text: 'var otherName string' })
  assert.equal(loads, 1)
  assert(a.some((hint) => hint.label === 'defer' && hint.kind === 'Keyword'))
  assert(a.some((hint) => hint.label === 'iferr' && hint.snippet?.includes('err != nil')))
  assert.equal(a.filter((hint) => hint.label === 'string').length, 1)
  assert.deepEqual(
    a.filter((hint) => hint.kind === 'Text').map((hint) => hint.label),
    ['siteName', '站点名称'],
  )
  assert.deepEqual(
    b.filter((hint) => hint.kind === 'Text').map((hint) => hint.label),
    ['otherName'],
  )
})

test('member completion uses the receiver and leaves existing parentheses intact', async () => {
  const complete = createCompletions([])
  const methods = await complete('go', { before: '  fmt.', trigger: '.', text: 'fmt.Println()' })
  assert.equal(methods.find((hint) => hint.label === 'Println').snippet, 'Println($0)')
  assert.equal(methods.filter((hint) => hint.label === 'Println').length, 1)
  const calls = await complete('javascript', { before: 'console.', after: '(' })
  assert.equal(calls.find((hint) => hint.label === 'log').snippet, undefined)
  const members = await complete('typescript', {
    before: 'item.',
    text: 'item.title; item?.name; otheritem.id; other.title2',
  })
  assert.deepEqual(
    members.map((hint) => hint.label),
    ['title', 'name'],
  )
  assert.deepEqual(await complete('javascript', { before: 'constructor.' }), [])
  assert.deepEqual(await complete('go', { before: 'console.' }), [])
})

test('accepting a suggestion replaces only the current token, including CSS without a space', async () => {
  const complete = createCompletions([])
  const line = 'display:fl'
  const css = completionTarget('css', line, 11, { word: ':fl', startColumn: 8, endColumn: 11 })
  assert.equal(css.before, 'display:')
  const choice = (await complete('css', css)).find((hint) => hint.label === 'flex')
  assert.equal(line.slice(0, css.start - 1) + choice.label + line.slice(css.end - 1), 'display:flex')
  const js = completionTarget('javascript', 'console.loir(x)', 11, {
    word: 'loir',
    startColumn: 9,
    endColumn: 13,
  })
  assert.equal(js.after, '(')
  assert.equal(js.before, 'console.')
  assert.equal(js.end, 13)
})

test('tag, property and value completions respect the language and surrounding text', async () => {
  const complete = createCompletions([])
  const html = await complete('html', { before: '<', trigger: '<' })
  assert.equal(html.find((hint) => hint.label === 'div').snippet, 'div>$0</div>')
  assert.equal(html.find((hint) => hint.label === 'input').snippet, 'input>$0')
  assert.deepEqual(await complete('python', { before: 'x <', trigger: '<' }), [])
  assert.equal((await complete('css', {})).find((hint) => hint.label === 'display').snippet, 'display: $0;')
  assert((await complete('scss', { before: 'position: ' })).some((hint) => hint.label === 'sticky'))
  assert.deepEqual(
    (await complete('json', {})).map((hint) => hint.label),
    ['true', 'false', 'null'],
  )
})

test('an unavailable grammar still permits local suggestions with a bounded candidate count', async () => {
  const complete = createCompletions([
    {
      id: 'plain',
      loader: async () => {
        throw Error('Unavailable')
      },
    },
  ])
  const text = Array.from({ length: 1200 }, (_, i) => 'symbol' + i).join(' ')
  const result = await complete('plain', { text })
  assert.equal(result.length, 512)
  assert.equal(result[0].label, 'symbol0')
  assert.deepEqual(await complete('plain', {}), [])
})
