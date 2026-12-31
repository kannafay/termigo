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
const shellsLoaded = shallowRef(false)

export const defaultLocalShell = computed(() => {
  const saved = defaultLocalShellId.value
  const matched = localShells.value.find((shell) => shell.id === saved)
  if (matched) return matched
  if (saved && !shellsLoaded.value) {
    return { id: saved, name: localShellName(saved), path: '' }
  }
  return localShells.value[0] ?? fallbackShell
})

export function refreshLocalShell() {
  defaultLocalShellId.value = loadSavedShell()
  localShellError.value = ''
}

export function startLocalShellSync() {
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === storageKey) refreshLocalShell()
  }
  window.addEventListener('storage', onStorage)
  return () => window.removeEventListener('storage', onStorage)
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
  } finally {
    shellsLoaded.value = true
  }
}

export function localShellName(id?: string): string {
  if (!id) return defaultLocalShell.value.name
  const matched = localShells.value.find((shell) => shell.id === id)
  if (matched) return matched.name
  if (id.startsWith('wsl:') && id.length > 4) return `WSL · ${id.slice(4)}`
  return fallbackNames[id] ?? 'PowerShell'
}

export type ShellBrandIconId =
  | 'powershell'
  | 'git'
  | 'cmd'
  | 'linux'
  | 'ubuntu'
  | 'debian'
  | 'kali'
  | 'fedora'
  | 'archlinux'
  | 'opensuse'
  | 'almalinux'
  | 'rockylinux'
  | 'nixos'
  | 'redhat'
  | 'centos'

const wslDistroIcons: ReadonlyArray<readonly [pattern: RegExp, icon: ShellBrandIconId]> = [
  [/ubuntu/i, 'ubuntu'],
  [/debian/i, 'debian'],
  [/kali/i, 'kali'],
  [/fedora/i, 'fedora'],
  [/arch/i, 'archlinux'],
  [/suse/i, 'opensuse'],
  [/alma/i, 'almalinux'],
  [/rocky/i, 'rockylinux'],
  [/nixos/i, 'nixos'],
  [/red\s*hat|rhel/i, 'redhat'],
  [/centos/i, 'centos'],
]

export function shellIconId(id?: string, name = ''): ShellBrandIconId {
  const key = (id ?? '').toLowerCase()
  if (key === 'gitbash') return 'git'
  if (key === 'cmd') return 'cmd'
  if (key === 'wsl' || key.startsWith('wsl:')) {
    const label = `${key} ${name}`
    for (const [pattern, icon] of wslDistroIcons) {
      if (pattern.test(label)) return icon
    }
    return 'linux'
  }
  return 'powershell'
}
