import { remotePath, windowsPath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { fail, message, rawMessage } from '../errors.ts'
import { computed, onScopeDispose, shallowReactive, shallowRef, watch, type InjectionKey } from 'vue'
import type { TransferRequest, TransferResult, Progress } from '../desktop'

type Transport = {
  Transfer: (session: string, request: TransferRequest) => Promise<TransferResult>
  TransferProgress: (session: string, task: string) => Promise<Progress | null>
  CancelTransfer: (session: string, task: string) => Promise<void>
}
type Pane = { path: string; blocked: boolean; refresh: () => void }
type Decision = 'keep' | 'replace' | 'skip' | 'cancel' | 'upload'
type Prompt = { title: string; description: string; external?: boolean; canReplace?: boolean }
type Batch = {
  remaining: number
  done: number
  skipped: number
  last: string
  failure: string
  cancelled: boolean
}
export type TransferJob = {
  id: string
  session: string
  request: TransferRequest
  state: 'waiting' | 'running' | 'conflict' | 'done' | 'cancelled' | 'skipped' | 'failed'
  bytes: number
  total?: number
  resumed?: number
  error?: string
  savedName?: string
  batch: Batch
}
export const transferKey: InjectionKey<ReturnType<typeof useTransfers>> = Symbol('sftp')

export function droppedSource(path: string) {
  const trimmed = path.replace(/[\\/]+$/, '')
  const i = Math.max(trimmed.lastIndexOf('\\'), trimmed.lastIndexOf('/'))
  if (i < 0) return { local: '', name: '' }
  const name = trimmed.slice(i + 1)
  if (!name) return { local: '', name: '' }
  return { local: trimmed.slice(0, i + 1), name }
}

function newBatch(): Batch {
  return { remaining: 0, done: 0, skipped: 0, last: '', failure: '', cancelled: false }
}

function batchSummary(upload: boolean, { done, last, skipped, failure, cancelled }: Batch) {
  let summary = ''
  if (done === 1) summary = t(upload ? '已上传 {0}' : '已下载 {0}', last)
  if (done > 1) summary = t(upload ? '已上传 {0} 项' : '已下载 {0} 项', done)
  const problem = failure ? message(failure) : cancelled ? t('已取消') : ''
  return [summary, skipped ? t('已跳过 {0} 项', skipped) : '', problem].filter(Boolean).join(t('，'))
}

function key(session: string, req: TransferRequest) {
  return JSON.stringify([session, req.upload, req.local, req.remote, req.name])
}

// One serial worker per workspace. Never resolve queued paths against a later
// directory or replay a decision to replace a file on a retry.
export function useTransfers(api: Transport, active: () => boolean) {
  const local = shallowRef<Pane>()
  const remote = shallowRef<Pane & { id: string }>()
  const dragging = shallowRef<{ upload: boolean; names: string[] }>()
  const prompt = shallowRef<Prompt>()
  const status = shallowRef<{ upload: boolean; text: string; error?: boolean }>()
  const waiting = shallowRef<TransferJob[]>([])
  const history = shallowRef<TransferJob[]>([])
  const current = shallowRef<TransferJob>()
  const paused = shallowRef(false)
  const pending = computed(() => waiting.value.length + (current.value ? 1 : 0))
  const busy = computed(() => pending.value > 0)
  const stopping = shallowRef(false)
  const remoteReady = computed(() => active() && !prompt.value && !!remote.value && !remote.value.blocked)
  const ready = computed(
    () => remoteReady.value && !!local.value && !local.value.blocked && local.value.path !== '此电脑',
  )
  const keys = new Set<string>()
  let resolve: ((choice: Decision) => void) | undefined
  let decision: Promise<Decision> | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let disposed = false
  let worker: Promise<void> | undefined
  const connected = (job: TransferJob) => !disposed && remote.value?.id === job.session

  function ask(question: Prompt) {
    prompt.value = question
    decision = new Promise<Decision>((done) => {
      resolve = done
    })
    return decision
  }

  function answer(choice: Decision) {
    prompt.value = undefined
    resolve?.(choice)
    resolve = undefined
    decision = undefined
  }

  function dismiss() {
    clearTimeout(timer)
    status.value = undefined
  }

  function finish(job: TransferJob) {
    const { batch, request } = job
    keys.delete(key(job.session, request))
    if (job.state === 'done') {
      batch.done++
      batch.last = job.savedName ?? request.name
    } else if (job.state === 'skipped') batch.skipped++
    else if (job.state === 'failed') batch.failure = job.error!
    else batch.cancelled = true
    history.value = [job, ...history.value.slice(0, 99)]
    if (--batch.remaining || disposed) return
    const { done, failure } = batch
    const upload = request.upload
    const pane = upload ? remote.value : local.value
    const target = upload ? request.remote : request.local
    if (done && pane?.path === target && !pane.blocked && (!upload || connected(job))) pane.refresh()
    dismiss()
    status.value = { upload, get text() { return batchSummary(upload, batch) }, error: !!failure }
    if (!failure) timer = setTimeout(dismiss, 4000)
  }

  async function transfer(job: TransferJob) {
    let reading = false
    const timer = setInterval(async () => {
      if (reading || job.state !== 'running') return
      reading = true
      try {
        const value = await api.TransferProgress(job.session, job.id)
        if (value?.ready && current.value === job && job.state === 'running') {
          job.total = value.total
          job.bytes = value.bytes
        }
      } catch {
        // Transfer itself reports failures. A late poll can outlive a session.
      } finally {
        reading = false
      }
    }, 180)
    let conflict: 'keep' | 'replace' | undefined =
      job.request.conflict === 'keep' || job.request.conflict === 'replace'
        ? job.request.conflict
        : undefined
    const req = job.request
    try {
      while (connected(job) && !stopping.value) {
        job.state = 'running'
        const result = await api.Transfer(job.session, { ...req, task: job.id, conflict })
        if (!result.conflict) {
          job.state = 'done'
          job.savedName = result.name
          job.total = job.bytes = result.bytes
          job.resumed = result.resumed ?? 0
          return
        }
        // An Explorer drop can be awaiting confirmation when this copy reports a conflict.
        if (decision) await decision
        if (!connected(job) || stopping.value) break
        job.state = 'conflict'
        const choice = await ask({
          title: t('目标中已有同名项'),
          description: t('{0} 中已存在「{1}」。', req.upload ? req.remote : req.local, req.name),
          canReplace: result.canReplace,
        })
        if (!connected(job) || stopping.value) break
        if (choice === 'skip') {
          job.state = 'skipped'
          return
        }
        if (choice !== 'keep' && choice !== 'replace') break
        conflict = choice
      }
      job.state = 'cancelled'
    } catch (e) {
      job.state = stopping.value ? 'cancelled' : 'failed'
      if (!stopping.value) job.error = rawMessage(e)
    } finally {
      clearInterval(timer)
      if (!connected(job) && job.state !== 'done') {
        job.state = 'failed'
        job.error = 'SFTP 连接已断开'
      }
    }
  }

  function drain(): Promise<void> | undefined {
    if (worker || disposed || paused.value || !waiting.value.length) return worker
    worker = (async () => {
      while (!disposed && !paused.value && waiting.value.length) {
        const job = waiting.value[0]!
        waiting.value = waiting.value.slice(1)
        current.value = job
        stopping.value = false
        dismiss()
        await transfer(job)
        current.value = undefined
        stopping.value = false
        finish(job)
      }
      worker = undefined
    })()
    return worker
  }

  async function enqueue(session: string, requests: TransferRequest[]) {
    const batch = newBatch()
    const jobs: TransferJob[] = []
    for (const request of requests) {
      const identity = key(session, request)
      if (keys.has(identity)) continue
      keys.add(identity)
      batch.remaining++
      jobs.push(
        shallowReactive<TransferJob>({
          // Different workspaces can send progress and cancel calls to the same session.
          id: crypto.randomUUID(),
          session,
          request,
          batch,
          state: 'waiting',
          bytes: 0,
        }),
      )
    }
    if (!jobs.length) return
    waiting.value = [...waiting.value, ...jobs]
    await drain()
    return jobs[0]
  }

  // External editors need the actual published name, including any "(2)"
  // suffix. This also works in a project tab, which has no local pane.
  async function downloadCopy(id: string, directory: string, item: { name: string; kind: string }, local: string) {
    if (disposed || !id || remote.value?.id !== id) fail('SFTP 连接已断开')
    if (busy.value || prompt.value || paused.value) fail('SFTP 会话正忙或已关闭')
    const job = await enqueue(id, [{
      local, remote: directory, name: item.name, kind: item.kind, upload: false, conflict: 'keep',
    }])
    if (!job || !connected(job)) fail('SFTP 连接已断开')
    if (job.error) throw new Error(job.error)
    return job.state === 'done' ? job.savedName : undefined
  }

  async function run(upload: boolean, names: string[], folder = '', external = false) {
    if (!names.length || !remote.value || !(external ? upload && remoteReady.value : ready.value)) return
    const { id, path } = remote.value
    const localPath = local.value?.path ?? ''
    const destination = upload ? path : localPath
    const join = upload ? remotePath : windowsPath
    const target = folder ? join(destination, folder) : destination
    const items = names
      .map((name) => (external ? droppedSource(name) : { name, local: localPath }))
      .filter((item) => item.name && (!upload || item.local))
    if (!items.length) return
    if (external) {
      const choice = await ask({
        title: t('确认上传'),
        description: items.length === 1
          ? t('将{0}上传到 {1}？', t('「{0}」', items[0]!.name), target)
          : t('将 {0} 项上传到 {1}？', items.length, target),
        external: true,
      })
      if (choice !== 'upload' || disposed || remote.value?.id !== id) return
    }
    return enqueue(
      id,
      items.map((item) => ({
        name: item.name,
        upload,
        resume: true,
        local: upload ? item.local : target,
        remote: upload ? target : path,
      })),
    )
  }

  async function uploadPaths(paths: string[], folder = '', origin?: { sessionId: string; basePath: string }) {
    if (disposed || !paths.length || !remote.value || !remoteReady.value) return
    if (origin && remote.value.id !== origin.sessionId) return
    const id = origin ? origin.sessionId : remote.value.id
    const basePath = origin ? origin.basePath : remote.value.path
    const target = folder ? remotePath(basePath, folder) : basePath
    const items = paths.map(droppedSource).filter((item) => item.local && item.name)
    if (!items.length) return
    return enqueue(
      id,
      items.map((item) => ({
        name: item.name,
        upload: true,
        resume: true,
        local: item.local,
        remote: target,
      })),
    )
  }

  async function downloadTo(localDir: string, names: string[], origin?: { sessionId: string; basePath: string }) {
    if (disposed || !localDir || !names.length || !remote.value || !remoteReady.value) return
    if (origin && remote.value.id !== origin.sessionId) return
    const id = origin ? origin.sessionId : remote.value.id
    const basePath = origin ? origin.basePath : remote.value.path
    return enqueue(
      id,
      names.map((name) => ({
        name,
        upload: false,
        resume: true,
        local: localDir,
        remote: basePath,
      })),
    )
  }

  async function sync(upload: boolean, items: { name: string; replace?: boolean }[], localDir?: string, remoteDir?: string) {
    if (disposed || !items.length || !remote.value || !ready.value) return
    const sessionId = remote.value.id
    const lDir = localDir || local.value?.path || ''
    const rDir = remoteDir || remote.value.path
    if (!lDir || !rDir || lDir === '此电脑') return
    return enqueue(
      sessionId,
      items.map((item) => ({
        name: item.name,
        upload,
        resume: true,
        conflict: item.replace ? 'replace' : undefined,
        local: lDir,
        remote: rDir,
      })),
    )
  }

  function canResumeFailed(job: TransferJob): boolean {
    return (
      job.state === 'failed' &&
      !!job.request.resume &&
      !!remote.value &&
      !remote.value.blocked &&
      remote.value.id !== job.session &&
      !keys.has(key(remote.value.id, job.request))
    )
  }

  function resumeFailed(job: TransferJob) {
    if (!canResumeFailed(job) || !remote.value) return
    history.value = history.value.filter((row) => row !== job)
    return enqueue(remote.value.id, [{ ...job.request, resume: true }])
  }

  function cancel(target?: TransferJob) {
    const removed = target ? waiting.value.filter((job) => job === target) : waiting.value
    waiting.value = target ? waiting.value.filter((job) => job !== target) : []
    for (const job of removed) {
      job.state = 'cancelled'
      finish(job)
    }
    if (!waiting.value.length) paused.value = false
    const job = current.value
    if (!job || stopping.value || (target && job !== target)) return
    stopping.value = true
    if (job.state === 'conflict') answer('cancel')
    else void api.CancelTransfer(job.session, job.id).catch(() => {})
  }

  function retry(job: TransferJob) {
    if (
      !connected(job) ||
      !['failed', 'cancelled'].includes(job.state) ||
      keys.has(key(job.session, job.request))
    )
      return
    history.value = history.value.filter((row) => row !== job)
    return enqueue(job.session, [job.request])
  }

  function togglePause() {
    paused.value = !paused.value
    if (!paused.value) return drain()
  }

  watch(
    () => remote.value?.id,
    (id, old) => {
      dragging.value = undefined
      if (!old || id === old) return
      if (prompt.value) answer('cancel')
      const stale = waiting.value
      waiting.value = []
      paused.value = false
      for (const job of stale) {
        job.error = 'SFTP 连接已断开'
        job.state = 'failed'
        finish(job)
      }
    },
    { flush: 'sync' },
  )
  watch(active, (value) => {
    if (!value) dragging.value = undefined
  })
  onScopeDispose(() => {
    disposed = true
    dismiss()
    answer('cancel')
    if (current.value) cancel(current.value)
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
    pending,
    stopping,
    downloadCopy,
    run,
    sync,
    uploadPaths,
    downloadTo,
    cancel,
    status,
    dismiss,
    current,
    waiting,
    history,
    paused,
    togglePause,
    retry,
    canResumeFailed,
    resumeFailed,
    connected,
    clear: () => {
      history.value = []
    },
  }
}
