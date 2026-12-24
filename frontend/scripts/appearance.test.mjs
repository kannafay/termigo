import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import { activeTheme, refreshTheme, startAppearance, themeColor, themeMode } from '../src/appearance.ts'
import { terminalTheme, searchColors } from '../src/terminal/palette.ts'

const startup = readFileSync(new URL('../public/appearance.js', import.meta.url), 'utf8')

function environment(t, initial, light = true) {
  const media = Object.assign(new EventTarget(), { matches: light })
  const values = new Map([['theme', initial]])
  const writes = []
  const localStorage = {
    getItem: (key) => values.get(key) ?? null,
    setItem(key, value) {
      writes.push(value)
      values.set(key, value)
    },
  }
  const matchMedia = (query) => {
    assert.equal(query, '(prefers-color-scheme: light)')
    return media
  }
  const win = Object.assign(new EventTarget(), { localStorage, matchMedia })
  const root = {
    dataset: {},
    classList: {
      toggle(name, on) {
        root[name] = on
      },
    },
  }
  const doc = { documentElement: root }
  globalThis.window = win
  globalThis.document = doc
  const init = (search = '') =>
    runInNewContext(startup, {
      document: doc,
      location: { search },
      URLSearchParams,
      localStorage,
      matchMedia,
    })
  const sync = (key = 'theme') => win.dispatchEvent(Object.assign(new Event('storage'), { key }))
  function change(matches) {
    media.matches = matches
    media.dispatchEvent(new Event('change'))
  }
  const stopListeners = []
  function start() {
    const stop = startAppearance()
    stopListeners.push(stop)
    return stop
  }
  t.after(() => {
    for (const stop of stopListeners) stop()
    delete globalThis.window
    delete globalThis.document
  })
  return { init, start, win, localStorage, values, root, writes, sync, change }
}

for (const [value, light, expected] of [
  [null, true, 'dark'],
  ['unknown', true, 'dark'],
  ['dark', true, 'dark'],
  ['light', false, 'light'],
  ['system', true, 'light'],
  ['system', false, 'dark'],
]) {
  test(`initial preference ${value} agrees with the first frame (system light: ${light})`, (t) => {
    const { init, start, root, writes } = environment(t, value, light)
    init('?tray')
    assert.equal(root.tray, true)
    assert.equal(root.dataset.theme ?? 'dark', expected)
    start()
    assert.equal(root.dataset.theme, expected)
    assert.equal(activeTheme.value, expected)
    assert.deepEqual(writes, [])
  })
}

test('system changes only affect automatic mode, and never overwrite the chosen mode', (t) => {
  const { start, change, root, values, writes } = environment(t, 'light', true)
  const stop = start()
  change(false)
  assert.equal(root.dataset.theme, 'light')
  themeMode.value = 'system'
  assert.equal(root.dataset.theme, 'dark')
  change(true)
  assert.equal(root.dataset.theme, 'light')
  assert.equal(values.get('theme'), 'system')
  assert.deepEqual(writes, ['system'])
  stop()
  change(false)
  assert.equal(root.dataset.theme, 'light')
})

test('tray follows profile changes, suspended windows can refresh without echoing writes', (t) => {
  const { start, values, writes, sync, root } = environment(t, 'dark')
  start()
  values.set('theme', 'light')
  sync('other')
  assert.equal(root.dataset.theme, 'dark')
  sync()
  assert.equal(root.dataset.theme, 'light')
  values.clear()
  sync(null)
  assert.equal(root.dataset.theme, 'dark')
  values.set('theme', 'system')
  refreshTheme()
  assert.equal(root.dataset.theme, 'light')
  assert.deepEqual(writes, [])
})

test('a blocked profile does not prevent switching in the current window', (t) => {
  const { start, root, localStorage } = environment(t, 'dark')
  start()
  localStorage.getItem = localStorage.setItem = () => {
    throw Error('unavailable')
  }
  themeMode.value = 'light'
  refreshTheme()
  assert.equal(root.dataset.theme, 'light')
})

test('switching themes suppresses stale CSS transitions until the new theme frame paints', (t) => {
  const { start, root } = environment(t, 'dark')
  const frames = new Map()
  let nextId = 1
  const prevRaf = globalThis.requestAnimationFrame
  const prevCancel = globalThis.cancelAnimationFrame
  globalThis.requestAnimationFrame = (cb) => {
    const id = nextId++
    frames.set(id, cb)
    return id
  }
  globalThis.cancelAnimationFrame = (id) => {
    frames.delete(id)
  }
  t.after(() => {
    if (prevRaf === undefined) delete globalThis.requestAnimationFrame
    else globalThis.requestAnimationFrame = prevRaf
    if (prevCancel === undefined) delete globalThis.cancelAnimationFrame
    else globalThis.cancelAnimationFrame = prevCancel
  })

  const stop = start()
  assert.equal(root['theme-switching'], undefined)

  themeMode.value = 'light'
  assert.equal(root.dataset.theme, 'light')
  assert.equal(root['theme-switching'], true)
  assert.equal(frames.size, 1)

  const [[firstId, firstCb]] = [...frames.entries()]
  frames.delete(firstId)
  firstCb()
  assert.equal(root['theme-switching'], true)
  assert.equal(frames.size, 1)

  const [[secondId, secondCb]] = [...frames.entries()]
  frames.delete(secondId)
  secondCb()
  assert.equal(root['theme-switching'], false)
  assert.equal(frames.size, 0)

  // Stopping mid-switch cancels pending frames and clears the flag.
  themeMode.value = 'dark'
  assert.equal(root['theme-switching'], true)
  assert.equal(frames.size, 1)
  stop()
  assert.equal(root['theme-switching'], false)
  assert.equal(frames.size, 0)
})

test('expand short CSS colors before passing them to Monaco or xterm', () => {
  for (const [short, full] of [
    [' #fff ', '#ffffff'],
    ['#AbC9', '#AAbbCC99'],
    ['#6841c5', '#6841c5'],
    ['#ffffff0d', '#ffffff0d'],
  ]) {
    assert.equal(themeColor({ getPropertyValue: () => short }, 'input'), full)
  }
})

test('light ANSI and search colors remain distinct from the light canvas and dark theme', () => {
  const background = '#fcfcff'
  const light = terminalTheme('light', background)
  const dark = terminalTheme('dark', '#181a22')
  assert.equal(light.background, background)
  assert.notEqual(light.foreground, dark.foreground)
  assert.notEqual(searchColors.light.matchBackground, searchColors.dark.matchBackground)
  for (const color of ['Black', 'Red', 'Green', 'Yellow', 'Blue', 'Magenta', 'Cyan', 'White']) {
    for (const key of [color.toLowerCase(), 'bright' + color]) {
      assert.match(light[key], /^#[a-f0-9]{6}$/i)
      assert.notEqual(light[key], background)
    }
  }
})
