import { shallowRef, type ShallowRef } from 'vue'

export type ToastTone = 'info' | 'success' | 'warning' | 'error'

export type ToastItem = {
  id: number
  tone: ToastTone
  text: string
  duration: number
}

const defaultDurations: Record<ToastTone, number> = {
  info: 2600,
  success: 2600,
  warning: 3600,
  error: 4200,
}

type TimerHandle = ReturnType<typeof setTimeout>

export type ToastStoreOptions = {
  max?: number
  schedule?: (fn: () => void, ms: number) => TimerHandle
  clear?: (handle: TimerHandle) => void
  now?: () => number
}

export function createToastStore(options: ToastStoreOptions = {}) {
  const max = options.max ?? 4
  const schedule = options.schedule ?? ((fn, ms) => setTimeout(fn, ms))
  const clearTimer = options.clear ?? ((handle) => clearTimeout(handle))
  const now = options.now ?? (() => Date.now())

  const items: ShallowRef<ToastItem[]> = shallowRef([])
  const timers = new Map<number, { handle?: TimerHandle; remaining: number; startedAt: number }>()
  let nextId = 1

  function stopTimer(id: number) {
    const entry = timers.get(id)
    if (entry?.handle !== undefined) {
      clearTimer(entry.handle)
      entry.handle = undefined
    }
  }

  function startTimer(id: number, ms: number) {
    stopTimer(id)
    if (ms <= 0) return
    const startedAt = now()
    const handle = schedule(() => dismiss(id), ms)
    timers.set(id, { handle, remaining: ms, startedAt })
  }

  function dismiss(id: number) {
    stopTimer(id)
    timers.delete(id)
    if (!items.value.some((item) => item.id === id)) return
    items.value = items.value.filter((item) => item.id !== id)
  }

  function pause(id: number) {
    const entry = timers.get(id)
    if (!entry || entry.handle === undefined) return
    clearTimer(entry.handle)
    entry.handle = undefined
    entry.remaining = Math.max(400, entry.remaining - (now() - entry.startedAt))
  }

  function resume(id: number) {
    const entry = timers.get(id)
    if (!entry || entry.handle !== undefined) return
    startTimer(id, entry.remaining)
  }

  function push(tone: ToastTone, text: string, duration = defaultDurations[tone]): number {
    const message = text.trim()
    if (!message) return 0
    const existing = items.value.find((item) => item.tone === tone && item.text === message)
    if (existing) {
      startTimer(existing.id, duration)
      return existing.id
    }
    const id = nextId++
    const list = [...items.value, { id, tone, text: message, duration }]
    while (list.length > max) {
      const removed = list.shift()
      if (removed) {
        stopTimer(removed.id)
        timers.delete(removed.id)
      }
    }
    items.value = list
    startTimer(id, duration)
    return id
  }

  function clear() {
    for (const id of [...timers.keys()]) stopTimer(id)
    timers.clear()
    items.value = []
  }

  return {
    items,
    push,
    info: (text: string, duration?: number) => push('info', text, duration),
    success: (text: string, duration?: number) => push('success', text, duration),
    warning: (text: string, duration?: number) => push('warning', text, duration),
    error: (text: string, duration?: number) => push('error', text, duration),
    pause,
    resume,
    dismiss,
    clear,
  }
}

export const toast = createToastStore()
