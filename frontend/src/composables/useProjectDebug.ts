import { computed, onScopeDispose, shallowReactive, shallowRef, watch } from 'vue'
import {
  debugAdapter,
  debugClient,
  debugTarget,
  type Breakpoint,
  type DebugEvent,
  type DebugTarget,
  type Frame,
  type Scope,
  type Variable,
} from '../editor/debug.ts'
import { projectSource, type ToolAPI } from '../editor/tool.ts'
import type { ProjectFiles } from './useProjectFiles'

export type DebugAction = 'continue' | 'pause' | 'next' | 'stepIn' | 'stepOut'
export type ProjectDebug = ReturnType<typeof useProjectDebug>
type Client = ReturnType<typeof debugClient>
type Phase = 'idle' | 'starting' | 'running' | 'paused' | 'stopping' | 'ended'

function message(reason: unknown) {
  return reason instanceof Error ? reason.message : String(reason)
}
const validID = (id: number | undefined): id is number =>
  Number.isSafeInteger(id) && id !== undefined && id >= 0

export function useProjectDebug(root: string, session: () => string, files: ProjectFiles, api: ToolAPI) {
  const phase = shallowRef<Phase>('idle')
  const panel = shallowRef<'variables' | 'stack' | 'output'>('output')
  const target = shallowRef<DebugTarget>()
  const output = shallowRef('')
  const error = shallowRef('')
  const reason = shallowRef('')
  const frames = shallowRef<Frame[]>([])
  const frame = shallowRef<Frame>()
  const scopes = shallowRef<Scope[]>([])
  const inspecting = shallowRef(false)
  const busy = shallowRef(false)
  const breakpoints = shallowReactive(new Map<string, number[]>())
  const rejected = shallowReactive(new Map<string, number[]>())
  const selected = computed(() => (files.selected.value?.source.value ? files.selected.value.fullPath : ''))
  const candidate = computed(() => debugTarget(root, selected.value))
  const running = computed(() => !['idle', 'ended'].includes(phase.value))
  const canStart = computed(
    () =>
      !!session() &&
      !!candidate.value &&
      !running.value &&
      !files.saving.value &&
      !files.selected.value?.loading.value,
  )
  const marker = computed(() =>
    candidate.value
      ? {
          lines: breakpoints.get(selected.value) ?? [],
          rejected: rejected.get(selected.value) ?? [],
          current: frame.value?.source?.path === selected.value ? frame.value.line : undefined,
        }
      : undefined,
  )
  let client: Client | undefined
  let configured = false
  let thread: number | undefined
  let pauseVersion = 0
  let frameVersion = 0

  function append(text: string) {
    output.value = (output.value + text).slice(-65536)
  }
  function clearPause() {
    pauseVersion++
    frameVersion++
    inspecting.value = false
    frame.value = undefined
    frames.value = []
    scopes.value = []
    reason.value = ''
    busy.value = false
  }
  function finish(current: Client, failure?: unknown) {
    if (current !== client) return
    client = undefined
    configured = false
    clearPause()
    thread = undefined
    rejected.clear()
    phase.value = 'ended'
    panel.value = 'output'
    if (failure) error.value = message(failure)
    void current.stop().catch(() => {})
  }
  async function stop() {
    const current = client
    if (!current || phase.value === 'stopping') return
    phase.value = 'stopping'
    clearPause()
    try {
      await current.stop()
      finish(current)
    } catch (e) {
      finish(current, e)
    }
  }

  async function sendBreakpoints(current: Client, path: string) {
    const lines = breakpoints.get(path) ?? []
    const result = await current.request<{ breakpoints: Breakpoint[] }>('setBreakpoints', {
      source: { path },
      breakpoints: lines.map((line) => ({ line })),
      sourceModified: false,
    })
    if (client !== current || lines !== breakpoints.get(path)) return
    const failed = lines.filter((_, i) => !result?.breakpoints?.[i]?.verified)
    rejected.set(path, failed)
    if (failed.length) append('未能绑定断点 · ' + path + ' · ' + failed.join(', ') + '\n')
  }
  function setLines(lines: number[]) {
    const path = selected.value
    const candidateTool = candidate.value?.adapter
    if (!candidateTool) return
    const next = [...new Set(lines.filter((n) => Number.isSafeInteger(n) && n > 0))].sort((a, b) => a - b)
    if (next.length) breakpoints.set(path, next)
    else breakpoints.delete(path)
    rejected.delete(path)
    const current = client
    if (current && configured && candidateTool === target.value?.adapter) {
      void sendBreakpoints(current, path).catch((e) => {
        if (current !== client || breakpoints.get(path) !== (next.length ? next : undefined)) return
        rejected.set(path, next)
        error.value = message(e)
      })
    }
  }

  async function configure(current: Client) {
    if (configured || current !== client) return
    configured = true
    const requests = []
    for (const path of breakpoints.keys()) {
      if (debugAdapter(path) === target.value?.adapter) requests.push(sendBreakpoints(current, path))
    }
    await Promise.all(requests)
    if (current !== client || phase.value === 'stopping') return
    await current.request('configurationDone')
    if (current === client && phase.value === 'starting') phase.value = 'running'
  }

  function source(item: Frame) {
    return projectSource(root, item.source?.path)
  }
  async function selectFrame(item: Frame) {
    const current = client
    if (!current || phase.value !== 'paused' || !frames.value.includes(item)) return
    const version = ++frameVersion
    frame.value = item
    scopes.value = []
    error.value = ''
    inspecting.value = true
    const file = source(item)
    if (file && Number.isSafeInteger(item.line) && item.line > 0) {
      const slash = file.lastIndexOf('/')
      files.open(
        { session: session(), path: file.slice(0, slash) || '/', name: file.slice(slash + 1) },
        {
          line: item.line,
          column: validID(item.column) && item.column > 0 ? item.column : 1,
          value: '',
        },
      )
    }
    try {
      const response = await current.request<{ scopes: Scope[] }>('scopes', { frameId: item.id })
      if (version === frameVersion)
        scopes.value = response.scopes.filter(
          (s) => typeof s?.name === 'string' && validID(s.variablesReference) && s.variablesReference > 0,
        )
    } catch (e) {
      if (version === frameVersion) error.value = message(e)
    } finally {
      if (version === frameVersion) inspecting.value = false
    }
  }

  async function variables(reference: number) {
    const current = client
    if (!current || phase.value !== 'paused') return []
    const version = frameVersion
    const response = await current.request<{ variables: Variable[] }>('variables', {
      variablesReference: reference,
    })
    if (version !== frameVersion) return []
    const items = response.variables.filter(
      (v) => typeof v?.name === 'string' && typeof v.value === 'string' && validID(v.variablesReference),
    )
    if (target.value?.adapter === 'debugpy') {
      // debugpy lists synthetic groups such as "special variables" before real locals.
      const group = (v: Variable) =>
        Number(!v.value && v.variablesReference > 0 && v.name.endsWith(' variables'))
      items.sort((a, b) => group(a) - group(b))
    }
    return items
  }

  async function firstThread(current: Client) {
    const result = await current.request<{ threads: { id: number }[] }>('threads')
    const id = result.threads.find((t) => validID(t?.id))?.id
    if (!validID(id)) throw Error('没有可调试的线程')
    return id
  }
  async function paused(current: Client, body: DebugEvent['body']) {
    clearPause()
    thread = undefined
    const version = pauseVersion
    phase.value = 'paused'
    panel.value = 'variables'
    reason.value = body?.description || body?.text || ''
    if (body?.reason === 'exception') append('异常 · ' + reason.value + '\n')
    error.value = ''
    inspecting.value = true
    try {
      const id = validID(body?.threadId) ? body.threadId : await firstThread(current)
      if (version !== pauseVersion) return
      thread = id
      const result = await current.request<{ stackFrames: Frame[] }>('stackTrace', {
        threadId: id,
        startFrame: 0,
        levels: 80,
      })
      if (version !== pauseVersion) return
      frames.value = result.stackFrames.filter((f) => validID(f?.id) && typeof f.name === 'string')
      const initial = frames.value[0]
      if (!initial) throw Error('没有可用的调用帧')
      await selectFrame(initial)
    } catch (e) {
      if (version === pauseVersion) {
        error.value = message(e)
        inspecting.value = false
      }
    }
  }
  async function control(command: DebugAction) {
    const current = client
    if (!current || busy.value || phase.value !== (command === 'pause' ? 'running' : 'paused')) return
    const version = pauseVersion
    busy.value = true
    error.value = ''
    try {
      const id = command === 'pause' || thread === undefined ? await firstThread(current) : thread
      if (version !== pauseVersion) return
      await current.request(command, { threadId: id })
      if (version === pauseVersion && command !== 'pause') {
        clearPause()
        phase.value = 'running'
      }
    } catch (e) {
      if (version === pauseVersion) error.value = message(e)
    } finally {
      if (version === pauseVersion) busy.value = false
    }
  }
  function event(current: Client, { event, body }: DebugEvent) {
    if (current !== client) return
    if (event === 'output' && body?.category !== 'telemetry' && typeof body?.output === 'string')
      append(body.output)
    if (event === 'exited' && Number.isInteger(body?.exitCode))
      append('\n进程已退出，退出码 ' + body?.exitCode + '\n')
    if (event === 'terminated') return finish(current)
    if (phase.value === 'stopping') return
    if (event === 'initialized') void configure(current).catch((e) => finish(current, e))
    if (event === 'stopped') void paused(current, body)
    if (event === 'continued') {
      clearPause()
      phase.value = 'running'
    }
  }

  async function launch(entry: DebugTarget) {
    if (!canStart.value || candidate.value?.file !== entry.file || files.dirty.value) return
    target.value = candidate.value
    panel.value = 'output'
    output.value = ''
    error.value = ''
    phase.value = 'starting'
    function failed(e: unknown) {
      if (phase.value !== 'stopping') finish(current, e)
    }
    const current: Client = debugClient(
      api,
      session(),
      root,
      target.value,
      (msg) => event(current, msg),
      failed,
    )
    client = current
    try {
      await current.start()
    } catch (e) {
      failed(e)
    }
  }

  function reset() {
    if (client) finish(client)
    phase.value = 'idle'
    error.value = ''
    output.value = ''
    target.value = undefined
  }
  watch(session, reset, { flush: 'sync' })
  onScopeDispose(reset)
  return {
    phase,
    panel,
    target,
    candidate,
    running,
    canStart,
    reason,
    error,
    output,
    marker,
    frames,
    frame,
    scopes,
    inspecting,
    busy,
    launch,
    control,
    stop,
    selectFrame,
    variables,
    setLines,
    reset,
  }
}
