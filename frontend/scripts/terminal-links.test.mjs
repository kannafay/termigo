import test from 'node:test'
import assert from 'node:assert/strict'
import { createTerminalLinkProvider, findTerminalLinks, validTerminalUrl } from '../src/terminal/links.ts'

test('findTerminalLinks trims trailing punctuation while preserving balanced parentheses', () => {
  const line = 'See (https://en.wikipedia.org/wiki/SSH_(protocol)), http://127.0.0.1:8080/health.'
  const found = findTerminalLinks(line)
  assert.deepEqual(
    found.map((item) => item.url),
    [
      'https://en.wikipedia.org/wiki/SSH_(protocol)',
      'http://127.0.0.1:8080/health',
    ],
  )
})

test('validTerminalUrl rejects non-http protocols and malformed URLs', () => {
  assert.equal(validTerminalUrl('https://example.com/a?b=1#c'), 'https://example.com/a?b=1#c')
  assert.equal(validTerminalUrl('http://localhost:3000'), 'http://localhost:3000/')
  assert.equal(validTerminalUrl('javascript:alert(1)'), null)
  assert.equal(validTerminalUrl('file:///C:/Windows/win.ini'), null)
  assert.equal(validTerminalUrl('https://'), null)
})

function mockLine(text, wrapped = false) {
  const chars = [...text]
  const cells = []
  for (const ch of chars) {
    const wide = /[\u4e00-\u9fff]/.test(ch)
    cells.push({ getChars: () => ch, getWidth: () => (wide ? 2 : 1) })
    if (wide) cells.push({ getChars: () => '', getWidth: () => 0 })
  }
  return {
    isWrapped: wrapped,
    length: cells.length,
    getCell: (col) => cells[col],
    translateToString: (trimRight) => (trimRight ? text.replace(/\s+$/, '') : text),
  }
}

test('createTerminalLinkProvider resolves wrapped URLs and wide characters with Ctrl+Click gating', () => {
  const lines = [
    mockLine('访问 https://example.com/very-long-'),
    mockLine('path/to/resource?ok=1 完成', true),
  ]
  const terminal = {
    buffer: {
      active: {
        length: lines.length,
        getLine: (index) => lines[index],
      },
    },
  }
  const opened = []
  const hovered = []
  const provider = createTerminalLinkProvider(terminal, {
    onOpen: (url) => opened.push(url),
    onHover: (url) => hovered.push(url),
  })

  let result
  provider.provideLinks(2, (links) => {
    result = links
  })
  assert.equal(result?.length, 1)
  const link = result[0]
  assert.equal(link.text, 'https://example.com/very-long-path/to/resource?ok=1')
  assert.deepEqual(link.range, {
    start: { x: 6, y: 1 },
    end: { x: 21, y: 2 },
  })

  link.hover({}, link.text)
  assert.deepEqual(hovered, ['https://example.com/very-long-path/to/resource?ok=1'])

  link.activate({ ctrlKey: false, metaKey: false }, link.text)
  assert.equal(opened.length, 0)

  link.activate({ ctrlKey: true, metaKey: false }, link.text)
  assert.deepEqual(opened, ['https://example.com/very-long-path/to/resource?ok=1'])
})
