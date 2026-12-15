import { onScopeDispose, shallowRef, watch } from 'vue'

const delays = [3, 5, 10]

// The retry budget belongs to one tab. A flapping connection must not start
// an unlimited series of fresh logins.
export function useReconnect(enabled: () => boolean, connect: () => void, cancel: () => void) {
  const seconds = shallowRef(0)
  const pending = shallowRef(false)
  let timer: number | undefined
  let attempts = 0

  function reset() {
    window.clearInterval(timer)
    seconds.value = 0
    attempts = 0
  }

  function stop() {
    if (!seconds.value && !pending.value) return
    reset()
    pending.value = false
    cancel()
  }

  function schedule() {
    const delay = delays[attempts]
    if (!enabled() || delay === undefined) return
    attempts++
    seconds.value = delay
    timer = window.setInterval(() => {
      if (--seconds.value > 0) return
      window.clearInterval(timer)
      pending.value = true
      connect()
    }, 1000)
  }

  watch(enabled, (value) => {
    if (!value) stop()
  })
  onScopeDispose(reset)
  return { seconds, pending, schedule, reset, stop }
}
