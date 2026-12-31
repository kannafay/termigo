import assert from 'node:assert/strict'
import test from 'node:test'
import { extractTerminalText } from '../src/terminal/buffer.ts'
import {
  cellSpanForRange,
  compileActiveRules,
  defaultHighlightRules,
  findLineHighlights,
  highlightColors,
  highlightPalette,
  isUnsafeHighlightRegex,
  parseHighlights,
  validHighlightRule,
} from '../src/terminal/highlights.ts'

test('extractTerminalText joins soft-wrapped rows and trims trailing empty padding', () => {
  const rows = [
    { text: 'first line', wrapped: false },
    { text: 'part-one-', wrapped: false },
    { text: 'part-two', wrapped: true },
    { text: '', wrapped: false },
    { text: 'last', wrapped: false },
    { text: '   ', wrapped: false },
    { text: '', wrapped: false },
  ]
  const text = extractTerminalText({
    buffer: {
      active: {
        length: rows.length,
        getLine: (y) => ({
          isWrapped: rows[y].wrapped,
          translateToString: () => rows[y].text,
        }),
      },
    },
  })
  assert.equal(text, 'first line\npart-one-part-two\n\nlast\n')
})

test('highlight rules validate regexes, ignore corrupt storage, and expose 6-digit hex palettes', () => {
  assert.equal(validHighlightRule({ id: 'a', pattern: 'ERROR', color: 'red', enabled: true }), true)
  assert.equal(validHighlightRule({ id: 'b', pattern: '[unclosed', color: 'red', regex: true, enabled: true }), false)
  assert.equal(validHighlightRule({ id: 'c', pattern: 'ok', color: 'orange', enabled: true }), false)

  const parsed = parseHighlights(
    JSON.stringify({
      enabled: true,
      rules: [
        { id: 'r1', pattern: 'WARN', color: 'yellow', enabled: true },
        { id: 'r1', pattern: 'DUP', color: 'red', enabled: true },
        { id: 'bad', pattern: '(unclosed', color: 'red', regex: true, enabled: true },
      ],
    }),
  )
  assert.equal(parsed.enabled, true)
  assert.deepEqual(parsed.rules, [{ id: 'r1', pattern: 'WARN', color: 'yellow', enabled: true }])
  assert.equal(parseHighlights('{').rules.length, defaultHighlightRules().length)

  for (const theme of ['dark', 'light']) {
    for (const color of highlightColors) {
      const pair = highlightPalette(theme, color)
      assert.match(pair.backgroundColor, /^#[0-9a-f]{6}$/i)
      assert.match(pair.foregroundColor, /^#[0-9a-f]{6}$/i)
    }
  }
})

test('line matching resolves overlapping rules by priority, guards empty regexes, and maps wide CJK cells', () => {
  const compiled = compileActiveRules([
    { id: 'err', pattern: 'ERROR', color: 'red', enabled: true },
    { id: 'all', pattern: 'ERROR_CODE', color: 'yellow', enabled: true },
    { id: 'zero', pattern: 'a*', color: 'green', regex: true, enabled: true },
    { id: 'ip', pattern: '\\b(?:\\d{1,3}\\.){3}\\d{1,3}\\b', color: 'cyan', regex: true, enabled: true },
  ])
  const line = '日志 ERROR_CODE from 10.0.0.1'
  const matches = findLineHighlights(line, compiled)
  assert.deepEqual(matches, [
    { start: 3, end: 8, color: 'red' },
    { start: 19, end: 27, color: 'cyan' },
  ])

  // Build cells with wide CJK glyphs ('日', '志' take 2 columns each).
  const cells = [
    { chars: '日', width: 2 },
    { chars: '', width: 0 },
    { chars: '志', width: 2 },
    { chars: '', width: 0 },
    { chars: ' ', width: 1 },
    ...'ERROR'.split('').map((c) => ({ chars: c, width: 1 })),
  ]
  const bufferLine = {
    length: cells.length,
    getCell: (col) => ({ getChars: () => cells[col].chars, getWidth: () => cells[col].width }),
  }
  assert.deepEqual(cellSpanForRange(bufferLine, 3, 8), { x: 5, width: 5 })
})

test('highlight regex guard rejects catastrophic backtracking while allowing bounded patterns and surrogate pairs', () => {
  for (const unsafe of ['(a+)+', '(a*)*', '([a-z]+)+', '(a{1,3})+', '(a|aa)+', '(\\w+)\\1+']) {
    assert.equal(isUnsafeHighlightRegex(unsafe), true, unsafe)
    assert.equal(validHighlightRule({ id: 'u', pattern: unsafe, color: 'red', regex: true, enabled: true }), false)
  }
  for (const safe of ['\\b(?:\\d{1,3}\\.){3}\\d{1,3}\\b', '\\b(?:ERROR|WARN)\\b', '(?:foo|bar)+']) {
    assert.equal(isUnsafeHighlightRegex(safe), false, safe)
    assert.equal(validHighlightRule({ id: 's', pattern: safe, color: 'cyan', regex: true, enabled: true }), true)
  }

  const compiled = compileActiveRules([
    { id: 'z', pattern: '(?=.)', color: 'green', regex: true, enabled: true },
    { id: 'e', pattern: 'ERROR', color: 'red', enabled: true },
  ])
  const matches = findLineHighlights('🚀ERROR', compiled)
  assert.deepEqual(matches, [{ start: 2, end: 7, color: 'red' }])
})
