import { t } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import { activeTheme, themeColor, type Theme } from '../appearance.ts'
import { colorKeys, terminalTheme, type ColorKey, type ColorOverrides } from './palette.ts'

const key = 'terminalAppearance'
const defaultSize = 14
export const minSize = 11
export const maxSize = 24
export const defaultTerminalFont = "Consolas, 'Courier New', 'Microsoft YaHei UI', monospace"

export type FontSizeCheck =
  | { state: 'empty' }
  | { state: 'invalid' }
  | { state: 'valid'; value: number }
  | { state: 'range'; value: number; partial: boolean }

export function inspectFontSize(raw: string): FontSizeCheck {
  const trimmed = raw.trim()
  if (!trimmed) return { state: 'empty' }
  if (!/^\d+$/.test(trimmed)) return { state: 'invalid' }
  const value = Number(trimmed)
  if (!Number.isSafeInteger(value)) return { state: 'range', value: maxSize + 1, partial: false }
  if (value >= minSize && value <= maxSize) return { state: 'valid', value }
  return {
    state: 'range',
    value,
    partial: value < minSize && trimmed.length === 1 && (trimmed === '1' || trimmed === '2'),
  }
}

export function commitFontSize(raw: string, fallback: number): number {
  const trimmed = raw.trim()
  if (!/^\d+$/.test(trimmed)) return fallback
  const value = Number(trimmed)
  if (!Number.isFinite(value)) return fallback
  return Math.min(maxSize, Math.max(minSize, value))
}

function parseColors(raw: unknown) {
  const colors: ColorOverrides = {}
  if (!raw || typeof raw !== 'object') return colors
  for (const name of colorKeys) {
    const value = (raw as Record<string, unknown>)[name]
    if (typeof value === 'string' && /^#[a-f0-9]{6}$/i.test(value)) colors[name] = value.toLowerCase()
  }
  return colors
}

export function parseFont(value: unknown) {
  // Only one literal family name may precede Termigo's fallback stack.
  return typeof value === 'string' && /^[\p{L}\p{N}\p{M} ._()-]{1,80}$/u.test(value) ? value.trim() : ''
}

export function parseAppearance(raw: string | null, legacySize: string | null) {
  let data
  try {
    data = JSON.parse(raw ?? '{}')
  } catch {
    data = {}
  }
  const size = data?.size ?? Number(legacySize)
  return {
    size: Number.isInteger(size) && size >= minSize && size <= maxSize ? Number(size) : defaultSize,
    family: parseFont(data?.family),
    dark: parseColors(data?.dark),
    light: parseColors(data?.light),
  }
}

function load() {
  try {
    return parseAppearance(localStorage.getItem(key), localStorage.getItem('fontSize'))
  } catch {
    return parseAppearance(null, null)
  }
}

const initial = load()
const font = shallowRef({ size: initial.size, family: initial.family })
const overrides = shallowRef<Record<Theme, ColorOverrides>>({ dark: initial.dark, light: initial.light })
const error = shallowRef('')

export function refreshTerminalPreferences() {
  const { size, family, dark, light } = load()
  font.value = { size, family }
  overrides.value = { dark, light }
  error.value = ''
}

function persist() {
  try {
    localStorage.setItem(key, JSON.stringify({ ...font.value, ...overrides.value }))
    error.value = ''
  } catch {
    error.value = t('终端外观仅本次生效，无法写入本地设置')
  }
}

export const terminalFont = computed(() => {
  const { size, family } = font.value
  return {
    fontFamily: family ? `"${family}", ${defaultTerminalFont}` : defaultTerminalFont,
    fontSize: size,
  }
})

export const terminalColors = computed(() => {
  const theme = activeTheme.value
  const canvas = themeColor(getComputedStyle(document.documentElement), 'canvas')
  return terminalTheme(theme, canvas, overrides.value[theme])
})

export function useTerminalPreferences() {
  function setFont(family: string, size: number) {
    if (font.value.family === family && font.value.size === size) return
    font.value = { family, size }
    persist()
  }
  const size = computed({
    get: () => font.value.size,
    set(value: number) {
      if (Number.isInteger(value) && value >= minSize && value <= maxSize)
        setFont(font.value.family, value)
    },
  })
  const family = computed({
    get: () => font.value.family,
    set: (value: string) => setFont(parseFont(value), font.value.size),
  })
  function setColor(name: ColorKey, value: string) {
    if (!/^#[a-f0-9]{6}$/i.test(value)) return
    const theme = activeTheme.value
    const colors = { ...overrides.value[theme], [name]: value.toLowerCase() }
    overrides.value = { ...overrides.value, [theme]: colors }
    persist()
  }
  function resetColors() {
    overrides.value = { ...overrides.value, [activeTheme.value]: {} }
    persist()
  }
  const customized = computed(() => Object.keys(overrides.value[activeTheme.value]).length > 0)
  return { size, family, setColor, resetColors, customized, error }
}
