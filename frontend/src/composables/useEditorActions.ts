import { onScopeDispose, shallowRef, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'
import type { RemoteText } from './useRemoteText'

type Action = 'close' | 'reload'

// Keep focus on the loading panel until both the remote document and Monaco
// are ready. Moving to another control cancels the handoff naturally.
export function useEditorFocus(
  panel: Readonly<Ref<HTMLElement | null>>,
  editor: Readonly<Ref<{ ready: boolean; focus(): void } | null>>,
) {
  watch(
    () => editor.value?.ready,
    (ready) => {
      const target = panel.value
      if (ready && target && target.ownerDocument.activeElement === target) editor.value?.focus()
    },
    { flush: 'post' },
  )

  return () => {
    if (editor.value?.ready) editor.value.focus()
    else panel.value?.focus({ preventScroll: true })
  }
}

// A background tab can also request a close. Always act on the original file.
export function useEditorActions<T extends RemoteText>(close: (file: T, discard?: boolean) => void) {
  const confirm = shallowRef<{ file: T; action: Action }>()

  function run(file: T, action: Action, discard: boolean) {
    if (action === 'close') close(file, discard)
    else void file.reload()
  }

  function request(file: T, action: Action = 'close') {
    if (file.saving.value || confirm.value) return
    if (action === 'reload' && (!file.connected.value || file.loading.value)) return
    if (file.dirty.value) confirm.value = { file, action }
    else run(file, action, false)
  }

  function discard() {
    const choice = confirm.value
    if (!choice || choice.file.saving.value) return
    confirm.value = undefined
    run(choice.file, choice.action, true)
  }

  return { confirm, request, discard }
}

// Clipboard writes can finish after a tab switch, reload or further edit.
export function useEditorCopy(file: MaybeRefOrGetter<RemoteText>, write: (text: string) => Promise<unknown>) {
  const copied = shallowRef(false)
  let attempt = 0
  let resetTimer: ReturnType<typeof setTimeout> | undefined
  function reset() {
    attempt++
    if (resetTimer !== undefined) {
      clearTimeout(resetTimer)
      resetTimer = undefined
    }
    copied.value = false
  }
  watch([() => toValue(file), () => toValue(file).draft.value, () => toValue(file).source.value], reset, {
    flush: 'sync',
  })
  onScopeDispose(reset)

  async function copy() {
    const target = toValue(file)
    const id = ++attempt
    try {
      await write(target.draft.value)
      if (id === attempt) {
        copied.value = true
        if (resetTimer !== undefined) clearTimeout(resetTimer)
        resetTimer = setTimeout(() => {
          resetTimer = undefined
          if (id === attempt) copied.value = false
        }, 1800)
      }
    } catch (error) {
      if (id === attempt) {
        copied.value = false
        target.reportError(error)
      }
    }
  }

  return { copy, copied }
}
