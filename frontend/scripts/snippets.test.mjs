import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  commandPreview,
  filterSnippets,
  hasForbiddenControl,
  maxSnippetLength,
  normalizeCommand,
  prepareSnippetInput,
  snippetGroups,
  ungroupedFilter,
  validCommand,
  validGroup,
  validSnippet,
} from '../src/terminal/snippets.ts'

test('snippets allow single-line and multi-line scripts while blocking control characters', () => {
  assert.ok(validSnippet({ name: '查看状态', command: 'git status --short' }))
  assert.ok(validSnippet({ name: '部署脚本', group: '运维', command: 'cd /srv/app\r\ngit pull\n\tsystemctl restart app', autoRun: true }))
  assert.equal(normalizeCommand('a\r\nb\rc'), 'a\nb\nc')
  assert.equal(prepareSnippetInput('echo 1\necho 2\r\n\n', true), 'echo 1\necho 2')
  assert.equal(prepareSnippetInput('echo 1\n', false), 'echo 1\n')
  assert.equal(validSnippet({ name: ' ', command: 'ls' }), false)
  assert.equal(validSnippet({ name: 'ok', command: 'ls', autoRun: 'yes' }), false)
  assert.equal(validGroup('生产环境'), true)
  assert.equal(validGroup(' 首尾空格 '), false)
  assert.equal(validGroup('a'.repeat(41)), false)
  assert.equal(validCommand('a'.repeat(maxSnippetLength + 1)), false)
  for (const text of [null, 0, '', '  ', 'x\x03', 'a\u2028b', 'a\x1b[A', 'a\x00b']) {
    assert.equal(validCommand(text), false)
  }
  assert.equal(hasForbiddenControl('   \t\r\n  '), false)
  assert.equal(hasForbiddenControl('echo ok\x03'), true)
  assert.equal(hasForbiddenControl('echo \x1b[31m'), true)
})

test('groups, multi-term filtering and multiline previews work together', () => {
  const items = [
    { name: '重启 Nginx', group: '运维', command: 'sudo nginx -t\nsudo systemctl reload nginx', autoRun: true },
    { name: '磁盘占用', group: '监控', command: 'df -h' },
    { name: '快速查看', command: 'ls -la' },
  ]
  assert.deepEqual(snippetGroups(items), ['监控', '运维'])
  assert.deepEqual(filterSnippets(items, 'nginx reload').map((i) => i.name), ['重启 Nginx'])
  assert.deepEqual(filterSnippets(items, '', '监控').map((i) => i.name), ['磁盘占用'])
  assert.deepEqual(filterSnippets(items, '', ungroupedFilter).map((i) => i.name), ['快速查看'])
  assert.deepEqual(commandPreview('\n  echo hi\necho bye\n'), { firstLine: 'echo hi', extraLines: 3 })
})
