import assert from 'node:assert/strict'
import test from 'node:test'
import {
  ariaShortcuts, binding, commandIds, commands, eventChord, matchShortcut,
  parseBindings, resetBindings, setBinding, shortcutHint, shortcutLabel,
} from '../src/shortcuts.ts'

function storage(t) {
  let saved
  globalThis.localStorage = { setItem: (name, data) => {
    assert.equal(name, 'shortcuts')
    saved = JSON.parse(data)
  } }
  t.after(() => {
    resetBindings()
    delete globalThis.localStorage
  })
  return () => saved
}

test('defaults work in the matching area and expose readable and accessible labels', () => {
  for (const id of commandIds) assert.equal(binding(id), commands[id].key)
  const event = { code: 'KeyF', ctrlKey: true, shiftKey: true }
  assert.equal(matchShortcut(event, 'findProject', 'replaceProject'), 'findProject')
  assert.equal(matchShortcut(event, 'findOutput', 'snippets'), 'findOutput')
  assert.equal(matchShortcut({ code: 'F5' }, 'debug'), 'debug')
  assert.equal(matchShortcut({ code: 'F5' }, 'refresh'), 'refresh')
  assert.equal(shortcutLabel('tabLeft'), 'Ctrl+Shift+←')
  assert.equal(ariaShortcuts('tabLeft', 'snippets'), 'Control+Shift+ArrowLeft Control+Shift+P')
  assert.equal(shortcutHint('snippets'), '命令片段 (Ctrl+Shift+P)')
})

test('physical modifiers use a stable order and ignore composition or consumed events', () => {
  assert.equal(eventChord({ code: 'Digit2', shiftKey: true, ctrlKey: true, altKey: true }), 'Ctrl+Alt+Shift+2')
  assert.equal(eventChord({ code: 'NumpadEnter', altKey: true }), 'Alt+Enter')
  assert.equal(eventChord({ code: 'Comma', ctrlKey: true }), 'Ctrl+,')
  for (const skip of [{ isComposing: true }, { metaKey: true }, { getModifierState: () => true }, { defaultPrevented: true }]) {
    assert.equal(matchShortcut({ code: 'KeyN', ctrlKey: true, ...skip }, 'newHost'), undefined)
  }
})

test('binding changes are live, scoped and persisted as overrides only', (t) => {
  const saved = storage(t)
  assert.match(setBinding('quick', 'Ctrl+T'), /打开本地终端/)
  assert.equal(saved(), undefined)
  assert.equal(setBinding('findOutput', 'Alt+R'), '')
  assert.equal(setBinding('findProject', 'Alt+R'), '')
  assert.match(setBinding('address', 'Alt+R'), /搜索项目/)
  assert.equal(setBinding('local', ''), '')
  assert.equal(ariaShortcuts('local'), undefined)
  assert.equal(matchShortcut({ code: 'KeyT', ctrlKey: true }, 'local'), undefined)
  assert.deepEqual(saved(), { local: '', findOutput: 'Alt+R', findProject: 'Alt+R' })
  assert.equal(setBinding('findOutput', commands.findOutput.key), '')
  assert.deepEqual(saved(), { local: '', findProject: 'Alt+R' })
  assert.equal(resetBindings(), '')
  assert.deepEqual(saved(), {})
  assert.equal(shortcutHint('local'), '打开本地终端 (Ctrl+T)')
})

test('restoring a clipboard binding cannot silently take a secondary key from another action', (t) => {
  storage(t)
  assert.match(setBinding('snippets', 'Ctrl+Shift+C'), /复制/)
  assert.equal(setBinding('copy', ''), '')
  assert.equal(setBinding('snippets', 'Ctrl+Shift+C'), '')
  assert.match(setBinding('copy', 'Ctrl+C'), /命令片段/)
  assert.equal(binding('copy'), '')
  assert.equal(matchShortcut({ code: 'Insert', ctrlKey: true }, 'copy'), undefined)
  assert.equal(matchShortcut({ code: 'Insert', shiftKey: true }, 'paste'), 'paste')
})

test('invalid input, system keys and editing shortcuts are protected', () => {
  for (const key of ['K', 'Shift+K', 'Ctrl+Ctrl+K', 'Alt+F4', 'Shift+F10', 'Ctrl+C', 'Ctrl+V', 'Ctrl+Z', 'Ctrl+Space']) {
    assert.ok(setBinding('save', key))
  }
  assert.deepEqual(parseBindings('{"selectFiles":"Ctrl+X","save":"Ctrl+H","debug":"Ctrl+I"}'), {})
  assert.equal(binding('save'), 'Ctrl+S')
})

test('loading keeps swaps and explicit removals, discarding corrupt and colliding entries', () => {
  const swaps = { quick: 'Ctrl+T', local: 'Ctrl+K', paste: '', snippets: 'Ctrl+Shift+V' }
  assert.deepEqual(parseBindings(JSON.stringify(swaps)), swaps)
  for (const raw of [null, '{', 'null', '{"unknown":"Alt+U","quick":4}', '{"quick":"Ctrl+T","local":"Ctrl+N"}']) {
    assert.deepEqual(parseBindings(raw), {})
  }
})

test('storage failures do not change working bindings', () => {
  assert.match(setBinding('settings', 'Ctrl+.'), /无法保存/)
  assert.equal(binding('settings'), 'Ctrl+,')
})
