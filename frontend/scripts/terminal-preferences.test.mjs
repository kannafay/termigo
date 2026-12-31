import assert from 'node:assert/strict'
import test from 'node:test'
import { colorKeys, terminalTheme } from '../src/terminal/palette.ts'
import {
  commitFontSize,
  defaultTerminalFont,
  inspectFontSize,
  maxSize,
  minSize,
  parseAppearance,
  parseFont,
  terminalFont,
  useTerminalPreferences,
} from '../src/terminal/preferences.ts'

test('default terminal font matches VS Code Windows stack', () => {
  assert.match(defaultTerminalFont, /^Consolas, 'Courier New'/)
  assert.equal(terminalFont.value.fontFamily, defaultTerminalFont)
})

test('legacy font size survives first use, corrupt or out-of-range settings use defaults', () => {
  assert.equal(parseAppearance(null, '17').size, 17)
  assert.equal(parseAppearance('{', '17').size, 17)
  for (const size of [0, -3, 99, 14.5, '15px']) {
    assert.equal(parseAppearance(JSON.stringify({ size }), null).size, 14)
  }
  assert.equal(parseAppearance('{"size":20}', '16').size, 20)
  assert.equal(parseFont('  等距更纱黑体 SC  '), '等距更纱黑体 SC')
  assert.equal(parseFont('Consolas", serif'), '')
  assert.equal(parseFont('a'.repeat(81)), '')
})

test('only known terminal color keys and hex values are restored', () => {
  const settings = parseAppearance(JSON.stringify({
    dark: { background: '#ABCDEF', cursor: 'red', unknown: '#102030', foreground: '#12345' },
    light: { brightRed: '#010203', selectionBackground: '#223344' },
  }), null)
  assert.deepEqual(settings.dark, { background: '#abcdef' })
  assert.deepEqual(settings.light, { brightRed: '#010203', selectionBackground: '#223344' })
  for (const mode of ['light', 'dark']) {
    const palette = terminalTheme(mode, '#010101', settings[mode])
    for (const name of colorKeys) assert.match(palette[name], /^#[0-9a-f]{6}([0-9a-f]{2})?$/)
  }
})

test('selection opacity and unedited ANSI colors are preserved without mutating defaults', () => {
  const colors = { selectionBackground: '#112233', brightRed: '#aabbcc' }
  const light = terminalTheme('light', '#ffeecc', colors)
  assert.equal(light.selectionBackground, '#11223352')
  assert.equal(light.selectionInactiveBackground, '#11223343')
  assert.equal(light.brightRed, '#aabbcc')
  assert.equal(terminalTheme('dark', '#181a22', colors).selectionBackground, '#11223373')
  assert.equal(terminalTheme('light', '#ffeecc').brightRed, '#cf223e')
  assert.equal(terminalTheme('dark', '#181a22').brightRed, '#ef2929')
})

test('terminal preferences share the active font and reset only the selected theme', (t) => {
  let saved
  globalThis.localStorage = { setItem: (_, value) => (saved = JSON.parse(value)) }
  t.after(() => delete globalThis.localStorage)
  const prefs = useTerminalPreferences()
  prefs.size.value = 17
  prefs.size.value = 25
  prefs.family.value = 'Cascadia Code'
  prefs.setColor('cursor', '#abcdef')
  assert.equal(useTerminalPreferences().size.value, 17)
  assert.deepEqual(saved.dark, { cursor: '#abcdef' })
  assert.deepEqual(saved.light, {})
  prefs.resetColors()
  assert.deepEqual(saved, { family: 'Cascadia Code', size: 17, dark: {}, light: {} })
  delete globalThis.localStorage
  prefs.size.value = 14
  assert.equal(prefs.size.value, 14)
  assert.match(prefs.error.value, /本次生效/)
})

test('font size input inspection and commit clamp range and reject invalid formats', () => {
  assert.deepEqual(inspectFontSize(''), { state: 'empty' })
  assert.deepEqual(inspectFontSize('   '), { state: 'empty' })
  assert.deepEqual(inspectFontSize('1'), { state: 'range', value: 1, partial: true })
  assert.deepEqual(inspectFontSize('2'), { state: 'range', value: 2, partial: true })
  assert.deepEqual(inspectFontSize('8'), { state: 'range', value: 8, partial: false })
  assert.deepEqual(inspectFontSize('10'), { state: 'range', value: 10, partial: false })
  assert.deepEqual(inspectFontSize('11'), { state: 'valid', value: 11 })
  assert.deepEqual(inspectFontSize(' 18 '), { state: 'valid', value: 18 })
  assert.deepEqual(inspectFontSize('24'), { state: 'valid', value: 24 })
  assert.deepEqual(inspectFontSize('25'), { state: 'range', value: 25, partial: false })
  for (const bad of ['abc', '14.5', '-12', '1e2', '15px', '+16']) {
    assert.deepEqual(inspectFontSize(bad), { state: 'invalid' }, bad)
    assert.equal(commitFontSize(bad, 15), 15, bad)
  }
  assert.equal(commitFontSize('', 15), 15)
  assert.equal(commitFontSize('5', 15), minSize)
  assert.equal(commitFontSize('99', 15), maxSize)
  assert.equal(commitFontSize('016', 15), 16)
})
