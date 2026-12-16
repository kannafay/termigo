export type LanguageAPI = {
  StartLanguage: (session: string, root: string, name: string) => Promise<string>
  ReadLanguage: (session: string, token: string) => Promise<string>
  WriteLanguage: (session: string, token: string, message: string) => Promise<void>
  CloseLanguage: (session: string, token: string) => Promise<void>
}
export type Position = { line: number; character: number }
export type Span = { start: Position; end: Position }
export type Diagnostic = { range: Span; message: string; severity?: number }
export type EditorLanguage = {
  diagnostics: Diagnostic[]
  query: (
    kind: 'completion' | 'hover' | 'definition',
    position: Position,
    signal: AbortSignal,
  ) => Promise<unknown>
}
type Sync = { change?: number; save?: boolean | { includeText?: boolean } }
type InitializeResult = { capabilities?: { textDocumentSync?: number | Sync; positionEncoding?: string } }
type Published = { uri: string; version?: number; diagnostics: Diagnostic[] }
type Reply = { result?: unknown; error?: { message?: string } }

export function languageForFile(name: string) {
  if (!name.includes('.')) return
  const ext = name.toLowerCase().split('.').at(-1)
  switch (ext) {
    case 'go':
      return { server: 'gopls', id: 'go' }
    case 'py':
    case 'pyi':
      return { server: 'pyright-langserver', id: 'python' }
    case 'ts':
    case 'tsx':
    case 'mts':
    case 'cts':
      return { server: 'typescript-language-server', id: ext === 'tsx' ? 'typescriptreact' : 'typescript' }
    case 'js':
    case 'jsx':
    case 'mjs':
    case 'cjs':
      return { server: 'typescript-language-server', id: ext === 'jsx' ? 'javascriptreact' : 'javascript' }
  }
}

export function fileURI(path: string) {
  return 'file://' + path.split('/').map(encodeURIComponent).join('/')
}

// Do not let server-provided targets resolve to local files, other projects
// or arbitrary URLs. The SFTP reader also verifies the canonical directory.
export function projectPath(root: string, uri: unknown) {
  if (typeof uri !== 'string' || !uri.startsWith('file:///') || /[?#]/.test(uri)) return
  try {
    const path = decodeURIComponent(uri.slice(7))
    if (!path.startsWith(root === '/' ? '/' : root + '/') || /[\x00\r\n]/.test(path)) return
    if (
      path
        .slice(1)
        .split('/')
        .some((part) => !part || part === '.' || part === '..')
    )
      return
    return path
  } catch {
    return
  }
}

export function isPosition(value?: Position): value is Position {
  return (
    !!value &&
    Number.isSafeInteger(value.line) &&
    value.line >= 0 &&
    Number.isSafeInteger(value.character) &&
    value.character >= 0
  )
}

export function validSpan(range?: Span): range is Span {
  return (
    isPosition(range?.start) &&
    isPosition(range?.end) &&
    (range.start.line < range.end.line ||
      (range.start.line === range.end.line && range.start.character <= range.end.character))
  )
}

function offsetPosition(text: string, offset: number) {
  let line = 0
  let start = 0
  for (let i = text.indexOf('\n'); i >= 0 && i < offset; i = text.indexOf('\n', start)) {
    start = i + 1
    line++
  }
  return { line, character: offset - start }
}

// Monaco and LSP both count UTF-16 code units. Collapse a burst of edits into
// one replacement without splitting a surrogate pair at either boundary.
export function textDelta(old: string, text: string) {
  let start = 0
  const limit = Math.min(old.length, text.length)
  while (start < limit && old[start] === text[start]) start++
  if (start && /[\uD800-\uDBFF]/.test(old.charAt(start - 1))) start--
  let same = 0
  while (same < limit - start && old.at(-same - 1) === text.at(-same - 1)) same++
  if (same && /[\uDC00-\uDFFF]/.test(old.charAt(old.length - same))) same--
  return {
    range: { start: offsetPosition(old, start), end: offsetPosition(old, old.length - same) },
    text: text.slice(start, text.length - same),
  }
}

export function languageClient(
  api: LanguageAPI,
  session: string,
  root: string,
  name: string,
  diagnostics: (message: Published) => void,
  failed: (reason: unknown) => void,
) {
  const folder = { uri: fileURI(root), name: root.split('/').at(-1) || '/' }
  const pendingRequests = new Map<number, (reply: Reply) => void>()
  let token = ''
  let next = 0
  let writing = Promise.resolve()
  let stopping = false
  let closed = false
  let initialized = false

  function close() {
    if (closed) return
    closed = true
    for (const finish of pendingRequests.values()) finish({})
    if (token) void api.CloseLanguage(session, token).catch(() => {})
  }

  function fail(error: unknown) {
    if (closed) return
    close()
    if (!stopping) failed(error)
  }

  // Wails calls are asynchronous. Preserve didOpen/change/query order even
  // when the previous write has not yet reached the SSH channel.
  function send(message: object) {
    writing = writing
      .then(async () => {
        if (!closed) await api.WriteLanguage(session, token, JSON.stringify({ jsonrpc: '2.0', ...message }))
      })
      .catch(fail)
    return writing
  }
  const notify = (method: string, params?: unknown) => send({ method, params })
  function request(method: string, params: unknown, timeout: number, signal?: AbortSignal) {
    if (closed || signal?.aborted) return Promise.resolve<Reply>({})
    const id = ++next
    return new Promise<Reply>((resolve) => {
      function finish(reply: Reply) {
        if (!pendingRequests.delete(id)) return
        clearTimeout(timer)
        signal?.removeEventListener('abort', cancel)
        resolve(reply)
      }
      function cancel() {
        finish({})
        if (method !== 'shutdown') void notify('$/cancelRequest', { id })
      }
      const timer = setTimeout(cancel, timeout)
      pendingRequests.set(id, finish)
      signal?.addEventListener('abort', cancel, { once: true })
      void send({ id, method, params })
    })
  }

  async function read() {
    while (!closed) {
      const payload = await api.ReadLanguage(session, token)
      if (!payload) throw Error('远程语言服务已停止')
      const msg = JSON.parse(payload)
      if (closed || msg?.jsonrpc !== '2.0') continue
      const { method, id, params } = msg
      if (!method) {
        pendingRequests.get(id)?.(msg)
      } else if (id !== undefined) {
        // No editor commands or workspace edits initiated by a remote server.
        if (method === 'workspace/configuration' && Array.isArray(params?.items))
          void send({ id, result: params.items.map(() => null) })
        else if (method === 'workspace/workspaceFolders') void send({ id, result: [folder] })
        else if (method === 'window/workDoneProgress/create') void send({ id, result: null })
        else void send({ id, error: { code: -32601, message: 'Method not supported' } })
      } else if (
        !stopping &&
        method === 'textDocument/publishDiagnostics' &&
        Array.isArray(params?.diagnostics)
      ) {
        diagnostics(params)
      }
    }
  }

  async function start() {
    token = await api.StartLanguage(session, root, name)
    if (closed) {
      await api.CloseLanguage(session, token)
      return
    }
    void read().catch(fail)
    const reply = await request(
      'initialize',
      {
        processId: null,
        clientInfo: { name: 'Termigo' },
        rootUri: folder.uri,
        workspaceFolders: [folder],
        capabilities: {
          general: { positionEncodings: ['utf-16'] },
          workspace: { workspaceFolders: true, configuration: true },
          textDocument: {
            synchronization: { didSave: true },
            completion: { completionItem: { snippetSupport: false } },
            hover: { contentFormat: ['plaintext'] },
            definition: { linkSupport: true },
            publishDiagnostics: { versionSupport: true },
          },
        },
      },
      20000,
    )
    if (closed) return
    const caps = (reply.result as InitializeResult | undefined)?.capabilities
    if (!caps || (caps.positionEncoding && caps.positionEncoding !== 'utf-16')) {
      fail(Error(reply.error?.message || '语言服务未响应或不支持 UTF-16'))
      return
    }
    initialized = true
    void notify('initialized', {})
    const sync = caps.textDocumentSync
    return typeof sync === 'number' ? { change: sync, save: true } : (sync ?? {})
  }

  async function stop() {
    if (stopping || closed) return
    stopping = true
    if (initialized) {
      const result = await request('shutdown', undefined, 1200)
      if ('result' in result) await notify('exit')
    }
    close()
  }

  return { start, notify, request, stop }
}
