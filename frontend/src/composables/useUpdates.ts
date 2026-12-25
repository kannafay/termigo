import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { useErrorMessage } from '../errors.ts'

type API = {
  Check(): Promise<string>
  Download(version: string): Promise<void> & { cancel?: () => unknown }
  DownloadReady(version: string): Promise<boolean>
  Install(version: string): Promise<void>
}
type Phase = 'idle' | 'checking' | 'current' | 'available' | 'downloading' | 'cancelling' | 'ready' | 'installing'
const day = 24 * 60 * 60 * 1000

export type Updates = ReturnType<typeof useUpdates>

// The main window owns the update, even when Settings is closed. Network
// consent and scheduling are local to this profile and never come from JSON.
export function useUpdates(api: API, storage: Storage, saving: () => boolean) {
  const phase = shallowRef<Phase>('idle')
  const offered = shallowRef('')
  const failure = useErrorMessage()
  const percent = shallowRef(0)
  const stable = shallowRef(false)
  const automatic = shallowRef(storage.getItem('autoUpdate') !== 'false')
  const background = shallowRef(storage.getItem('downloadUpdates') === 'true')
  const disabled = computed(() => !stable.value || ['checking', 'downloading', 'cancelling', 'installing'].includes(phase.value))
  let timer: ReturnType<typeof setTimeout> | undefined
  let downloadTask: ReturnType<API['Download']> | undefined
  let disposed = false

  function store(key: string, value: string) {
    try {
      storage.setItem(key, value)
    } catch {
      failure.value = '无法保存更新偏好'
    }
  }

  function schedule(delay: number) {
    clearTimeout(timer)
    if (disposed || !stable.value || !automatic.value || offered.value || disabled.value) return
    timer = setTimeout(() => void check(true), delay)
  }

  function start(version: string) {
    stable.value = /^\d+\.\d+\.\d+$/.test(version)
    const elapsed = Date.now() - Number(storage.getItem('updateCheckedAt'))
    schedule(elapsed >= 0 && elapsed < day ? day - elapsed : 0)
  }

  watch(automatic, (on) => {
    store('autoUpdate', String(on))
    schedule(0)
  })
  watch(background, (on) => {
    store('downloadUpdates', String(on))
    if (on && automatic.value && phase.value === 'available') void download()
  })

  async function check(silent = false) {
    if (disabled.value || phase.value === 'ready') return
    clearTimeout(timer)
    failure.value = offered.value = ''
    phase.value = 'checking'
    try {
      const next = await api.Check()
      if (disposed) return
      offered.value = next
      phase.value = next ? 'available' : 'current'
      if (!next) store('updateCheckedAt', String(Date.now()))
      else if (silent && automatic.value && background.value) await download()
    } catch (e) {
      phase.value = 'idle'
      failure.value = e
    } finally {
      schedule(day)
    }
  }

  function progress(data: { written: number; total: number }) {
    if (phase.value === 'downloading' && data?.total > 0 && Number.isFinite(data.written)) {
      percent.value = Math.max(0, Math.min(100, Math.floor((data.written / data.total) * 100)))
    }
  }

  async function recoverDownload(version: string, error: unknown) {
    if (disposed) return false
    if (phase.value === 'cancelling') {
      // A locally cancelled promise says nothing about the staged binary.
      try {
        return await api.DownloadReady(version)
      } catch (e) {
        error = e
      }
    }
    if (!disposed) failure.value = error
    return false
  }

  async function download() {
    if (phase.value !== 'available') return
    const version = offered.value
    failure.value = ''
    phase.value = 'downloading'
    percent.value = 0
    let ready = false
    try {
      downloadTask = api.Download(version)
      await downloadTask
      ready = true
    } catch (e) {
      ready = await recoverDownload(version, e)
    } finally {
      downloadTask = undefined
    }
    if (disposed) return
    percent.value = ready ? 100 : 0
    phase.value = ready ? 'ready' : 'available'
  }

  function cancel() {
    if (phase.value !== 'downloading' || !downloadTask?.cancel) return
    phase.value = 'cancelling'
    void downloadTask.cancel()
  }

  async function install() {
    if (phase.value !== 'ready' || saving()) return
    failure.value = ''
    phase.value = 'installing'
    try {
      await api.Install(offered.value)
    } catch (e) {
      phase.value = 'available'
      failure.value = e
    }
  }

  function resetPreferences() {
    automatic.value = true
    background.value = false
  }

  onScopeDispose(() => {
    disposed = true
    clearTimeout(timer)
    cancel()
  })
  return {
    phase,
    offered,
    failure,
    percent,
    disabled,
    automatic,
    background,
    start,
    check,
    download,
    install,
    cancel,
    progress,
    resetPreferences,
  }
}
