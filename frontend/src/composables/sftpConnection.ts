import { t } from '../i18n.ts'
import { message } from '../errors.ts'
import { shallowRef } from 'vue'
import type { Directory, Host, Login, OpenResult, Sessions } from '../desktop'
import { beginSession } from './sessionAttempt.ts'

type Transport = Pick<typeof Sessions, 'OpenSFTP' | 'CancelOpen' | 'WaitSFTP' | 'Close'>
type Attempt = ReturnType<typeof beginSession>
export type SftpConnection = ReturnType<typeof createSftpConnection>
export type Project = {
  root: string
  connection?: SftpConnection
  takeInitial?: () => Directory | undefined
}

// Hand off the validated listing once. Copies and reconnects must read afresh.
export function createProject(connection: SftpConnection, directory: Directory): Project {
  const session = connection.id.value
  let initial: Directory | undefined = directory
  return {
    root: directory.path,
    connection,
    takeInitial() {
      const listing = initial
      initial = undefined
      return session === connection.id.value ? listing : undefined
    },
  }
}

// Related tabs share the authenticated channel, never a saved copy of the login.
// Each tab still owns its own directory history, selection and editor.
export function createSftpConnection(api: Transport, host: Host) {
  const id = shallowRef('')
  const failure = shallowRef('')
  const prompt = shallowRef<OpenResult>()
  let owners = 0
  let login: Login = {}
  let opening: Attempt | undefined

  function cancel() {
    opening?.cancel()
    opening = undefined
    login = {}
    prompt.value = undefined
    failure.value = t('已取消连接')
  }

  async function monitor(key: string) {
    try {
      await api.WaitSFTP(key)
      if (id.value === key) failure.value = t('SFTP 连接已断开')
    } catch (e) {
      if (id.value === key) failure.value = message(e)
    } finally {
      if (id.value === key) {
        id.value = ''
        void api.Close(key)
      }
    }
  }

  async function connect(reply: Login = {}) {
    if (opening || id.value || !owners) return
    login = { ...login, jump: prompt.value?.jump, ...reply }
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
        failure.value = result.offline ? message(result.offline) : t('无法连接 SFTP')
        return
      }
      id.value = result.id
      void monitor(result.id)
    } catch (e) {
      if (opening !== request) return
      login = {}
      failure.value = message(e)
    } finally {
      if (opening === request) opening = undefined
    }
  }

  function attach() {
    if (++owners === 1) void connect()
  }

  function detach() {
    if (--owners) return
    cancel()
    const old = id.value
    id.value = ''
    if (old) void api.Close(old)
  }

  return { id, failure, prompt, connect, cancel, attach, detach }
}
