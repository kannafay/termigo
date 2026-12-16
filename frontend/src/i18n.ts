import { computed, shallowRef, watch } from 'vue'
import { english } from './en.ts'

export const languages = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en', label: 'English' },
] as const
export type Message = keyof typeof english
type Language = (typeof languages)[number]['value']
const current = shallowRef<Language>('zh-CN')

export function parseLanguage(value: string | null): Language {
  return languages.find((option) => option.value === value)?.value ?? 'zh-CN'
}

export const language = computed({
  get: () => current.value,
  set(value: string) {
    current.value = parseLanguage(value)
    try {
      window.localStorage.setItem('language', current.value)
    } catch {
      // Keep the local selection if the profile is read-only.
    }
  },
})

// Interpolate once, so file names and host labels are always literal.
export function t(key: Message, ...args: unknown[]): string {
  const message = current.value === 'en' ? english[key] : key
  return args.length ? message.replace(/\{(\d+)\}/g, (_, index) => String(args[Number(index)])) : message
}

export function refreshLanguage() {
  try {
    current.value = parseLanguage(window.localStorage.getItem('language'))
  } catch {
    // A temporarily inaccessible profile should not change the live language.
  }
}

export function startLanguage() {
  refreshLanguage()
  const stop = watch(current, (value) => {
    document.documentElement.lang = value
  }, { immediate: true, flush: 'sync' })
  function sync(event: StorageEvent) {
    if (event.key === 'language' || event.key === null) refreshLanguage()
  }
  window.addEventListener('storage', sync)
  return () => {
    window.removeEventListener('storage', sync)
    stop()
  }
}
