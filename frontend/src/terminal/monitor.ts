import { shallowRef } from 'vue'

const storageKey = 'serverMonitorBar'

function readInitial(): boolean {
  try {
    return typeof localStorage !== 'undefined' && localStorage.getItem(storageKey) === 'true'
  } catch {
    return false
  }
}

export const serverMonitorEnabled = shallowRef(readInitial())

export function refreshServerMonitor() {
  serverMonitorEnabled.value = readInitial()
}

export function setServerMonitor(enabled: boolean) {
  serverMonitorEnabled.value = enabled
  try {
    localStorage.setItem(storageKey, String(enabled))
  } catch {
    // Ignore storage quota errors; toggle still works for the current session.
  }
}

export function toggleServerMonitor() {
  setServerMonitor(!serverMonitorEnabled.value)
}

export function formatCompactBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0B'
  const units = ['B', 'K', 'M', 'G', 'T']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  const digits = value >= 100 || unit === 0 ? 0 : 1
  return `${value.toFixed(digits)}${units[unit]}`
}

export function formatBytePair(used: number, total: number): string {
  if (!Number.isFinite(total) || total <= 0) return '—'
  const units = ['B', 'K', 'M', 'G', 'T']
  let unit = 0
  let t = total
  while (t >= 1024 && unit < units.length - 1) {
    t /= 1024
    unit++
  }
  const divisor = 1024 ** unit
  const u = Math.max(0, Number.isFinite(used) ? used : 0) / divisor
  const fmt = (v: number) => (v >= 100 || unit === 0 ? v.toFixed(0) : v.toFixed(1))
  return `${fmt(u)}/${fmt(t)}${units[unit]}`
}

export function formatRate(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec < 0) return '—'
  return `${formatCompactBytes(bytesPerSec)}/s`
}

export function formatUptime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return ''
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const mins = Math.floor((seconds % 3600) / 60)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${mins}m`
  return `${Math.max(1, mins)}m`
}

export function metricSeverity(percent: number): 'normal' | 'warn' | 'high' {
  if (!Number.isFinite(percent)) return 'normal'
  if (percent >= 90) return 'high'
  if (percent >= 75) return 'warn'
  return 'normal'
}
