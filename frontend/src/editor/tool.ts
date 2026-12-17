import { inProject } from '../filePaths.ts'
import { t } from '../i18n.ts'
export type ToolAPI = {
  StartTool: (session: string, root: string, name: string) => Promise<string>
  ReadTool: (session: string, token: string) => Promise<string>
  WriteTool: (session: string, token: string, message: string) => Promise<void>
  CloseTool: (session: string, token: string) => Promise<void>
}

export function projectSource(root: string, path?: string) {
  if (
    typeof path !== 'string' ||
    path === root ||
    !inProject(root, path) ||
    /[\x00\r\n]/.test(path)
  )
    return
  if (
    path
      .slice(1)
      .split('/')
      .some((part) => !part || part === '.')
  )
    return
  return path
}

// Wails calls are asynchronous. Keep framed messages ordered and bind every
// pending read or write to the token and SSH session that created it.
export function editorTool(
  api: ToolAPI,
  session: string,
  root: string,
  name: string,
  receive: (payload: string) => void,
  failed: (error: unknown) => void,
) {
  let token = ''
  let closed = false
  let writing = Promise.resolve()

  async function read() {
    while (!closed) {
      const data = await api.ReadTool(session, token)
      if (closed) return
      if (!data) throw Error(t('{0} 已停止', name))
      receive(data)
    }
  }
  function fail(reason: unknown) {
    if (!closed) failed(reason)
  }
  async function start() {
    token = await api.StartTool(session, root, name)
    if (closed) {
      await api.CloseTool(session, token)
      return
    }
    void read().catch(fail)
  }
  function send(message: object) {
    writing = writing
      .then(async () => {
        if (!closed) await api.WriteTool(session, token, JSON.stringify(message))
      })
      .catch(fail)
    return writing
  }
  function close() {
    if (closed) return
    closed = true
    if (token) void api.CloseTool(session, token).catch(() => {})
  }
  return { start, send, close }
}
