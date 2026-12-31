import { useErrorMessage } from '../errors.ts'
import { shallowRef } from 'vue'
import type { Host, Login, OpenResult, Sessions } from '../desktop'
import { beginSession } from './sessionAttempt.ts'
import { mergeLogin } from '../hosts/jumpChain.ts'

type Transport = Pick<typeof Sessions, 'OpenSFTP' | 'CancelOpen' | 'WaitSFTP' | 'Close'>
type Attempt = ReturnType<typeof beginSession>
export type SftpConnection = ReturnType<typeof createSftpConnection>

function connectionSignature(h: Host): string {
  return JSON.stringify({
    address: h.address,
    port: h.port,
    user: h.user,
    auth: h.auth,
    hasSecret: !!h.hasSecret,
    keyFingerprint: h.keyFingerprint ?? '',
    identityFile: h.identityFile ?? '',
    agentForward: !!h.agentForward,
    proxy: h.proxy ?? null,
    jumpId: h.jumpId ?? '',
    jumpIds: h.jumpIds ?? null,
  })
}

export type SftpConnectionOptions = {
  initialSessionId?: string
  registerSession?: (id: string) => void
  releaseSession?: (id: string) => void
}

// Related tabs share the authenticated channel, never a saved copy of the login.
// Each tab still owns its own directory history, selection and editor.
export function createSftpConnection(
  api: Transport,
  initialHost: Host,
  options?: SftpConnectionOptions,
) {
  let host = initialHost
  let pendingInitialId = options?.initialSessionId ?? ''
  const id = shallowRef(pendingInitialId)
  const failure = useErrorMessage()
  const prompt = shallowRef<OpenResult>()
  let owners = 0
  let login: Login = {}
  let lastJump: Login['jump']
  let lastJumps: Login['jumps']
  let opening: Attempt | undefined

  function closeSession(key: string) {
    if (!key) return
    if (options?.releaseSession) options.releaseSession(key)
    else void api.Close(key)
  }

  function updateHost(next: Host) {
    const prevSig = connectionSignature(host)
    host = next
    if (prevSig === connectionSignature(next)) return
    const shouldReconnect = !id.value && owners > 0 && (!!prompt.value || !!opening)
    opening?.cancel()
    opening = undefined
    login = {}
    lastJump = undefined
    lastJumps = undefined
    prompt.value = undefined
    if (shouldReconnect) {
      void connect()
    }
  }

  function cancel() {
    opening?.cancel()
    opening = undefined
    login = {}
    prompt.value = undefined
    failure.value = '已取消连接'
  }

  async function monitor(key: string) {
    try {
      await api.WaitSFTP(key)
      if (id.value === key) failure.value = 'SFTP 连接已断开'
    } catch (e) {
      if (id.value === key) failure.value = e
    } finally {
      if (id.value === key) {
        id.value = ''
        closeSession(key)
      }
    }
  }

  async function connect(reply: Login = {}) {
    if (opening || id.value || !owners) return
    login = mergeLogin(login, prompt.value, reply, lastJumps, lastJump)
    prompt.value = undefined
    failure.value = ''
    let request: Attempt | undefined
    try {
      request = beginSession(api, login, (input) => api.OpenSFTP(host, input))
      opening = request
      const result = await request.result
      if (opening !== request) {
        if (result.id) void api.Close(result.id)
        return
      }
      if (result.step) {
        prompt.value = result
        return
      }
      login = {}
      if (!result.id) {
        failure.value = result.offline || '无法连接 SFTP'
        return
      }
      lastJump = result.jump
      lastJumps = result.jumps?.length ? result.jumps : undefined
      options?.registerSession?.(result.id)
      id.value = result.id
      void monitor(result.id)
    } catch (e) {
      if (opening !== request) return
      login = {}
      failure.value = e
    } finally {
      if (opening === request) opening = undefined
    }
  }

  function attach() {
    if (++owners === 1) {
      if (pendingInitialId) {
        const adopted = pendingInitialId
        pendingInitialId = ''
        void monitor(adopted)
      } else {
        void connect()
      }
    }
  }

  function detach() {
    if (--owners) return
    cancel()
    const old = id.value
    id.value = ''
    pendingInitialId = ''
    if (old) closeSession(old)
  }

  return { id, failure, prompt, connect, cancel, attach, detach, updateHost }
}
