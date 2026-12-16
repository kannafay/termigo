import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { message } from '../errors.ts'
import { language, t } from '../i18n.ts'
import type { Opener, Program } from '../desktop'
import type { OpenTarget } from './fileActions.ts'
import type { useTransfers } from './useTransfers.ts'

// Program IDs are issued by the native picker and expire with the process.
const recent = shallowRef<Program>()
type API = Pick<typeof Opener, 'Open' | 'PickProgram'>
type Transfers = Pick<ReturnType<typeof useTransfers>, 'downloadCopy' | 'local' | 'remote' | 'current' | 'cancel'>

export function useOpenWith(
  target: () => OpenTarget | undefined,
  transfers: Transfers,
  api: API,
  chooseFolder: (initial: string) => Promise<string>,
  close: () => void,
) {
  const program = shallowRef('')
  const folder = shallowRef('')
  const saved = shallowRef('')
  const error = shallowRef('')
  const phase = shallowRef<'choosing' | 'downloading' | 'opening'>()
  const busy = computed(() => !!phase.value)
  let stopped = false

  watch(target, item => {
    if (!item) return
    program.value = item.kind === 'directory' ? 'explorer' : 'windows'
    const local = transfers.local.value
    folder.value = local && !local.blocked && local.path !== '此电脑' ? local.path : ''
    saved.value = error.value = ''
    phase.value = undefined
    stopped = false
  }, { immediate: true })

  async function browse(application: boolean) {
    const item = target()
    if (!item || busy.value) return
    phase.value = 'choosing'
    error.value = ''
    try {
      if (application) {
        const next = await api.PickProgram(language.value === 'en')
        if (next.id) {
          recent.value = next
          if (target() === item) program.value = next.id
        }
      } else {
        const path = await chooseFolder(folder.value)
        if (path && target() === item) folder.value = path
      }
    } catch (e) {
      if (target() === item) error.value = message(e)
    } finally {
      if (target() === item) phase.value = undefined
    }
  }

  function cancel() {
    if (phase.value !== 'downloading' || stopped) return
    stopped = true
    const job = transfers.current.value
    if (job && job.session === target()?.session) transfers.cancel(job)
  }
  onScopeDispose(() => {
    cancel()
    stopped = true
  })

  async function open() {
    const item = target()
    if (!item || busy.value || !program.value) return
    if (item.session && !folder.value) return
    error.value = ''
    stopped = false
    try {
      if (item.session && !saved.value) {
        phase.value = 'downloading'
        const result = await transfers.downloadCopy(item.session, item.path, item, folder.value)
        if (target() !== item) return
        if (!result) return
        saved.value = result
      }
      if (stopped || target() !== item) return
      if (item.session && transfers.remote.value?.id !== item.session) throw new Error(t('SFTP 连接已断开'))
      phase.value = 'opening'
      // Keep a successful copy on picker cancellation or launch failure, so
      // another program can retry without downloading the same file twice.
      const opened = await api.Open(
        item.session ? folder.value : item.path, saved.value || item.name, item.kind, program.value,
      )
      if (opened === true && !stopped && target() === item) close()
    } catch (e) {
      if (!stopped && target() === item) error.value = message(e)
    } finally {
      if (target() === item) phase.value = undefined
    }
  }

  return { program, folder, saved, recent, phase, busy, error, browse, open, cancel }
}
