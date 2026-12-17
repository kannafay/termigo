import { splitRemotePath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { editorTool, projectSource, type ToolAPI } from './tool.ts'

export type Adapter = 'dlv' | 'debugpy'
export type DebugTarget = { adapter: Adapter; file: string; program: string; mode?: 'test' | 'debug' }
export type DebugEvent = {
  event: string
  body?: {
    threadId?: number
    reason?: string
    description?: string
    text?: string
    output?: string
    category?: string
    exitCode?: number
  }
}
export type Frame = {
  id: number
  name: string
  line: number
  column: number
  source?: { path?: string; name?: string }
}
export type Variable = { name: string; value: string; type?: string; variablesReference: number }
export type Scope = Pick<Variable, 'name' | 'variablesReference'> & {
  expensive?: boolean
  presentationHint?: string
}
export type Breakpoint = { verified: boolean; line?: number; message?: string }
type Pending = { finish: (error?: Error, value?: unknown) => void }

export function debugAdapter(file: string): Adapter | undefined {
  if (file.endsWith('.go')) return 'dlv'
  if (file.endsWith('.py')) return 'debugpy'
}

export function debugTarget(root: string, file: string): DebugTarget | undefined {
  if (!projectSource(root, file)) return
  const adapter = debugAdapter(file)
  if (!adapter) return
  if (adapter === 'dlv')
    return {
      adapter,
      file,
      program: splitRemotePath(file).path,
      mode: file.endsWith('_test.go') ? 'test' : 'debug',
    }
  return { adapter, file, program: file }
}

function launchOptions(root: string, target: DebugTarget) {
  const { program, mode, adapter } = target
  return adapter === 'dlv'
    ? { request: 'launch', type: 'go', name: 'Termigo', mode, program, cwd: program, outputMode: 'remote' }
    : {
        request: 'launch',
        type: 'debugpy',
        name: 'Termigo',
        program,
        cwd: root,
        console: 'internalConsole',
        redirectOutput: true,
        justMyCode: true,
        subProcess: false,
      }
}

// A launch is always initiated by the UI. Never honor a reverse request to
// start another debug session, run a terminal command or open a local path.
export function debugClient(
  api: ToolAPI,
  session: string,
  root: string,
  target: DebugTarget,
  onEvent: (event: DebugEvent) => void,
  onFailure: (error: unknown) => void,
) {
  const tool = editorTool(api, session, root, target.adapter, receive, fail)
  const pending = new Map<number, Pending>()
  let seq = 0
  let closed = false
  let connected = false
  let stopping = false
  let startup: ReturnType<typeof setTimeout> | undefined

  function fail(reason: unknown) {
    if (closed) return
    close()
    if (!stopping) onFailure(reason)
  }

  function receive(payload: string) {
    const msg = JSON.parse(payload)
    if (msg?.type === 'response') {
      const request = pending.get(msg.request_seq)
      if (!request) return
      const detail = msg.body?.error?.format || msg.message
      request.finish(
        msg.success ? undefined : Error(typeof detail === 'string' ? detail : t('调试请求失败')),
        msg.body,
      )
    } else if (msg?.type === 'event') {
      if (msg.event === 'initialized') clearTimeout(startup)
      onEvent(msg)
    } else if (msg?.type === 'request') {
      void tool.send({
        type: 'response',
        seq: ++seq,
        request_seq: msg.seq,
        command: msg.command,
        success: false,
        message: 'Unsupported request',
      })
    }
  }

  function request<T = void>(command: string, args: object = {}, timeout = 10000): Promise<T> {
    if (!connected || closed) return Promise.reject(Error(t('调试已结束')))
    const id = ++seq
    return new Promise<T>((resolve, reject) => {
      const timer = setTimeout(() => finish(Error(t('调试请求超时 · {0}', command))), timeout)
      function finish(error?: Error, value?: unknown) {
        clearTimeout(timer)
        pending.delete(id)
        if (error) reject(error)
        else resolve(value as T)
      }
      pending.set(id, { finish })
      void tool.send({ type: 'request', seq: id, command, arguments: args })
    })
  }

  async function start() {
    await tool.start()
    if (closed) return
    connected = true
    await request('initialize', {
      clientID: 'termigo',
      clientName: 'Termigo',
      adapterID: target.adapter === 'dlv' ? 'go' : 'debugpy',
      pathFormat: 'path',
      linesStartAt1: true,
      columnsStartAt1: true,
      supportsVariableType: true,
      supportsRunInTerminalRequest: false,
      supportsStartDebuggingRequest: false,
    })
    if (closed || stopping) return
    // debugpy waits for configurationDone before it answers launch. Handle
    // initialized events independently from request completion.
    startup = setTimeout(() => fail(Error(t('调试器启动超时'))), 60000)
    await request('launch', launchOptions(root, target), 60000)
  }

  function close() {
    if (closed) return
    closed = true
    clearTimeout(startup)
    for (const req of pending.values()) req.finish(Error(t('调试已结束')))
    tool.close()
  }
  async function stop() {
    if (closed || stopping) return
    stopping = true
    try {
      if (connected) await request('disconnect', { terminateDebuggee: true }, 2000)
    } finally {
      close()
    }
  }
  return { start, request, stop, close }
}
