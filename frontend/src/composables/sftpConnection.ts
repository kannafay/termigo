import { t } from '../i18n.ts'
import { message } from '../errors.ts'
import { shallowRef } from 'vue'
import type { Directory, Host, Login, OpenResult, Sessions } from '../desktop'

type Transport = Pick<typeof Sessions, 'OpenSFTP' | 'WaitSFTP' | 'Close'>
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
  let opening: ReturnType<Transport['OpenSFTP']> | undefined

  function cancel() {
    login = {}
    prompt.value = undefined
    failure.value = t('已取消连接')
  }

  async function connect(reply: Login = {}) {
    if (opening || id.value || !owners) return
    login = { ...login, jump: prompt.value?.jump, ...reply }
    prompt.value = undefined
    failure.value = ''
    try {
      opening = api.OpenSFTP(host, login)
      const result = await opening
      opening = undefined
      if (!owners) {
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
      try {
        await api.WaitSFTP(result.id)
        failure.value = t('SFTP 连接已断开')
      } finally {
        if (owners) void api.Close(result.id)
        id.value = ''
      }
    } catch (e) {
      login = {}
      if (owners) failure.value = message(e)
    } finally {
      opening = undefined
    }
  }

  function attach() {
    if (++owners === 1) void connect()
  }

  function detach() {
    if (--owners) return
    login = {}
    prompt.value = undefined
    if (id.value) void api.Close(id.value)
    else void opening?.cancel()
  }

  return { id, failure, prompt, connect, cancel, attach, detach }
}
