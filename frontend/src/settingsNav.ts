import { shallowRef } from 'vue'
import { System } from '@wailsio/runtime'
import { EditorWindows } from './desktop'

export type SettingsPage = 'general' | 'terminal' | 'keys' | 'proxy' | 'shortcuts' | 'backup' | 'about'
export type SettingsTarget = { page: SettingsPage; focus?: string; seq: number }

const validPages = new Set<SettingsPage>(['general', 'terminal', 'keys', 'proxy', 'shortcuts', 'backup', 'about'])
export const settingsTarget = shallowRef<SettingsTarget | null>(null)
let seq = 0

function isDetachedWindow(): boolean {
  if (typeof window === 'undefined') return false
  const params = new URLSearchParams(window.location.search)
  return params.has('window') || params.has('editor') || params.has('standby')
}

export function parseSettingsPage(value: unknown): SettingsPage | null {
  return typeof value === 'string' && validPages.has(value as SettingsPage) ? (value as SettingsPage) : null
}

export function openSettingsSection(page: SettingsPage, focus?: string) {
  if (isDetachedWindow() && System.IsDesktop()) {
    void EditorWindows.OpenMainSettings(page, focus ?? '').catch(() => {})
    return
  }
  settingsTarget.value = { page, focus, seq: ++seq }
}

export function clearSettingsTarget() {
  settingsTarget.value = null
}
