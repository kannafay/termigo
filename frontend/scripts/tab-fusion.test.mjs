import test from 'node:test'
import assert from 'node:assert/strict'
import { computeDropSlot } from '../src/composables/tabDrop.ts'
import { useTabs } from '../src/composables/useTabs.ts'
import { createPaneLayout, FILES_PANE_KEY } from '../src/terminal/layout.ts'
import { serializeTerminalBuffer } from '../src/terminal/buffer.ts'

test('computeDropSlot resolves exact insertion index and indicator x across tabs', () => {
  const items = [
    { left: 100, width: 160 }, // mid 180
    { left: 260, width: 160 }, // mid 340
    { left: 420, width: 160 }, // mid 500
  ]
  assert.deepEqual(computeDropSlot([], 100, 140), { index: 0, indicatorX: 0 })
  assert.deepEqual(computeDropSlot(items, 100, 120), { index: 0, indicatorX: 0 })
  assert.deepEqual(computeDropSlot(items, 100, 190), { index: 1, indicatorX: 160 })
  assert.deepEqual(computeDropSlot(items, 100, 350), { index: 2, indicatorX: 320 })
  assert.deepEqual(computeDropSlot(items, 100, 560), { index: 3, indicatorX: 480 })
})

test('insertTransferredTab restores editor, sftp, and split terminal tabs at exact index', () => {
  const state = useTabs()
  state.open(null) // index 0

  const editorRes = state.insertTransferredTab(
    {
      kind: 'editor',
      path: 'D:\\WWW',
      name: 'index.ts',
      draft: { text: 'console.log(1)', revision: 'r1' },
      languageOverride: 'typescript',
    },
    0,
  )
  assert.equal(editorRes.created, true)
  assert.equal(state.tabs.value[0].kind, 'editor')
  assert.equal(state.tabs.value[0].initialDraft?.text, 'console.log(1)')
  assert.equal(state.tabs.value[0].initialLanguage, 'typescript')

  // Duplicate local editor (case-insensitive) focuses existing tab without creating a duplicate.
  const dupRes = state.insertTransferredTab({
    kind: 'editor',
    path: 'd:\\www',
    name: 'INDEX.TS',
  })
  assert.equal(dupRes.created, false)
  assert.equal(dupRes.key, editorRes.key)
  assert.equal(state.focusEditorFile(null, 'D:\\WWW', 'index.ts'), true)

  // SFTP tab preserves local/remote paths and leased session ID.
  const sftpHost = { id: 'h1', name: 'prod', address: '10.0.0.1', port: 22, user: 'root' }
  const sftpRes = state.insertTransferredTab(
    {
      kind: 'sftp',
      host: sftpHost,
      localPath: 'D:\\Downloads',
      remotePath: '/var/log',
      sessionId: 'sftp-42',
    },
    1,
  )
  assert.equal(sftpRes.created, true)
  const sftpTab = state.tabs.value[1]
  assert.equal(sftpTab.kind, 'sftp')
  assert.equal(sftpTab.initialLocalPath, 'D:\\Downloads')
  assert.equal(sftpTab.initialPath, '/var/log')
  assert.equal(sftpTab.leasedSessionId, 'sftp-42')

  // Terminal tab preserves keyed split layout, drawer pane, focused pane, and adopted panes.
  const sourceLayout = createPaneLayout()
  sourceLayout.bounds = { x: 0, y: 0, width: 1000, height: 600 }
  sourceLayout.split('x', 0)
  sourceLayout.attachPane(FILES_PANE_KEY, 'right')
  const keyedSnapshot = sourceLayout.snapshotWithKeys()

  const termRes = state.insertTransferredTab(
    {
      kind: 'terminal',
      title: 'My Shell',
      customTitle: true,
      shell: 'pwsh',
      layout: keyedSnapshot,
      focusedPaneKey: sourceLayout.current,
      panes: [
        { paneKey: 0, sessionId: 'term-0', snapshot: 'hello', cwd: 'D:\\' },
        { paneKey: sourceLayout.current, sessionId: 'term-1', snapshot: 'world', cwd: 'C:\\' },
      ],
      drawer: { open: true, dock: 'right', follow: true, path: 'D:\\' },
    },
    2,
  )
  assert.equal(termRes.created, true)
  const termTab = state.tabs.value[2]
  assert.equal(termTab.kind, 'terminal')
  assert.equal(termTab.title, 'My Shell')
  assert.equal(termTab.customTitle, true)
  assert.equal(termTab.layout.hasPane(FILES_PANE_KEY), true)
  assert.equal(termTab.layout.terminalCount, 2)
  assert.equal(termTab.layout.current, sourceLayout.current)
  assert.equal(termTab.adoptedPanes?.[0]?.sessionId, 'term-0')
  assert.equal(termTab.adoptedDrawer?.dock, 'right')
})

test('serializeTerminalBuffer preserves ANSI SGR styles, soft wraps, wide chars, and alt screen', () => {
  function makeCell(ch, opts = {}) {
    return {
      getWidth: () => opts.width ?? 1,
      getChars: () => ch,
      isBold: () => !!opts.bold,
      isDim: () => false,
      isItalic: () => !!opts.italic,
      isUnderline: () => false,
      isInverse: () => false,
      isStrikethrough: () => false,
      getFgColorMode: () => (opts.fgRgb !== undefined ? 2 : opts.fg !== undefined ? 1 : 0),
      isFgDefault: () => opts.fg === undefined && opts.fgRgb === undefined,
      isFgPalette: () => opts.fg !== undefined,
      isFgRGB: () => opts.fgRgb !== undefined,
      getFgColor: () => opts.fgRgb ?? opts.fg ?? 0,
      getBgColorMode: () => 0,
      isBgDefault: () => true,
      isBgPalette: () => false,
      isBgRGB: () => false,
      getBgColor: () => 0,
    }
  }
  function makeLine(cells, isWrapped = false) {
    return {
      isWrapped,
      length: cells.length,
      getCell: (x) => cells[x],
      translateToString: () => cells.map((c) => c.getChars()).join('').trimEnd(),
    }
  }

  const lines = [
    makeLine([makeCell('H', { bold: true, fg: 2 }), makeCell('i', { bold: true, fg: 2 })], false),
    makeLine([makeCell('中', { width: 2 }), makeCell('', { width: 0 }), makeCell('A')], true),
    makeLine([makeCell('$'), makeCell(' ')], false),
  ]
  const res = serializeTerminalBuffer({
    buffer: {
      active: {
        type: 'normal',
        length: lines.length,
        baseY: 0,
        cursorX: 2,
        cursorY: 2,
        getLine: (y) => lines[y],
      },
    },
  })
  assert.equal(res.altScreen, false)
  assert.ok(res.snapshot.includes('\x1b[0;1;32mHi'))
  assert.ok(res.snapshot.includes('\x1b[0m中A\r\n$'))

  const altRes = serializeTerminalBuffer({
    buffer: {
      active: {
        type: 'alternate',
        length: 1,
        baseY: 0,
        cursorX: 4,
        cursorY: 1,
        getLine: () => makeLine([makeCell('V', { fgRgb: 0x112233 })], false),
      },
    },
  })
  assert.equal(altRes.altScreen, true)
  assert.ok(altRes.snapshot.startsWith('\x1b[?1049h\x1b[H'))
  assert.ok(altRes.snapshot.includes('38;2;17;34;51'))
  assert.ok(altRes.snapshot.endsWith('\x1b[2;5H'))
})
