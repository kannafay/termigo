import { t, type Message } from './i18n.ts'
import { shallowRef } from 'vue'

type Scope = '工作台' | '终端' | '文件管理'

function action(scope: Scope, label: Message, key = '') {
  return { scope, get label() { return t(label) }, key }
}

export const commands = {
  palette: action('工作台', '命令面板', 'Ctrl+Shift+K'),
  quick: action('工作台', '快速连接', 'Ctrl+K'),
  newHost: action('工作台', '新建主机', 'Ctrl+N'),
  local: action('工作台', '打开本地终端', 'Ctrl+T'),
  findHost: action('工作台', '搜索主机', 'Ctrl+F'),
  sidebar: action('工作台', '切换主机栏', 'Ctrl+B'),
  settings: action('工作台', '打开设置', 'Ctrl+,'),
  tabLeft: action('工作台', '左移焦点页签', 'Ctrl+Shift+ArrowLeft'),
  tabRight: action('工作台', '右移焦点页签', 'Ctrl+Shift+ArrowRight'),
  copy: action('终端', '复制', 'Ctrl+C'),
  paste: action('终端', '粘贴', 'Ctrl+V'),
  selectOutput: action('终端', '全选终端文本', 'Ctrl+Shift+A'),
  findOutput: action('终端', '搜索终端', 'Ctrl+Shift+F'),
  snippets: action('终端', '命令片段', 'Ctrl+Shift+P'),
  broadcast: action('终端', '广播输入', 'Ctrl+Shift+B'),
  splitRight: action('终端', '向右分屏'),
  splitDown: action('终端', '向下分屏'),
  back: action('文件管理', '后退', 'Alt+ArrowLeft'),
  forward: action('文件管理', '前进', 'Alt+ArrowRight'),
  up: action('文件管理', '上一级', 'Alt+ArrowUp'),
  address: action('文件管理', '编辑路径', 'Ctrl+L'),
  refresh: action('文件管理', '刷新目录', 'F5'),
  selectFiles: action('文件管理', '全选文件', 'Ctrl+A'),
  newFolder: action('文件管理', '新建文件夹', 'Ctrl+Shift+N'),
  rename: action('文件管理', '重命名', 'F2'),
  permissions: action('文件管理', '文件权限', 'Alt+Enter'),
  deleteFiles: action('文件管理', '删除文件', 'Delete'),
  save: action('文件管理', '保存文件', 'Ctrl+S'),
}

export type ShortcutId = keyof typeof commands
type Bindings = Partial<Record<ShortcutId, string>>
export const commandIds = Object.keys(commands) as ShortcutId[]
const storageKey = 'shortcuts'
const codeNames: Record<string, string> = {
  Comma: ',', Period: '.', Slash: '/', Semicolon: ';', Quote: "'", Backslash: '\\',
  BracketLeft: '[', BracketRight: ']', Minus: '-', Equal: '=', Backquote: '\x60',
  NumpadEnter: 'Enter',
}
const namedKeys = /^(?:[A-Z0-9]|F(?:[1-9]|1[0-2])|Arrow(?:Left|Right|Up|Down)|Home|End|PageUp|PageDown|Enter|Insert|Delete|Space)$/

export function eventChord(e: KeyboardEvent) {
  if (e.metaKey || e.isComposing || e.getModifierState?.('AltGraph')) return ''
  const key = codeNames[e.code] ?? e.code.replace(/^(?:Key|Digit)/, '')
  if (!namedKeys.test(key) && !Object.hasOwn(codeNames, e.code)) return ''
  return (e.ctrlKey ? 'Ctrl+' : '') + (e.altKey ? 'Alt+' : '') + (e.shiftKey ? 'Shift+' : '') + key
}

// Preserve the shell's interrupt and standard editing shortcuts. Function keys
// and the file list's Delete command do not require a modifier.
function invalid(id: ShortcutId, chord: string) {
  if (!chord) return ''
  const key = chord.replace(/^(Ctrl\+)?(Alt\+)?(Shift\+)?/, '')
  if (!namedKeys.test(key) && !Object.values(codeNames).includes(key)) return t('不支持这个按键')
  if (['Alt+F4', 'Alt+Space', 'Ctrl+Alt+Delete', 'Shift+F10'].includes(chord)) return t('这个组合由系统使用')
  if (chord === 'Delete' && id === 'deleteFiles') return ''
  if (!/^(Ctrl\+|Alt\+|(?:Shift\+)?F\d+$)/.test(chord)) return t('请搭配 Ctrl 或 Alt，或使用功能键')
  if (chord === 'Ctrl+C' && id !== 'copy') return t('Ctrl+C 保留用于复制或中断')
  if (chord === 'Ctrl+V' && id !== 'paste') return t('Ctrl+V 保留用于粘贴')
  const scope = commands[id].scope
  if (scope !== '终端' && /^Ctrl\+[AXZY]$/.test(chord) && !(id === 'selectFiles' && chord === 'Ctrl+A'))
    return t('这个组合用于文本编辑')
  if (id === 'save' && /^Ctrl\+(?:[FHIM]|Space)$/.test(chord)) return t('这个组合用于代码编辑')
  return ''
}

// The terminal owns its keystrokes.
function overlap(a: Scope, b: Scope) {
  if (a === b) return true
  if (a === '终端' || b === '终端') return false
  return true
}

function bound(keys: Bindings, id: ShortcutId, chord: string) {
  const key = keys[id] ?? commands[id].key
  if (!chord || !key) return false
  if (key === chord) return true
  if (id === 'copy') return chord === 'Ctrl+Insert' || (key === 'Ctrl+C' && chord === 'Ctrl+Shift+C')
  if (id === 'paste') return chord === 'Shift+Insert' || (key === 'Ctrl+V' && chord === 'Ctrl+Shift+V')
  return false
}

function conflict(keys: Bindings, id: ShortcutId) {
  // Restoring a clipboard default can bring back a secondary key too.
  return commandIds.find((other) => {
    if (other === id || !overlap(commands[id].scope, commands[other].scope)) return false
    return bound(keys, other, keys[id] ?? commands[id].key) || bound(keys, id, keys[other] ?? commands[other].key)
  })
}

export function parseBindings(raw: string | null): Bindings {
  let saved
  try {
    saved = JSON.parse(raw ?? '{}')
  } catch {
    return {}
  }
  const keys: Bindings = {}
  for (const id of commandIds) {
    const chord = saved?.[id]
    if (typeof chord === 'string' && chord !== commands[id].key && !invalid(id, chord)) keys[id] = chord
  }
  // Apply overrides together so swaps survive reload. Restoring a default
  // after an invalid entry can introduce another conflict.
  let changed
  do {
    changed = false
    for (const id of commandIds) {
      if (keys[id] && conflict(keys, id)) {
        delete keys[id]
        changed = true
      }
    }
  } while (changed)
  return keys
}

function load() {
  try {
    return parseBindings(localStorage.getItem(storageKey))
  } catch {
    return {}
  }
}
const overrides = shallowRef<Bindings>(load())

export function refreshBindings() {
  overrides.value = load()
}

export function startBindingsSync() {
  if (typeof window === 'undefined') return () => {}
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === storageKey) refreshBindings()
  }
  window.addEventListener('storage', onStorage)
  return () => window.removeEventListener('storage', onStorage)
}

export function binding(id: ShortcutId) {
  return overrides.value[id] ?? commands[id].key
}

export function formatChord(chord: string, separator = '+') {
  return chord
    .replace('ArrowLeft', '←')
    .replace('ArrowRight', '→')
    .replace('ArrowUp', '↑')
    .replace('ArrowDown', '↓')
    .replaceAll('+', separator)
}

export function shortcutLabel(id: ShortcutId, separator = '+') {
  return formatChord(binding(id), separator)
}

export function shortcutHint(id: ShortcutId, label = commands[id].label) {
  const key = shortcutLabel(id)
  return key ? label + ' (' + key + ')' : label
}

export function ariaShortcuts(...ids: ShortcutId[]) {
  return ids.map((id) => binding(id).replace('Ctrl+', 'Control+')).filter(Boolean).join(' ') || undefined
}

export function matchShortcut<T extends ShortcutId>(event: KeyboardEvent, ...ids: T[]) {
  if (event.defaultPrevented) return
  const chord = eventChord(event)
  return chord ? ids.find((id) => bound(overrides.value, id, chord)) : undefined
}

function save(keys: Bindings) {
  try {
    localStorage.setItem(storageKey, JSON.stringify(keys))
    overrides.value = keys
    return ''
  } catch {
    return t('无法保存快捷键，请检查本地存储空间')
  }
}

export function setBinding(id: ShortcutId, chord: string) {
  const issue = invalid(id, chord)
  if (issue) return issue
  const next = { ...overrides.value }
  if (chord === commands[id].key) delete next[id]
  else next[id] = chord
  const other = conflict(next, id)
  if (other) return t('已用于「{0}」', commands[other].label)
  return save(next)
}

export function resetBindings() {
  return save({})
}
