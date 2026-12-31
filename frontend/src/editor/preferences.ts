import { shallowRef } from 'vue'
import { t } from '../i18n.ts'

export type FileOpenMode = 'window' | 'tab'

const storageKey = 'fileOpenMode'

export function parseFileOpenMode(raw: string | null | undefined): FileOpenMode {
  return raw === 'window' ? 'window' : 'tab'
}

function readFileOpenMode(): FileOpenMode {
  try {
    return typeof localStorage === 'undefined' ? 'tab' : parseFileOpenMode(localStorage.getItem(storageKey))
  } catch {
    return 'tab'
  }
}

export const fileOpenMode = shallowRef<FileOpenMode>(readFileOpenMode())

export const fileOpenModeOptions = [
  {
    value: 'tab' as const,
    get label() {
      return t('新标签页')
    },
  },
  {
    value: 'window' as const,
    get label() {
      return t('新窗口')
    },
  },
]

export function setFileOpenMode(mode: FileOpenMode) {
  const normalized = parseFileOpenMode(mode)
  fileOpenMode.value = normalized
  try {
    localStorage.setItem(storageKey, normalized)
  } catch {
    // Ignore storage quota errors.
  }
}

export function refreshFileOpenMode() {
  fileOpenMode.value = readFileOpenMode()
}

export function startFileOpenModeSync() {
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === storageKey) refreshFileOpenMode()
  }
  window.addEventListener('storage', onStorage)
  return () => window.removeEventListener('storage', onStorage)
}
