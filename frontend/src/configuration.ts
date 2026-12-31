import { languages, parseLanguage } from './i18n.ts'
import { fail } from './errors.ts'
import type { Host } from './desktop.ts'
import { accentOptions, parseAccent, themeOptions } from './appearance.ts'
import { parseBindings } from './shortcuts.ts'
import { parseAppearance } from './terminal/preferences.ts'
import { parseHighlights } from './terminal/highlights.ts'
import { parseLocalShell } from './terminal/shells.ts'
import { validSnippet, type Snippet } from './terminal/snippets.ts'
import { parsePresets } from './workspace/presets.ts'
import { parseGroupOrder } from './hosts/order.ts'
import { parseFileOpenMode } from './editor/preferences.ts'
import { minWidth, maxWidth, defaultWidth } from './composables/useSidebar.ts'

export const maxBackupSize = 8 * 1024 * 1024
const format = 'termigo'
const version = 1

function preferences(storage: Storage) {
  const theme = storage.getItem('theme')
  const width = Number(storage.getItem('sidebarWidth'))
  return {
    language: parseLanguage(storage.getItem('language')),
    theme: themeOptions.find((item) => item.value === theme)?.value ?? 'dark',
    accent: parseAccent(storage.getItem('accent')),
    sidebar: storage.getItem('sidebar') === 'hidden' ? 'hidden' : 'visible',
    sidebarWidth: width >= minWidth && width <= maxWidth ? width : defaultWidth,
    autoReconnect: storage.getItem('autoReconnect') === 'true',
    rememberConnections: storage.getItem('rememberConnections') !== 'false',
    fileOpenMode: parseFileOpenMode(storage.getItem('fileOpenMode')),
    localShell: parseLocalShell(storage.getItem('localShell')),
    terminalAppearance: parseAppearance(storage.getItem('terminalAppearance'), storage.getItem('fontSize')),
    terminalHighlights: parseHighlights(storage.getItem('terminalHighlights')),
    sessionPresets: parsePresets(storage.getItem('sessionPresets')),
    hostGroupOrder: parseGroupOrder(storage.getItem('hostGroupOrder')),
    shortcuts: parseBindings(storage.getItem('shortcuts')),
  }
}

type Preferences = ReturnType<typeof preferences>
export type Backup = {
  groups: string[]
  hosts: Host[]
  preferences: Preferences
}

export type ClientBundle = {
  groups: string[]
  preferences: Preferences
  snippets: Snippet[]
}

export function isEncryptedConfig(text: string): boolean {
  try {
    const data = JSON.parse(text.replace(/^\uFEFF/, ''))
    return data?.format === 'termigo-encrypted'
  } catch {
    return false
  }
}

export function isPlainBundleConfig(text: string): boolean {
  try {
    const data = JSON.parse(text.replace(/^\uFEFF/, ''))
    return data?.format === format && data?.version === 2
  } catch {
    return false
  }
}

function readStoredSnippets(storage: Storage): Snippet[] {
  try {
    const raw = JSON.parse(storage.getItem('terminalSnippets') ?? '[]')
    return Array.isArray(raw) ? raw.filter(validSnippet) : []
  } catch {
    return []
  }
}

export function mergeSnippets(existing: readonly Snippet[], incoming: readonly Snippet[]): Snippet[] {
  const result = [...existing]
  const seen = new Set(existing.map((item) => `${item.name}\0${item.command}`))
  for (const item of incoming) {
    if (!validSnippet(item)) continue
    const key = `${item.name}\0${item.command}`
    if (seen.has(key)) continue
    seen.add(key)
    result.push(item)
  }
  return result
}

export function exportClientBundle(groups: string[], storage: Storage): string {
  return JSON.stringify({
    groups,
    preferences: preferences(storage),
    snippets: readStoredSnippets(storage),
  })
}

export function readClientBundle(text: string): ClientBundle {
  let data
  try {
    data = JSON.parse(text.replace(/^\uFEFF/, ''))
  } catch {
    fail('无法解析 JSON 文件')
  }
  const { groups, preferences: prefs, snippets } = data ?? {}
  if (
    !Array.isArray(groups) ||
    !groups.every(
      (name) => typeof name === 'string' && name && name === name.trim() && [...name].length <= 40 && !/\p{Cc}/u.test(name),
    )
  ) {
    fail('配置中的主机或分组无效')
  }
  const parsedPrefs = validatePreferences(prefs)
  const validSnippets = Array.isArray(snippets) ? snippets.filter(validSnippet) : []
  return { groups, preferences: parsedPrefs, snippets: validSnippets }
}

// Use an allowlist at every level. Do not serialize a Host, a credential
// record or the WebView profile directly, even when the vault is locked.
function bookmark(host: Host) {
  const {
    id,
    name,
    address,
    user,
    port,
    favorite,
    group,
    icon,
    color,
    auth,
    agentForward,
    jumpId,
    jumpIds,
    startupCommand,
    proxy,
    forwards,
  } = host
  return {
    id,
    name,
    address,
    user,
    port,
    favorite,
    group,
    icon: icon || undefined,
    color: color || undefined,
    auth,
    agentForward,
    jumpId,
    jumpIds: jumpIds?.length ? [...jumpIds] : undefined,
    startupCommand: startupCommand || undefined,
    proxy: proxy && {
      type: proxy.type,
      address: proxy.address,
      port: proxy.port,
      user: proxy.user,
      nodeId: proxy.nodeId || undefined,
    },
    forwards: forwards?.map(({ direction, listenPort, address, port, disabled }) => ({
      direction, listenPort, address, port, disabled,
    })),
  }
}

export function exportConfig(hosts: Host[], groups: string[], storage: Storage) {
  return JSON.stringify({ format, version, groups, hosts: hosts.map(bookmark), preferences: preferences(storage) }, null, 2)
}

function sameRecord(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (Array.isArray(a) || Array.isArray(b)) {
    return (
      Array.isArray(a) &&
      Array.isArray(b) &&
      a.length === b.length &&
      a.every((item, index) => sameRecord(item, b[index]))
    )
  }
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object')
    return false
  const entries = Object.entries(a)
  return entries.length === Object.keys(b).length && entries.every(([key, value]) =>
    Object.hasOwn(b, key) && sameRecord(value, (b as Record<string, unknown>)[key]))
}

function validatePreferences(prefs: any): Preferences {
  if (
    !prefs ||
    (prefs.language !== undefined && !languages.some((item) => item.value === prefs.language)) ||
    !themeOptions.some((item) => item.value === prefs.theme) ||
    (prefs.accent !== undefined && !accentOptions.some((item) => item.value === prefs.accent)) ||
    !['hidden', 'visible'].includes(prefs.sidebar) ||
    typeof prefs.sidebarWidth !== 'number' ||
    prefs.sidebarWidth < minWidth ||
    prefs.sidebarWidth > maxWidth ||
    typeof prefs.rememberConnections !== 'boolean' ||
    typeof prefs.autoReconnect !== 'boolean' ||
    (prefs.fileOpenMode !== undefined && prefs.fileOpenMode !== 'window' && prefs.fileOpenMode !== 'tab') ||
    (prefs.localShell !== undefined &&
      (typeof prefs.localShell !== 'string' || parseLocalShell(prefs.localShell) !== prefs.localShell)) ||
    !sameRecord(prefs.terminalAppearance, parseAppearance(JSON.stringify(prefs.terminalAppearance), null)) ||
    (prefs.terminalHighlights !== undefined &&
      !sameRecord(prefs.terminalHighlights, parseHighlights(JSON.stringify(prefs.terminalHighlights)))) ||
    (prefs.sessionPresets !== undefined &&
      !sameRecord(prefs.sessionPresets, parsePresets(JSON.stringify(prefs.sessionPresets)))) ||
    (prefs.hostGroupOrder !== undefined &&
      !sameRecord(prefs.hostGroupOrder, parseGroupOrder(JSON.stringify(prefs.hostGroupOrder)))) ||
    !sameRecord(prefs.shortcuts, parseBindings(JSON.stringify(prefs.shortcuts)))
  ) {
    fail('配置中的偏好设置无效')
  }
  // Never spread file-supplied keys into localStorage.
  const { theme, sidebar, sidebarWidth, autoReconnect, rememberConnections, terminalAppearance, shortcuts } = prefs
  return {
    language: parseLanguage(prefs.language),
    theme,
    accent: parseAccent(prefs.accent),
    sidebar,
    sidebarWidth,
    autoReconnect,
    rememberConnections,
    fileOpenMode: parseFileOpenMode(prefs.fileOpenMode),
    localShell: parseLocalShell(prefs.localShell),
    terminalAppearance,
    terminalHighlights:
      prefs.terminalHighlights === undefined
        ? parseHighlights(null)
        : parseHighlights(JSON.stringify(prefs.terminalHighlights)),
    sessionPresets:
      prefs.sessionPresets === undefined ? parsePresets(null) : parsePresets(JSON.stringify(prefs.sessionPresets)),
    hostGroupOrder:
      prefs.hostGroupOrder === undefined ? [] : parseGroupOrder(JSON.stringify(prefs.hostGroupOrder)),
    shortcuts,
  }
}

export function readConfig(text: string): Backup {
  let data
  try {
    data = JSON.parse(text.replace(/^\uFEFF/, ''))
  } catch {
    fail('无法解析 JSON 文件')
  }
  if (data?.format !== format || data.version !== version) fail('不支持的 Termigo 配置版本')
  const { groups, hosts, preferences: prefs } = data
  if (!Array.isArray(hosts) || !hosts.every((item) => item && typeof item.id === 'string') ||
      !Array.isArray(groups) || !groups.every((name) => typeof name === 'string' && name && name === name.trim() &&
        [...name].length <= 40 && !/\p{Cc}/u.test(name))) fail('配置中的主机或分组无效')
  return {
    groups,
    hosts,
    preferences: validatePreferences(prefs),
  }
}

// Stage the small preference writes first. If a quota check or the atomic
// host merge fails, restore the old values before publishing reactive state.
export async function applyConfig<T>(
  storage: Storage,
  folders: string[],
  prefs: Preferences | undefined,
  merge: () => Promise<T>,
  snippets?: Snippet[],
) {
  const original = new Map<string, string | null>()
  function write(key: string, value: string) {
    const before = storage.getItem(key)
    if (before === value) return
    storage.setItem(key, value)
    original.set(key, before)
  }
  try {
    write('hostFolders', JSON.stringify(folders))
    if (prefs) {
      for (const [key, value] of Object.entries(prefs))
        write(key, typeof value === 'string' ? value : JSON.stringify(value))
    }
    if (snippets?.length) {
      const merged = mergeSnippets(readStoredSnippets(storage), snippets)
      write('terminalSnippets', JSON.stringify(merged))
    }
    return await merge()
  } catch (e) {
    for (const [key, value] of [...original].reverse()) {
      if (value === null) storage.removeItem(key)
      else storage.setItem(key, value)
    }
    throw e
  }
}

export type ResetScope = {
  preferences: boolean
  hosts: boolean
  snippets: boolean
  history: boolean
}

const preferenceStorageKeys = [
  'theme',
  'accent',
  'language',
  'sidebar',
  'sidebarWidth',
  'hostGroupOrder',
  'hostCollapsedGroups',
  'hostExpandedGroups',
  'autoReconnect',
  'confirmCloseTab',
  'recoverDrafts',
  'rememberConnections',
  'localShell',
  'terminalAppearance',
  'fontSize',
  'terminalHighlights',
  'serverMonitorBar',
  'terminalSftpDock',
  'terminalSftpFollow',
  'editorWordWrap',
  'editorMinimap',
  'fileOpenMode',
  'shortcuts',
  'autoUpdate',
  'downloadUpdates',
  'updateCheckedAt',
  'dismissedPasswordPrompts',
  'termigo.proxyCorePrerelease',
] as const

const hostStorageKeys = [
  'hostFolders',
  'hostGroupOrder',
  'hostCollapsedGroups',
  'hostExpandedGroups',
  'dismissedPasswordPrompts',
] as const

const snippetStorageKeys = ['terminalSnippets', 'sessionPresets'] as const
const historyStorageKeys = ['recentConnections'] as const

export function resetConfigStorage(storage: Storage, scope: ResetScope) {
  if (scope.preferences) {
    for (const key of preferenceStorageKeys) storage.removeItem(key)
  }
  if (scope.hosts) {
    for (const key of hostStorageKeys) storage.removeItem(key)
    const draftKeys: string[] = []
    for (let i = 0; i < storage.length; i++) {
      const key = storage.key(i)
      if (key?.startsWith('draft.')) draftKeys.push(key)
    }
    for (const key of draftKeys) storage.removeItem(key)
  }
  if (scope.snippets) {
    for (const key of snippetStorageKeys) storage.removeItem(key)
  }
  if (scope.history) {
    for (const key of historyStorageKeys) storage.removeItem(key)
  }
}
