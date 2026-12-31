import { computed, shallowRef, watch, type Ref } from 'vue'
import type { Host, Hosts, TextDocument } from '../desktop'
import { useErrorMessage } from '../errors.ts'
import type { TextTarget } from './useRemoteText'

export const recoverDrafts = shallowRef(false)
export function refreshDraftRecovery() {
  try {
    recoverDrafts.value = localStorage.getItem('recoverDrafts') === 'true'
  } catch {
    recoverDrafts.value = false
  }
}
refreshDraftRecovery()

export function startDraftRecoverySync() {
  if (typeof window === 'undefined') return () => {}
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === 'recoverDrafts') refreshDraftRecovery()
  }
  window.addEventListener('storage', onStorage)
  return () => window.removeEventListener('storage', onStorage)
}

export type Recovery = {
  host: Host
  vault: Pick<typeof Hosts, 'SealDraft' | 'UnsealDraft'>
  storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>
}
const owners = new Map<string, () => void>()
const openEditors = new Set<() => void>()

export function discardOpenDrafts() {
  for (const discard of openEditors) discard()
}

// Only the editor that wrote or explicitly recovered a snapshot can remove it.
// An unopened backup must survive reading a file, cancelling or closing a tab.
export function useDraftRecovery(
  recovery: Recovery | undefined,
  target: () => TextTarget | undefined,
  source: Ref<TextDocument | undefined>,
  draft: Ref<string>,
  dirty: Readonly<Ref<boolean>>,
) {
  const warning = useErrorMessage()
  const available = shallowRef(false)
  let restore: (() => Promise<void>) | undefined
  const identity = computed(() => {
    const file = target()
    if (!recovery || !recoverDrafts.value || !file) return ''
    const h = recovery.host
    return JSON.stringify([h.id, h.user, h.address, h.port, h.jumpIds?.length ? h.jumpIds : h.jumpId, file.path, file.name])
  })

  watch(identity, async (id, _, onCleanup) => {
    if (!id || !recovery) return
    const { storage, vault } = recovery
    let key = ''
    let disposed = false
    let owned: string | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    let generation = 0
    const failed = '未能保存恢复副本，请检查凭据库和本地空间'

    function discard() {
      generation++
      clearTimeout(timer)
      timer = undefined
      if (owners.get(key) !== discard) return
      owners.delete(key)
      try {
        if (owned && storage.getItem(key) === owned) storage.removeItem(key)
        owned = null
      } catch {
        warning.value = failed
      }
    }

    async function backup() {
      timer = undefined
      const doc = source.value
      if (!dirty.value || !doc || doc.readOnly || disposed) return
      const run = ++generation
      try {
        const sealed = await vault.SealDraft(id, JSON.stringify([doc.revision, draft.value]))
        if (run !== generation || disposed || !dirty.value || source.value !== doc) return
        if (storage.getItem(key) !== owned || (owners.has(key) && owners.get(key) !== discard)) {
          warning.value = '另有恢复副本，本次修改仅保留在内存中'
          return
        }
        storage.setItem(key, sealed)
        owned = sealed
        owners.set(key, discard)
        warning.value = ''
      } catch {
        if (run === generation) warning.value = failed
      }
    }

    function update() {
      if (!dirty.value) {
        warning.value = ''
        discard()
      } else if (key && !timer) {
        timer = setTimeout(backup, 800)
      }
    }

    const stop = watch([draft, source], update)
    openEditors.add(discard)
    onCleanup(() => {
      openEditors.delete(discard)
      disposed = true
      stop()
      discard()
      available.value = false
      restore = undefined
      warning.value = ''
    })
    try {
      const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(id))
      if (disposed) return
      key = 'draft.' + btoa(String.fromCharCode(...new Uint8Array(hash)))
      const stored = storage.getItem(key)
      if (dirty.value) update()
      if (!stored || owners.has(key)) return
      available.value = true
      restore = async () => {
        const doc = source.value
        if (!doc || doc.readOnly || dirty.value || disposed) return
        try {
          const [revision, text] = JSON.parse(await vault.UnsealDraft(id, stored))
          if (disposed || dirty.value || source.value !== doc) return
          if (owners.has(key) || storage.getItem(key) !== stored || typeof text !== 'string' || typeof revision !== 'string') {
            warning.value = '无法验证恢复草稿，请检查凭据库和文件'
            return
          }
          available.value = false
          owned = stored
          owners.set(key, discard)
          warning.value = ''
          if (text === doc.text) return discard()
          if (revision !== doc.revision) {
            source.value = { ...doc, readOnly: '远程版本已变化，请复制草稿后重新加载' }
          }
          draft.value = text
        } catch (error) {
          if (!disposed) warning.value = error
        }
      }
    } catch {
      if (!disposed) warning.value = failed
    }
  }, { immediate: true, flush: 'sync' })
  return { available, warning, restore: () => restore?.() }
}
