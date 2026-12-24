import { computed, shallowRef } from 'vue'
import type { LocalShell } from '../desktop.ts'
import { t } from '../i18n.ts'

const storageKey = 'localShell'
const fallbackShell: LocalShell = { id: 'powershell', name: 'PowerShell', path: '' }
const shellIdPattern = /^[a-zA-Z0-9._:-]{1,80}$/
const fallbackNames: Record<string, string> = {
  powershell: 'PowerShell',
  pwsh: 'PowerShell 7',
  gitbash: 'Git Bash',
  wsl: 'WSL',
  cmd: 'CMD',
}

export function parseLocalShell(value: unknown): string {
  return typeof value === 'string' && shellIdPattern.test(value) ? value : ''
}

function loadSavedShell() {
  try {
    return parseLocalShell(localStorage.getItem(storageKey))
  } catch {
    return ''
  }
}

export const localShells = shallowRef<readonly LocalShell[]>([fallbackShell])
export const defaultLocalShellId = shallowRef<string>(loadSavedShell())
export const localShellError = shallowRef('')

export const defaultLocalShell = computed(
  () => localShells.value.find((shell) => shell.id === defaultLocalShellId.value) ?? localShells.value[0] ?? fallbackShell,
)

export function refreshLocalShell() {
  defaultLocalShellId.value = loadSavedShell()
  localShellError.value = ''
}

export function setDefaultLocalShell(id: string) {
  const next = parseLocalShell(id)
  defaultLocalShellId.value = next
  try {
    if (next) localStorage.setItem(storageKey, next)
    else localStorage.removeItem(storageKey)
    localShellError.value = ''
    return ''
  } catch {
    localShellError.value = t('无法保存本地终端设置，请检查本地存储空间')
    return localShellError.value
  }
}

export async function loadLocalShells(fetchShells: () => PromiseLike<LocalShell[] | null>) {
  try {
    const detected = await fetchShells()
    if (Array.isArray(detected) && detected.length) localShells.value = detected
  } catch {
    // Keep the built-in PowerShell fallback when detection is unavailable.
  }
}

export function localShellName(id?: string): string {
  if (!id) return defaultLocalShell.value.name
  const matched = localShells.value.find((shell) => shell.id === id)
  if (matched) return matched.name
  if (id.startsWith('wsl:') && id.length > 4) return `WSL · ${id.slice(4)}`
  return fallbackNames[id] ?? 'PowerShell'
}
