import { t } from './i18n.ts'
import { computed, shallowRef, watch } from 'vue'

export const themeOptions = [
  { value: 'dark', get label() { return t('深色') } },
  { value: 'light', get label() { return t('浅色') } },
  { value: 'system', get label() { return t('跟随系统') } },
] as const
type ThemeMode = (typeof themeOptions)[number]['value']
export type Theme = Exclude<ThemeMode, 'system'>

const key = 'theme'
const preference = shallowRef<ThemeMode>('dark')
const system = shallowRef<Theme>('dark')
export const activeTheme = computed(() => (preference.value === 'system' ? system.value : preference.value))

// The production CSS optimizer can shorten #ffffff to #fff. Monaco's
// tokenizer and the ANSI renderer need complete byte pairs.
export function themeColor(style: CSSStyleDeclaration, token: string) {
  const color = style.getPropertyValue('--' + token).trim()
  return /^#[\da-f]{3,4}$/i.test(color) ? color.replace(/[\da-f]/gi, '$&$&') : color
}

function parse(value: string | null) {
  return themeOptions.find((option) => option.value === value)?.value ?? 'dark'
}

export const themeMode = computed({
  get: () => preference.value,
  set(value: string) {
    preference.value = parse(value)
    try {
      window.localStorage.setItem(key, preference.value)
    } catch {
      // Keep the current window usable even if the profile cannot be written.
    }
  },
})

// Both WebViews use the same profile. Only an explicit selection writes the
// preference. A system change must never turn "system" into a fixed theme.
export function refreshTheme() {
  try {
    preference.value = parse(window.localStorage.getItem(key))
  } catch {
    // Retain the in-memory choice if storage is temporarily unavailable.
  }
}

export function startAppearance() {
  const media = window.matchMedia('(prefers-color-scheme: light)')
  const syncSystem = () => {
    system.value = media.matches ? 'light' : 'dark'
  }
  const syncWindow = (event: StorageEvent) => {
    if (event.key === key || event.key === null) refreshTheme()
  }
  syncSystem()
  refreshTheme()
  let frame1: number | undefined
  let frame2: number | undefined
  const clearSwitch = () => {
    if (frame1 !== undefined && typeof cancelAnimationFrame === 'function') cancelAnimationFrame(frame1)
    if (frame2 !== undefined && typeof cancelAnimationFrame === 'function') cancelAnimationFrame(frame2)
    frame1 = frame2 = undefined
    document.documentElement.classList?.toggle('theme-switching', false)
  }
  const stop = watch(
    activeTheme,
    (theme, previous) => {
      const root = document.documentElement
      if (previous !== undefined && typeof requestAnimationFrame === 'function') {
        clearSwitch()
        root.classList?.toggle('theme-switching', true)
        root.dataset.theme = theme
        // Flush styles while transitions are suppressed so every surface switches in the same frame.
        void root.offsetWidth
        frame1 = requestAnimationFrame(() => {
          frame1 = undefined
          frame2 = requestAnimationFrame(() => {
            frame2 = undefined
            root.classList?.toggle('theme-switching', false)
          })
        })
        return
      }
      root.dataset.theme = theme
    },
    { immediate: true, flush: 'sync' },
  )
  media.addEventListener('change', syncSystem)
  window.addEventListener('storage', syncWindow)
  return () => {
    clearSwitch()
    stop()
    media.removeEventListener('change', syncSystem)
    window.removeEventListener('storage', syncWindow)
  }
}
