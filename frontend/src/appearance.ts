import { t } from './i18n.ts'
import { computed, shallowRef, watch } from 'vue'

export const themeOptions = [
  { value: 'system', get label() { return t('跟随系统') } },
  { value: 'light', get label() { return t('浅色') } },
  { value: 'dark', get label() { return t('深色') } },
] as const
type ThemeMode = (typeof themeOptions)[number]['value']
export type Theme = Exclude<ThemeMode, 'system'>

export const accentOptions = [
  { value: 'purple', swatch: '#7656e4', get label() { return t('默认紫') } },
  { value: 'blue', swatch: '#3b82f6', get label() { return t('晴空蓝') } },
  { value: 'cyan', swatch: '#06b6d4', get label() { return t('青碧') } },
  { value: 'green', swatch: '#10b981', get label() { return t('翡翠绿') } },
  { value: 'orange', swatch: '#f59e0b', get label() { return t('琥珀橙') } },
  { value: 'rose', swatch: '#f43f5e', get label() { return t('绯红') } },
  { value: 'graphite', swatch: '#71717a', get label() { return t('石墨灰') } },
] as const
export type AccentColor = (typeof accentOptions)[number]['value']

const key = 'theme'
const accentKey = 'accent'
const preference = shallowRef<ThemeMode>('dark')
const system = shallowRef<Theme>('dark')
const accentPreference = shallowRef<AccentColor>('purple')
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

export function parseAccent(value: string | null): AccentColor {
  return accentOptions.find((option) => option.value === value)?.value ?? 'purple'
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

export const accentColor = computed({
  get: () => accentPreference.value,
  set(value: string) {
    accentPreference.value = parseAccent(value)
    try {
      if (accentPreference.value === 'purple') window.localStorage.removeItem(accentKey)
      else window.localStorage.setItem(accentKey, accentPreference.value)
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
    accentPreference.value = parseAccent(window.localStorage.getItem(accentKey))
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
    if (event.key === key || event.key === accentKey || event.key === null) refreshTheme()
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
  const applyDataset = (root: HTMLElement, theme: Theme, accent: AccentColor) => {
    root.dataset.theme = theme
    if (accent === 'purple') delete root.dataset.accent
    else root.dataset.accent = accent
  }
  let ready = false
  const stop = watch(
    [activeTheme, accentPreference],
    ([theme, accent]) => {
      const root = document.documentElement
      if (ready && typeof requestAnimationFrame === 'function') {
        clearSwitch()
        root.classList?.toggle('theme-switching', true)
        applyDataset(root, theme, accent)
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
      ready = true
      applyDataset(root, theme, accent)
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
