import { shallowRef } from 'vue'
import { t } from '../i18n.ts'
import { toast } from '../toast.ts'

const storageKey = 'commandNotify'
export const defaultNotifyThresholdMs = 10_000
const defaultIdleSettleMs = 1_800

function readInitial(): boolean {
  try {
    const raw = typeof localStorage !== 'undefined' ? localStorage.getItem(storageKey) : null
    return raw === null ? true : raw === 'true'
  } catch {
    return true
  }
}

export const commandNotifyEnabled = shallowRef(readInitial())

export function refreshCommandNotify() {
  commandNotifyEnabled.value = readInitial()
}

export function setCommandNotify(enabled: boolean) {
  commandNotifyEnabled.value = enabled
  try {
    localStorage.setItem(storageKey, String(enabled))
  } catch {
    // Keep in-memory state when storage is unavailable.
  }
}

export function startCommandNotifySync() {
  if (typeof window === 'undefined') return () => {}
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === storageKey) refreshCommandNotify()
  }
  window.addEventListener('storage', onStorage)
  return () => window.removeEventListener('storage', onStorage)
}

export function formatCommandDuration(ms: number): string {
  const totalSec = Math.max(1, Math.round(ms / 1000))
  const hours = Math.floor(totalSec / 3600)
  const mins = Math.floor((totalSec % 3600) / 60)
  const secs = totalSec % 60
  if (hours > 0) return `${hours}h ${String(mins).padStart(2, '0')}m`
  if (mins > 0) return `${mins}m ${String(secs).padStart(2, '0')}s`
  return `${secs}s`
}

export function notifyCommandComplete(label: string, durationMs: number, exitCode?: number) {
  const duration = formatCommandDuration(durationMs)
  const failed = exitCode !== undefined && exitCode !== 0
  const body = failed
    ? t('「{0}」命令执行失败 (退出码 {1}) · {2}', label, exitCode, duration)
    : t('「{0}」命令已完成 · {1}', label, duration)

  if (failed) toast.error(body)
  else toast.success(body)

  if (
    typeof document !== 'undefined' &&
    document.hidden &&
    typeof Notification !== 'undefined' &&
    Notification.permission === 'granted'
  ) {
    try {
      new Notification(t('Termigo 命令通知'), { body, silent: false })
    } catch {
      // Ignore native notification failures in restricted webviews.
    }
  }
}

export function requestNotificationPermissionIfNeeded() {
  if (typeof Notification === 'undefined') return
  if (Notification.permission === 'default') {
    void Notification.requestPermission().catch(() => {})
  }
}

export type CommandNotifierOptions = {
  thresholdMs?: number
  idleSettleMs?: number
  isEnabled: () => boolean
  isBackground: () => boolean
  onNotify: (durationMs: number, exitCode?: number) => void
  now?: () => number
  setTimer?: (cb: () => void, ms: number) => number
  clearTimer?: (id: number) => void
}

// Tracks command execution duration via OSC 133 shell integration when present,
// falling back to Enter -> output settle timing for standard remote shells.
export function createCommandNotifier(options: CommandNotifierOptions) {
  const thresholdMs = options.thresholdMs ?? defaultNotifyThresholdMs
  const idleSettleMs = options.idleSettleMs ?? defaultIdleSettleMs
  const now = options.now ?? (() => Date.now())
  const setTimer = options.setTimer ?? ((cb, ms) => window.setTimeout(cb, ms))
  const clearTimer = options.clearTimer ?? ((id) => window.clearTimeout(id))

  let startedAt: number | null = null
  let hasOutput = false
  let osc133Active = false
  let idleTimer: number | undefined
  let disposed = false

  function clearIdle() {
    if (idleTimer !== undefined) {
      clearTimer(idleTimer)
      idleTimer = undefined
    }
  }

  function reset() {
    clearIdle()
    startedAt = null
    hasOutput = false
  }

  function emitIfEligible(exitCode?: number) {
    if (disposed || startedAt === null) return
    const elapsed = now() - startedAt
    const producedOutput = hasOutput || osc133Active
    reset()
    if (!producedOutput || elapsed < thresholdMs) return
    if (!options.isEnabled() || !options.isBackground()) return
    options.onNotify(elapsed, exitCode)
  }

  function onUserInput(text: string, isAltScreen: boolean) {
    if (disposed || !text) return
    if (isAltScreen) {
      reset()
      return
    }
    if (text.includes('\x03') || text.includes('\x04')) {
      reset()
      return
    }
    if (text.includes('\r') || text.includes('\n')) {
      clearIdle()
      startedAt = now()
      hasOutput = false
    }
  }

  function onOsc133(data: string) {
    if (disposed || !data) return
    const kind = data[0]
    if (kind === 'C') {
      osc133Active = true
      clearIdle()
      startedAt = now()
      hasOutput = true
    } else if (kind === 'D') {
      osc133Active = true
      let exitCode: number | undefined
      const sep = data.indexOf(';')
      if (sep >= 0) {
        const rawCode = data.slice(sep + 1).split(';')[0]?.trim()
        if (rawCode && /^\d+$/.test(rawCode)) exitCode = Number(rawCode)
      }
      emitIfEligible(exitCode)
    } else if (kind === 'A' || kind === 'B') {
      osc133Active = true
    }
  }

  function onOutput(isAltScreen: boolean) {
    if (disposed || startedAt === null) return
    if (isAltScreen) {
      reset()
      return
    }
    hasOutput = true
    if (osc133Active) return
    clearIdle()
    idleTimer = setTimer(() => {
      idleTimer = undefined
      emitIfEligible()
    }, idleSettleMs)
  }

  function dispose() {
    disposed = true
    reset()
  }

  return { onUserInput, onOsc133, onOutput, reset, dispose }
}
