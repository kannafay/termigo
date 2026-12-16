import { computed, onScopeDispose, shallowRef, watch, type InjectionKey } from 'vue'
import type { TransferRequest, TransferResult } from '../desktop'

type Transport = {
  Transfer: (session: string, request: TransferRequest) => Promise<TransferResult>
  CancelTransfer: (session: string) => Promise<void>
}
type Pane = { path: string; blocked: boolean; refresh: () => void }
type Decision = 'keep' | 'replace' | 'skip' | 'cancel' | 'upload'
type Prompt = { title: string; description: string; external?: boolean; canReplace?: boolean }
type Source = { name: string; local: string }

export const transferKey: InjectionKey<ReturnType<typeof useTransfers>> = Symbol('sftp')

export function droppedSource(path: string): Source {
  const i = path.lastIndexOf('\\')
  return { local: path.slice(0, i + 1), name: path.slice(i + 1) }
}

// Each workspace owns just one batch. Capture both paths and the authenticated
// session once, so browsing or reconnecting cannot redirect a pending copy.
export function useTransfers(api: Transport, active: () => boolean) {
  const local = shallowRef<Pane>()
  const remote = shallowRef<Pane & { id: string }>()
  const dragging = shallowRef<{ upload: boolean; names: string[] }>()
  const prompt = shallowRef<Prompt>()
  const status = shallowRef<{ upload: boolean; text: string; error?: boolean }>()
  const busy = shallowRef(false)
  const stopping = shallowRef(false)
  const remoteReady = computed(() => active() && !busy.value && !!remote.value && !remote.value.blocked)
  const ready = computed(
    () => remoteReady.value && !!local.value && !local.value.blocked && local.value.path !== '此电脑',
  )
  let resolve: ((choice: Decision) => void) | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let disposed = false

  function ask(question: Prompt) {
    prompt.value = question
    return new Promise<Decision>((done) => {
      resolve = done
    })
  }

  function answer(choice: Decision) {
    prompt.value = undefined
    resolve?.(choice)
    resolve = undefined
  }

  function cancel() {
    if (!busy.value || stopping.value) return
    stopping.value = true
    if (prompt.value) answer('cancel')
    else if (remote.value) void api.CancelTransfer(remote.value.id).catch(() => {})
  }

  function dismiss() {
    clearTimeout(timer)
    status.value = undefined
  }

  async function run(upload: boolean, names: string[], folder = '', external = false) {
    if (!names.length || !remote.value || !(external ? upload && remoteReady.value : ready.value)) return
    const { id, path } = remote.value
    const localPath = local.value?.path ?? ''
    const destination = upload ? path : localPath
    const sep = upload ? '/' : '\\'
    const target = folder ? destination + (destination.endsWith(sep) ? '' : sep) + folder : destination
    const items = names.map((name) => (external ? droppedSource(name) : { name, local: localPath }))
    const verb = upload ? '上传' : '下载'
    const count = items.length
    let done = 0
    let skipped = 0
    let last = ''
    let failure = ''
    const connected = () => !disposed && remote.value?.id === id
    dismiss()
    busy.value = true
    stopping.value = false
    try {
      if (external) {
        const what = count === 1 ? '「' + items[0]!.name + '」' : count + ' 项'
        const choice = await ask({
          title: '确认上传',
          description: '将' + what + '上传到 ' + target + '？',
          external: true,
        })
        if (choice !== 'upload') {
          stopping.value = true
          return
        }
      }
      for (const item of items) {
        const request: TransferRequest = {
          name: item.name,
          upload,
          local: upload ? item.local : target,
          remote: upload ? target : path,
        }
        const counter = count > 1 ? ' ' + (done + skipped + 1) + '/' + count : ''
        status.value = { upload, text: '正在' + verb + counter + ' · ' + item.name }
        while (connected() && !stopping.value) {
          const result = await api.Transfer(id, request)
          if (!result.conflict) {
            done++
            last = result.name
            break
          }
          if (!connected() || stopping.value) break
          const choice = await ask({
            title: '目标中已有同名项',
            description: target + ' 中已存在「' + item.name + '」。',
            canReplace: result.canReplace,
          })
          if (choice === 'skip') {
            skipped++
            break
          }
          if (choice === 'cancel') {
            stopping.value = true
            break
          }
          request.conflict = choice
        }
        if (!connected() || stopping.value) break
      }
    } catch (e) {
      if (!stopping.value) failure = e instanceof Error ? e.message : String(e)
    } finally {
      busy.value = false
      if (!disposed) {
        const current = upload ? remote.value : local.value
        if (done && current?.path === target && !current.blocked && (!upload || connected()))
          current.refresh()
        const summary = done ? '已' + verb + ' ' + (count > 1 ? done + ' 项' : last) : ''
        const skippedText = skipped ? '已跳过 ' + skipped + ' 项' : ''
        const error = failure || (!connected() ? 'SFTP 连接已断开' : '')
        const stopped = stopping.value && done + skipped < count ? '已取消' : ''
        const text = [summary, skippedText, error || stopped].filter(Boolean).join('，')
        status.value = { upload, text, error: !!error }
        if (!error) timer = setTimeout(dismiss, 4000)
      }
    }
  }

  watch(
    () => remote.value?.id,
    () => {
      dragging.value = undefined
      if (prompt.value) answer('cancel')
    },
  )
  watch(active, (value) => {
    if (!value) dragging.value = undefined
  })
  onScopeDispose(() => {
    disposed = true
    dismiss()
    answer('cancel')
  })
  return {
    local,
    remote,
    ready,
    remoteReady,
    dragging,
    prompt,
    answer,
    busy,
    stopping,
    run,
    cancel,
    status,
    dismiss,
  }
}
