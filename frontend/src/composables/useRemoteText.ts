import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import type { TextDocument, TextEdit } from '../desktop'

export type TextTarget = { session: string; path: string; name: string }
export type TextAPI = {
  ReadRemoteText: (
    session: string,
    path: string,
    name: string,
  ) => Promise<TextDocument> & { cancel?: () => unknown }
  SaveRemoteText: (session: string, edit: TextEdit) => Promise<string>
}

export function useRemoteText(
  api: TextAPI,
  target: () => TextTarget | undefined,
  session: () => string,
  refreshed: (file: TextTarget) => void,
  keepOnReconnect = false,
) {
  const source = shallowRef<TextDocument>()
  const draft = shallowRef('')
  const error = shallowRef('')
  const loading = shallowRef(false)
  const saving = shallowRef(false)
  const dirty = computed(() => !!source.value && draft.value !== source.value.text)
  const connected = computed(() => !!session() && target()?.session === session())
  const canSave = computed(
    () => connected.value && dirty.value && !loading.value && !saving.value && !source.value?.readOnly,
  )
  let request: ReturnType<TextAPI['ReadRemoteText']> | undefined
  let disposed = false

  function cancelRead() {
    void request?.cancel?.()
    request = undefined
    loading.value = false
  }

  async function reload() {
    const file = target()
    if (!file || !connected.value || saving.value || loading.value) return
    loading.value = true
    error.value = ''
    const pending = api.ReadRemoteText(file.session, file.path, file.name)
    request = pending
    try {
      const doc = await pending
      if (request !== pending || !connected.value) return
      source.value = doc
      draft.value = doc.text
    } catch (e) {
      if (request === pending) error.value = e instanceof Error ? e.message : String(e)
    } finally {
      if (request === pending) {
        request = undefined
        loading.value = false
      }
    }
  }

  async function save() {
    const file = target()
    const doc = source.value
    if (!file || !doc || !canSave.value) return
    saving.value = true
    error.value = ''
    const text = draft.value
    try {
      const revision = await api.SaveRemoteText(file.session, {
        path: file.path,
        name: file.name,
        revision: doc.revision,
        text,
      })
      if (disposed || file !== target()) return
      source.value = { ...doc, text, revision }
      if (connected.value) refreshed(file)
    } catch (e) {
      if (!disposed && file === target()) error.value = e instanceof Error ? e.message : String(e)
    } finally {
      saving.value = false
    }
  }

  watch(
    target,
    (file, previous) => {
      cancelRead()
      // A project stays bound to one host. Keep its draft and revision across
      // sessions; only an explicit save may publish it after reconnecting.
      if (
        keepOnReconnect &&
        source.value &&
        file &&
        previous &&
        file.path === previous.path &&
        file.name === previous.name
      )
        return
      error.value = ''
      source.value = undefined
      draft.value = ''
      if (file) void reload()
    },
    { immediate: true, flush: 'sync' },
  )
  onScopeDispose(() => {
    disposed = true
    cancelRead()
  })
  return { source, draft, error, loading, saving, dirty, connected, canSave, reload, save }
}
