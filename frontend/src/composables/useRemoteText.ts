import { message, useErrorMessage } from '../errors.ts'
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import type { TextDocument, TextEdit } from '../desktop'
import { useDraftRecovery, type Recovery } from './useDraftRecovery.ts'

export type RemoteText = ReturnType<typeof useRemoteText>
export type TextTarget = { session: string; path: string; name: string }
export type TextAPI = {
  recovery?: Recovery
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
  const localError = useErrorMessage()
  const saveError = useErrorMessage()
  const error = computed(() => localError.value || saveError.value)
  const format = computed(() => {
    const doc = source.value
    return doc ? `UTF-8${doc.bom ? ' BOM' : ''} · ${message(doc.ending || '')}` : ''
  })
  const loading = shallowRef(false)
  const saving = shallowRef(false)
  const externalChanged = shallowRef(false)
  const dirty = computed(() => !!source.value && draft.value !== source.value.text)
  const recovery = useDraftRecovery(api.recovery, target, source, draft, dirty)
  const notice = computed(() => error.value || message(source.value?.readOnly || '') || recovery.warning.value)
  const connected = computed(() => !!session() && target()?.session === session())
  const canSave = computed(
    () => connected.value && dirty.value && !loading.value && !saving.value && !source.value?.readOnly,
  )
  let request: ReturnType<TextAPI['ReadRemoteText']> | undefined
  let syncing = false
  let syncQueued = false
  let disposed = false

  function reportError(e: unknown) {
    localError.value = e
  }

  function clearErrors() {
    localError.value = ''
    saveError.value = ''
  }

  function cancelRead() {
    void request?.cancel?.()
    request = undefined
    loading.value = false
  }

  async function reload() {
    const file = target()
    if (!file || !connected.value || saving.value || loading.value) return
    loading.value = true
    clearErrors()
    const pending = api.ReadRemoteText(file.session, file.path, file.name)
    request = pending
    try {
      const doc = await pending
      if (request !== pending || !connected.value) return
      source.value = doc
      draft.value = doc.text
      externalChanged.value = false
    } catch (e) {
      if (request === pending) reportError(e)
    } finally {
      if (request === pending) {
        request = undefined
        loading.value = false
      }
    }
  }

  // Refresh from disk without flashing loading state or disturbing cursor/focus.
  // Clean buffers hot-sync immediately; dirty buffers keep user edits intact.
  let pendingOnSync: ((text: string) => void) | undefined
  async function syncExternal(onSync?: (text: string) => void) {
    const file = target()
    if (disposed || !file || !connected.value || !source.value || loading.value || saving.value) return
    if (onSync) pendingOnSync = onSync
    if (syncing) {
      syncQueued = true
      return
    }
    syncing = true
    try {
      const doc = await api.ReadRemoteText(file.session, file.path, file.name)
      if (disposed || file !== target() || !connected.value || loading.value || saving.value || !source.value) return
      if (doc.revision === source.value.revision) {
        externalChanged.value = false
        return
      }
      if (!dirty.value) {
        pendingOnSync?.(doc.text)
        source.value = doc
        draft.value = doc.text
        externalChanged.value = false
        localError.value = ''
      } else if (doc.text === draft.value) {
        source.value = doc
        externalChanged.value = false
        saveError.value = ''
      } else {
        externalChanged.value = true
      }
    } catch {
      // Transient mid-save locks or external deletions settle on the next event.
    } finally {
      syncing = false
      if (syncQueued && !disposed) {
        syncQueued = false
        void syncExternal(pendingOnSync)
      }
    }
  }

  // Reserve the file and capture exactly what the user chose to save. A
  // workspace prepares all drafts together, then writes them one at a time.
  function prepareSave(onSaved = refreshed) {
    const file = target()
    const doc = source.value
    if (disposed || !file || !doc || !canSave.value) return
    const text = draft.value
    saving.value = true
    clearErrors()
    return async () => {
      try {
        if (disposed || file !== target() || !connected.value) return
        const revision = await api.SaveRemoteText(file.session, {
          path: file.path,
          name: file.name,
          revision: doc.revision,
          text,
        })
        if (disposed || file !== target() || !connected.value) return
        source.value = { ...doc, text, revision }
        externalChanged.value = false
        onSaved(file)
      } catch (e) {
        if (!disposed && file === target()) saveError.value = e
      } finally {
        if (!dirty.value) saveError.value = ''
        else if (!disposed && keepOnReconnect && (file !== target() || !connected.value)) {
          saveError.value = '保存时连接已中断，请核对远程版本后重试'
        }
        saving.value = false
      }
    }
  }

  async function save() {
    await prepareSave()?.()
  }

  // Undoing an edit also dismisses its failed save. A later clipboard or
  // read error must never make a draft eligible for "retry failed".
  watch(
    dirty,
    (changed) => {
      if (!changed) saveError.value = ''
    },
    { flush: 'sync' },
  )

  watch(
    target,
    (file, previous) => {
      cancelRead()
      // An editor stays bound to one host. Keep its draft and revision across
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
      clearErrors()
      externalChanged.value = false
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
  return {
    source,
    recovery,
    draft,
    error,
    notice,
    format,
    saveError,
    reportError,
    loading,
    saving,
    dirty,
    externalChanged,
    connected,
    canSave,
    reload,
    syncExternal,
    save,
    prepareSave,
  }
}
